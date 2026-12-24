package notify

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"alter/internal/platform/db"
)

const weeklyHour = 9 // Monday, local time

type weeklyArgs struct{}

func (weeklyArgs) Kind() string { return "notify.weekly" }

type week struct {
	Profile                             uuid.UUID
	Agent                               string
	Discoveries, People, Groups, Events int
}

// weekly tells members what really happened in the last seven days, on Monday
// morning where they live. A week with nothing in it stays silent.
func (s *Service) weekly(ctx context.Context, _ *river.Job[weeklyArgs]) error {
	now := s.Clock()
	rows, err := s.DB.Query(ctx, `SELECT DISTINCT timezone FROM profiles WHERE deleted_at IS NULL AND suspended_at IS NULL`)
	if err != nil {
		return err
	}
	zones, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	due := map[string][]string{} // zones by local date, because Monday starts at different times
	for _, z := range zones {
		if local := now.In(zone(z)); local.Weekday() == time.Monday && local.Hour() >= weeklyHour {
			due[local.Format(time.DateOnly)] = append(due[local.Format(time.DateOnly)], z)
		}
	}
	for date, zones := range due {
		key := "week/" + date
		rows, err := s.DB.Query(ctx, `SELECT * FROM (
			SELECT p.id, COALESCE(a.name, 'Your agent'),
			  (SELECT count(*) FROM discoveries d WHERE d.profile_id = p.id AND d.created_at >= $2 AND NOT is_blocked(p.id, d.other_id))::int found,
			  (SELECT count(*) FROM connections k WHERE p.id IN (k.a_id, k.b_id) AND k.created_at >= $2 AND k.ended_at IS NULL)::int met,
			  (SELECT count(*) FROM group_members g WHERE g.profile_id = p.id AND g.state = 'joined' AND g.decided_at >= $2)::int joined,
			  (SELECT count(*) FROM activities x JOIN activity_responses r ON r.activity_id = x.id AND r.profile_id = p.id AND r.response = 'yes'
				WHERE x.state = 'done' AND x.starts_at >= $2)::int done
			FROM profiles p LEFT JOIN agents a ON a.profile_id = p.id
			WHERE p.timezone = ANY ($1) AND p.deleted_at IS NULL AND p.suspended_at IS NULL AND NOT p.synthetic
			  AND NOT EXISTS (SELECT 1 FROM notifications n WHERE n.profile_id = p.id AND n.dedupe_key = $3)) w
			WHERE found + met + joined + done > 0`, zones, now.AddDate(0, 0, -7), key)
		if err != nil {
			return err
		}
		list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[week])
		if err != nil {
			return err
		}
		for _, w := range list {
			if err := db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
				return s.Send(ctx, tx, w.Profile, Notice{Kind: Summary, Title: w.Agent + ": your week on Say Hi For Me",
					Body: w.text(), Link: "/world", DedupeKey: key})
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (w week) text() string {
	var parts []string
	add := func(n int, one, many string) {
		switch {
		case n == 1:
			parts = append(parts, one)
		case n > 1:
			parts = append(parts, fmt.Sprintf(many, n))
		}
	}
	add(w.Discoveries, "I found 1 person worth your time", "I found %d people worth your time")
	add(w.People, "you made 1 new connection", "you made %d new connections")
	add(w.Groups, "you joined 1 group", "you joined %d groups")
	add(w.Events, "1 plan went ahead", "%d plans went ahead")
	out := strings.Join(parts, ", ")
	if i := strings.LastIndex(out, ", "); i >= 0 {
		out = out[:i] + " and " + out[i+2:]
	}
	return "In the last seven days, " + out + "."
}
