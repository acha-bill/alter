-- Unread chat messages can reach a member who is away.
ALTER TABLE notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check CHECK (kind IN ('message','discovery','introduction',
  'investigation','clarification','group','activity','follow_up','intention','summary','billing','safety'));
