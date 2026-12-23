package chat

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"alter/internal/platform/db"
	"alter/internal/profile"
)

// People is the profile package.
type People interface {
	Person(ctx context.Context, q db.Querier, viewer, other uuid.UUID) (profile.Person, error)
}

// FormerMember is shown instead of the name of a closed or suspended account.
const FormerMember = "Former member"

// Card is a Person reduced to a name and the look of the agent. Callers check
// that the reader already met them.
func Card(ctx context.Context, q db.Querier, id uuid.UUID) (profile.Person, error) {
	p := profile.Person{ID: id}
	err := q.QueryRow(ctx, `
		SELECT p.first_name, p.synthetic, COALESCE(a.name, 'Agent'), COALESCE(a.avatar_id, 'moss'),
		       COALESCE(a.accent, 'default'), COALESCE(a.accessory, 'none')
		FROM profiles p LEFT JOIN agents a ON a.profile_id = p.id WHERE p.id = $1`, id).
		Scan(&p.FirstName, &p.TestMember, &p.Agent.Name, &p.Agent.AvatarID, &p.Agent.Accent, &p.Agent.Accessory)
	return p, err
}

// Show returns the full Person, or a plain card once the viewer may no longer
// see the profile. An old conversation still needs a name for the other side.
func Show(ctx context.Context, q db.Querier, people People, viewer, other uuid.UUID) (profile.Person, error) {
	p, err := people.Person(ctx, q, viewer, other)
	if !errors.Is(err, profile.ErrNoPerson) {
		return p, err
	}
	var gone bool
	if err := q.QueryRow(ctx, `SELECT suspended_at IS NOT NULL OR deleted_at IS NOT NULL FROM profiles WHERE id = $1`, other).Scan(&gone); err != nil {
		return p, err
	}
	if gone {
		return profile.Person{ID: other, FirstName: FormerMember,
			Agent: profile.Look{Name: "Agent", AvatarID: "moss", Accent: "default", Accessory: "none"}}, nil
	}
	return Card(ctx, q, other)
}
