-- A member may choose a province or country instead of a city. It has no centre, so
-- distance cannot be measured. It is compared by name: every label ends with the
-- larger areas it lies in, such as "Toronto, Ontario, Canada".
--
-- NULL means a place saved before this column. alter migrate sorts those once from
-- the place directory, because a bare old city name is not an area.
ALTER TABLE profiles ADD COLUMN wide_area boolean;
UPDATE profiles SET wide_area = false WHERE location IS NOT NULL OR area_label = '';
ALTER TABLE profiles ALTER COLUMN wide_area SET DEFAULT false;
ALTER TABLE profiles ADD CONSTRAINT profiles_wide_area_check CHECK (wide_area IS NOT TRUE OR location IS NULL);

-- True when one place is a province or country and the other is the same place or
-- lies inside it. Two cities never overlap: they use distance.
CREATE FUNCTION areas_overlap(a text, a_wide boolean, b text, b_wide boolean) RETURNS boolean
LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
    SELECT (COALESCE(a_wide, false) AND a <> '' AND (b = a OR right(b, length(a) + 2) = ', ' || a))
        OR (COALESCE(b_wide, false) AND b <> '' AND (a = b OR right(a, length(b) + 2) = ', ' || b))
$$;

-- Development fixtures used short names that did not say which area they are in.
WITH named(old, label) AS (VALUES
    ('Toronto', 'Toronto, Ontario, Canada'),
    ('Mississauga', 'Mississauga, Ontario, Canada'),
    ('Brampton', 'Brampton, Ontario, Canada'),
    ('Markham', 'Markham, Ontario, Canada'),
    ('Vaughan', 'Vaughan, Ontario, Canada'),
    ('Richmond Hill', 'Richmond Hill, Ontario, Canada'),
    ('Oakville', 'Oakville, Ontario, Canada'),
    ('Pickering', 'Pickering, Ontario, Canada'),
    ('Montréal', 'Montréal, Quebec, Canada'),
    ('Vancouver', 'Vancouver, British Columbia, Canada'),
    ('Lisbon', 'Lisbon, Lisbon, Portugal'),
    ('Douala', 'Douala, Littoral, Cameroon'),
    ('London', 'London, England, United Kingdom')
), moved AS (
    UPDATE profiles p SET area_label = named.label FROM named
    WHERE p.synthetic AND p.area_label = named.old RETURNING p.id, named.old, named.label
)
UPDATE memories m SET body = 'Lives around ' || moved.label FROM moved
WHERE m.profile_id = moved.id AND m.key = 'identity.area' AND m.body = 'Lives around ' || moved.old;

-- Sorting older places counts as a change of place, so those members are searched again.
DROP TRIGGER discovery_profile_changed ON profiles;
CREATE TRIGGER discovery_profile_changed AFTER UPDATE OF onboarding_step, discoverable, location, wide_area, languages, dating_opt_in_at, suspended_at
ON profiles FOR EACH ROW WHEN (NEW.onboarding_step = 'done' AND NEW.deleted_at IS NULL)
EXECUTE FUNCTION signal_discovery_change();

-- The same member checks as before, which 0017 renamed. The goal checks in
-- permitted_island_encounters sit on top and do not change. Agents whose members
-- chose overlapping areas may also talk.
CREATE OR REPLACE VIEW island_participant_permissions AS
SELECT e.id,e.district,e.category,e.state,e.topic,e.investigation_id,
       e.started_at,e.updated_at,e.next_at,e.expires_at FROM island_encounters e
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
              AND (ST_DWithin(p.location,q.location,1000.0*COALESCE(c.max_distance_km,25))
                   OR areas_overlap(p.area_label,p.wide_area,q.area_label,q.wide_area)) IS NOT TRUE)
          OR a.paused_at IS NOT NULL OR NOT COALESCE(c.spontaneous_enabled,true)
          OR NOT COALESCE(c.serendipity_enabled,true) OR a.autonomy='selective'))
      OR (e.topic IS NOT NULL AND (m.id IS NULL OR m.category <> 'interests' OR m.key <> 'interest.' || e.topic OR m.updated_at > e.started_at OR m.certainty <> 'confirmed'
          OR m.visibility <> 'shareable' OR COALESCE(o.visibility,m.visibility) <> 'shareable'
          OR m.review_after <= now() OR e.topic=ANY(c.excluded_topics) OR e.category=ANY(c.excluded_categories)
          OR (cardinality(c.serendipity_categories)>0 AND NOT e.category=ANY(c.serendipity_categories))))
      OR EXISTS (SELECT 1 FROM island_seats b WHERE b.encounter_id=e.id AND b.seat>s.seat AND is_blocked(s.profile_id,b.profile_id))
    )
  )
  AND NOT EXISTS (
    SELECT 1 FROM island_seats speaker
    CROSS JOIN LATERAL unnest(speaker.interest_ids) AS ref(id)
    LEFT JOIN memories fact ON fact.id=ref.id AND fact.profile_id=speaker.profile_id
    LEFT JOIN disclosure_overrides rules ON rules.profile_id=speaker.profile_id
      AND rules.intention_category=e.category AND rules.memory_category='interests'
    WHERE speaker.encounter_id=e.id AND (
      fact.id IS NULL OR fact.category<>'interests' OR fact.key NOT LIKE 'interest._%'
      OR fact.updated_at>e.started_at OR fact.certainty<>'confirmed' OR fact.review_after<=now()
      OR fact.visibility<>'shareable' OR COALESCE(rules.visibility,fact.visibility)<>'shareable'
      OR EXISTS (
        SELECT 1 FROM island_seats audience JOIN discovery_controls dc USING (profile_id)
        WHERE audience.encounter_id=e.id AND (
          substring(fact.key FROM 10)=ANY(dc.excluded_topics) OR e.category=ANY(dc.excluded_categories)
          OR (cardinality(dc.serendipity_categories)>0 AND NOT e.category=ANY(dc.serendipity_categories))
        )
      )
    )
  );
