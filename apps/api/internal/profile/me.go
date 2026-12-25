package profile

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/platform/auth"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
	"alter/internal/platform/realtime"
)

// Unread holds the badge counts.
type Unread struct {
	Discoveries   int `json:"discoveries"`
	Chats         int `json:"chats"` // conversations with something new
	Notifications int `json:"notifications"`
	Approvals     int `json:"approvals"`
}

// Me is the contract's Me: the member's view of their own account.
type Me struct {
	ID             uuid.UUID `json:"id"`
	Email          string    `json:"email"`
	EmailVerified  bool      `json:"email_verified"`
	FirstName      string    `json:"first_name"`
	Headline       string    `json:"headline"`
	AreaLabel      string    `json:"area_label"`
	HasLocation    bool      `json:"has_location"` // a city, so distance can be measured
	WideArea       bool      `json:"wide_area"`    // a province or country, so it cannot
	Timezone       string    `json:"timezone"`
	Languages      []string  `json:"languages"`
	PhotoURL       *string   `json:"photo_url"`
	OnboardingStep string    `json:"onboarding_step"`
	Discoverable   bool      `json:"discoverable"`
	DatingOptIn    bool      `json:"dating_opt_in"`
	Role           string    `json:"role"`
	Plan           string    `json:"plan"`
	TestMember     bool      `json:"test_member"`
	Unread         Unread    `json:"unread"`
}

func (s *Service) load(ctx context.Context, q db.Querier, id uuid.UUID) (Me, error) {
	m := Me{ID: id, Plan: "free"}
	var photo *string
	err := q.QueryRow(ctx, `
		SELECT email, email_verified_at IS NOT NULL, first_name, headline, area_label,
		       location IS NOT NULL, COALESCE(wide_area, false), timezone, languages, photo_key, onboarding_step, discoverable,
		       true, role, synthetic,
		       (SELECT count(*) FROM discoveries WHERE profile_id = p.id AND status = 'new'),
		       (SELECT count(*) FROM conversation_members c WHERE c.profile_id = p.id AND c.left_at IS NULL
		          AND EXISTS (SELECT 1 FROM messages x WHERE x.conversation_id = c.conversation_id
		                      AND x.seq > c.last_read_seq AND x.sender_id IS DISTINCT FROM p.id)),
		       (SELECT count(*) FROM notifications WHERE profile_id = p.id AND read_at IS NULL),
		       (SELECT count(*) FROM disclosure_requests r WHERE r.owner_id = p.id AND r.state = 'pending'
		          AND r.expires_at > $2 AND NOT is_blocked(r.owner_id, r.recipient_id))
		FROM profiles p WHERE id = $1`, id, s.Clock()).
		Scan(&m.Email, &m.EmailVerified, &m.FirstName, &m.Headline, &m.AreaLabel, &m.HasLocation, &m.WideArea,
			&m.Timezone, &m.Languages, &photo, &m.OnboardingStep, &m.Discoverable, &m.DatingOptIn, &m.Role, &m.TestMember,
			&m.Unread.Discoveries, &m.Unread.Chats, &m.Unread.Notifications, &m.Unread.Approvals)
	if err != nil {
		return Me{}, err
	}
	if s.Plan != nil {
		if m.Plan, err = s.Plan(ctx, q, id); err != nil {
			return Me{}, err
		}
	}
	if photo != nil {
		link, err := s.Files.URL(ctx, *photo)
		if err != nil {
			return Me{}, err
		}
		m.PhotoURL = &link
	}
	return m, nil
}

func (s *Service) me(ctx context.Context, _ *http.Request) (any, error) {
	id := auth.Profile(ctx).ID
	if s.Seen != nil {
		if err := s.Seen(ctx, s.DB, id); err != nil { // never keep a member out because of a statistic
			s.Log.WarnContext(ctx, "a visit was not counted", "error", err)
		}
	}
	return result(s.load(ctx, s.DB, id))
}

func result(m Me, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return m, nil
}

