-- 0005_concurrency_hardening.sql
-- Scope applied_mutations idempotency by (user_id, mutation_id) and track shared->personal project revocations.

CREATE TABLE applied_mutations_v2 (
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    mutation_id TEXT NOT NULL,
    entity_type TEXT NOT NULL,
    entity_id TEXT NOT NULL,
    sync_seq INTEGER NOT NULL,
    applied_at TEXT NOT NULL,
    PRIMARY KEY (user_id, mutation_id)
);

INSERT INTO applied_mutations_v2 (user_id, mutation_id, entity_type, entity_id, sync_seq, applied_at)
SELECT user_id, mutation_id, entity_type, entity_id, sync_seq, applied_at FROM applied_mutations;

DROP TABLE applied_mutations;
ALTER TABLE applied_mutations_v2 RENAME TO applied_mutations;

CREATE INDEX idx_applied_mutations_user ON applied_mutations(user_id, applied_at);

CREATE TABLE project_revocations (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    sync_seq INTEGER NOT NULL,
    revoked_at TEXT NOT NULL
);

CREATE INDEX idx_project_revocations_seq ON project_revocations(sync_seq);
