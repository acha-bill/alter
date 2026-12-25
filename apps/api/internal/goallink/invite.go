package goallink

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/analytics"
	"alter/internal/entitlement"
	"alter/internal/intention"
	"alter/internal/llm"
	"alter/internal/match"
	"alter/internal/platform/auth"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
)

// Relations between a signed-in member and the person behind a link.
const (
	owner      = "owner"      // it is their own link
	connected  = "connected"  // they already have a chat
	introduced = "introduced" // an introduction is waiting for them
	talking    = "talking"    // the two agents have not finished
	none       = "none"       // no introduction this time
	fresh      = "new"
)

// You says where the viewer stands with the person behind a link.
type You struct {
	Relation     string     `json:"relation"`
	Conversation *uuid.UUID `json:"conversation_id"`
	Discovery    *uuid.UUID `json:"discovery_id"`
	Intention    *uuid.UUID `json:"intention_id"` // the goal concerned, always the viewer's own
}

func (s *Service) relation(ctx context.Context, q db.Querier, me uuid.UUID, l link) (You, error) {
	if l.Owner == me {
		return You{Relation: owner, Intention: &l.Goal}, nil
	}
	var y You
	var state *string
	err := q.QueryRow(ctx, `SELECT
			(SELECT c.id FROM conversations c JOIN connections k ON k.id = c.connection_id
				WHERE k.a_id = LEAST($1::uuid, $2) AND k.b_id = GREATEST($1::uuid, $2) AND k.ended_at IS NULL LIMIT 1),
			(SELECT d.id FROM discoveries d WHERE d.profile_id = $1 AND d.other_id = $2 AND NOT is_blocked($1, $2)
				AND d.status IN ('new', 'seen', 'investigating', 'accepted', 'saved') ORDER BY d.created_at DESC LIMIT 1),
			g.state, g.intention_id
		FROM (SELECT 1) one LEFT JOIN LATERAL (SELECT g.state, g.intention_id FROM goal_invites g JOIN goal_links x ON x.id = g.link_id
			WHERE g.profile_id = $1 AND x.intention_id = $3 AND (g.state = 'sent' OR g.state = 'none' AND g.updated_at > $4::timestamptz - interval '30 days')
			ORDER BY g.updated_at DESC LIMIT 1) g ON true`, me, l.Owner, l.Goal, s.Clock()).Scan(&y.Conversation, &y.Discovery, &state, &y.Intention)
	switch {
	case err != nil:
		return y, err
	case y.Conversation != nil:
		y.Relation = connected
	case y.Discovery != nil:
		y.Relation = introduced
	case state != nil && *state == "sent":
		y.Relation = talking
	case state != nil:
		y.Relation = none
	default:
		y.Relation = fresh
	}
	return y, nil
}

func (s *Service) you(ctx context.Context, r *http.Request) (any, error) {
	l, err := s.byCode(ctx, s.DB, r.PathValue("code"))
	if err != nil {
		return nil, err
	}
	return s.relation(ctx, s.DB, auth.Profile(ctx).ID, l)
}

// Goal names one of the member's own goals.
type Goal struct {
	ID        uuid.UUID `json:"id"`
	Objective string    `json:"objective"`
}

// Draft is the same goal as the owner's, ready for its new owner to edit. It is made
// of the approved text and the subjects any agent may say, and of nothing else.
type Draft struct {
	Category    string       `json:"category"`
	Objective   string       `json:"objective"`
	Topics      []string     `json:"topics"`
	RemoteOK    bool         `json:"remote_ok"`
	Preferences []match.Term `json:"preferences"`
}

// Invite is a link the member said yes to and has not acted on yet.
type Invite struct {
	Page
	Code  string `json:"code"`
	Draft Draft  `json:"draft"`
	// Intention is the draft they already made for it.
	Intention *uuid.UUID `json:"intention_id"`
	// Matching is an active goal of theirs that could answer this one as it is.
	Matching *Goal `json:"matching"`
	// Running is what they have active when their plan has no room for one more.
	Running []Goal `json:"running"`
}

// Saved is the answer of every invite route. Invite is null when there is none.
type Saved struct {
	Invite *Invite `json:"invite"`
	You    *You    `json:"you"` // only after saving
}

