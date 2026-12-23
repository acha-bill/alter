package profile

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
)

// ErrNoPerson is returned for someone who is unknown, blocked in either
// direction, suspended or gone. The viewer cannot tell which.
var ErrNoPerson = httpx.NotFound("We could not find that person.")

// Look is how an agent appears to other members.
type Look struct {
	Name      string `json:"name"`
	AvatarID  string `json:"avatar_id"`
	Accent    string `json:"accent"`
	Accessory string `json:"accessory"`
}

// Person is the contract's Person: only what one viewer may see right now.
type Person struct {
	ID           uuid.UUID `json:"id"`
	FirstName    string    `json:"first_name"`
	AgeRange     *string   `json:"age_range"`
	Headline     *string   `json:"headline"`
	AreaLabel    *string   `json:"area_label"`
	DistanceBand *string   `json:"distance_band"`
	PhotoURL     *string   `json:"photo_url"` // only while the two are connected
	Verified     bool      `json:"verified"`
	TestMember   bool      `json:"test_member"`
	Agent        Look      `json:"agent"`
}

// Person returns what viewer may see of other, or ErrNoPerson. It does not check
// that the two have a reason to meet: the caller does.
//
// Distance is measured to the middle of the other person's area, about 3 km wide,
// plus the 2.5 km they may be from it. Otherwise a viewer who keeps moving their own
// location could find where the bands change and work out the exact place.
func (s *Service) Person(ctx context.Context, q db.Querier, viewer, other uuid.UUID) (Person, error) {
	p := Person{ID: other}
	var photo *string
	var metres *float64
	var age *int
	err := q.QueryRow(ctx, `
		SELECT p.first_name, NULLIF(p.headline, ''), NULLIF(p.area_label, ''),
		       p.email_verified_at IS NOT NULL, p.synthetic,
		       date_part('year', age(($3::timestamptz AT TIME ZONE p.timezone)::date, p.birth_date))::int,
		       (SELECT ST_Distance(ST_SetSRID(ST_MakePoint(round(ST_X(p.location::geometry) / s.x) * s.x, y.lat), 4326)::geography, v.location) + 2500
		          FROM (SELECT round(ST_Y(p.location::geometry) / 0.03) * 0.03 AS lat) y,
		               LATERAL (SELECT 0.03 / GREATEST(cos(radians(y.lat)), 0.03) AS x) s),
		       CASE WHEN p.id = v.id OR EXISTS (SELECT 1 FROM connections c WHERE c.ended_at IS NULL
		              AND c.a_id = LEAST(p.id, v.id) AND c.b_id = GREATEST(p.id, v.id))
		            THEN p.photo_key END,
		       COALESCE(a.name, 'Agent'), COALESCE(a.avatar_id, 'moss'),
		       COALESCE(a.accent, 'default'), COALESCE(a.accessory, 'none')
		FROM profiles p JOIN profiles v ON v.id = $1 LEFT JOIN agents a ON a.profile_id = p.id
		WHERE p.id = $2 AND p.deleted_at IS NULL AND p.suspended_at IS NULL AND NOT is_blocked($1, $2)`,
		viewer, other, s.Clock()).
		Scan(&p.FirstName, &p.Headline, &p.AreaLabel, &p.Verified, &p.TestMember, &age, &metres, &photo,
			&p.Agent.Name, &p.Agent.AvatarID, &p.Agent.Accent, &p.Agent.Accessory)
	if errors.Is(err, pgx.ErrNoRows) {
		return Person{}, ErrNoPerson
	}
	if err != nil {
		return Person{}, err
	}
	p.AgeRange, p.DistanceBand = ageRange(age), distanceBand(metres)
	if photo != nil {
		link, err := s.Files.URL(ctx, *photo)
		if err != nil {
			return Person{}, err
		}
		p.PhotoURL = &link
	}
	return p, nil
}

func ageRange(age *int) *string {
	if age == nil {
		return nil
	}
	for _, b := range []struct {
		below int
		label string
	}{{25, "18 to 24"}, {35, "25 to 34"}, {45, "35 to 44"}, {55, "45 to 54"}, {65, "55 to 64"}} {
		if *age < b.below {
			return &b.label
		}
	}
	oldest := "65 or over"
	return &oldest
}

// distanceBand words a distance that is already rounded up, so it is never untrue.
func distanceBand(metres *float64) *string {
	if metres == nil {
		return nil
	}
	for _, b := range []struct {
		km    float64
		label string
	}{{5, "Within 5 km"}, {10, "Within 10 km"}, {25, "Within 25 km"}, {50, "Within 50 km"}, {100, "Within 100 km"}} {
		if *metres <= b.km*1000 {
			return &b.label
		}
	}
	far := "More than 100 km away"
	return &far
}
