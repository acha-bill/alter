-- Facts without permanent event rows. Persist counts only, never text,
-- coordinates, member interests, venue names or other participants.
CREATE TABLE agent_counters (
  agent_id uuid NOT NULL REFERENCES agents ON DELETE CASCADE,
  day date NOT NULL,
  metric text NOT NULL CHECK (metric IN ('active_seconds','public_stops','memories_added',
    'memories_from_chat','memories_revised','questions_approved','questions_dismissed',
    'owner_messages','private_replies')),
  amount bigint NOT NULL CHECK (amount > 0),
  PRIMARY KEY (agent_id,day,metric)
);

CREATE FUNCTION count_agent_event(a uuid, at_time timestamptz, key text, delta bigint DEFAULT 1)
RETURNS void LANGUAGE sql AS $$
  INSERT INTO agent_counters AS c (agent_id,day,metric,amount)
    SELECT a,(at_time AT TIME ZONE 'UTC')::date,key,delta WHERE a IS NOT NULL AND delta>0
    ON CONFLICT(agent_id,day,metric) DO UPDATE SET amount=c.amount+EXCLUDED.amount
$$;

-- Count only the time between consecutive observations, never a worker
-- outage, pause, or time before the first observation. Split at UTC midnight.
CREATE FUNCTION count_worker_interval() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
  midnight timestamptz := date_trunc('day',NEW.last_tick,'UTC');
  previous timestamptz := date_trunc('second',OLD.last_tick);
  current_tick timestamptz := date_trunc('second',NEW.last_tick);
BEGIN
  IF previous < midnight THEN
    PERFORM count_agent_event(NEW.agent_id,previous,'active_seconds',extract(epoch FROM midnight-previous)::bigint);
    previous := midnight;
  END IF;
  PERFORM count_agent_event(NEW.agent_id,current_tick,'active_seconds',extract(epoch FROM current_tick-previous)::bigint);
  RETURN NEW;
END $$;
CREATE TRIGGER count_active_interval AFTER UPDATE OF last_tick ON agent_runtime
  FOR EACH ROW WHEN (NEW.started_at=OLD.started_at AND NEW.last_tick>OLD.last_tick)
  EXECUTE FUNCTION count_worker_interval();

CREATE FUNCTION count_agent_change() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE a uuid;
BEGIN
  IF TG_TABLE_NAME='island_walks' THEN
    IF TG_OP='INSERT' OR OLD.stops[1]<>NEW.stops[1] OR OLD.walk_day<>NEW.walk_day THEN
      PERFORM count_agent_event(NEW.agent_id,now(),'public_stops');
    END IF;
    RETURN NEW;
  END IF;
  SELECT id INTO a FROM agents WHERE profile_id=NEW.profile_id;
  IF TG_TABLE_NAME='memories' THEN
    IF TG_OP='INSERT' THEN
      PERFORM count_agent_event(a,NEW.created_at,'memories_added');
      IF NEW.source='chat' THEN
        PERFORM count_agent_event(a,NEW.created_at,'memories_from_chat');
      END IF;
    ELSIF NEW.body IS DISTINCT FROM OLD.body THEN
      PERFORM count_agent_event(a,NEW.updated_at,'memories_revised');
    END IF;
  ELSIF TG_TABLE_NAME='agent_messages' THEN
    PERFORM count_agent_event(a,NEW.created_at,CASE WHEN NEW.role='human' THEN 'owner_messages' ELSE 'private_replies' END);
  ELSIF TG_TABLE_NAME='island_seats' THEN
    PERFORM count_agent_event(a,now(),CASE WHEN NEW.owner_answer='investigate' THEN 'questions_approved' ELSE 'questions_dismissed' END);
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER observed_stop AFTER INSERT OR UPDATE OF stops ON island_walks
  FOR EACH ROW EXECUTE FUNCTION count_agent_change();
CREATE TRIGGER notebook_change AFTER INSERT OR UPDATE OF body ON memories
  FOR EACH ROW EXECUTE FUNCTION count_agent_change();
CREATE TRIGGER private_message AFTER INSERT ON agent_messages
  FOR EACH ROW WHEN (NEW.remember) EXECUTE FUNCTION count_agent_change();