func (s *Service) load(ctx context.Context, q db.Querier, me uuid.UUID) (*Invite, error) {
	var id uuid.UUID
	var code string
	var draft *uuid.UUID
	err := q.QueryRow(ctx, `SELECT l.id, l.code, i.id FROM goal_invites g JOIN goal_links l ON l.id = g.link_id JOIN intentions o ON o.id = l.intention_id
		LEFT JOIN intentions i ON i.id = g.intention_id AND i.profile_id = g.profile_id AND i.status = 'draft' AND i.category = o.category
		WHERE g.profile_id = $1 AND g.state = 'saved'`, me).Scan(&id, &code, &draft)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	l, err := s.find(ctx, q, `l.id = $1`, id)
	if errors.As(err, &httpx.Error{}) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if l.Off {
		l.State, l.Text = "ended", ""
	}
	in := &Invite{Page: l.Page, Code: code, Intention: draft, Running: []Goal{}, Draft: Draft{Category: l.Category, Topics: []string{}, Preferences: []match.Term{}}}
	if l.State == "ended" {
		return in, nil
	}
	theirs, _, err := match.LoadWant(ctx, q, l.Goal, s.Clock())
	if err != nil {
		return nil, err
	}
	var text string
	if err := q.QueryRow(ctx, `SELECT text FROM goal_links WHERE id = $1`, l.ID).Scan(&text); err != nil {
		return nil, err
	}
	in.Draft.Topics, in.Draft.RemoteOK = s.told(theirs.Topics), theirs.RemoteOK
	// Anything else the owner chose to say in the approved words.
	if out, err := s.rules.ParseIntention(ctx, llm.ParseInput{Text: "Find " + text, Now: s.Clock()}); err == nil && out.Refusal == "" {
		for _, t := range out.Draft.Topics {
			if slices.Contains(theirs.Topics, t) && !slices.Contains(in.Draft.Topics, t) {
				in.Draft.Topics = append(in.Draft.Topics, t)
			}
		}
	}
	shared := theirs
	shared.Topics = in.Draft.Topics
	objective, preferences := s.matcher.Reply(shared, text)
	in.Draft.Objective = objective
	if preferences != nil {
		in.Draft.Preferences = preferences
	}

	rows, err := q.Query(ctx, `SELECT id, objective FROM intentions WHERE profile_id = $1 AND status = 'active'
		AND (expires_at IS NULL OR expires_at > $2) ORDER BY created_at DESC, id`, me, s.Clock())
	if err != nil {
		return nil, err
	}
	active, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Goal])
	if err != nil {
		return nil, err
	}
	for _, g := range active {
		mine, _, err := match.LoadWant(ctx, q, g.ID, s.Clock())
		if err != nil {
			return nil, err
		}
		if s.matcher.Answers(shared, mine) {
			in.Matching = &g
			break
		}
	}
	room, err := s.plans.Allowance(ctx, q, me, entitlement.Intention)
	if err != nil {
		return nil, err
	}
	if room.Limit != nil && room.Used >= *room.Limit && active != nil {
		in.Running = active
	}
	return in, nil
}

func (s *Service) saved(ctx context.Context, _ *http.Request) (any, error) {
	in, err := s.load(ctx, s.DB, auth.Profile(ctx).ID)
	return Saved{Invite: in}, err
}

