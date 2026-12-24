package world

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/platform/auth"
	"alter/internal/platform/db"
)

// MeetingRecaps renders private check-ins at their original times. Resolve all
// check-ins on one page together, applying today's permissions even to old
// replies. Only current agent names and public landmarks can enter a recap.
func (s *Service) MeetingRecaps(ctx context.Context, q db.Querier, times []time.Time) ([]string, error) {
	me := auth.Profile(ctx)
	loc, err := time.LoadLocation(me.Timezone)
	if err != nil {
		loc = time.UTC
	}
	starts := make([]time.Time, len(times))
	out := make([]string, len(times))
	for i, at := range times {
		y, m, d := at.In(loc).Date()
		starts[i] = time.Date(y, m, d, 0, 0, 0, 0, loc)
		out[i] = "I don't have any island chats to share from today."
	}
	rows, err := q.Query(ctx, `
		WITH latest AS (
			SELECT DISTINCT ON (day.n, other.profile_id) day.n, other.profile_id, e.district, e.started_at
			FROM unnest($2::timestamptz[], $3::timestamptz[]) WITH ORDINALITY AS day(start_at, until_at, n)
			JOIN island_seats mine ON mine.profile_id = $1
			JOIN visible_island_encounters e ON e.id = mine.encounter_id
			JOIN island_seats other ON other.encounter_id = e.id AND other.profile_id <> $1
			WHERE EXISTS (SELECT 1 FROM island_turns t WHERE t.encounter_id = e.id AND t.published_at BETWEEN day.start_at AND day.until_at)
			ORDER BY day.n, other.profile_id, e.started_at DESC, e.id
		), ranked AS (
			SELECT *, row_number() OVER (PARTITION BY n ORDER BY started_at DESC, profile_id) AS rank
			FROM latest
		)
		SELECT r.n - 1, a.name, p.synthetic, r.district
		FROM ranked r JOIN agents a ON a.profile_id = r.profile_id JOIN profiles p ON p.id = r.profile_id
		WHERE rank <= 4 ORDER BY n, rank`, me.ID, starts, times)
	if err != nil {
		return nil, err
	}
	names := make([][]string, len(times))
	var i int
	var name, district string
	var test bool
	_, err = pgx.ForEachRow(rows, []any{&i, &name, &test, &district}, func() error {
		if test {
			name += " (test agent)"
		}
		if d, ok := s.cat.District(district); ok {
			name += " " + landmark(d)
		}
		names[i] = append(names[i], name)
		return nil
	})
	if err != nil {
		return nil, err
	}
	for i, people := range names {
		switch len(people) {
		case 0:
			continue
		case 1:
			out[i] = "I met " + people[0] + "."
		case 2:
			out[i] = "I met " + strings.Join(people, " and ") + "."
		default:
			out[i] = "I met " + strings.Join(people[:2], ", ") + ", and " + people[2] + "."
			if len(people) > 3 {
				out[i] += " You can see more of my chats in Discoveries."
			}
		}
	}
	return out, nil
}

// ConversationForRecap pins the answer to the latest eligible encounter at
// the time of the question. Re-reading it after a block must not silently
// substitute a different person or expose a newer turn.
func (s *Service) ConversationForRecap(ctx context.Context, q db.Querier, name string, today bool, at time.Time) (uuid.UUID, bool, error) {
	me := auth.Profile(ctx)
	var start *time.Time
	if today {
		loc, err := time.LoadLocation(me.Timezone)
		if err != nil {
			loc = time.UTC
		}
		y, m, d := at.In(loc).Date()
		midnight := time.Date(y, m, d, 0, 0, 0, 0, loc)
		start = &midnight
	}
	var id *uuid.UUID
	var ambiguous bool
	err := q.QueryRow(ctx, `
 WITH conversations AS (
   SELECT e.id, other.profile_id, max(t.published_at) AS spoken
   FROM island_seats mine
   JOIN visible_island_encounters e ON e.id=mine.encounter_id AND e.state='closed'
   JOIN island_seats other ON other.encounter_id=e.id AND other.profile_id<>mine.profile_id
   JOIN agents a ON a.profile_id=other.profile_id
   JOIN island_turns t ON t.encounter_id=e.id
   WHERE mine.profile_id=$1 AND ($2::text='' OR lower(a.name)=lower($2))
     AND t.published_at<=$3 AND ($4::timestamptz IS NULL OR t.published_at>=$4)
   GROUP BY e.id,other.profile_id
 )
 SELECT (array_agg(id ORDER BY spoken DESC,id))[1], $2<>'' AND count(DISTINCT profile_id)>1
 FROM conversations`, me.ID, name, at, start).Scan(&id, &ambiguous)
	if err != nil || id == nil || ambiguous {
		return uuid.Nil, ambiguous, err
	}
	return *id, false, nil
}

