-- A browser endpoint is a capability. Keep it out of the inbox, exports and logs.
CREATE TABLE push_subscriptions (
    endpoint text PRIMARY KEY CHECK (length(endpoint) BETWEEN 1 AND 2048),
    profile_id uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
    p256dh text NOT NULL,
    auth text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX push_subscriptions_profile ON push_subscriptions (profile_id);

ALTER TABLE notifications ADD COLUMN push_handled_at timestamptz;
