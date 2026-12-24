-- Wake discovery on changes to eligibility, not on a member's billing cycle.
-- Coalesce changes during onboarding. Never store profile or memory contents.
ALTER TABLE intentions DROP COLUMN next_explore_at;
CREATE TABLE discovery_changes (
  profile_id uuid PRIMARY KEY REFERENCES profiles ON DELETE CASCADE,
  changed_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX discovery_changes_oldest ON discovery_changes (changed_at, profile_id);

CREATE FUNCTION signal_discovery_change() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
  owner_id uuid;
BEGIN
  IF TG_TABLE_NAME = 'profiles' THEN
    owner_id := NEW.id;
  ELSE
    owner_id := NEW.profile_id;
  END IF;
  INSERT INTO discovery_changes (profile_id) VALUES (owner_id)
  ON CONFLICT (profile_id) DO UPDATE SET changed_at=discovery_changes.changed_at;
  RETURN NEW;
END $$;

CREATE TRIGGER discovery_profile_changed AFTER UPDATE OF onboarding_step, discoverable, location, languages, dating_opt_in_at, suspended_at
ON profiles FOR EACH ROW WHEN (NEW.onboarding_step = 'done' AND NEW.deleted_at IS NULL)
EXECUTE FUNCTION signal_discovery_change();
CREATE TRIGGER discovery_agent_changed AFTER UPDATE OF paused_at, autonomy ON agents
FOR EACH ROW WHEN (NEW.paused_at IS NULL) EXECUTE FUNCTION signal_discovery_change();
CREATE TRIGGER discovery_interest_changed AFTER INSERT OR UPDATE OF key, body, visibility, certainty ON memories
FOR EACH ROW WHEN (NEW.visibility IN ('shareable','matching','ask')) EXECUTE FUNCTION signal_discovery_change();
CREATE TRIGGER discovery_controls_changed AFTER INSERT OR UPDATE ON discovery_controls
FOR EACH ROW EXECUTE FUNCTION signal_discovery_change();
CREATE TRIGGER discovery_intention_changed AFTER INSERT OR UPDATE OF status, topics, availability, max_distance_km, remote_ok, requirements, exclusions, preferences
ON intentions FOR EACH ROW WHEN (NEW.status = 'active') EXECUTE FUNCTION signal_discovery_change();

-- Reconsider old active intentions once, even those formerly waiting a week.
INSERT INTO discovery_changes (profile_id)
SELECT DISTINCT profile_id FROM intentions WHERE status='active';
