-- Shared by every metric. $1 and $2 are the window, $3 includes test members and $4
-- lists the events a member causes. A pair counts only when both people do.
WITH people AS (
  SELECT id, created_at FROM profiles WHERE deleted_at IS NULL AND ($3::bool OR NOT synthetic)
), acts AS (
  SELECT a.profile_id, a.at FROM (
    SELECT profile_id, created_at AS at FROM analytics_events WHERE name = ANY ($4::text[])
    UNION ALL SELECT profile_id, created_at FROM agent_messages WHERE role = 'human'
    UNION ALL SELECT sender_id, created_at FROM messages
    UNION ALL SELECT profile_id, created_at FROM intentions
  ) a JOIN people p ON p.id = a.profile_id
), active AS (          -- monthly active members when the window is a month
  SELECT DISTINCT profile_id FROM acts WHERE at >= $1::timestamptz AND at < $2::timestamptz
), cohort AS (
  SELECT id, created_at FROM people WHERE created_at >= $1 AND created_at < $2
), pairs AS (           -- connections, with their conversation
  SELECT c.id, c.a_id, c.b_id, c.created_at, v.id AS conversation_id
  FROM connections c JOIN people a ON a.id = c.a_id JOIN people b ON b.id = c.b_id
  LEFT JOIN conversations v ON v.connection_id = c.id
), third AS (           -- when each person sent their third message
  SELECT conversation_id, sender_id, created_at FROM (
    SELECT m.conversation_id, m.sender_id, m.created_at,
           row_number() OVER (PARTITION BY m.conversation_id, m.sender_id ORDER BY m.seq) AS n
    FROM messages m JOIN pairs p ON p.conversation_id = m.conversation_id) t
  WHERE n = 3
), met AS (             -- both said yes, it went ahead, someone rated it great and nobody objected
  SELECT p.id, min(x.starts_at) AS at
  FROM pairs p JOIN activities x ON x.conversation_id = p.conversation_id
  WHERE x.state IN ('confirmed', 'done') AND x.starts_at < $2
    AND (SELECT count(*) FROM activity_responses r WHERE r.activity_id = x.id
           AND r.response = 'yes' AND r.profile_id IN (p.a_id, p.b_id)) = 2
    AND EXISTS (SELECT 1 FROM activity_responses r WHERE r.activity_id = x.id AND r.feedback = 'great')
    AND NOT EXISTS (SELECT 1 FROM activity_responses r WHERE r.activity_id = x.id
           AND r.feedback IN ('not_for_me', 'did_not_happen'))
  GROUP BY p.id
), meaningful AS (
  -- NORTH STAR. A connection becomes meaningful once, at the earlier of: the moment
  -- each person has sent the other three messages, or a shared activity in "met".
  -- A connection that ended in a block never counts.
  SELECT p.id, p.a_id, p.b_id, p.created_at, LEAST(GREATEST(ta.created_at, tb.created_at), met.at) AS at
  FROM pairs p
  LEFT JOIN (third ta JOIN third tb ON tb.conversation_id = ta.conversation_id)
    ON ta.conversation_id = p.conversation_id AND ta.sender_id = p.a_id AND tb.sender_id = p.b_id
  LEFT JOIN met ON met.id = p.id
  WHERE (tb.created_at IS NOT NULL OR met.at IS NOT NULL) AND NOT is_blocked(p.a_id, p.b_id)
), paying AS (
  SELECT s.profile_id FROM subscriptions s JOIN people p ON p.id = s.profile_id
  WHERE s.stripe_subscription_id IS NOT NULL AND s.status IN ('active', 'past_due')
), decided AS (
  SELECT d.id, d.profile_id, d.status, v.kind FROM discoveries d
  JOIN investigations v ON v.id = d.investigation_id
  JOIN people p ON p.id = d.profile_id JOIN people o ON o.id = d.other_id
  WHERE d.created_at >= $1 AND d.created_at < $2
), introduced AS (
  SELECT i.* FROM introductions i JOIN people a ON a.id = i.a_id JOIN people b ON b.id = i.b_id
  WHERE i.created_at >= $1 AND i.created_at < $2 AND 'accepted' IN (i.a_decision, i.b_decision)
)
