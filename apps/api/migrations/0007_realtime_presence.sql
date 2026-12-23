-- One short-lived lease per authenticated socket. Presence is transient and
-- may safely disappear on a database restart. A profile can use several devices.
CREATE UNLOGGED TABLE realtime_presence (
  socket_id uuid PRIMARY KEY,
  profile_id uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
  expires_at timestamptz NOT NULL
);
CREATE INDEX realtime_presence_expires_idx ON realtime_presence (expires_at);
CREATE INDEX realtime_presence_profile_idx ON realtime_presence (profile_id);
