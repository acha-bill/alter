package network

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/match"
	"alter/internal/notify"
	"alter/internal/platform/db"
	"alter/internal/platform/realtime"
	"alter/internal/world"
)

// InviteArgs checks one person who came through a shared link against the goal
// behind it.
type InviteArgs struct {
	InviteID uuid.UUID `json:"invite_id"`
}

func (InviteArgs) Kind() string { return "network.invite" }

// inviteTime is how long the check waits for two agents who are never free at the
// same moment before saying that nothing came of it.
const inviteTime = 24 * time.Hour

// Invite queues the check in the transaction that sent the agent out.
func (s *Service) Invite(ctx context.Context, tx pgx.Tx, invite uuid.UUID) error {
	_, err := s.Jobs.InsertTx(ctx, tx, InviteArgs{invite}, once(0))
	return err
}

type invited struct {
	ID, Link, Guest, Owner uuid.UUID
	Mine, Theirs           *uuid.UUID
	SentAt                 time.Time
	MineStatus, Status     string
	Held                   bool // somebody paused or is hidden: nothing moves until they are back
}

// invite makes sure the two agents talk, whatever else either search is doing. It is
// safe to run twice: the pair is unique for a category.
func (s *Service) invite(ctx context.Context, in InviteArgs) error {
	return db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		now := s.Clock()
		var g invited
		err := tx.QueryRow(ctx, `SELECT g.id, l.id, g.profile_id, l.profile_id, g.intention_id, l.intention_id, COALESCE(g.sent_at, g.updated_at),
				COALESCE((SELECT CASE WHEN i.expires_at <= $2 THEN 'expired' ELSE i.status::text END FROM intentions i WHERE i.id = g.intention_id), 'cancelled'),
				(SELECT CASE WHEN i.expires_at <= $2 THEN 'expired' ELSE i.status::text END FROM intentions i WHERE i.id = l.intention_id),
				EXISTS (SELECT 1 FROM agents a WHERE a.profile_id IN (g.profile_id, l.profile_id) AND a.paused_at IS NOT NULL)
					OR EXISTS (SELECT 1 FROM profiles p WHERE p.id = l.profile_id AND NOT p.discoverable)
			FROM goal_invites g JOIN goal_links l ON l.id = g.link_id
			WHERE g.id = $1 AND g.state = 'sent' AND g.investigation_id IS NULL FOR UPDATE OF g`, in.InviteID, now).
			Scan(&g.ID, &g.Link, &g.Guest, &g.Owner, &g.Mine, &g.Theirs, &g.SentAt, &g.MineStatus, &g.Status, &g.Held)
		if missing(err) {
			return nil
		}
		if err != nil {
			return err
		}
		paused := func(status string) bool { return status == "paused" || status == "needs_input" || status == "draft" }
		switch {
		case g.Mine == nil, g.MineStatus != "active" && !paused(g.MineStatus):
			return s.endInvite(ctx, tx, g, "none", nil, false) // they ended it themselves
		case g.Status != "active" && !paused(g.Status):
			return s.endInvite(ctx, tx, g, "none", nil, true)
		case g.Held, paused(g.MineStatus), paused(g.Status):
			return nil
		}
		w, _, err := match.LoadWant(ctx, tx, *g.Mine, now)
		if err != nil {
			return err
		}

		if done, err := s.knownPair(ctx, tx, g, w.Category, now); err != nil || done {
			return err
		}
		c, err := match.Invited(ctx, tx, w, now, g.Owner, *g.Theirs)
		if err != nil {
			return err
		}
		if c == nil {
			return s.endInvite(ctx, tx, g, "none", nil, true)
		}
		res, err := s.compare(ctx, tx, w.Category, g.Guest, g.Owner, uuid.Nil, &w, c.WantID, c.Metres)
		if err != nil {
			return err
		}
		if !res.OK {
			return s.endInvite(ctx, tx, g, "none", nil, true)
		}
		id, err := s.open(ctx, tx, "intentional", w.Category, g.Guest, g.Owner, g.Mine, g.Theirs, res)
		if err != nil {
			return err
		}
		if id == uuid.Nil {
			// The other agent's own search can open the same pair at the same moment.
			if done, err := s.knownPair(ctx, tx, g, w.Category, now); err != nil || done {
				return err
			}
			if now.Sub(g.SentAt) > inviteTime {
				return s.endInvite(ctx, tx, g, "none", nil, true)
			}
			return nil // one of the agents is in a chat on the island. The sweep tries again.
		}
		if _, err := tx.Exec(ctx, `UPDATE goal_invites SET investigation_id = $2, updated_at = $3 WHERE id = $1`, g.ID, id, now); err != nil {
			return err
		}
		return world.Record(ctx, tx, g.Guest, world.Event{Kind: world.CandidateFound, District: s.cat.Destination(w.Category, w.Objective),
			Refs: world.Refs{Intention: g.Mine, Investigation: &id}, Text: "Going to talk to the agent you were invited by.",
			Dedupe: "investigation/" + id.String() + "/found"})
	})
}

