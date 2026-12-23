package intention

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/platform/auth"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
	"alter/internal/platform/realtime"
)

// Controls is the contract's DiscoveryControls.
type Controls struct {
	SpontaneousEnabled    *bool    `json:"spontaneous_enabled,omitempty"`
	SocialMode            string   `json:"social_mode,omitempty"`
	SerendipityEnabled    bool     `json:"serendipity_enabled"`
	SerendipityCategories []string `json:"serendipity_categories"` // empty means every kind but sensitive ones
	ExcludedCategories    []string `json:"excluded_categories"`
	ExcludedTopics        []string `json:"excluded_topics"`
	MaxDistanceKM         int      `json:"max_distance_km"`
	Frequency             string   `json:"frequency"`
}

// Controls reads what the member allows.
func (s *Service) Controls(ctx context.Context, q db.Querier, me uuid.UUID) (Controls, error) {
	enabled := true
	c := Controls{&enabled, "balanced", true, []string{}, []string{}, []string{}, 25, "weekly"}
	err := q.QueryRow(ctx, `SELECT spontaneous_enabled,social_mode,serendipity_enabled, serendipity_categories, excluded_categories, excluded_topics, max_distance_km, frequency
		FROM discovery_controls WHERE profile_id = $1`, me).
		Scan(&c.SpontaneousEnabled, &c.SocialMode, &c.SerendipityEnabled, &c.SerendipityCategories, &c.ExcludedCategories, &c.ExcludedTopics, &c.MaxDistanceKM, &c.Frequency)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return c, err
}

// SetControls stores what the member allows. It holds from the next step of
// every search.
func (s *Service) SetControls(ctx context.Context, tx pgx.Tx, me uuid.UUID, c Controls) (Controls, error) {
	c.SerendipityCategories, c.ExcludedCategories, c.ExcludedTopics = unique(c.SerendipityCategories), unique(c.ExcludedCategories), unique(c.ExcludedTopics)
	for _, id := range c.SerendipityCategories {
		if x, ok := s.cat.Category(id); !ok || x.Sensitive {
			return c, httpx.Invalid("Choose from the list. Manage romantic introductions separately in Settings.")
		}
	}
	for _, id := range c.ExcludedCategories {
		if _, ok := s.cat.Category(id); !ok {
			return c, httpx.Invalid("Choose kinds from the list.")
		}
	}
	for _, id := range c.ExcludedTopics {
		if _, ok := s.cat.Topic(id); !ok {
			return c, httpx.Invalid("Choose topics from the list.")
		}
	}
	if c.MaxDistanceKM < 1 || c.MaxDistanceKM > 20000 {
		return c, httpx.Invalid("Choose a distance from 1 to 20,000 km.")
	}
	if c.SocialMode != "" && c.SocialMode != "reserved" && c.SocialMode != "balanced" && c.SocialMode != "outgoing" {
		return c, httpx.Invalid("Choose Reserved, Balanced or Outgoing.")
	}
	if c.Frequency != "daily" && c.Frequency != "weekly" && c.Frequency != "monthly" {
		return c, httpx.Invalid("Choose daily, weekly or monthly.")
	}
	if err := tx.QueryRow(ctx, `INSERT INTO discovery_controls (profile_id, serendipity_enabled, serendipity_categories, excluded_categories,
			excluded_topics, max_distance_km, frequency,spontaneous_enabled,social_mode) VALUES ($1, $2, $3, $4, $5, $6, $7,COALESCE($8,true),COALESCE(NULLIF($9,''),'balanced'))
		ON CONFLICT (profile_id) DO UPDATE SET serendipity_enabled = EXCLUDED.serendipity_enabled, serendipity_categories = EXCLUDED.serendipity_categories,
			excluded_categories = EXCLUDED.excluded_categories, excluded_topics = EXCLUDED.excluded_topics,
			max_distance_km = EXCLUDED.max_distance_km, frequency = EXCLUDED.frequency,
 spontaneous_enabled=COALESCE($8,discovery_controls.spontaneous_enabled),social_mode=COALESCE(NULLIF($9,''),discovery_controls.social_mode)
 RETURNING spontaneous_enabled,social_mode`,
		me, c.SerendipityEnabled, c.SerendipityCategories, c.ExcludedCategories, c.ExcludedTopics, c.MaxDistanceKM, c.Frequency, c.SpontaneousEnabled, c.SocialMode).Scan(&c.SpontaneousEnabled, &c.SocialMode); err != nil {
		return c, err
	}
	return c, s.Realtime.Publish(ctx, tx, me, realtime.MeUpdated, nil)
}

func (s *Service) controls(ctx context.Context, _ *http.Request) (any, error) {
	return s.Controls(ctx, s.DB, auth.Profile(ctx).ID)
}

func (s *Service) saveControls(ctx context.Context, r *http.Request) (any, error) {
	in, err := httpx.Decode[Controls](r)
	if err != nil {
		return nil, err
	}
	err = db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		in, err = s.SetControls(ctx, tx, auth.Profile(ctx).ID, in)
		return err
	})
	if err != nil {
		return nil, err
	}
	return in, nil
}
