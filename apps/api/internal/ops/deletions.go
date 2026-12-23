package ops

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"alter/internal/platform/config"
	"alter/internal/platform/db"
)

// A backup still contains members who deleted their account after it was made. Both
// functions here record such deletions again. The member is hidden at once, and the
// worker's account.sweep job, which runs when a worker starts and then hourly, queues
// the full erasure of data, files, billing and sign-in.

// Deletion is a row of account_deletions.
type Deletion struct {
	Subject   string
	Requested time.Time
}

// ReadDeletions reads lines of "auth_subject<tab>requested_at".
func ReadDeletions(r io.Reader) ([]Deletion, error) {
	var out []Deletion
	lines := bufio.NewScanner(r)
	for n := 1; lines.Scan(); n++ {
		if strings.TrimSpace(lines.Text()) == "" {
			continue
		}
		subject, at, _ := strings.Cut(lines.Text(), "\t")
		_, bad := uuid.Parse(subject)
		when, err := time.Parse(time.RFC3339, strings.TrimSpace(at))
		if bad != nil || err != nil {
			return nil, fmt.Errorf("line %d is not an account id, a tab and a time", n)
		}
		out = append(out, Deletion{subject, when})
	}
	return out, lines.Err()
}

// Reapply records the deletions in a restored database and returns how many members
// had come back. Repeating it changes nothing.
func Reapply(ctx context.Context, pool *pgxpool.Pool, list []Deletion) (back int, err error) {
	err = db.Tx(ctx, pool, func(tx pgx.Tx) error {
		for _, d := range list {
			var id uuid.UUID
			err := tx.QueryRow(ctx, `UPDATE profiles SET deleted_at = COALESCE(deleted_at, $2), discoverable = false,
				dating_opt_in_at = NULL, location = NULL WHERE auth_subject = $1 RETURNING id`, d.Subject, d.Requested).Scan(&id)
			present := err == nil
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			// Without a profile the record still stops an old token from making a new one.
			if _, err := tx.Exec(ctx, `INSERT INTO account_deletions (auth_subject, requested_at, completed_at)
				VALUES ($1, $2, CASE WHEN $3 THEN NULL ELSE now() END)
				ON CONFLICT (auth_subject) DO UPDATE SET completed_at = CASE WHEN $3 THEN NULL ELSE account_deletions.completed_at END`,
				d.Subject, d.Requested, present); err != nil {
				return err
			}
			if !present {
				continue
			}
			back++
			if _, err := tx.Exec(ctx, `UPDATE agents SET paused_at = COALESCE(paused_at, now()) WHERE profile_id = $1`, id); err != nil {
				return err
			}
		}
		return nil
	})
	return back, err
}

// WithoutSignIn returns members whose sign-in no longer exists. Erasing an account
// removes the sign-in too, so this finds deletions even when the old database is lost.
// It reads the auth service and changes nothing.
func WithoutSignIn(ctx context.Context, pool *pgxpool.Pool, cfg config.Auth, client *http.Client) (gone []Deletion, checked int, err error) {
	rows, err := pool.Query(ctx, `SELECT auth_subject FROM profiles WHERE NOT synthetic AND deleted_at IS NULL ORDER BY id`)
	if err != nil {
		return nil, 0, err
	}
	subjects, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, 0, err
	}
	for _, s := range subjects {
		found, err := signInExists(ctx, cfg, client, s)
		if err != nil {
			return nil, checked, err
		}
		checked++
		if !found {
			gone = append(gone, Deletion{s, time.Now().UTC()})
		}
	}
	return gone, checked, nil
}

func signInExists(ctx context.Context, cfg config.Auth, client *http.Client, subject string) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cfg.AdminURL+"/admin/users/"+url.PathEscape(subject), http.NoBody)
	if err != nil {
		return false, err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.ServiceRoleKey)
	req.Header.Set("apikey", cfg.ServiceRoleKey)
	res, err := client.Do(req)
	if err != nil {
		return false, errors.New("the auth service did not answer")
	}
	defer res.Body.Close()
	var body struct {
		ID   string `json:"id"`
		Code string `json:"error_code"`
	}
	json.NewDecoder(io.LimitReader(res.Body, 256<<10)).Decode(&body)
	switch {
	case res.StatusCode == http.StatusOK && body.ID == subject:
		return true, nil
	case res.StatusCode == http.StatusNotFound && body.Code == "user_not_found":
		return false, nil // a wrong address also answers 404, but not with this code
	}
	return false, fmt.Errorf("the auth service gave an unexpected answer: %d", res.StatusCode)
}