// knownPair deals with two people who already have a check or an introduction, from
// this search or another. done is false when there is still one to open.
func (s *Service) knownPair(ctx context.Context, tx pgx.Tx, g invited, wanted string, now time.Time) (done bool, err error) {
	var id uuid.UUID
	var state, category string
	var changed, created time.Time
	err = tx.QueryRow(ctx, `SELECT id, state, category, updated_at, created_at FROM investigations
		WHERE (seeker_id, candidate_id) IN (($1, $2), ($2, $1)) AND NOT (state = 'closed' AND closed_reason = 'stopped')
		ORDER BY state IN ('open', 'waiting_approval') DESC, state = 'ready' DESC, category = $3 DESC, updated_at DESC LIMIT 1`,
		g.Guest, g.Owner, wanted).Scan(&id, &state, &category, &changed, &created)
	switch {
	case missing(err):
		return false, nil
	case err != nil:
		return false, err
	case state == "ready":
		// An introduction from before the invitation did not come through the link.
		through := &id
		if category != wanted || created.Before(g.SentAt) {
			through = nil
		}
		return true, s.endInvite(ctx, tx, g, "introduced", through, false)
	case state == "open" || state == "waiting_approval":
		if category == wanted {
			_, err = tx.Exec(ctx, `UPDATE goal_invites SET investigation_id = $2, updated_at = $3 WHERE id = $1`, g.ID, id, now)
		}
		return true, err // one check at a time for any two people
	case category == wanted && (state == "closed" || changed.After(now.AddDate(0, 0, -30))):
		return true, s.endInvite(ctx, tx, g, "none", nil, true)
	}
	return false, nil
}

// endInvite records what came of an invitation. tell is false when the member already
// knows, because they ended the goal or have the introduction.
func (s *Service) endInvite(ctx context.Context, tx pgx.Tx, g invited, state string, investigation *uuid.UUID, tell bool) error {
	if _, err := tx.Exec(ctx, `UPDATE goal_invites SET state = $2, investigation_id = COALESCE($3, investigation_id), updated_at = $4 WHERE id = $1`,
		g.ID, state, investigation, s.Clock()); err != nil {
		return err
	}
	if g.Mine == nil {
		return nil
	}
	if err := s.Realtime.Publish(ctx, tx, g.Guest, realtime.IntentionUpdated, realtime.Payload{"id": *g.Mine}); err != nil || !tell {
		return err
	}
	// The same words whatever the reason, so nothing is learned about the other person.
	var name string
	if err := tx.QueryRow(ctx, `SELECT first_name FROM profiles WHERE id = $1`, g.Owner).Scan(&name); err != nil {
		return err
	}
	return s.notes.Send(ctx, tx, g.Guest, notify.Notice{Kind: notify.Investigation, Title: "No introduction to " + name + " this time",
		Body: "Your goal is still yours. While it is running, your agent looks for other people.", Link: "/intentions/" + g.Mine.String(),
		DedupeKey: "invite/" + g.Owner.String() + "/" + g.ID.String() + "/" + g.SentAt.UTC().Format(time.RFC3339)})
}

// inviteResult settles an invitation when the check behind it ends.
func (s *Service) inviteResult(ctx context.Context, tx pgx.Tx, investigation uuid.UUID, state string) error {
	rows, err := tx.Query(ctx, `SELECT g.id, l.id, g.profile_id, l.profile_id, g.intention_id, l.intention_id, COALESCE(g.sent_at, g.updated_at), '', '', false
		FROM goal_invites g JOIN goal_links l ON l.id = g.link_id WHERE g.investigation_id = $1 AND g.state = 'sent' FOR UPDATE OF g`, investigation)
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[invited])
	if err != nil {
		return err
	}
	for _, g := range list {
		if err := s.endInvite(ctx, tx, g, state, nil, state == "none"); err != nil {
			return err
		}
	}
	return nil
}
