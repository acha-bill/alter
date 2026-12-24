package adminops

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"alter/internal/platform/httpx"
)

// Allow only recent, idempotent notification work with delivery-time checks.
// Jobs for erasure, billing and autonomous agent work must never be replayed.
const retrySQL = `state='discarded' AND created_at>now()-interval '24 hours'
 AND kind IN ('notify.push','notify.email','notify.digest','notify.welcome','chat.unread')`
const failuresSQL = `SELECT coalesce(jsonb_agg(j),'[]') FROM (SELECT id::text AS id,kind,attempt AS attempts,
 finalized_at AS failed_at,(` + retrySQL + `) AS retryable FROM river_job WHERE state='discarded'`
const limitSQL = ` ORDER BY finalized_at DESC,river_job.id DESC LIMIT 30) j`

func (s *service) retry(ctx context.Context, r *http.Request) (any, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		return nil, httpx.Invalid("Choose a failed job.")
	}
	in, err := httpx.Decode[struct{ Reason string }](r)
	if err != nil {
		return nil, err
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if !valid(in.Reason, 3, 500) {
		return nil, httpx.Invalid("Give a reason in 3 to 500 characters.")
	}
	return s.change(ctx, r, "job.retry", strconv.FormatInt(id, 10), object{"reason": in.Reason}, func(tx pgx.Tx) error {
		var kind string
		err := tx.QueryRow(ctx, `SELECT kind FROM river_job WHERE id=$1 AND `+retrySQL+` FOR UPDATE`, id).Scan(&kind)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.Conflict("not_retryable", "This job can’t be retried. Refresh to see its status.")
		}
		if err != nil {
			return err
		}
		_, err = s.Jobs.JobRetryTx(ctx, tx, id)
		return err
	})
}

func probe(ctx context.Context, url string) *bool {
	if url == "" {
		return nil
	}
	healthy := false
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return &healthy
	}
	client := &http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err == nil {
		res.Body.Close()
		healthy = res.StatusCode == http.StatusOK
	}
	return &healthy
}

func (s *service) health(ctx context.Context, _ *http.Request) (any, error) {
	api := probe(ctx, os.Getenv("API_HEALTH_URL"))
	worker := probe(ctx, os.Getenv("WORKER_HEALTH_URL"))
	checks := []object{}
	for _, check := range []struct {
		name    string
		enabled bool
	}{{"Push", s.notes.QueueWebPush}, {"Email", !s.Config.Email.Disabled}} {
		status, detail := "unknown", "Delivery is disabled in this console."
		if check.enabled {
			status, detail = "healthy", "Queueing is enabled. Provider delivery is tracked separately."
		}
		checks = append(checks, object{"name": check.name, "status": status, "detail": detail})
	}
	checks = append(checks, object{"name": "Backups", "status": "unknown", "detail": "Check the database provider for backup and restore status."})
	return singleJSON(ctx, s.DB, `SELECT jsonb_build_object(
 'database',true,'api',$1::boolean,'worker',$2::boolean,'checks',$3::jsonb,
 'version',$4::text,'checked_at',now(),
 'queued_jobs',count(*) FILTER(WHERE state IN ('scheduled','available','retryable','pending')),
 'running_jobs',count(*) FILTER(WHERE state='running'),
 'failed_jobs',count(*) FILTER(WHERE state='discarded'),
 'last_activity_at',max(finalized_at) FILTER(WHERE state='completed'),
 'jobs',(`+failuresSQL+limitSQL+`)) FROM river_job`, api, worker, checks, os.Getenv("APP_VERSION"))
}
