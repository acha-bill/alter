package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/platform/config"
)

// emailHash recognises an address without storing it. Without the key nobody can
// test whether an address is in the table.
func emailHash(cfg config.Auth, email string) []byte {
	h := hmac.New(sha256.New, []byte(cfg.HashKey))
	h.Write([]byte(strings.ToLower(strings.TrimSpace(email))))
	return h.Sum(nil)
}

// KeepBlocks turns the blocks against a deleted profile into former blocks, which
// survive its erasure. Call it in the transaction that erases the profile, with
// the profile locked.
func KeepBlocks(ctx context.Context, tx pgx.Tx, cfg config.Auth, profile uuid.UUID, email string, now time.Time) error {
	// A person who returned and left again keeps the id the blocker knows them by.
	_, err := tx.Exec(ctx, `
		WITH gone AS (DELETE FROM blocks WHERE blocked_id = $1 RETURNING blocker_id, created_at, former_id)
		INSERT INTO former_blocks (id, blocker_id, email_hash, created_at, delete_after)
		SELECT COALESCE(g.former_id, gen_random_uuid()), g.blocker_id, $2, g.created_at, $3
		FROM gone g JOIN profiles p ON p.id = g.blocker_id AND p.deleted_at IS NULL
		ON CONFLICT (blocker_id, email_hash) DO UPDATE SET delete_after = EXCLUDED.delete_after`,
		profile, emailHash(cfg, email), now.AddDate(1, 0, 0))
	return err
}

// create makes the profile of a verified address. Blocks against an earlier
// account with the same address apply again from the start. Nobody is told.
func (s *Service) create(ctx context.Context, tx pgx.Tx, c claims) error {
	now := s.now()
	var id uuid.UUID
	// Deleting an account leaves its tokens valid until they expire. The
	// deletion record stops one of them from creating the profile again.
	err := tx.QueryRow(ctx, `
		INSERT INTO profiles (auth_subject, email, email_verified_at, last_seen_at)
		SELECT $1, $2, $3, $3
		WHERE NOT EXISTS (SELECT 1 FROM account_deletions WHERE auth_subject = $1)
		ON CONFLICT (auth_subject) DO NOTHING RETURNING id`, c.Subject, c.Email, now).Scan(&id)
	if err != nil {
		return err
	}
	// The earlier account may still wait for its erasure.
	rows, err := tx.Query(ctx, `SELECT id FROM profiles WHERE email = $1 AND deleted_at IS NOT NULL ORDER BY id FOR UPDATE`, c.Email)
	if err != nil {
		return err
	}
	waiting, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, old := range waiting {
		if err := KeepBlocks(ctx, tx, s.cfg, old, c.Email, now); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, `
		WITH back AS (DELETE FROM former_blocks WHERE email_hash = $2 AND delete_after > $3 RETURNING id, blocker_id, created_at)
		INSERT INTO blocks (blocker_id, blocked_id, created_at, former_id) SELECT blocker_id, $1, created_at, id FROM back`,
		id, emailHash(s.cfg, c.Email), now)
	return err
}
