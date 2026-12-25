-- A member can share one active goal with a link. The page behind it says only what
-- they approved here. Turning a link off is final: sharing again makes a new code.
CREATE TABLE goal_links (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code         text NOT NULL UNIQUE CHECK (code ~ '^[a-z2-9]{16}$'),
    intention_id uuid NOT NULL REFERENCES intentions ON DELETE CASCADE,
    profile_id   uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
    text         text NOT NULL CHECK (length(text) BETWEEN 1 AND 120),
    off_at       timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX goal_links_on_idx ON goal_links (intention_id) WHERE off_at IS NULL;
CREATE INDEX goal_links_profile_idx ON goal_links (profile_id);

-- Somebody who opened a link and chose to let the two agents talk. It is saved to the
-- account as soon as they sign in, so it survives setup, a reload and another device.
CREATE TABLE goal_invites (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    link_id          uuid NOT NULL REFERENCES goal_links ON DELETE CASCADE,
    profile_id       uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
    intention_id     uuid REFERENCES intentions ON DELETE SET NULL, -- their own goal, once sent
    investigation_id uuid REFERENCES investigations ON DELETE SET NULL,
    -- saved: not sent yet. sent: the agents have not finished. none: no introduction.
    state            text NOT NULL DEFAULT 'saved' CHECK (state IN ('saved', 'sent', 'introduced', 'none')),
    sent_at          timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    UNIQUE (link_id, profile_id)
);
CREATE UNIQUE INDEX goal_invites_saved_idx ON goal_invites (profile_id) WHERE state = 'saved';
CREATE INDEX goal_invites_profile_idx ON goal_invites (profile_id);
CREATE INDEX goal_invites_intention_idx ON goal_invites (intention_id);
CREATE INDEX goal_invites_investigation_idx ON goal_invites (investigation_id);
CREATE INDEX goal_invites_waiting_idx ON goal_invites (updated_at) WHERE state = 'sent' AND investigation_id IS NULL;
