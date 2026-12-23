-- A block outlives the blocked person's account, so that deleting it and signing up
-- again does not end the block. Only a keyed hash of the email is kept. The row goes
-- when the blocker unblocks or leaves, when the person returns, or after 12 months.
CREATE TABLE former_blocks (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  blocker_id   uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
  email_hash   bytea NOT NULL,
  created_at   timestamptz NOT NULL,                     -- when the block was made
  delete_after timestamptz NOT NULL,
  UNIQUE (blocker_id, email_hash)
);
CREATE INDEX former_blocks_email_idx ON former_blocks (email_hash);

-- Set on a block that came back with the person. The blocker knows it only by this id,
-- as a deleted account, and never learns that the person returned.
ALTER TABLE blocks ADD COLUMN former_id uuid UNIQUE;

-- Deleted accounts that still wait for their erasure.
CREATE INDEX profiles_deleted_email_idx ON profiles (email) WHERE deleted_at IS NOT NULL;
