ALTER TABLE users ADD COLUMN invite_quota INTEGER NOT NULL DEFAULT 3;

ALTER TABLE invites ADD COLUMN project_id TEXT REFERENCES projects(id) ON DELETE SET NULL;

CREATE TABLE project_members (
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role TEXT NOT NULL DEFAULT 'editor' CHECK (role IN ('editor')),
    created_at TEXT NOT NULL,
    PRIMARY KEY (project_id, user_id)
);

CREATE INDEX idx_project_members_user ON project_members(user_id);

CREATE TABLE project_share_invites (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    invited_by_user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    invitee_email TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'accepted', 'declined', 'revoked')),
    created_at TEXT NOT NULL,
    responded_at TEXT
);

CREATE UNIQUE INDEX idx_project_share_invites_pending ON project_share_invites(project_id, lower(invitee_email)) WHERE status = 'pending';
CREATE INDEX idx_project_share_invites_email ON project_share_invites(lower(invitee_email)) WHERE status = 'pending';

INSERT OR IGNORE INTO project_members (project_id, user_id, role, created_at)
SELECT p.id, u.id, 'editor', p.created_at
FROM projects p
JOIN users u ON u.id != p.owner_user_id AND u.scope = 'household'
WHERE p.visibility = 'shared' AND p.deleted_at IS NULL;
