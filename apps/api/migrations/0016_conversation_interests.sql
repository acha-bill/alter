-- Keep the supporting IDs even after deletion so a paraphrase of a removed
-- interest cannot become eligible for recall. Existing chats have none.
ALTER TABLE island_seats ADD COLUMN interest_ids uuid[] NOT NULL DEFAULT '{}';

-- Keep the original checks for seats, visibility, blocks, distance and shared
-- topics. A speaker can also contribute an interest the others do not share.
CREATE OR REPLACE VIEW permitted_island_encounters AS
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
              AND ST_DWithin(p.location,q.location,1000.0*COALESCE(c.max_distance_km,25)) IS NOT TRUE)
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