// change runs fn with the caller's profile locked, tells their other screens and
// returns the new state.
func (s *Service) change(ctx context.Context, fn func(tx pgx.Tx, current Me) error) (any, error) {
	id := auth.Profile(ctx).ID
	var out Me
	err := db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM profiles WHERE id = $1 FOR NO KEY UPDATE`, id); err != nil {
			return err
		}
		current, err := s.load(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := fn(tx, current); err != nil {
			return err
		}
		if err := s.Realtime.Publish(ctx, tx, id, realtime.MeUpdated, nil); err != nil {
			return err
		}
		out, err = s.load(ctx, tx, id)
		return err
	})
	return result(out, err)
}

type meUpdate struct {
	FirstName    *string         `json:"first_name"`
	Headline     *string         `json:"headline"`
	AreaLabel    *string         `json:"area_label"`
	Location     json.RawMessage `json:"location"` // Reject legacy device coordinates, allow null to forget.
	Timezone     *string         `json:"timezone"`
	Languages    *[]string       `json:"languages"`
	Discoverable *bool           `json:"discoverable"`
	DatingOptIn  *bool           `json:"dating_opt_in"`
}

// Time zone can be set before the member chooses a name.
func (u meUpdate) onlyTimezone() bool {
	return u.FirstName == nil && u.Headline == nil && u.AreaLabel == nil && u.Location == nil &&
		u.Languages == nil && u.Discoverable == nil && u.DatingOptIn == nil
}

func (s *Service) update(ctx context.Context, r *http.Request) (any, error) {
	in, err := httpx.Decode[meUpdate](r)
	if err != nil {
		return nil, err
	}
	if auth.Profile(ctx).OnboardingStep == "eligibility" && !in.onlyTimezone() {
		return nil, errNameFirst
	}
	at, err := in.check()
	if err != nil {
		return nil, err
	}
	return s.change(ctx, func(tx pgx.Tx, me Me) error {
		if _, err := tx.Exec(ctx, `UPDATE profiles SET first_name = COALESCE($2, first_name), headline = COALESCE($3, headline),
				area_label = COALESCE($4, area_label), timezone = COALESCE($5, timezone), languages = COALESCE($6, languages),
				discoverable = COALESCE($7, discoverable), updated_at = $8 WHERE id = $1`,
			me.ID, in.FirstName, in.Headline, in.AreaLabel, in.Timezone, in.Languages, in.Discoverable, s.Clock()); err != nil {
			return err
		}
		if in.AreaLabel != nil || in.Location != nil {
			var lat, lng any
			if len(at) == 2 {
				lat, lng = at[0], at[1]
			}
			wide := in.AreaLabel != nil && *in.AreaLabel != "" && len(at) == 0
			if _, err := tx.Exec(ctx, `UPDATE profiles SET legacy_place = false, wide_area = $4,
				location = ST_SetSRID(ST_MakePoint($3, $2), 4326)::geography WHERE id = $1`, me.ID, lat, lng, wide); err != nil {
				return err
			}
		}
		if in.AreaLabel != nil {
			if err := s.note(ctx, tx, me.ID, "identity", "identity.area", "Lives around ", *in.AreaLabel); err != nil {
				return err
			}
		}
		if in.Languages != nil && !slices.Equal(*in.Languages, me.Languages) {
			if err := s.note(ctx, tx, me.ID, "background", "background.languages", "Speaks ", strings.Join(*in.Languages, ", ")); err != nil {
				return err
			}
		}
		// Old clients can still stop dating searches. Availability is now universal.
		if in.DatingOptIn != nil && !*in.DatingOptIn {
			return s.stopDating(ctx, tx, me)
		}
		return nil
	})
}

func (s *Service) note(ctx context.Context, tx pgx.Tx, id uuid.UUID, category, key, prefix, value string) error {
	if s.Note == nil {
		return nil
	}
	if value != "" {
		value = prefix + value
	}
	return s.Note(ctx, tx, id, category, key, value)
}

// check trims and validates the update, and returns a public city centre, if chosen.
func (u *meUpdate) check() ([]float64, error) {
	if u.FirstName != nil {
		name, err := cleanName(*u.FirstName)
		if err != nil {
			return nil, err
		}
		u.FirstName = &name
	}
	if u.Headline != nil {
		*u.Headline = strings.Join(strings.Fields(*u.Headline), " ")
		if utf8.RuneCountInString(*u.Headline) > 120 {
			return nil, httpx.Invalid("Keep your headline to 120 characters.")
		}
		if TooPrecise(*u.Headline) {
			return nil, httpx.Invalid("Leave addresses, links and contact details out of your headline. People you have not met can read it.")
		}
	}
	if u.Timezone != nil {
		if _, err := time.LoadLocation(*u.Timezone); err != nil || *u.Timezone == "" || *u.Timezone == "Local" {
			return nil, httpx.Invalid("Choose a time zone such as America/Toronto.")
		}
	}
	if u.Languages != nil {
		list := []string{}
		for _, l := range *u.Languages {
			l = strings.Join(strings.Fields(l), " ")
			if l == "" || utf8.RuneCountInString(l) > 40 || TooPrecise(l) {
				return nil, httpx.Invalid("Write each language as a short name, such as French.")
			}
			if !slices.ContainsFunc(list, func(x string) bool { return strings.EqualFold(x, l) }) {
				list = append(list, l)
			}
		}
		if len(list) > 10 {
			return nil, httpx.Invalid("Choose up to 10 languages.")
		}
		u.Languages = &list
	}
	if u.Location != nil && string(u.Location) != "null" {
		return nil, httpx.Invalid("Choose a city, province or country. Device coordinates are not accepted.")
	}
	if u.AreaLabel == nil || *u.AreaLabel == "" {
		return nil, nil
	}
	centre, ok := places[*u.AreaLabel]
	if !ok {
		return nil, httpx.Invalid("Choose a city, province or country from the suggestions.")
	}
	return centre, nil
}

func cleanName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	n := utf8.RuneCountInString(name)
	if n < 1 || n > 40 || !strings.ContainsFunc(name, unicode.IsLetter) || strings.ContainsFunc(name, unicode.IsControl) || TooPrecise(name) {
		return "", httpx.Invalid("Write your first name in up to 40 characters.")
	}
	return name, nil
}
