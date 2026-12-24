-- Add optional task description (plain text / markdown) and deadline_date (YYYY-MM-DD, separate from due_date).
ALTER TABLE tasks ADD COLUMN description TEXT NOT NULL DEFAULT '';
ALTER TABLE tasks ADD COLUMN deadline_date TEXT;
