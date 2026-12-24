-- An administrator is still a normal member on member-facing routes.
CREATE TABLE admin_grants (
    profile_id uuid PRIMARY KEY REFERENCES profiles(id) ON DELETE CASCADE,
    identity_hash bytea NOT NULL,
    granted_at timestamptz NOT NULL DEFAULT now(),
    revoked_at timestamptz
);
CREATE TABLE admin_bootstrap (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    initialized_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE admin_audit (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    actor_id uuid REFERENCES profiles(id) ON DELETE SET NULL,
    action text NOT NULL, target text NOT NULL,
    details jsonb NOT NULL DEFAULT '{}', created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX admin_audit_actor_idx ON admin_audit(actor_id);
CREATE TABLE admin_announcement_previews (
    token uuid PRIMARY KEY, actor_id uuid NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    fingerprint text NOT NULL, expires_at timestamptz NOT NULL
);
CREATE TABLE admin_world (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    config jsonb NOT NULL, revision bigint NOT NULL DEFAULT 1
);
INSERT INTO admin_world(config) VALUES
('{"enabled":true,"maximum":10,"automatic":true,"activity":"normal","idle_min":30,"idle_max":180,"move_min":120,"move_max":300,"schedule":true}');
CREATE TABLE admin_residents (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(), config jsonb NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);
-- Scenery has no account, agent, membership, conversation or social history.
INSERT INTO admin_residents(config)
SELECT jsonb_build_object('name',n,'avatar_id',a,'accent','default','accessory','none','active',true,
    'districts',array[d,e,f],'pace',p,'idle',0,'move',0,
    'schedule',jsonb_build_object('morning',d,'afternoon',e,'evening',f,'night','residential'))
FROM (VALUES
 ('Olive','moss','cafe','bakery','park','relaxed'),
 ('Atlas','reed','park','trail','plaza','brisk'),
 ('Felix','ember','plaza','district','restaurant','normal'),
 ('Luna','cairn','museum','studio','theatre','relaxed'),
 ('Sage','sprig','library','bookshop','cafe','relaxed'),
 ('Rio','quill','gym','park','beach','brisk'),
 ('Nova','coil','district','workshop','plaza','normal'),
 ('Maple','fold','greenhouse','market','community','relaxed'),
 ('Theo','skein','beach','boardwalk','harbour','normal'),
 ('Cleo','umber','pier','lighthouse','cafe','relaxed')
) AS seeds(n,a,d,e,f,p);
