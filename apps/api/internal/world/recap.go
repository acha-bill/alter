package world

import (
	"context"
	"strings"
	"time"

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
