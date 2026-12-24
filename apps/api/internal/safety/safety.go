// Package safety owns reports, moderation and the management of existing blocks.
// See README.md for how to appoint a moderator.
package safety

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"alter/internal/analytics"
	"alter/internal/chat"
	"alter/internal/notify"
	"alter/internal/platform"
	"alter/internal/platform/auth"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
	"alter/internal/platform/jobs"
	"alter/internal/profile"
)

type Service struct {
	platform.Deps
	chat    *chat.Service
	notices *notify.Service
	events  chat.Tracker
}

func New(d platform.Deps, chats *chat.Service, notices *notify.Service, events chat.Tracker) *Service {
	return &Service{d, chats, notices, events}
}

func (s *Service) Routes(r httpx.Router) {
	r.Handle("GET /v1/blocks", httpx.Handle(s.blocked))
	r.Handle("DELETE /v1/blocks/{id}", httpx.Handle(s.unblock))
	r.Handle("POST /v1/reports", httpx.Limit(httpx.Rate{Count: 20, Per: time.Hour}, httpx.Handle(s.report)))
	r.Handle("GET /v1/moderation/reports", auth.Moderator(httpx.Handle(s.queue)))
	r.Handle("POST /v1/moderation/reports/{id}/actions", auth.Moderator(httpx.Handle(s.moderate)))
}

func (s *Service) Workers(w *river.Workers) { river.AddWorker(w, river.WorkFunc(s.purge)) }

func (s *Service) Schedules() []*river.PeriodicJob {
	return []*river.PeriodicJob{jobs.Every(24*time.Hour, purgeArgs{})}
}

// Subject is the contract's Subject: something the caller can see that leads to
// one other person.
type Subject struct {
	Kind      string     `json:"kind"`
	ID        uuid.UUID  `json:"id"`
	ProfileID *uuid.UUID `json:"profile_id"`
}

var notFound = httpx.NotFound("We could not find that person.")

// resolve finds the person behind a subject. It answers 404 unless the caller
// really met them, so it cannot be used to test whether an account exists.
func (s *Service) resolve(ctx context.Context, q db.Querier, me uuid.UUID, sub Subject) (uuid.UUID, error) {
	var sql string
	args := []any{me, sub.ID}
	switch sub.Kind {
	case "discovery":
		sql = `SELECT other_id FROM discoveries WHERE id = $2 AND profile_id = $1`
	case "conversation":
		if sub.ProfileID == nil {
			sql = `SELECT o.profile_id FROM conversations c
				JOIN conversation_members m ON m.conversation_id = c.id AND m.profile_id = $1
				JOIN conversation_members o ON o.conversation_id = c.id AND o.profile_id <> $1
				WHERE c.id = $2 AND c.kind = 'direct'`
			break
		}
		sql = `SELECT o.profile_id FROM conversation_members m JOIN conversation_members o ON o.conversation_id = m.conversation_id
			WHERE m.conversation_id = $2 AND m.profile_id = $1 AND o.profile_id = $3 AND o.profile_id <> $1`
		args = append(args, sub.ProfileID)
	case "group":
		if sub.ProfileID == nil {
			return uuid.Nil, httpx.Invalid("Choose which person in the group this is about.")
		}
		// Only people who joined: naming anyone else would confirm an invitation.
		sql = `SELECT o.profile_id FROM group_members m JOIN group_members o ON o.group_id = m.group_id
			WHERE m.group_id = $2 AND m.profile_id = $1 AND o.profile_id = $3 AND o.profile_id <> $1
			  AND o.state IN ('joined', 'left', 'removed')`
		args = append(args, sub.ProfileID)
	case "profile":
		sql = `SELECT p.id FROM profiles p WHERE p.id = $2 AND p.id <> $1 AND (
			EXISTS (SELECT 1 FROM discoveries WHERE profile_id = $1 AND other_id = p.id)
			OR EXISTS (SELECT 1 FROM connections WHERE a_id = LEAST($1, p.id) AND b_id = GREATEST($1, p.id))
			OR EXISTS (SELECT 1 FROM blocks WHERE blocker_id = $1 AND blocked_id = p.id AND former_id IS NULL)
			OR EXISTS (SELECT 1 FROM disclosure_requests WHERE owner_id = $1 AND recipient_id = p.id)
			OR EXISTS (SELECT 1 FROM group_members m JOIN group_members o ON o.group_id = m.group_id
				WHERE m.profile_id = $1 AND o.profile_id = p.id AND o.state IN ('joined', 'left', 'removed')))`
	default:
		return uuid.Nil, httpx.Invalid("Choose a discovery, a conversation, a group member or a person.")
	}
	var other uuid.UUID
	err := q.QueryRow(ctx, sql, args...).Scan(&other)
	if errors.Is(err, pgx.ErrNoRows) {
		err = notFound
	}
	return other, err
}

