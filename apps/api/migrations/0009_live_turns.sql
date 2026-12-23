-- An old scripted conversation is never a source of dialogue or social memory.
-- Preserve previously published data for the member's export only.
ALTER TABLE island_encounters
 ADD COLUMN live boolean NOT NULL DEFAULT false,
 ADD COLUMN ending boolean NOT NULL DEFAULT false,
 ADD COLUMN interrupted boolean NOT NULL DEFAULT false,
 ADD COLUMN lease uuid,
 ADD COLUMN lease_until timestamptz,
 ADD COLUMN attempts smallint NOT NULL DEFAULT 0;
ALTER TABLE island_seats
 ADD COLUMN owner_question text CHECK(length(owner_question) BETWEEN 1 AND 280),
 ADD COLUMN owner_answer text CHECK(owner_answer IN ('investigate','dismiss')),
 ADD COLUMN goal_id uuid REFERENCES intentions ON DELETE SET NULL,
 ADD COLUMN goal_required boolean NOT NULL DEFAULT false,
 ADD COLUMN proposed boolean NOT NULL DEFAULT false;
UPDATE island_encounters SET state='cancelled' WHERE state IN ('talking','preparing');
UPDATE island_seats SET active=false WHERE active;
DELETE FROM island_turns WHERE published_at IS NULL;
ALTER TABLE island_turns ALTER COLUMN published_at SET NOT NULL;

-- The previous permission view stays authoritative for every participant.
-- Expose the new columns without changing the old view's output.
CREATE OR REPLACE VIEW visible_island_encounters AS
SELECT e.* FROM island_encounters e
WHERE e.live AND e.state IN ('talking','closed')
 AND EXISTS (SELECT 1 FROM permitted_island_encounters allowed WHERE allowed.id=e.id)
 AND EXISTS (SELECT 1 FROM island_turns t WHERE t.encounter_id=e.id);
