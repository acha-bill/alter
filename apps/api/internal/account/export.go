package account

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"

	"alter/internal/agentstats"
	"alter/internal/platform/auth"
)

// sections lists what is exported, one query per section. Each selects rows of
// the caller ($1) without what others keep private: another person appears by
// first name only, as the member already sees them.
var sections = []struct{ name, sql string }{
	{"profile", `SELECT id, email, first_name, headline, area_label, timezone, languages, onboarding_step, email_verified_at, phone_verified_at,
		discoverable, dating_opt_in_at, role, synthetic AS test_member, last_seen_at, created_at, updated_at
		FROM profiles WHERE id = $1`},
	{"personality", `SELECT bank_version, answers, dimensions, archetype_id, summary, edited_summary, updated_at
		FROM personality_results WHERE profile_id = $1`},
	{"agent", `SELECT name, avatar_id, personality_id, accent, accessory, home_theme, autonomy, paused_at, created_at, updated_at, w.walk_day, w.stops AS island_stops
		FROM agents a LEFT JOIN island_walks w ON w.agent_id=a.id WHERE profile_id = $1`},
	{"agent_statistics", `SELECT day,metric,amount FROM agent_daily_stats($1) WHERE ` + agentstats.MemberMetricSQL + ` ORDER BY day,metric`},
	{"discovery_controls", `SELECT serendipity_enabled, serendipity_categories, excluded_categories, excluded_topics,
		max_distance_km, frequency, spontaneous_enabled, social_mode FROM discovery_controls WHERE profile_id = $1`},
	{"memories", `SELECT id, category, key, body, visibility, certainty, source, source_ref, review_after, created_at, updated_at
		FROM memories WHERE profile_id = $1 ORDER BY created_at, id`},
	{"disclosure_overrides", `SELECT intention_category, memory_category, visibility FROM disclosure_overrides
		WHERE profile_id = $1 ORDER BY 1, 2`},
	{"disclosure_requests", `SELECT r.id, r.kind, r.memory_id, r.question, r.purpose, r.answer, r.state, r.expires_at, r.decided_at, r.created_at,
		p.first_name AS recipient FROM disclosure_requests r JOIN profiles p ON p.id = r.recipient_id
		WHERE r.owner_id = $1 ORDER BY r.created_at, r.id`},
	{"intentions", `SELECT to_jsonb(i) - 'profile_id' AS intention FROM intentions i WHERE profile_id = $1 ORDER BY created_at, id`},
	// How many people came through a link is on the goal's own page. Who they were is not
	// for its owner, here or there.
	{"goal_links", `SELECT id, code, intention_id, text, off_at, created_at, updated_at FROM goal_links WHERE profile_id = $1 ORDER BY created_at, id`},
	{"goal_invites", `SELECT g.id, p.first_name AS invited_by, g.intention_id, g.state, g.sent_at, g.created_at, g.updated_at
		FROM goal_invites g JOIN goal_links l ON l.id = g.link_id JOIN profiles p ON p.id = l.profile_id
		WHERE g.profile_id = $1 ORDER BY g.created_at, g.id`},
	{"agent_messages", `SELECT id, role, body, remember, intention_id, suggestions, card, created_at FROM agent_messages
		WHERE profile_id = $1 ORDER BY created_at, id`},
	// Nobody is told that another agent considered them and moved on, so those are
	// left out unless the member's own agent said something or they saw the result.
	{"investigations", `SELECT id, kind, category, state, created_at, updated_at,
		CASE WHEN seeker_id = $1 THEN seeker_intention_id ELSE candidate_intention_id END AS intention_id
		FROM investigations v WHERE seeker_id = $1 OR candidate_id = $1
		  AND (EXISTS (SELECT 1 FROM discoveries d WHERE d.investigation_id = v.id AND d.profile_id = $1)
		    OR EXISTS (SELECT 1 FROM investigation_messages m WHERE m.investigation_id = v.id AND m.sender_id = $1)
		    OR EXISTS (SELECT 1 FROM disclosure_requests r WHERE r.investigation_id = v.id AND r.owner_id = $1))
		ORDER BY created_at, id`},
	{"shared_by_your_agent", `SELECT investigation_id, kind, certainty, memory_ids, created_at FROM investigation_messages
		WHERE sender_id = $1 ORDER BY created_at, id`},
	{"discoveries", `SELECT d.id, d.investigation_id, d.intention_id, d.direction, d.headline, d.message, d.reasons, d.open_questions,
		d.mismatches, d.status, d.created_at, d.updated_at, p.first_name AS person
		FROM discoveries d JOIN profiles p ON p.id = d.other_id WHERE d.profile_id = $1 ORDER BY d.created_at, d.id`},
	// The other person's undecided or negative answer is theirs, so only the caller's
	// is here. updated_at would tell when the other one decided.
	{"introductions", `SELECT id, investigation_id, CASE WHEN a_id = $1 THEN a_decision ELSE b_decision END AS your_decision,
		connection_id, created_at FROM introductions WHERE a_id = $1 OR b_id = $1 ORDER BY created_at, id`},
	{"connections", `SELECT c.id, c.category, c.summary, c.created_at, c.ended_at, p.first_name AS person
		FROM connections c JOIN profiles p ON p.id = CASE WHEN c.a_id = $1 THEN c.b_id ELSE c.a_id END
		WHERE c.a_id = $1 OR c.b_id = $1 ORDER BY c.created_at, c.id`},
	// A declined row without a date is an invitation that a block stopped. The member
	// was never told about it.
	{"groups", `SELECT g.id, g.name, g.purpose, g.category, g.cadence, g.state AS group_state, g.owner_id = $1 AS is_owner,
		COALESCE(m.state, 'joined') AS your_state, m.reason, m.invited_at, m.decided_at, g.created_at
		FROM groups g LEFT JOIN group_members m ON m.group_id = g.id AND m.profile_id = $1
		WHERE g.owner_id = $1 OR m.profile_id = $1 AND NOT (m.state = 'declined' AND m.decided_at IS NULL) ORDER BY g.created_at, g.id`},
	{"conversations", `SELECT c.id, c.kind, c.context, m.joined_at, m.left_at, m.last_read_seq, m.agent_access
		FROM conversation_members m JOIN conversations c ON c.id = m.conversation_id WHERE m.profile_id = $1 ORDER BY m.joined_at, c.id`},
	{"messages_you_sent", `SELECT id, conversation_id, body, created_at FROM messages WHERE sender_id = $1 ORDER BY seq`},
	{"activities_you_proposed", `SELECT id, conversation_id, title, place, starts_at, state, created_at FROM activities
		WHERE proposed_by = $1 ORDER BY created_at, id`},
	{"activity_responses", `SELECT r.activity_id, a.title, r.response, r.feedback FROM activity_responses r
		JOIN activities a ON a.id = r.activity_id WHERE r.profile_id = $1 ORDER BY a.created_at, a.id`},
	{"reminders", `SELECT id, connection_id, body, due_at, sent_at, created_at FROM reminders WHERE profile_id = $1 ORDER BY created_at, id`},
	// As on the screen: a person who returned after a block is still a deleted account.
	{"people_you_blocked", `SELECT CASE WHEN b.former_id IS NULL THEN p.first_name ELSE 'A deleted account' END AS person, b.created_at
		FROM blocks b JOIN profiles p ON p.id = b.blocked_id WHERE b.blocker_id = $1
		UNION ALL SELECT 'A deleted account', created_at FROM former_blocks WHERE blocker_id = $1 ORDER BY created_at`},
	{"reports_you_made", `SELECT id, subject_kind, reason, details, state, created_at, delete_after FROM reports
		WHERE reporter_id = $1 ORDER BY created_at, id`},
	{"moderation_actions_you_took", `SELECT id, report_id, action, note, created_at FROM moderation_actions
		WHERE moderator_id = $1 ORDER BY created_at, id`},
	{"notification_preferences", `SELECT email_enabled, email_mode, muted_kinds, quiet_start, quiet_end, hide_content
		FROM notification_preferences WHERE profile_id = $1`},
	// A subscription URL and its keys grant delivery access to the browser.
	{"push_subscriptions", `SELECT created_at, updated_at FROM push_subscriptions
		WHERE profile_id = $1 ORDER BY created_at`},
	{"notifications", `SELECT n.id, n.kind, n.title, n.body, n.link, n.read_at, n.created_at, e.state AS email_state
		FROM notifications n LEFT JOIN email_deliveries e ON e.notification_id = n.id
		WHERE n.profile_id = $1 ORDER BY n.created_at, n.id`},
	{"island_conversations", `SELECT e.id,e.district,source.live,s.owner_question IS NOT NULL AS asked_owner,s.owner_answer,t.ordinal,t.published_at
 FROM island_seats s JOIN permitted_island_encounters e ON s.encounter_id=e.id JOIN island_encounters source ON source.id=e.id JOIN island_turns t ON t.encounter_id=e.id
 WHERE s.profile_id=$1 AND t.speaker_id=s.profile_id AND t.published_at IS NOT NULL ORDER BY t.published_at`},
	{"world_events", `SELECT kind, district, refs, text, created_at FROM world_events WHERE profile_id = $1 ORDER BY seq`},
	{"subscription", `SELECT stripe_customer_id, stripe_subscription_id, status, current_period_end, cancel_at_period_end, updated_at
		FROM subscriptions WHERE profile_id = $1`},
	{"usage", `SELECT kind, period, used FROM usage_counters WHERE profile_id = $1 ORDER BY period, kind`},
	{"usage_receipts", `SELECT kind, ref, created_at FROM usage_receipts WHERE profile_id = $1 ORDER BY created_at, kind, ref`},
	{"model_usage", `SELECT purpose, model, input_tokens, output_tokens, ok, created_at FROM inference_usage
		WHERE profile_id = $1 ORDER BY id`},
	{"analytics", `SELECT name, props, created_at FROM analytics_events WHERE profile_id = $1 ORDER BY id`},
}

func (s *Service) export(ctx context.Context, _ *http.Request) (any, error) {
	me := auth.Profile(ctx).ID
	out := map[string]any{
		"exported_at": s.Clock(),
		"about": "Your account data excludes agent dialogue and messages from other people. Other people appear by first name only. " +
			"If someone reported you, that is left out to protect them. Your password is held by the sign-in service and cannot be read.",
	}
	// One snapshot, so the sections agree with each other.
	err := pgx.BeginTxFunc(ctx, s.DB, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		for _, x := range sections {
			var rows json.RawMessage
			if err := tx.QueryRow(ctx, `WITH x AS (`+x.sql+`) SELECT COALESCE(jsonb_agg(to_jsonb(x)), '[]') FROM x`, me).Scan(&rows); err != nil {
				return fmt.Errorf("export %s: %w", x.name, err)
			}
			out[x.name] = rows
		}
		var photo *string
		if err := tx.QueryRow(ctx, `SELECT photo_key FROM profiles WHERE id = $1`, me).Scan(&photo); err != nil || photo == nil {
			return err
		}
		link, err := s.Files.URL(ctx, *photo)
		out["photo_url"] = link // works for ten minutes
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
