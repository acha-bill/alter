package world

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Scenery is a read-only rendering input. Explicit fields keep private names,
// admin metadata and future settings out of the member API.
type ambientWorld struct {
	ServerTime time.Time `json:"server_time"`
	Revision   int64     `json:"revision"`
	Settings   struct {
		Enabled   bool   `json:"enabled"`
		Maximum   int    `json:"maximum"`
		Automatic bool   `json:"automatic"`
		Activity  string `json:"activity"`
		IdleMin   int    `json:"idle_min"`
		IdleMax   int    `json:"idle_max"`
		MoveMin   int    `json:"move_min"`
		MoveMax   int    `json:"move_max"`
		Schedule  bool   `json:"schedule"`
	} `json:"settings"`
	Residents []struct {
		ID        string   `json:"id"`
		AvatarID  string   `json:"avatar_id"`
		Accent    string   `json:"accent"`
		Accessory string   `json:"accessory"`
		Districts []string `json:"districts"`
		Pace      string   `json:"pace"`
		Idle      int      `json:"idle"`
		Move      int      `json:"move"`
		Schedule  struct {
			Morning   string `json:"morning"`
			Afternoon string `json:"afternoon"`
			Evening   string `json:"evening"`
			Night     string `json:"night"`
		} `json:"schedule"`
	} `json:"residents"`
}

func (s *Service) ambient(ctx context.Context, now time.Time) (*ambientWorld, error) {
	a := ambientWorld{ServerTime: now.UTC()}
	// Read settings and the stable active roster from one snapshot. The client
	// can further reduce this cap using only walkers already visible to it.
	err := s.DB.QueryRow(ctx, `
        SELECT w.revision, w.config, (
            SELECT jsonb_agg(r.config || jsonb_build_object('id', r.id) ORDER BY r.id)
            FROM (
                SELECT id, config FROM admin_residents WHERE config @> '{"active":true}'
                ORDER BY id LIMIT LEAST((w.config->>'maximum')::int, 50)
            ) r
        ) FROM admin_world w
        WHERE w.singleton AND w.config @> '{"enabled":true}' AND (w.config->>'maximum')::int > 0`).
		Scan(&a.Revision, &a.Settings, &a.Residents)
	var pgErr *pgconn.PgError
	// Older databases may be serving the map during a rolling migration.
	if errors.Is(err, pgx.ErrNoRows) || (errors.As(err, &pgErr) && pgErr.Code == "42P01") {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if len(a.Residents) == 0 {
		return nil, nil
	}
	return &a, nil
}
