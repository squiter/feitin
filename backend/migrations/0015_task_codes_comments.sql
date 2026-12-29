-- 0015_task_codes_comments.sql
-- Short task codes (e.g. FED-01) and task comments.
-- Existing projects and tasks get their codes at startup, since prefixes come from accented list names.

ALTER TABLE projects ADD COLUMN code_prefix TEXT;
ALTER TABLE projects ADD COLUMN last_task_number INTEGER NOT NULL DEFAULT 0;
ALTER TABLE tasks ADD COLUMN code TEXT;

-- Deleted projects keep their prefix, so an old code never points to a different task.
CREATE UNIQUE INDEX idx_projects_owner_code_prefix ON projects(owner_user_id, code_prefix);
CREATE INDEX idx_tasks_code ON tasks(code) WHERE deleted_at IS NULL;

CREATE TABLE task_comments (
    id TEXT PRIMARY KEY,
    task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    author_user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    author_name TEXT NOT NULL,
    body TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    deleted_at TEXT,
    sync_seq INTEGER NOT NULL
);

CREATE INDEX idx_task_comments_task ON task_comments(task_id, created_at) WHERE deleted_at IS NULL;
CREATE INDEX idx_task_comments_sync_seq ON task_comments(sync_seq);
