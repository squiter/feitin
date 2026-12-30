-- 0016_project_evictions.sql
-- Tells collaborators to drop a list that was erased together with its owner's account.
-- project_id has no foreign key because the project no longer exists.

CREATE TABLE project_evictions (
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    project_id TEXT NOT NULL,
    sync_seq INTEGER NOT NULL,
    PRIMARY KEY (user_id, project_id)
);
