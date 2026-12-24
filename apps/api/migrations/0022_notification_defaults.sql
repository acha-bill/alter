-- Keep all existing choices, including one-click unsubscribes and daily digests.
-- A first preference row may be created by an alert or a quiet-hours change.
ALTER TABLE notification_preferences
    ALTER COLUMN email_enabled SET DEFAULT true,
    ALTER COLUMN email_mode SET DEFAULT 'immediate';