CREATE TRIGGER question_answered AFTER UPDATE OF owner_answer ON island_seats
  FOR EACH ROW WHEN (OLD.owner_answer IS NULL AND NEW.owner_answer IS NOT NULL)
  EXECUTE FUNCTION count_agent_change();

-- Keep historical counts only where the original event and date are known.
INSERT INTO agent_counters
SELECT a.id,(m.created_at AT TIME ZONE 'UTC')::date,CASE WHEN m.role='human' THEN 'owner_messages' ELSE 'private_replies' END,count(*)
FROM agent_messages m JOIN agents a USING(profile_id) WHERE m.remember GROUP BY 1,2,3;
INSERT INTO agent_counters
SELECT a.id,(m.created_at AT TIME ZONE 'UTC')::date,metric,count(*)
FROM memories m JOIN agents a USING(profile_id)
CROSS JOIN LATERAL (VALUES ('memories_added'),(CASE WHEN m.source='chat' THEN 'memories_from_chat' END)) x(metric)
WHERE metric IS NOT NULL GROUP BY 1,2,3;

-- Immutable activity comes straight from the source records. This avoids
-- duplicating transcripts, charging failed reservations or counting retries.
CREATE INDEX inference_profile_time ON inference_usage(profile_id,created_at);
CREATE FUNCTION agent_daily_stats(owner_id uuid)
RETURNS TABLE(day date,metric text,amount bigint) LANGUAGE sql STABLE AS $$
  WITH chats AS (
    SELECT e.id,e.state,e.interrupted,e.updated_at,s.seat,s.owner_question IS NOT NULL AS asked
    FROM island_seats s JOIN island_encounters e ON e.id=s.encounter_id
    WHERE s.profile_id=owner_id AND e.live
  ), activity AS (
    SELECT e.created_at AS at_time,e.kind AS metric,1::bigint AS n
    FROM world_events e WHERE e.profile_id=owner_id
    UNION ALL SELECT d.created_at,'discoveries_' || d.direction,1 FROM discoveries d WHERE d.profile_id=owner_id
    UNION ALL SELECT c.created_at,'connections',1 FROM connections c WHERE owner_id IN (c.a_id,c.b_id)
    UNION ALL SELECT i.created_at,'intentions_created',1 FROM intentions i WHERE i.profile_id=owner_id
    UNION ALL SELECT t.published_at,v.metric,1
    FROM chats c JOIN island_turns t ON t.encounter_id=c.id
    CROSS JOIN LATERAL (VALUES
      (CASE WHEN t.speaker_id=owner_id THEN 'turns_sent' ELSE 'turns_received' END),
      (CASE WHEN t.ordinal=0 THEN 'chats_started' END),
      (CASE WHEN t.ordinal=0 AND c.seat=0 THEN 'chats_initiated' END)
    ) v(metric) WHERE v.metric IS NOT NULL
    UNION ALL SELECT c.updated_at,v.metric,1 FROM chats c
    CROSS JOIN LATERAL (VALUES
      (CASE WHEN c.interrupted THEN 'chats_interrupted' WHEN c.state='closed' THEN 'chats_completed' END),
      (CASE WHEN c.asked AND c.state='closed' AND NOT c.interrupted THEN 'questions_asked' END)
    ) v(metric) WHERE v.metric IS NOT NULL AND EXISTS(SELECT 1 FROM island_turns t WHERE t.encounter_id=c.id)
    UNION ALL SELECT u.created_at,v.metric,v.n FROM inference_usage u
    CROSS JOIN LATERAL (VALUES ('model_requests',1::bigint),('model_successes',u.ok::int),
      ('input_tokens',u.input_tokens),('output_tokens',u.output_tokens),
      ('model_cost_micros',CASE WHEN u.ok OR u.input_tokens+u.output_tokens>0 THEN u.cost_micros ELSE 0 END),
      ('island_requests',(u.purpose='island_turn')::int)) v(metric,n)
    WHERE u.profile_id=owner_id AND v.n>0
  )
  SELECT (at_time AT TIME ZONE 'UTC')::date,activity.metric,sum(n)::bigint FROM activity GROUP BY 1,2
  UNION ALL SELECT c.day,c.metric,c.amount FROM agent_counters c JOIN agents a ON a.id=c.agent_id WHERE a.profile_id=owner_id
$$;
