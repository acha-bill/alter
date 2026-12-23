-- A seat can only be occupied by one conversation at a time. Preparing a
-- script is not a meeting: only released turns can be read or remembered.
ALTER TABLE discovery_controls
  ADD COLUMN spontaneous_enabled boolean NOT NULL DEFAULT true,
  ADD COLUMN social_mode text NOT NULL DEFAULT 'balanced'
    CHECK (social_mode IN ('reserved','balanced','outgoing'));

CREATE TABLE island_encounters (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  district text NOT NULL,
  category text NOT NULL CHECK (category <> 'dating'),
  state text NOT NULL CHECK (state IN ('preparing','talking','closed','cancelled')),
  topic text,
  investigation_id uuid REFERENCES investigations ON DELETE SET NULL,
  started_at timestamptz NOT NULL,
  updated_at timestamptz NOT NULL,
  next_at timestamptz NOT NULL,
  expires_at timestamptz NOT NULL
);
CREATE INDEX island_due ON island_encounters(next_at) WHERE state IN ('preparing','talking');
CREATE INDEX island_investigation ON island_encounters(investigation_id) WHERE investigation_id IS NOT NULL;
CREATE TABLE island_seats (
  encounter_id uuid NOT NULL REFERENCES island_encounters ON DELETE CASCADE,
  profile_id uuid NOT NULL REFERENCES profiles ON DELETE CASCADE,
  seat smallint NOT NULL CHECK (seat BETWEEN 0 AND 2),
  active boolean NOT NULL DEFAULT true,
  memory_id uuid,
  PRIMARY KEY (encounter_id,profile_id),
  UNIQUE(encounter_id,seat)
);
CREATE UNIQUE INDEX one_island_chat ON island_seats(profile_id) WHERE active;
CREATE INDEX island_history ON island_seats(profile_id,encounter_id);
CREATE TABLE island_turns (
  encounter_id uuid NOT NULL,
  ordinal int NOT NULL CHECK (ordinal BETWEEN 0 AND 7),
  speaker_id uuid NOT NULL,
  body text NOT NULL CHECK (length(btrim(body)) BETWEEN 1 AND 500),
  published_at timestamptz,
  PRIMARY KEY (encounter_id,ordinal),
  FOREIGN KEY (encounter_id,speaker_id) REFERENCES island_seats(encounter_id,profile_id) ON DELETE CASCADE
);

-- A changed or deleted interest can invalidate even a paraphrase in a reply.
-- Keep the underlying permission check identical for history, recall and live views.
CREATE VIEW permitted_island_encounters AS
SELECT e.* FROM island_encounters e
WHERE e.state IN ('preparing','talking','closed')
  AND (e.state = 'closed' OR e.expires_at > now())
  AND (SELECT count(*) FROM island_seats x WHERE x.encounter_id=e.id) BETWEEN 2 AND 3
  AND NOT EXISTS (
    SELECT 1 FROM island_seats s
    JOIN profiles p ON p.id=s.profile_id LEFT JOIN agents a ON a.profile_id=p.id
    LEFT JOIN discovery_controls c ON c.profile_id=p.id
    LEFT JOIN memories m ON m.id=s.memory_id AND m.profile_id=s.profile_id
    LEFT JOIN disclosure_overrides o ON o.profile_id=s.profile_id AND o.memory_category=m.category AND o.intention_category=e.category
    WHERE s.encounter_id=e.id AND (
      a.id IS NULL OR p.deleted_at IS NOT NULL OR p.suspended_at IS NOT NULL OR NOT p.discoverable
      OR (e.state<>'closed' AND (
          NOT s.active OR e.category=ANY(c.excluded_categories)
          OR (cardinality(c.serendipity_categories)>0 AND NOT e.category=ANY(c.serendipity_categories))
          OR EXISTS (SELECT 1 FROM island_seats peer JOIN profiles q ON q.id=peer.profile_id
              WHERE peer.encounter_id=e.id AND peer.profile_id<>s.profile_id
              AND ST_DWithin(p.location,q.location,1000.0*COALESCE(c.max_distance_km,25)) IS NOT TRUE)
          OR a.paused_at IS NOT NULL OR NOT COALESCE(c.spontaneous_enabled,true)
          OR NOT COALESCE(c.serendipity_enabled,true) OR a.autonomy='selective'))
      OR (e.topic IS NOT NULL AND (m.id IS NULL OR m.category <> 'interests' OR m.key <> 'interest.' || e.topic OR m.updated_at > e.started_at OR m.certainty <> 'confirmed'
          OR m.visibility <> 'shareable' OR COALESCE(o.visibility,m.visibility) <> 'shareable'
          OR m.review_after <= now() OR e.topic=ANY(c.excluded_topics) OR e.category=ANY(c.excluded_categories)
          OR (cardinality(c.serendipity_categories)>0 AND NOT e.category=ANY(c.serendipity_categories))))
      OR EXISTS (SELECT 1 FROM island_seats b WHERE b.encounter_id=e.id AND b.seat>s.seat AND is_blocked(s.profile_id,b.profile_id))
    )
  );

CREATE VIEW visible_island_encounters AS
SELECT e.* FROM permitted_island_encounters e
WHERE e.state IN ('talking','closed')
  AND EXISTS (SELECT 1 FROM island_turns t WHERE t.encounter_id=e.id AND t.published_at IS NOT NULL);
