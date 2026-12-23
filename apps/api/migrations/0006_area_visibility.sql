-- Keep the member's sharing choice when a city is cleared and selected again.
ALTER TABLE profiles ADD COLUMN area_visibility visibility NOT NULL DEFAULT 'shareable';

-- Provide a switch for pre-existing labels even if their original memory
-- was deleted. Do not assume permission to share a real member's old label.
INSERT INTO memories (profile_id, category, key, body, visibility, source)
SELECT id, 'identity', 'identity.area', 'Lives around ' || area_label,
       CASE WHEN synthetic THEN 'shareable'::visibility ELSE 'private'::visibility END, 'onboarding'
FROM profiles WHERE area_label <> '' AND deleted_at IS NULL
ON CONFLICT (profile_id, key) DO NOTHING;

UPDATE profiles AS p
SET area_visibility = m.visibility
FROM memories AS m
WHERE m.profile_id = p.id AND m.key = 'identity.area';
