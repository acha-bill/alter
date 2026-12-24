package analytics

import (
	"context"
	"encoding/json"
	"time"

	"alter/internal/platform/db"
)

// Dashboard returns a single aggregate row for the private administration
// console. Reuse the product report's definitions of activity, discovery,
// introduction and meaningful connection. No message content is read.
func Dashboard(ctx context.Context, q db.Querier, from, to time.Time) (json.RawMessage, error) {
	var byMembers []string
	for name, event := range events {
		if event.member {
			byMembers = append(byMembers, name)
		}
	}
	var result json.RawMessage
	err := q.QueryRow(ctx, shared+`SELECT jsonb_build_object(
 'registrations',(SELECT count(*) FROM cohort),
 'active_members',(SELECT count(*) FROM active),
 'onboarded',(SELECT count(*) FROM cohort c JOIN profiles p ON p.id=c.id WHERE p.onboarding_step='done'),
 'discoveries',(SELECT count(*) FROM decided),
 'introductions',(SELECT count(*) FROM introduced),
 'connections',(SELECT count(*) FROM pairs WHERE created_at>=$1 AND created_at<$2),
 'conversations',(SELECT count(*) FROM pairs p WHERE p.created_at>=$1 AND p.created_at<$2
 AND (SELECT count(DISTINCT m.sender_id) FROM messages m WHERE m.conversation_id=p.conversation_id AND m.created_at<$2)=2),
 'meaningful',(SELECT count(*) FROM meaningful WHERE at>=$1 AND at<$2),
 'ai_cost_usd',(SELECT coalesce(sum(u.cost_micros),0)/1e6 FROM inference_usage u JOIN people p ON p.id=u.profile_id
 WHERE u.created_at>=$1 AND u.created_at<$2),
 'emails_sent',(SELECT count(*) FROM email_deliveries WHERE state='sent' AND updated_at>=$1 AND updated_at<$2),
 'emails_failed',(SELECT count(*) FROM email_deliveries WHERE state='failed' AND updated_at>=$1 AND updated_at<$2))`,
		from, to, false, byMembers).Scan(&result)
	return result, err
}
