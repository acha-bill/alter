-- Alter application schema. Supabase Auth owns credentials and sessions only;
-- every row here is keyed by an application profile.
CREATE EXTENSION IF NOT EXISTS postgis;
CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TYPE visibility AS ENUM ('private', 'matching', 'ask', 'shareable', 'restricted');
CREATE TYPE autonomy AS ENUM ('selective', 'balanced', 'exploratory');
CREATE TYPE intention_status AS ENUM
  ('draft', 'active', 'paused', 'needs_input', 'completed', 'cancelled', 'expired');

CREATE TABLE profiles (
  id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  auth_subject      text NOT NULL UNIQUE,
  email             text NOT NULL,
  first_name        text NOT NULL DEFAULT '',
  birth_date        date,
  headline          text NOT NULL DEFAULT '',
  area_label        text NOT NULL DEFAULT '',            -- coarse, e.g. "Mississauga"
  location          geography(Point, 4326),              -- rounded to ~1 km before storage
  timezone          text NOT NULL DEFAULT 'UTC',
  languages         text[] NOT NULL DEFAULT '{}',
  photo_key         text,
  onboarding_step   text NOT NULL DEFAULT 'eligibility'
    CHECK (onboarding_step IN ('eligibility','personality','agent','about','privacy','intention','done')),
  email_verified_at timestamptz,
  phone_verified_at timestamptz,
  discoverable      boolean NOT NULL DEFAULT true,
  dating_opt_in_at  timestamptz,
  role              text NOT NULL DEFAULT 'member' CHECK (role IN ('member', 'moderator')),
  suspended_at      timestamptz,
  synthetic         boolean NOT NULL DEFAULT false,      -- development test member
  last_seen_at      timestamptz,
  created_at        timestamptz NOT NULL DEFAULT now(),
  updated_at        timestamptz NOT NULL DEFAULT now(),
  deleted_at        timestamptz
);
CREATE INDEX profiles_location_idx ON profiles USING gist (location);

