-- Only the current public visit needs a timestamp. Existing visits keep
-- their last meeting until the worker sees a change of stop.
ALTER TABLE island_walks ADD COLUMN arrived_at timestamptz NOT NULL DEFAULT '-infinity';
