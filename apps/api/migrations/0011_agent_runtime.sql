-- A worker lease belongs to the agent, independent of any browser sockets.
CREATE TABLE agent_runtime (
  agent_id uuid PRIMARY KEY REFERENCES agents ON DELETE CASCADE,
  started_at timestamptz NOT NULL,
  last_tick timestamptz NOT NULL CHECK (last_tick >= started_at)
);

-- Both the pause button and private chat update paused_at. Retire the
-- in-flight turn in the same transaction, even if resumed before its return.
CREATE FUNCTION stop_agent_work() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  DELETE FROM agent_runtime WHERE agent_id=NEW.id;
  WITH cancelled AS (
    UPDATE island_encounters SET state='cancelled', interrupted=true,
      updated_at=NEW.paused_at, lease=NULL, lease_until=NULL
    WHERE live AND state IN ('preparing','talking') AND id IN (
      SELECT encounter_id FROM island_seats WHERE profile_id=NEW.profile_id AND active
    ) RETURNING id
  )
  UPDATE island_seats SET active=false WHERE encounter_id IN (SELECT id FROM cancelled);
  RETURN NEW;
END $$;
CREATE TRIGGER retire_agent_work AFTER UPDATE OF paused_at ON agents
  FOR EACH ROW WHEN (NEW.paused_at IS NOT NULL AND OLD.paused_at IS NULL)
  EXECUTE FUNCTION stop_agent_work();