func (s *Service) save(ctx context.Context, r *http.Request) (any, error) {
	in, err := httpx.Decode[struct {
		Code string `json:"code"`
	}](r)
	if err != nil {
		return nil, err
	}
	me := auth.Profile(ctx).ID
	var out Saved
	err = db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		l, err := s.byCode(ctx, tx, in.Code)
		if err != nil {
			return err
		}
		y, err := s.relation(ctx, tx, me, l)
		if err != nil {
			return err
		}
		out.You = &y
		if y.Relation != fresh || l.State != "open" {
			return nil // there is nothing to set up. The page says why.
		}
		// The lock keeps one saved invitation when two arrive together.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM profiles WHERE id = $1 FOR NO KEY UPDATE`, me); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM goal_invites WHERE profile_id = $1 AND state = 'saved' AND link_id <> $2`, me, l.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO goal_invites (link_id, profile_id, created_at, updated_at) VALUES ($1, $2, $3, $3)
			ON CONFLICT (link_id, profile_id) DO UPDATE SET state = 'saved', intention_id = CASE goal_invites.state WHEN 'saved' THEN goal_invites.intention_id END, investigation_id = NULL, sent_at = NULL, updated_at = EXCLUDED.updated_at`,
			l.ID, me, s.Clock()); err != nil {
			return err
		}
		out.Invite, err = s.load(ctx, tx, me)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// prepare remembers which draft was made for the invitation, so the draft can still be
// sent to the owner's agent after a break or from another device.
func (s *Service) prepare(ctx context.Context, r *http.Request) (any, error) {
	in, err := httpx.Decode[struct {
		Intention uuid.UUID `json:"intention_id"`
	}](r)
	if err != nil {
		return nil, err
	}
	me := auth.Profile(ctx).ID
	var out Saved
	err = db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := s.goals.One(ctx, tx, me, in.Intention); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE goal_invites SET intention_id = $2, updated_at = $3 WHERE profile_id = $1 AND state = 'saved'`, me, in.Intention, s.Clock())
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return noInvite
		}
		out.Invite, err = s.load(ctx, tx, me)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

var noInvite = httpx.Conflict("no_invite", "There is no invitation to answer any more. Open the link again.")

// drop forgets an invitation nobody acted on. The owner is not told.
func (s *Service) drop(ctx context.Context, _ *http.Request) (any, error) {
	_, err := s.DB.Exec(ctx, `DELETE FROM goal_invites WHERE profile_id = $1 AND state = 'saved'`, auth.Profile(ctx).ID)
	return Saved{}, err
}

// send starts the member's goal and has their agent talk to the owner's. When the plan
// has no room, the goals named in pause stop first, in the same step or not at all.
func (s *Service) send(ctx context.Context, r *http.Request) (any, error) {
	in, err := httpx.Decode[struct {
		Intention uuid.UUID   `json:"intention_id"`
		Pause     []uuid.UUID `json:"pause"`
	}](r)
	if err != nil {
		return nil, err
	}
	me := auth.Profile(ctx).ID
	var out intention.Intention
	err = db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		if out, err = s.goals.One(ctx, tx, me, in.Intention); err != nil {
			return err
		}
		var invite, linkID uuid.UUID
		err := tx.QueryRow(ctx, `SELECT id, link_id FROM goal_invites WHERE profile_id = $1 AND state = 'saved' FOR UPDATE`, me).Scan(&invite, &linkID)
		if errors.Is(err, pgx.ErrNoRows) {
			var sent bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM goal_invites WHERE profile_id = $1 AND intention_id = $2)`, me, in.Intention).Scan(&sent); err != nil || sent {
				return err // a second tap
			}
			return noInvite
		}
		if err != nil {
			return err
		}
		l, err := s.find(ctx, tx, `l.id = $1`, linkID)
		if err != nil && !errors.As(err, &httpx.Error{}) {
			return err
		}
		if err != nil || l.Off || l.State == "ended" {
			return httpx.Conflict("link_ended", "That goal has ended, so there is nobody to talk to. You can still start your own.")
		}
		if out.Category != l.Category {
			return httpx.Conflict("different_goal", "This is a different kind of goal from "+l.FirstName+"’s, so their agents have nothing to talk about.")
		}
		for _, id := range in.Pause {
			if id == in.Intention {
				continue
			}
			if _, err := s.goals.Change(ctx, tx, me, id, intention.Pause); err != nil {
				return err
			}
		}
		now := s.Clock()
		if _, err := tx.Exec(ctx, `UPDATE goal_invites SET state = 'sent', intention_id = $2, sent_at = $3, updated_at = $3 WHERE id = $1`, invite, in.Intention, now); err != nil {
			return err
		}
		// Queued before the wider search, because this is who the member asked for.
		if err := s.net.Invite(ctx, tx, invite); err != nil {
			return err
		}
		switch out.Status {
		case "active":
		case "draft":
			_, err = s.goals.Change(ctx, tx, me, in.Intention, intention.Activate)
		default:
			_, err = s.goals.Change(ctx, tx, me, in.Intention, intention.Resume)
		}
		if err != nil {
			return err
		}
		if err := s.stats.Track(ctx, tx, me, analytics.InviteSent, nil); err != nil {
			return err
		}
		out, err = s.goals.One(ctx, tx, me, in.Intention)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