CREATE TABLE personality_results (
  profile_id     uuid PRIMARY KEY REFERENCES profiles ON DELETE CASCADE,
  bank_version   int NOT NULL,
  answers        jsonb NOT NULL,                         -- [{question, choice|null}]
  dimensions     jsonb NOT NULL,                         -- {dimension: {score, confidence}}
  archetype_id   text NOT NULL,
  summary        text NOT NULL,
  edited_summary text,
  updated_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE agents (
  id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  profile_id     uuid NOT NULL UNIQUE REFERENCES profiles ON DELETE CASCADE,
  name           text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 24),
  avatar_id      text NOT NULL,
  personality_id text NOT NULL,
  accent         text NOT NULL DEFAULT 'default',
  accessory      text NOT NULL DEFAULT 'none',
  home_theme     text NOT NULL DEFAULT 'default',
  autonomy       autonomy NOT NULL DEFAULT 'balanced',
  paused_at      timestamptz,
  created_at     timestamptz NOT NULL DEFAULT now(),
  updated_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE discovery_controls (
  profile_id            uuid PRIMARY KEY REFERENCES profiles ON DELETE CASCADE,
  serendipity_enabled   boolean NOT NULL DEFAULT true,
  serendipity_categories text[] NOT NULL DEFAULT '{}',   -- empty means every non-sensitive category
  excluded_categories   text[] NOT NULL DEFAULT '{}',
  excluded_topics       text[] NOT NULL DEFAULT '{}',
  max_distance_km       int NOT NULL DEFAULT 25 CHECK (max_distance_km BETWEEN 1 AND 20000),
  frequency             text NOT NULL DEFAULT 'weekly' CHECK (frequency IN ('daily','weekly','monthly'))
);

CREATE TABLE memories (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  profile_id   uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
  category     text NOT NULL CHECK (category IN ('identity','background','interests','personality','objectives',
                 'availability','relationships','experiences','preferences','boundaries','feedback')),
  key          text NOT NULL,                            -- stable slug, e.g. "interest.tennis"
  body         text NOT NULL CHECK (length(body) BETWEEN 1 AND 500),
  visibility   visibility NOT NULL DEFAULT 'private',
  certainty    text NOT NULL DEFAULT 'confirmed' CHECK (certainty IN ('confirmed','inferred')),
  source       text NOT NULL CHECK (source IN ('onboarding','chat','intention','feedback','manual')),
  source_ref   uuid,
  review_after timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now(),
  UNIQUE (profile_id, key)
);

-- Overrides a memory's visibility while a given intention category is being pursued.
CREATE TABLE disclosure_overrides (
  profile_id         uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
  intention_category text NOT NULL,
  memory_category    text NOT NULL,
  visibility         visibility NOT NULL,
  PRIMARY KEY (profile_id, intention_category, memory_category)
);

CREATE TABLE intentions (
  id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  profile_id     uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
  category       text NOT NULL,
  objective      text NOT NULL CHECK (length(objective) BETWEEN 1 AND 200),
  description    text NOT NULL DEFAULT '',
  mode           text NOT NULL DEFAULT 'one_to_one' CHECK (mode IN ('one_to_one','group')),
  group_size     int CHECK (group_size BETWEEN 3 AND 12),
  topics         text[] NOT NULL DEFAULT '{}',           -- normalised slugs, e.g. {tennis}
  level          text CHECK (level IN ('beginner','intermediate','advanced','any')),
  remote_ok      boolean NOT NULL DEFAULT false,
  max_distance_km int NOT NULL DEFAULT 25 CHECK (max_distance_km BETWEEN 1 AND 20000),
  availability   text[] NOT NULL DEFAULT '{}',           -- {sat_morning, weekday_evening, ...}; empty = flexible
  requirements   jsonb NOT NULL DEFAULT '[]',            -- [{label, topic}] mandatory
  preferences    jsonb NOT NULL DEFAULT '[]',            -- [{label, topic}] desirable
  exclusions     jsonb NOT NULL DEFAULT '[]',            -- [{label, topic}] disqualifying
  priority       int NOT NULL DEFAULT 2 CHECK (priority BETWEEN 1 AND 3),
  recurrence     text NOT NULL DEFAULT 'one_time' CHECK (recurrence IN ('one_time','recurring')),
  autonomy       autonomy,                               -- null inherits the agent's setting
  status         intention_status NOT NULL DEFAULT 'draft',
  status_reason  text,
  expires_at     timestamptz,
  last_explored_at timestamptz,
  next_explore_at  timestamptz,
  activated_at   timestamptz,
  created_at     timestamptz NOT NULL DEFAULT now(),
  updated_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX intentions_owner_idx ON intentions (profile_id, status);
CREATE INDEX intentions_match_idx ON intentions (category, status);
CREATE INDEX intentions_topics_idx ON intentions USING gin (topics);

CREATE TABLE agent_messages (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  profile_id   uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
  role         text NOT NULL CHECK (role IN ('human','agent')),
  body         text NOT NULL,
  client_id    uuid,                                     -- idempotency for human messages
  remember     boolean NOT NULL DEFAULT true,
  intention_id uuid REFERENCES intentions ON DELETE SET NULL,
  suggestions  jsonb NOT NULL DEFAULT '[]',              -- tap choices [{label, value}]
  card         jsonb,                                    -- {type, id} rendered inline
  created_at   timestamptz NOT NULL DEFAULT now(),
  UNIQUE (profile_id, client_id)
);
CREATE INDEX agent_messages_idx ON agent_messages (profile_id, created_at DESC);

CREATE TABLE investigations (
  id                    uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  kind                  text NOT NULL DEFAULT 'intentional' CHECK (kind IN ('intentional','serendipitous')),
  category              text NOT NULL,
  seeker_id             uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
  candidate_id          uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
  seeker_intention_id   uuid REFERENCES intentions ON DELETE SET NULL,
  candidate_intention_id uuid REFERENCES intentions ON DELETE SET NULL,
  pair_key              text NOT NULL UNIQUE,            -- ordered profile ids + category; prevents repeat outreach
  state                 text NOT NULL DEFAULT 'open'
    CHECK (state IN ('open','waiting_approval','ready','rejected','closed')),
  score                 real NOT NULL DEFAULT 0,
  checks                jsonb NOT NULL DEFAULT '[]',     -- [{key,label,state: met|unmet|unknown}]
  closed_reason         text,
  created_at            timestamptz NOT NULL DEFAULT now(),
  updated_at            timestamptz NOT NULL DEFAULT now(),
  CHECK (seeker_id <> candidate_id)
);

-- Exactly what one agent disclosed to the other. Never contains undisclosed facts.
CREATE TABLE investigation_messages (
  id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  investigation_id uuid NOT NULL REFERENCES investigations ON DELETE CASCADE,
  sender_id        uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
  kind             text NOT NULL CHECK (kind IN ('statement','question','answer','declined')),
  certainty        text NOT NULL DEFAULT 'confirmed' CHECK (certainty IN ('confirmed','inferred','unknown')),
  body             text NOT NULL,
  memory_ids       uuid[] NOT NULL DEFAULT '{}',
  created_at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX investigation_messages_idx ON investigation_messages (investigation_id, created_at);

-- Ask-first approval: scoped to one fact, one recipient and one purpose.
CREATE TABLE disclosure_requests (
  id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  owner_id         uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
  recipient_id     uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
  investigation_id uuid NOT NULL REFERENCES investigations ON DELETE CASCADE,
  memory_id        uuid REFERENCES memories ON DELETE CASCADE,
  question         text NOT NULL,
  purpose          text NOT NULL,
  answer           text,                                 -- typed by the human when no memory exists
  state            text NOT NULL DEFAULT 'pending'
    CHECK (state IN ('pending','approved','denied','expired','revoked')),
  expires_at       timestamptz NOT NULL,
  decided_at       timestamptz,
  created_at       timestamptz NOT NULL DEFAULT now(),
  UNIQUE NULLS NOT DISTINCT (investigation_id, owner_id, memory_id, question)
);

-- One row per human per investigation: each side sees only its own card.
CREATE TABLE discoveries (
  id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  profile_id       uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
  other_id         uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
  investigation_id uuid NOT NULL REFERENCES investigations ON DELETE CASCADE,
  intention_id     uuid REFERENCES intentions ON DELETE SET NULL,
  direction        text NOT NULL CHECK (direction IN ('outgoing','incoming')), -- incoming is always free
  headline         text NOT NULL,
  message          text NOT NULL,                        -- first-person update in the agent's voice
  reasons          jsonb NOT NULL DEFAULT '[]',          -- [{label, certainty}]
  open_questions   jsonb NOT NULL DEFAULT '[]',          -- [label]
  mismatches       jsonb NOT NULL DEFAULT '[]',
  status           text NOT NULL DEFAULT 'new'
    CHECK (status IN ('new','seen','saved','investigating','accepted','passed','connected','closed')),
  created_at       timestamptz NOT NULL DEFAULT now(),
  updated_at       timestamptz NOT NULL DEFAULT now(),
  UNIQUE (investigation_id, profile_id)
);
CREATE INDEX discoveries_owner_idx ON discoveries (profile_id, status, created_at DESC);

CREATE TABLE connections (
  id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  a_id             uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
  b_id             uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
  investigation_id uuid REFERENCES investigations ON DELETE SET NULL,
  category         text NOT NULL,
  summary          text NOT NULL DEFAULT '',
  created_at       timestamptz NOT NULL DEFAULT now(),
  ended_at         timestamptz,
  CHECK (a_id < b_id),
  UNIQUE (a_id, b_id)
);

-- Consent for one introduction. The connection is created when both are 'accepted'.
CREATE TABLE introductions (
  id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  investigation_id uuid NOT NULL UNIQUE REFERENCES investigations ON DELETE CASCADE,
  a_id             uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
  b_id             uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
  a_decision       text NOT NULL DEFAULT 'pending' CHECK (a_decision IN ('pending','accepted','declined','withdrawn')),
  b_decision       text NOT NULL DEFAULT 'pending' CHECK (b_decision IN ('pending','accepted','declined','withdrawn')),
  connection_id    uuid REFERENCES connections ON DELETE SET NULL,
  created_at       timestamptz NOT NULL DEFAULT now(),
  updated_at       timestamptz NOT NULL DEFAULT now(),
  CHECK (a_id < b_id)
);

CREATE TABLE groups (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  owner_id     uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
  intention_id uuid REFERENCES intentions ON DELETE SET NULL,
  name         text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 60),
  purpose      text NOT NULL,
  category     text NOT NULL,
  cadence      text NOT NULL DEFAULT 'once' CHECK (cadence IN ('once','weekly','fortnightly','monthly')),
  target_size  int NOT NULL CHECK (target_size BETWEEN 3 AND 12),
  state        text NOT NULL DEFAULT 'forming' CHECK (state IN ('forming','active','closed')),
  created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE group_members (
  group_id   uuid NOT NULL REFERENCES groups ON DELETE CASCADE,
  profile_id uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
  state      text NOT NULL DEFAULT 'invited' CHECK (state IN ('invited','joined','declined','left','removed')),
  reason     text NOT NULL DEFAULT '',
  invited_at timestamptz NOT NULL DEFAULT now(),
  decided_at timestamptz,
  PRIMARY KEY (group_id, profile_id)
);

CREATE TABLE conversations (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  kind          text NOT NULL CHECK (kind IN ('direct','group')),
  connection_id uuid UNIQUE REFERENCES connections ON DELETE CASCADE,
  group_id      uuid UNIQUE REFERENCES groups ON DELETE CASCADE,
  context       text NOT NULL DEFAULT '',
  created_at    timestamptz NOT NULL DEFAULT now(),
  CHECK ((kind = 'direct') = (connection_id IS NOT NULL)),
  CHECK ((kind = 'group') = (group_id IS NOT NULL))
);

CREATE TABLE conversation_members (
  conversation_id uuid NOT NULL REFERENCES conversations ON DELETE CASCADE,
  profile_id      uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
  joined_at       timestamptz NOT NULL DEFAULT now(),
  left_at         timestamptz,
  last_read_seq   bigint NOT NULL DEFAULT 0,
  agent_access    boolean NOT NULL DEFAULT false,        -- this member lets their own agent read the chat
  PRIMARY KEY (conversation_id, profile_id)
);

CREATE TABLE messages (
  seq             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  id              uuid NOT NULL UNIQUE DEFAULT gen_random_uuid(),
  conversation_id uuid NOT NULL REFERENCES conversations ON DELETE CASCADE,
  sender_id       uuid REFERENCES profiles ON DELETE SET NULL,
  client_id       uuid NOT NULL,
  body            text NOT NULL CHECK (length(body) BETWEEN 1 AND 4000),
  created_at      timestamptz NOT NULL DEFAULT now(),
  UNIQUE (conversation_id, sender_id, client_id)
);
CREATE INDEX messages_conversation_idx ON messages (conversation_id, seq);

-- Real-world plans and follow-ups after an introduction.
CREATE TABLE activities (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  conversation_id uuid NOT NULL REFERENCES conversations ON DELETE CASCADE,
  proposed_by     uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
  title           text NOT NULL,
  place           text NOT NULL DEFAULT '',
  starts_at       timestamptz NOT NULL,
  state           text NOT NULL DEFAULT 'proposed' CHECK (state IN ('proposed','confirmed','cancelled','done')),
  created_at      timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE activity_responses (
  activity_id uuid NOT NULL REFERENCES activities ON DELETE CASCADE,
  profile_id  uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
  response    text NOT NULL CHECK (response IN ('yes','no','maybe')),
  feedback    text CHECK (feedback IN ('great','okay','not_for_me','did_not_happen')),
  PRIMARY KEY (activity_id, profile_id)
);
CREATE TABLE reminders (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  profile_id    uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
  connection_id uuid REFERENCES connections ON DELETE CASCADE,
  body          text NOT NULL,
  due_at        timestamptz NOT NULL,
  sent_at       timestamptz,
  created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE blocks (
  blocker_id uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
  blocked_id uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (blocker_id, blocked_id),
  CHECK (blocker_id <> blocked_id)
);
CREATE INDEX blocks_reverse_idx ON blocks (blocked_id);

CREATE FUNCTION is_blocked(x uuid, y uuid) RETURNS boolean LANGUAGE sql STABLE AS $$
  SELECT EXISTS (SELECT 1 FROM blocks
                 WHERE (blocker_id = x AND blocked_id = y) OR (blocker_id = y AND blocked_id = x))
$$;

-- Reports outlive account deletion, so the people are referenced without cascade.
CREATE TABLE reports (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  reporter_id  uuid REFERENCES profiles ON DELETE SET NULL,
  subject_id   uuid REFERENCES profiles ON DELETE SET NULL,
  subject_kind text NOT NULL CHECK (subject_kind IN ('discovery','conversation','group','profile')),
  subject_ref  uuid,
  reason       text NOT NULL CHECK (reason IN ('harassment','fake_profile','unsafe_meeting','inappropriate',
                 'underage','spam','other')),
  details      text NOT NULL DEFAULT '' CHECK (length(details) <= 2000),
  state        text NOT NULL DEFAULT 'open' CHECK (state IN ('open','reviewing','actioned','dismissed')),
  created_at   timestamptz NOT NULL DEFAULT now(),
  delete_after timestamptz NOT NULL DEFAULT now() + interval '12 months'
);
CREATE TABLE moderation_actions (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  report_id    uuid NOT NULL REFERENCES reports ON DELETE CASCADE,
  moderator_id uuid REFERENCES profiles ON DELETE SET NULL,
  action       text NOT NULL CHECK (action IN ('review','dismiss','warn','suspend','reinstate')),
  note         text NOT NULL DEFAULT '',
  created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE notification_preferences (
  profile_id     uuid PRIMARY KEY REFERENCES profiles ON DELETE CASCADE,
  email_enabled  boolean NOT NULL DEFAULT false,         -- opt-in
  email_mode     text NOT NULL DEFAULT 'summary' CHECK (email_mode IN ('immediate','summary')),
  muted_kinds    text[] NOT NULL DEFAULT '{}',
  quiet_start    time,
  quiet_end      time,
  hide_content   boolean NOT NULL DEFAULT true,
  unsubscribe_token uuid NOT NULL UNIQUE DEFAULT gen_random_uuid()
);
CREATE TABLE notifications (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  profile_id uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
  kind       text NOT NULL CHECK (kind IN ('discovery','introduction','investigation','clarification','group',
               'activity','follow_up','intention','summary','billing','safety')),
  title      text NOT NULL,
  body       text NOT NULL DEFAULT '',
  link       text NOT NULL DEFAULT '/',
  dedupe_key text NOT NULL,
  read_at    timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (profile_id, dedupe_key)
);
CREATE TABLE email_deliveries (
  notification_id uuid PRIMARY KEY REFERENCES notifications ON DELETE CASCADE,
  state           text NOT NULL DEFAULT 'queued' CHECK (state IN ('queued','sent','failed','suppressed')),
  provider_id     text,
  attempts        int NOT NULL DEFAULT 0,
  updated_at      timestamptz NOT NULL DEFAULT now()
);

-- Owner-scoped activity feed. The World animates only what is recorded here.
CREATE TABLE world_events (
  seq        bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  id         uuid NOT NULL UNIQUE DEFAULT gen_random_uuid(),
  profile_id uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
  kind       text NOT NULL CHECK (kind IN ('intention_activated','search_started','candidate_found',
               'investigation_started','waiting','discovery_ready','introduction_accepted','search_finished',
               'paused','resumed','returned_home','group_forming')),
  district   text,
  refs       jsonb NOT NULL DEFAULT '{}',                -- {intention, investigation, discovery, group}
  text       text NOT NULL DEFAULT '',
  dedupe_key text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (profile_id, dedupe_key)
);
CREATE INDEX world_events_owner_idx ON world_events (profile_id, seq);

CREATE TABLE subscriptions (
  profile_id           uuid PRIMARY KEY REFERENCES profiles ON DELETE CASCADE,
  stripe_customer_id   text UNIQUE,
  stripe_subscription_id text UNIQUE,
  status               text NOT NULL DEFAULT 'none',     -- Stripe status or 'none'
  current_period_end   timestamptz,
  cancel_at_period_end boolean NOT NULL DEFAULT false,
  last_event_at        timestamptz,                      -- ignores out-of-order webhooks
  updated_at           timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE billing_events (
  id           text PRIMARY KEY,                         -- Stripe event id
  kind         text NOT NULL,
  occurred_at  timestamptz NOT NULL,
  processed_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE usage_counters (
  profile_id uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
  kind       text NOT NULL CHECK (kind IN ('agent_message','proactive_discovery','investigation','exploration')),
  period     date NOT NULL,                              -- first day of the period, UTC
  used       int NOT NULL DEFAULT 0,
  PRIMARY KEY (profile_id, kind, period)
);
CREATE TABLE usage_receipts (                            -- one count per logical action, even on retry
  profile_id uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
  kind       text NOT NULL,
  ref        text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (profile_id, kind, ref)
);

CREATE TABLE inference_usage (
  id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  profile_id    uuid REFERENCES profiles ON DELETE SET NULL,
  purpose       text NOT NULL,
  model         text NOT NULL,
  input_tokens  int NOT NULL,
  output_tokens int NOT NULL,
  cost_micros   bigint NOT NULL,                         -- millionths of a US dollar
  ok            boolean NOT NULL,
  created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE analytics_events (
  id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  profile_id uuid REFERENCES profiles ON DELETE CASCADE,
  name       text NOT NULL,
  props      jsonb NOT NULL DEFAULT '{}',                -- allowlisted keys only
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX analytics_events_idx ON analytics_events (name, created_at);

CREATE TABLE account_deletions (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  auth_subject text NOT NULL UNIQUE,
  requested_at timestamptz NOT NULL DEFAULT now(),
  completed_at timestamptz
);
