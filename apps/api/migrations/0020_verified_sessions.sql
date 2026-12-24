-- Only the server records successful Turnstile checks. A refreshed Supabase
-- token retains its session_id, while a new login must be checked again.
CREATE TABLE verified_sessions (
    session_id uuid PRIMARY KEY,
    verified_at timestamptz NOT NULL DEFAULT now()
);
