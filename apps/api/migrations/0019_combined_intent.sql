-- The old voice step followed a saved draft. Reopen that draft for review.
UPDATE profiles SET onboarding_step='criteria' WHERE onboarding_step='voice';
ALTER TABLE profiles DROP CONSTRAINT profiles_onboarding_step_check;
ALTER TABLE profiles ADD CONSTRAINT profiles_onboarding_step_check
  CHECK (onboarding_step IN ('eligibility','about','criteria','agent','privacy','intention','done'));

-- Keep personality_id readable by older clients. It no longer changes a
-- conversation's purpose or makes two agents repeat an earlier encounter.
CREATE OR REPLACE FUNCTION intention_match_revision() RETURNS trigger LANGUAGE plpgsql AS $$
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
        NEW.exclusions, NEW.recurrence, NEW.match_questions)
       IS DISTINCT FROM
       (OLD.category, OLD.objective, OLD.description, OLD.topics, OLD.mode, OLD.group_size, OLD.level,
        OLD.remote_ok, OLD.max_distance_km, OLD.availability, OLD.requirements, OLD.preferences,
        OLD.exclusions, OLD.recurrence, OLD.match_questions) THEN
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
