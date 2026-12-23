-- Add task priority (1=P1 highest .. 4=P4 default) and JSON-encoded @labels array.
ALTER TABLE tasks ADD COLUMN priority INTEGER NOT NULL DEFAULT 4;
ALTER TABLE tasks ADD COLUMN labels TEXT NOT NULL DEFAULT '[]';
