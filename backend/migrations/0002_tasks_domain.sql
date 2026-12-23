-- 0002_tasks_domain.sql
-- Core task management domain: projects (personal/shared + inbox), sections, and tasks with recurrence.

CREATE TABLE projects (
    id TEXT PRIMARY KEY,
    owner_user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    visibility TEXT NOT NULL CHECK (visibility IN ('personal', 'shared')),
    is_inbox INTEGER NOT NULL DEFAULT 0 CHECK (is_inbox IN (0, 1)),
    color TEXT NOT NULL DEFAULT '',
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    deleted_at TEXT
);

CREATE UNIQUE INDEX idx_projects_one_inbox_per_user
    ON projects(owner_user_id)
    WHERE is_inbox = 1 AND deleted_at IS NULL;

CREATE INDEX idx_projects_owner_visibility
    ON projects(owner_user_id, visibility)
    WHERE deleted_at IS NULL;

CREATE TABLE sections (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    deleted_at TEXT
);

CREATE INDEX idx_sections_project
    ON sections(project_id, sort_order)
    WHERE deleted_at IS NULL;

CREATE TABLE tasks (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    section_id TEXT REFERENCES sections(id) ON DELETE SET NULL,
    created_by_user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    due_date TEXT,
    due_time TEXT,
    recurrence_mode TEXT CHECK (recurrence_mode IS NULL OR recurrence_mode IN ('fixed', 'after_completion')),
    recurrence_unit TEXT CHECK (recurrence_unit IS NULL OR recurrence_unit IN ('day', 'week', 'month', 'year')),
    recurrence_interval INTEGER CHECK (recurrence_interval IS NULL OR recurrence_interval >= 1),
    recurrence_day_of_month INTEGER CHECK (recurrence_day_of_month IS NULL OR (recurrence_day_of_month >= 1 AND recurrence_day_of_month <= 31)),
    recurrence_weekdays TEXT,
    completed_at TEXT,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    deleted_at TEXT
);

CREATE INDEX idx_tasks_project_section
    ON tasks(project_id, section_id, sort_order)
    WHERE deleted_at IS NULL;

CREATE INDEX idx_tasks_due_date
    ON tasks(due_date)
    WHERE deleted_at IS NULL AND completed_at IS NULL;
