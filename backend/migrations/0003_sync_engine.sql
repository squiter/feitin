-- 0003_sync_engine.sql
-- Monotonic server sync cursor, entity sync_seq columns, and idempotent mutation log.

CREATE TABLE sync_meta (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    current_seq INTEGER NOT NULL DEFAULT 0
);

INSERT INTO sync_meta (id, current_seq) VALUES (1, 0);

ALTER TABLE projects ADD COLUMN sync_seq INTEGER NOT NULL DEFAULT 0;
ALTER TABLE sections ADD COLUMN sync_seq INTEGER NOT NULL DEFAULT 0;
ALTER TABLE tasks ADD COLUMN sync_seq INTEGER NOT NULL DEFAULT 0;

CREATE INDEX idx_projects_sync_seq ON projects(sync_seq);
CREATE INDEX idx_sections_sync_seq ON sections(sync_seq);
CREATE INDEX idx_tasks_sync_seq ON tasks(sync_seq);

CREATE TABLE applied_mutations (
    mutation_id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    entity_type TEXT NOT NULL,
    entity_id TEXT NOT NULL,
    sync_seq INTEGER NOT NULL,
    applied_at TEXT NOT NULL
);

CREATE INDEX idx_applied_mutations_user ON applied_mutations(user_id, applied_at);
