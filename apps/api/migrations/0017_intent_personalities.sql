-- Keep private matching answers on their owner's intention, never on a turn.
ALTER TABLE intentions
  ADD COLUMN personality_id text NOT NULL DEFAULT '',
  ADD COLUMN match_questions jsonb NOT NULL DEFAULT '[]'
    CHECK (jsonb_typeof(match_questions) = 'array' AND jsonb_array_length(match_questions) <= 8),
  ADD COLUMN match_revision bigint NOT NULL DEFAULT 1,
  ADD COLUMN disclosure_revision bigint NOT NULL DEFAULT 1;

-- After an answer-only change we can still show a completed conversation.
-- Removing a permitted question invalidates even a paraphrase of that question.
CREATE FUNCTION allowed_intent_questions(items jsonb) RETURNS text[] LANGUAGE sql IMMUTABLE AS $$
  SELECT ARRAY(SELECT q->>'question' FROM jsonb_array_elements(items) AS q
    WHERE q->>'ask' = 'true' ORDER BY 1)
$$;

-- Covers pre-existing intentions, private chat drafts, seeds and direct imports.
CREATE FUNCTION intention_match_revision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.personality_id = '' THEN
    NEW.personality_id := CASE
      WHEN NEW.category = 'dating' THEN 'playful_sidekick'
      WHEN NEW.category IN ('entrepreneurship','professional_networking') THEN 'straight_shooter'
      WHEN NEW.category IN ('travel','sports','fitness','shared_activities') THEN 'practical_planner'
      WHEN NEW.category IN ('learning','creative_collaboration') THEN 'curious_explorer'
      ELSE 'warm_encourager' END;
  END IF;
  IF TG_OP = 'UPDATE' THEN
    NEW.match_revision := OLD.match_revision;
    IF (NEW.category, NEW.objective, NEW.description, NEW.topics, NEW.mode, NEW.group_size, NEW.level,
        NEW.remote_ok, NEW.max_distance_km, NEW.availability, NEW.requirements, NEW.preferences,
        NEW.exclusions, NEW.recurrence, NEW.personality_id, NEW.match_questions)
       IS DISTINCT FROM
       (OLD.category, OLD.objective, OLD.description, OLD.topics, OLD.mode, OLD.group_size, OLD.level,
        OLD.remote_ok, OLD.max_distance_km, OLD.availability, OLD.requirements, OLD.preferences,
        OLD.exclusions, OLD.recurrence, OLD.personality_id, OLD.match_questions) THEN
      NEW.match_revision := OLD.match_revision + 1;
      IF (NEW.category,NEW.topics,NEW.objective,NEW.description) IS DISTINCT FROM
         (OLD.category,OLD.topics,OLD.objective,OLD.description)
         OR NOT allowed_intent_questions(NEW.match_questions) @> allowed_intent_questions(OLD.match_questions) THEN
        NEW.disclosure_revision := NEW.match_revision;
      END IF;
    END IF;
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER intention_match_revision BEFORE INSERT OR UPDATE ON intentions
  FOR EACH ROW EXECUTE FUNCTION intention_match_revision();
UPDATE intentions SET personality_id = '' WHERE personality_id = '';

ALTER TABLE island_encounters DROP CONSTRAINT island_encounters_category_check;
ALTER TABLE island_seats ADD COLUMN goal_revision bigint,
  ADD COLUMN match_followup text CHECK (length(btrim(match_followup)) BETWEEN 1 AND 160);

-- Layer goal permission over all pre-existing checks for members, interests,
-- blocks and location. A changed purpose invalidates recall as well as display.
ALTER VIEW permitted_island_encounters RENAME TO island_participant_permissions;
CREATE VIEW permitted_island_encounters AS
SELECT base.* FROM island_participant_permissions base
WHERE (base.category <> 'dating' OR
       (SELECT count(*) FROM island_seats s WHERE s.encounter_id = base.id) = 2)
  AND NOT EXISTS (
    SELECT 1 FROM island_seats s
    LEFT JOIN intentions i ON i.id = s.goal_id AND i.profile_id = s.profile_id
    JOIN profiles p ON p.id = s.profile_id
    WHERE s.encounter_id = base.id AND (
      (base.category = 'dating' AND (s.goal_revision IS NULL OR p.email_verified_at IS NULL))
      OR (s.goal_revision IS NOT NULL AND (
        i.id IS NULL OR i.disclosure_revision > s.goal_revision OR i.category <> base.category
        OR (base.state <> 'closed' AND
          (i.status <> 'active' OR i.match_revision <> s.goal_revision OR i.expires_at <= now()))
      ))
    )
  );

-- Rebind to the new view, since PostgreSQL retains dependencies after a rename.
CREATE OR REPLACE VIEW visible_island_encounters AS
SELECT e.* FROM island_encounters e
WHERE e.live AND e.state IN ('talking','closed')
 AND EXISTS (SELECT 1 FROM permitted_island_encounters allowed WHERE allowed.id=e.id)
 AND EXISTS (SELECT 1 FROM island_turns t WHERE t.encounter_id=e.id);
