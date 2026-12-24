-- Distinguish automatic due-time reminders (replaced/cleared on reschedule) from manual reminders,
-- and add per-user opt-in daily digest notification preferences.
ALTER TABLE reminders ADD COLUMN is_auto INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN daily_digest_enabled INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN daily_digest_time TEXT NOT NULL DEFAULT '08:00';
ALTER TABLE users ADD COLUMN last_daily_digest_date TEXT;
