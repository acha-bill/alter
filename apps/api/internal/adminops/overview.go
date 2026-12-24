package adminops

import (
	"context"
	"net/http"
	"time"

	"alter/internal/analytics"
)

func (s *service) overview(ctx context.Context, r *http.Request) (any, error) {
	d, err := days(r)
	if err != nil {
		return nil, err
	}
	end := s.Clock()
	span := time.Duration(d) * 24 * time.Hour
	start := end.Add(-span)
	current, err := analytics.Dashboard(ctx, s.DB, start, end)
	if err != nil {
		return nil, err
	}
	previous, err := analytics.Dashboard(ctx, s.DB, start.Add(-span), start)
	if err != nil {
		return nil, err
	}
	return singleJSON(ctx, s.DB, `SELECT jsonb_build_object(
 'members',(SELECT count(*) FROM profiles WHERE deleted_at IS NULL AND NOT synthetic),
 'active_intents',(SELECT count(*) FROM intentions i JOIN profiles p ON p.id=i.profile_id
 WHERE p.deleted_at IS NULL AND NOT p.synthetic AND p.suspended_at IS NULL AND i.status='active'),
 'open_reports',(SELECT count(*) FROM reports WHERE state IN ('open','reviewing')),
 'failed_jobs',(SELECT count(*) FROM river_job WHERE state='discarded'),
 'current',$1::jsonb,'previous',$2::jsonb,'days',$3::int)`, current, previous, d)
}
