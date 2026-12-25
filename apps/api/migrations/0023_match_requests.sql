-- A match question is put to the other member before an introduction. Its answer is only
-- for comparing goals, so it is kept apart from a request to share a fact with someone.
ALTER TABLE disclosure_requests
    ADD COLUMN kind text NOT NULL DEFAULT 'share' CHECK (kind IN ('share', 'match'));

-- The same words may be asked once to share an answer and once to compare it.
DO $$
DECLARE old text;
BEGIN
    SELECT conname INTO STRICT old FROM pg_constraint
        WHERE conrelid = 'disclosure_requests'::regclass AND contype = 'u';
    EXECUTE format('ALTER TABLE disclosure_requests DROP CONSTRAINT %I', old);
END $$;
ALTER TABLE disclosure_requests ADD CONSTRAINT disclosure_requests_once
    UNIQUE NULLS NOT DISTINCT (investigation_id, owner_id, memory_id, question, kind);

-- Answers are looked up for each person compared.
CREATE INDEX disclosure_requests_match_idx ON disclosure_requests (owner_id) WHERE kind = 'match';