func (s *Service) blocked(ctx context.Context, _ *http.Request) (any, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT COALESCE(former_id, blocked_id), former_id IS NOT NULL, created_at FROM blocks WHERE blocker_id = $1
		UNION ALL SELECT id, true, created_at FROM former_blocks WHERE blocker_id = $1
		ORDER BY 3 DESC, 1 LIMIT $2`, auth.Profile(ctx).ID, maxBlocks)
	if err != nil {
		return nil, err
	}
	type row struct {
		ID   uuid.UUID
		Gone bool
		At   time.Time
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[row])
	if err != nil {
		return nil, err
	}
	items := make([]Blocked, 0, len(found))
	for _, b := range found {
		p := profile.Person{ID: b.ID, FirstName: deletedAccount,
			Agent: profile.Look{Name: "Agent", AvatarID: "moss", Accent: "default", Accessory: "none"}}
		if !b.Gone {
			p, err = chat.Card(ctx, s.DB, b.ID)
			if errors.Is(err, pgx.ErrNoRows) { // erased a moment ago: the next read shows it as a deleted account
				continue
			}
			if err != nil {
				return nil, err
			}
		}
		items = append(items, Blocked{p, b.Gone})
	}
	return map[string]any{"items": items}, nil
}

const (
	maxBlocks      = 500 // most that one read returns, newest first
	deletedAccount = "A deleted account"
)

// Blocked is one row of the blocks list. When the person deleted their account, the
// id names the block and the rest says nothing about them. It stays that way when
// they return, so the blocker does not learn of it.
type Blocked struct {
	profile.Person
	DeletedAccount bool `json:"deleted_account"`
}

// unblock allows new introductions. What was closed stays closed. The id is the one
// in the list, so a profile id never reveals that a person returned.
func (s *Service) unblock(ctx context.Context, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	var found bool
	// The person may be leaving or returning at this moment, which moves the block
	// from one table to the other.
	for range 2 {
		err = s.DB.QueryRow(ctx, `
			WITH a AS (DELETE FROM blocks WHERE blocker_id = $1 AND COALESCE(former_id, blocked_id) = $2 RETURNING 1),
			     b AS (DELETE FROM former_blocks WHERE blocker_id = $1 AND id = $2 RETURNING 1)
			SELECT EXISTS (SELECT 1 FROM a) OR EXISTS (SELECT 1 FROM b)`, auth.Profile(ctx).ID, id).Scan(&found)
		if err != nil || found {
			return nil, err
		}
	}
	return nil, httpx.NotFound("You have not blocked that person.")
}

var reasons = map[string]bool{"harassment": true, "fake_profile": true, "unsafe_meeting": true, "inappropriate": true,
	"underage": true, "spam": true, "other": true}

func (s *Service) report(ctx context.Context, r *http.Request) (any, error) {
	in, err := httpx.Decode[struct {
		Subject     Subject `json:"subject"`
		Reason      string  `json:"reason"`
		Details     string  `json:"details"`
		LegacyBlock bool    `json:"also_block"` // Accept false from older clients.
	}](r)
	if err != nil {
		return nil, err
	}
	if in.LegacyBlock {
		return nil, httpx.Invalid("Blocking is no longer available. Send the report on its own.")
	}
	in.Details = strings.TrimSpace(in.Details)
	if !reasons[in.Reason] {
		return nil, httpx.Invalid("Choose one of the listed reasons.")
	}
	if utf8.RuneCountInString(in.Details) > 2000 || strings.ContainsRune(in.Details, 0) {
		return nil, httpx.Invalid("Keep the details under 2,000 characters.")
	}
	me := auth.Profile(ctx).ID
	other, err := s.resolve(ctx, s.DB, me, in.Subject)
	if err != nil {
		return nil, err
	}
	var id uuid.UUID
	err = db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		now := s.Clock()
		if err := tx.QueryRow(ctx, `INSERT INTO reports (reporter_id, subject_id, subject_kind, subject_ref, reason, details, created_at, delete_after)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`, me, other, in.Subject.Kind, in.Subject.ID, in.Reason, in.Details,
			now, now.AddDate(1, 0, 0)).Scan(&id); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT id FROM profiles WHERE role = 'moderator' AND id <> $1 AND suspended_at IS NULL AND deleted_at IS NULL`, other)
		if err != nil {
			return err
		}
		moderators, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return err
		}
		for _, m := range moderators {
			if err := s.notices.Send(ctx, tx, m, notify.Notice{Kind: notify.Safety, Title: "A new report is waiting",
				Body: "Open the moderation queue to review it.", Link: "/moderation", DedupeKey: "report/" + id.String()}); err != nil {
				return err
			}
		}
		return s.events.Track(ctx, tx, me, analytics.ReportFiled, map[string]any{"reason": in.Reason})
	})
	if err != nil {
		return nil, err
	}
	return httpx.Created(map[string]any{"id": id}), nil
}

type purgeArgs struct{}

func (purgeArgs) Kind() string { return "safety.purge" }

// purge erases reports, and with them their moderation history, 12 months after
// they were filed.
func (s *Service) purge(ctx context.Context, _ *river.Job[purgeArgs]) error {
	_, err := s.DB.Exec(ctx, `DELETE FROM reports WHERE delete_after <= $1`, s.Clock())
	return err
}