// ConversationRecaps reads only the original participants' published lines.
// A transcript page can include many such questions. Resolve them in one
// query with today's permissions and each question's original time bound.
func (s *Service) ConversationRecaps(ctx context.Context, q db.Querier, ids []uuid.UUID, times []time.Time) ([]string, error) {
	me := auth.Profile(ctx)
	rows, err := q.Query(ctx, `
 SELECT request.n-1,e.district,peers.names,t.speaker_id=$1,a.name,p.synthetic,t.body
 FROM unnest($2::uuid[],$3::timestamptz[]) WITH ORDINALITY request(id,until_at,n)
 JOIN island_seats mine ON mine.profile_id=$1 AND mine.encounter_id=request.id
 JOIN visible_island_encounters e ON e.id=mine.encounter_id AND e.state='closed'
 JOIN island_turns t ON t.encounter_id=e.id AND t.published_at<=request.until_at
 JOIN agents a ON a.profile_id=t.speaker_id JOIN profiles p ON p.id=t.speaker_id
 CROSS JOIN LATERAL (
    SELECT array_agg(other.name || CASE WHEN peer.synthetic THEN ' (test agent)' ELSE '' END ORDER BY seat.seat) AS names
    FROM island_seats seat JOIN agents other ON other.profile_id=seat.profile_id
    JOIN profiles peer ON peer.id=seat.profile_id
    WHERE seat.encounter_id=e.id AND seat.profile_id<>$1
 ) peers
 ORDER BY request.n,t.ordinal`, me.ID, ids, times)
	if err != nil {
		return nil, err
	}
	type utterance struct{ speaker, body string }
	type chat struct {
		district string
		peers    []string
		lines    []utterance
	}
	chats := make([]chat, len(ids))
	var i int
	var district, name, body string
	var names []string
	var own, synthetic bool
	_, err = pgx.ForEachRow(rows, []any{&i, &district, &names, &own, &name, &synthetic, &body}, func() error {
		if own {
			name = "I"
		} else if synthetic {
			name += " (test agent)"
		}
		c := &chats[i]
		c.district, c.peers = district, names
		c.lines = append(c.lines, utterance{name, body})
		return nil
	})
	if err != nil {
		return nil, err
	}
	replies := make([]string, len(ids))
	for i, c := range chats {
		replies[i] = "I don’t have a conversation I can share for that."
		if len(c.lines) == 0 || len(c.peers) == 0 {
			continue
		}
		// Quote an adjacent exchange verbatim. A longer pair usually carries
		// more of the conversation than a greeting or a goodbye.
		best, score := 0, 0
		for j := 1; j < len(c.lines); j++ {
			length := utf8.RuneCountInString(c.lines[j-1].body) + utf8.RuneCountInString(c.lines[j].body)
			if length > score {
				best, score = j-1, length
			}
		}
		text := "I met " + strings.Join(c.peers, " and ")
		if d, ok := s.cat.District(c.district); ok {
			text += " " + landmark(d)
		}
		text += "."
		for _, line := range c.lines[best:min(best+2, len(c.lines))] {
			verb := "said"
			if strings.HasSuffix(strings.TrimSpace(line.body), "?") {
				verb = "asked"
			}
			text += " " + line.speaker + " " + verb + ", “" + line.body + "”"
		}
		replies[i] = text
	}
	return replies, nil
}
