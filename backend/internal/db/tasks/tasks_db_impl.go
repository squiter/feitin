package tasksdb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	domainerrors "github.com/squiter/feitin/backend/internal/errors"
)

// SQLiteStore implements Store backed by a single SQLite database handle.
type SQLiteStore struct {
	db *sql.DB
}

// NewSQLiteStore constructs a tasks Store using db.
func NewSQLiteStore(db *sql.DB) *SQLiteStore {
	return &SQLiteStore{db: db}
}

func (s *SQLiteStore) MaybeGetInboxProject(ctx context.Context, ownerUserID string) (*ProjectRow, error) {
	row, err := scanProject(s.db.QueryRowContext(
		ctx,
		`SELECT id, owner_user_id, name, visibility, is_inbox, color, sort_order, created_at, updated_at, deleted_at
		 FROM projects
		 WHERE owner_user_id = ? AND is_inbox = 1 AND deleted_at IS NULL`,
		ownerUserID,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get inbox project: %w", err)
	}
	return &row, nil
}

func nextSyncSeqTx(ctx context.Context, tx *sql.Tx) (int64, error) {
	if _, err := tx.ExecContext(ctx, `UPDATE sync_meta SET current_seq = current_seq + 1 WHERE id = 1`); err != nil {
		return 0, fmt.Errorf("increment sync_seq: %w", err)
	}
	var seq int64
	if err := tx.QueryRowContext(ctx, `SELECT current_seq FROM sync_meta WHERE id = 1`).Scan(&seq); err != nil {
		return 0, fmt.Errorf("read sync_seq: %w", err)
	}
	return seq, nil
}

func (s *SQLiteStore) CreateProject(ctx context.Context, row ProjectRow) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin create project tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	seq, err := nextSyncSeqTx(ctx, tx)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(
		ctx,
		`INSERT INTO projects (id, owner_user_id, name, visibility, is_inbox, color, sort_order, created_at, updated_at, deleted_at, sync_seq)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		row.ID,
		row.OwnerUserID,
		row.Name,
		row.Visibility,
		row.IsInbox,
		row.Color,
		row.SortOrder,
		row.CreatedAt,
		row.UpdatedAt,
		nullableString(row.MaybeDeletedAt),
		seq,
	)
	if err != nil {
		if isUniqueConstraintError(err) {
			return domainerrors.Wrap(domainerrors.ErrConflict, "project already exists")
		}
		return fmt.Errorf("insert project: %w", err)
	}
	return tx.Commit()
}

func (s *SQLiteStore) GetProjectByID(ctx context.Context, projectID string) (ProjectRow, error) {
	row, err := scanProject(s.db.QueryRowContext(
		ctx,
		`SELECT id, owner_user_id, name, visibility, is_inbox, color, sort_order, created_at, updated_at, deleted_at
		 FROM projects
		 WHERE id = ? AND deleted_at IS NULL`,
		projectID,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return ProjectRow{}, domainerrors.Wrap(domainerrors.ErrNotFound, "project not found")
	}
	if err != nil {
		return ProjectRow{}, fmt.Errorf("get project by id: %w", err)
	}
	return row, nil
}

func (s *SQLiteStore) ListVisibleProjects(ctx context.Context, userID string, includeShared bool) ([]ProjectRow, error) {
	visClause := "owner_user_id = ?"
	if includeShared {
		visClause = "(visibility = 'shared' OR owner_user_id = ?)"
	}
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, owner_user_id, name, visibility, is_inbox, color, sort_order, created_at, updated_at, deleted_at
		 FROM projects
		 WHERE deleted_at IS NULL AND `+visClause+`
		 ORDER BY is_inbox DESC, sort_order ASC, created_at ASC`,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("list visible projects: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []ProjectRow
	for rows.Next() {
		row, err := scanProject(rows)
		if err != nil {
			return nil, fmt.Errorf("scan project: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate projects: %w", err)
	}
	return out, nil
}

func (s *SQLiteStore) UpdateProject(ctx context.Context, row ProjectRow) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin update project tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var prevVisibility string
	err = tx.QueryRowContext(
		ctx,
		`SELECT visibility FROM projects WHERE id = ? AND deleted_at IS NULL`,
		row.ID,
	).Scan(&prevVisibility)
	if errors.Is(err, sql.ErrNoRows) {
		return domainerrors.Wrap(domainerrors.ErrNotFound, "project not found")
	}
	if err != nil {
		return fmt.Errorf("read previous project visibility: %w", err)
	}

	seq, err := nextSyncSeqTx(ctx, tx)
	if err != nil {
		return err
	}

	res, err := tx.ExecContext(
		ctx,
		`UPDATE projects
		 SET name = ?, visibility = ?, color = ?, sort_order = ?, updated_at = ?, sync_seq = ?
		 WHERE id = ? AND deleted_at IS NULL`,
		row.Name,
		row.Visibility,
		row.Color,
		row.SortOrder,
		row.UpdatedAt,
		seq,
		row.ID,
	)
	if err != nil {
		return fmt.Errorf("update project: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("update project rows affected: %w", err)
	}
	if affected == 0 {
		return domainerrors.Wrap(domainerrors.ErrNotFound, "project not found")
	}

	// Record a revocation when a shared project becomes personal so other users evict it on their next sync pull.
	if prevVisibility == "shared" && row.Visibility == "personal" {
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO project_revocations (project_id, sync_seq, revoked_at) VALUES (?, ?, ?)`,
			row.ID,
			seq,
			row.UpdatedAt,
		); err != nil {
			return fmt.Errorf("insert project revocation: %w", err)
		}
	}

	return tx.Commit()
}

func (s *SQLiteStore) SoftDeleteProject(ctx context.Context, projectID string, deletedAtRFC3339 string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin soft delete project tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	seq, err := nextSyncSeqTx(ctx, tx)
	if err != nil {
		return err
	}

	res, err := tx.ExecContext(
		ctx,
		`UPDATE projects SET deleted_at = ?, updated_at = ?, sync_seq = ? WHERE id = ? AND deleted_at IS NULL`,
		deletedAtRFC3339,
		deletedAtRFC3339,
		seq,
		projectID,
	)
	if err != nil {
		return fmt.Errorf("soft delete project: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("soft delete project rows affected: %w", err)
	}
	if affected == 0 {
		return domainerrors.Wrap(domainerrors.ErrNotFound, "project not found")
	}

	if _, err := tx.ExecContext(
		ctx,
		`UPDATE sections SET deleted_at = ?, updated_at = ?, sync_seq = ? WHERE project_id = ? AND deleted_at IS NULL`,
		deletedAtRFC3339,
		deletedAtRFC3339,
		seq,
		projectID,
	); err != nil {
		return fmt.Errorf("soft delete project sections: %w", err)
	}

	if _, err := tx.ExecContext(
		ctx,
		`UPDATE tasks SET deleted_at = ?, updated_at = ?, sync_seq = ? WHERE project_id = ? AND deleted_at IS NULL`,
		deletedAtRFC3339,
		deletedAtRFC3339,
		seq,
		projectID,
	); err != nil {
		return fmt.Errorf("soft delete project tasks: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit soft delete project tx: %w", err)
	}
	return nil
}

func (s *SQLiteStore) CreateSection(ctx context.Context, row SectionRow) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin create section tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	seq, err := nextSyncSeqTx(ctx, tx)
	if err != nil {
		return err
	}

	var activeProj int
	if err := tx.QueryRowContext(
		ctx,
		`SELECT COUNT(*) FROM projects WHERE id = ? AND deleted_at IS NULL`,
		row.ProjectID,
	).Scan(&activeProj); err != nil {
		return fmt.Errorf("check active project for section: %w", err)
	}
	if activeProj == 0 {
		return domainerrors.Wrap(domainerrors.ErrNotFound, "project not found")
	}

	_, err = tx.ExecContext(
		ctx,
		`INSERT INTO sections (id, project_id, name, sort_order, created_at, updated_at, deleted_at, sync_seq)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		row.ID,
		row.ProjectID,
		row.Name,
		row.SortOrder,
		row.CreatedAt,
		row.UpdatedAt,
		nullableString(row.MaybeDeletedAt),
		seq,
	)
	if err != nil {
		if isUniqueConstraintError(err) {
			return domainerrors.Wrap(domainerrors.ErrConflict, "section already exists")
		}
		return fmt.Errorf("insert section: %w", err)
	}
	return tx.Commit()
}

func (s *SQLiteStore) GetSectionByID(ctx context.Context, sectionID string) (SectionRow, error) {
	row, err := scanSection(s.db.QueryRowContext(
		ctx,
		`SELECT id, project_id, name, sort_order, created_at, updated_at, deleted_at
		 FROM sections
		 WHERE id = ? AND deleted_at IS NULL`,
		sectionID,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return SectionRow{}, domainerrors.Wrap(domainerrors.ErrNotFound, "section not found")
	}
	if err != nil {
		return SectionRow{}, fmt.Errorf("get section by id: %w", err)
	}
	return row, nil
}

func (s *SQLiteStore) ListSectionsByProject(ctx context.Context, projectID string) ([]SectionRow, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, project_id, name, sort_order, created_at, updated_at, deleted_at
		 FROM sections
		 WHERE project_id = ? AND deleted_at IS NULL
		 ORDER BY sort_order ASC, created_at ASC`,
		projectID,
	)
	if err != nil {
		return nil, fmt.Errorf("list sections: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []SectionRow
	for rows.Next() {
		row, err := scanSection(rows)
		if err != nil {
			return nil, fmt.Errorf("scan section: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate sections: %w", err)
	}
	return out, nil
}

func (s *SQLiteStore) UpdateSection(ctx context.Context, row SectionRow) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin update section tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	seq, err := nextSyncSeqTx(ctx, tx)
	if err != nil {
		return err
	}

	res, err := tx.ExecContext(
		ctx,
		`UPDATE sections SET name = ?, sort_order = ?, updated_at = ?, sync_seq = ? WHERE id = ? AND deleted_at IS NULL`,
		row.Name,
		row.SortOrder,
		row.UpdatedAt,
		seq,
		row.ID,
	)
	if err != nil {
		return fmt.Errorf("update section: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("update section rows affected: %w", err)
	}
	if affected == 0 {
		return domainerrors.Wrap(domainerrors.ErrNotFound, "section not found")
	}
	return tx.Commit()
}

func (s *SQLiteStore) SoftDeleteSection(ctx context.Context, sectionID string, deletedAtRFC3339 string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin soft delete section tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	seq, err := nextSyncSeqTx(ctx, tx)
	if err != nil {
		return err
	}

	res, err := tx.ExecContext(
		ctx,
		`UPDATE sections SET deleted_at = ?, updated_at = ?, sync_seq = ? WHERE id = ? AND deleted_at IS NULL`,
		deletedAtRFC3339,
		deletedAtRFC3339,
		seq,
		sectionID,
	)
	if err != nil {
		return fmt.Errorf("soft delete section: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("soft delete section rows affected: %w", err)
	}
	if affected == 0 {
		return domainerrors.Wrap(domainerrors.ErrNotFound, "section not found")
	}

	// Keep tasks in the project when their section is removed.
	if _, err := tx.ExecContext(
		ctx,
		`UPDATE tasks SET section_id = NULL, updated_at = ?, sync_seq = ? WHERE section_id = ? AND deleted_at IS NULL`,
		deletedAtRFC3339,
		seq,
		sectionID,
	); err != nil {
		return fmt.Errorf("detach tasks from deleted section: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit soft delete section tx: %w", err)
	}
	return nil
}

func (s *SQLiteStore) CreateTask(ctx context.Context, row TaskRow) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin create task tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Verify target project (and optional section) are still active inside the same write transaction
	// to prevent orphaned active tasks racing with project/section soft-deletes.
	var activeProj int
	if err := tx.QueryRowContext(
		ctx,
		`SELECT COUNT(*) FROM projects WHERE id = ? AND deleted_at IS NULL`,
		row.ProjectID,
	).Scan(&activeProj); err != nil {
		return fmt.Errorf("check active project for task: %w", err)
	}
	if activeProj == 0 {
		return domainerrors.Wrap(domainerrors.ErrNotFound, "project not found")
	}

	if row.MaybeSectionID != nil {
		var activeSec int
		if err := tx.QueryRowContext(
			ctx,
			`SELECT COUNT(*) FROM sections WHERE id = ? AND project_id = ? AND deleted_at IS NULL`,
			*row.MaybeSectionID,
			row.ProjectID,
		).Scan(&activeSec); err != nil {
			return fmt.Errorf("check active section for task: %w", err)
		}
		if activeSec == 0 {
			return domainerrors.Wrap(domainerrors.ErrNotFound, "section not found")
		}
	}

	seq, err := nextSyncSeqTx(ctx, tx)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(
		ctx,
		`INSERT INTO tasks (
			id, project_id, section_id, created_by_user_id, title, description, priority, labels,
			due_date, due_time, deadline_date,
			recurrence_mode, recurrence_unit, recurrence_interval, recurrence_day_of_month, recurrence_weekdays,
			completed_at, sort_order, created_at, updated_at, deleted_at, sync_seq
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		row.ID,
		row.ProjectID,
		nullableString(row.MaybeSectionID),
		row.CreatedByUserID,
		row.Title,
		row.Description,
		row.Priority,
		row.LabelsJSON,
		nullableString(row.MaybeDueDate),
		nullableString(row.MaybeDueTime),
		nullableString(row.MaybeDeadline),
		nullableString(row.MaybeRecurrenceMode),
		nullableString(row.MaybeRecurrenceUnit),
		nullableInt(row.MaybeRecurrenceInterval),
		nullableInt(row.MaybeRecurrenceDay),
		nullableString(row.MaybeRecurrenceWeekdays),
		nullableString(row.MaybeCompletedAt),
		row.SortOrder,
		row.CreatedAt,
		row.UpdatedAt,
		nullableString(row.MaybeDeletedAt),
		seq,
	)
	if err != nil {
		if isUniqueConstraintError(err) {
			return domainerrors.Wrap(domainerrors.ErrConflict, "task already exists")
		}
		return fmt.Errorf("insert task: %w", err)
	}
	return tx.Commit()
}

func (s *SQLiteStore) GetTaskByID(ctx context.Context, taskID string) (TaskRow, error) {
	row, err := scanTask(s.db.QueryRowContext(
		ctx,
		`SELECT id, project_id, section_id, created_by_user_id, title, description, priority, labels,
		        due_date, due_time, deadline_date,
		        recurrence_mode, recurrence_unit, recurrence_interval, recurrence_day_of_month, recurrence_weekdays,
		        completed_at, sort_order, created_at, updated_at, deleted_at
		 FROM tasks
		 WHERE id = ? AND deleted_at IS NULL`,
		taskID,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return TaskRow{}, domainerrors.Wrap(domainerrors.ErrNotFound, "task not found")
	}
	if err != nil {
		return TaskRow{}, fmt.Errorf("get task by id: %w", err)
	}
	return row, nil
}

func (s *SQLiteStore) ListVisibleTasks(
	ctx context.Context,
	userID string,
	includeShared bool,
	maybeProjectID *string,
	maybeMaxDueDate *string,
	onlyWithDueDate bool,
	includeCompleted bool,
) ([]TaskRow, error) {
	var where []string
	var args []any

	visClause := "p.owner_user_id = ?"
	if includeShared {
		visClause = "(p.visibility = 'shared' OR p.owner_user_id = ?)"
	}
	where = append(where, "t.deleted_at IS NULL", "p.deleted_at IS NULL", visClause)
	args = append(args, userID)

	if maybeProjectID != nil {
		where = append(where, "t.project_id = ?")
		args = append(args, *maybeProjectID)
	}
	if !includeCompleted {
		where = append(where, "t.completed_at IS NULL")
	}
	if onlyWithDueDate {
		where = append(where, "t.due_date IS NOT NULL")
	}
	if maybeMaxDueDate != nil {
		where = append(where, "t.due_date IS NOT NULL AND t.due_date <= ?")
		args = append(args, *maybeMaxDueDate)
	}

	orderBy := `ORDER BY (t.due_date IS NULL) ASC, t.due_date ASC, t.sort_order ASC, (t.due_time IS NULL) ASC, t.due_time ASC, t.created_at ASC`
	if maybeProjectID != nil && maybeMaxDueDate == nil && !onlyWithDueDate {
		orderBy = `ORDER BY t.sort_order ASC, t.created_at ASC`
	}

	query := `
		SELECT t.id, t.project_id, t.section_id, t.created_by_user_id, t.title, t.description, t.priority, t.labels,
		       t.due_date, t.due_time, t.deadline_date,
		       t.recurrence_mode, t.recurrence_unit, t.recurrence_interval, t.recurrence_day_of_month, t.recurrence_weekdays,
		       t.completed_at, t.sort_order, t.created_at, t.updated_at, t.deleted_at
		FROM tasks t
		INNER JOIN projects p ON p.id = t.project_id
		WHERE ` + strings.Join(where, " AND ") + `
		` + orderBy

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list visible tasks: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []TaskRow
	for rows.Next() {
		row, err := scanTask(rows)
		if err != nil {
			return nil, fmt.Errorf("scan task: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tasks: %w", err)
	}
	return out, nil
}

func (s *SQLiteStore) UpdateTask(ctx context.Context, row TaskRow) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin update task tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	seq, err := nextSyncSeqTx(ctx, tx)
	if err != nil {
		return err
	}

	res, err := tx.ExecContext(
		ctx,
		`UPDATE tasks
		 SET project_id = ?, section_id = ?, title = ?, description = ?, priority = ?, labels = ?,
		     due_date = ?, due_time = ?, deadline_date = ?,
		     recurrence_mode = ?, recurrence_unit = ?, recurrence_interval = ?, recurrence_day_of_month = ?, recurrence_weekdays = ?,
		     completed_at = ?, sort_order = ?, updated_at = ?, sync_seq = ?
		 WHERE id = ? AND deleted_at IS NULL`,
		row.ProjectID,
		nullableString(row.MaybeSectionID),
		row.Title,
		row.Description,
		row.Priority,
		row.LabelsJSON,
		nullableString(row.MaybeDueDate),
		nullableString(row.MaybeDueTime),
		nullableString(row.MaybeDeadline),
		nullableString(row.MaybeRecurrenceMode),
		nullableString(row.MaybeRecurrenceUnit),
		nullableInt(row.MaybeRecurrenceInterval),
		nullableInt(row.MaybeRecurrenceDay),
		nullableString(row.MaybeRecurrenceWeekdays),
		nullableString(row.MaybeCompletedAt),
		row.SortOrder,
		row.UpdatedAt,
		seq,
		row.ID,
	)
	if err != nil {
		return fmt.Errorf("update task: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("update task rows affected: %w", err)
	}
	if affected == 0 {
		return domainerrors.Wrap(domainerrors.ErrNotFound, "task not found")
	}
	return tx.Commit()
}

func (s *SQLiteStore) SoftDeleteTask(ctx context.Context, taskID string, deletedAtRFC3339 string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin soft delete task tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	seq, err := nextSyncSeqTx(ctx, tx)
	if err != nil {
		return err
	}

	res, err := tx.ExecContext(
		ctx,
		`UPDATE tasks SET deleted_at = ?, updated_at = ?, sync_seq = ? WHERE id = ? AND deleted_at IS NULL`,
		deletedAtRFC3339,
		deletedAtRFC3339,
		seq,
		taskID,
	)
	if err != nil {
		return fmt.Errorf("soft delete task: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("soft delete task rows affected: %w", err)
	}
	if affected == 0 {
		return domainerrors.Wrap(domainerrors.ErrNotFound, "task not found")
	}
	return tx.Commit()
}

func (s *SQLiteStore) ClearUserAccountData(
	ctx context.Context,
	ownerUserID string,
	deletedAtRFC3339 string,
) (int, int, int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("begin clear user account data tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	seq, err := nextSyncSeqTx(ctx, tx)
	if err != nil {
		return 0, 0, 0, err
	}

	resTasks, err := tx.ExecContext(
		ctx,
		`UPDATE tasks
		 SET deleted_at = ?, updated_at = ?, sync_seq = ?
		 WHERE deleted_at IS NULL
		   AND project_id IN (SELECT id FROM projects WHERE owner_user_id = ?)`,
		deletedAtRFC3339,
		deletedAtRFC3339,
		seq,
		ownerUserID,
	)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("clear user tasks: %w", err)
	}
	delTasks, _ := resTasks.RowsAffected()

	resSecs, err := tx.ExecContext(
		ctx,
		`UPDATE sections
		 SET deleted_at = ?, updated_at = ?, sync_seq = ?
		 WHERE deleted_at IS NULL
		   AND project_id IN (SELECT id FROM projects WHERE owner_user_id = ?)`,
		deletedAtRFC3339,
		deletedAtRFC3339,
		seq,
		ownerUserID,
	)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("clear user sections: %w", err)
	}
	delSecs, _ := resSecs.RowsAffected()

	resProjs, err := tx.ExecContext(
		ctx,
		`UPDATE projects
		 SET deleted_at = ?, updated_at = ?, sync_seq = ?
		 WHERE owner_user_id = ? AND is_inbox = 0 AND deleted_at IS NULL`,
		deletedAtRFC3339,
		deletedAtRFC3339,
		seq,
		ownerUserID,
	)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("clear user projects: %w", err)
	}
	delProjs, _ := resProjs.RowsAffected()

	if _, err := tx.ExecContext(
		ctx,
		`UPDATE reminders SET deleted_at = ?, updated_at = ? WHERE user_id = ? AND deleted_at IS NULL`,
		deletedAtRFC3339,
		deletedAtRFC3339,
		ownerUserID,
	); err != nil {
		return 0, 0, 0, fmt.Errorf("clear user reminders: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return 0, 0, 0, fmt.Errorf("commit clear user account data tx: %w", err)
	}
	return int(delProjs), int(delSecs), int(delTasks), nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanProject(sc rowScanner) (ProjectRow, error) {
	var (
		row       ProjectRow
		deletedAt sql.NullString
	)
	if err := sc.Scan(
		&row.ID,
		&row.OwnerUserID,
		&row.Name,
		&row.Visibility,
		&row.IsInbox,
		&row.Color,
		&row.SortOrder,
		&row.CreatedAt,
		&row.UpdatedAt,
		&deletedAt,
	); err != nil {
		return ProjectRow{}, err
	}
	if deletedAt.Valid {
		v := deletedAt.String
		row.MaybeDeletedAt = &v
	}
	return row, nil
}

func scanSection(sc rowScanner) (SectionRow, error) {
	var (
		row       SectionRow
		deletedAt sql.NullString
	)
	if err := sc.Scan(
		&row.ID,
		&row.ProjectID,
		&row.Name,
		&row.SortOrder,
		&row.CreatedAt,
		&row.UpdatedAt,
		&deletedAt,
	); err != nil {
		return SectionRow{}, err
	}
	if deletedAt.Valid {
		v := deletedAt.String
		row.MaybeDeletedAt = &v
	}
	return row, nil
}

func scanTask(sc rowScanner) (TaskRow, error) {
	var (
		row          TaskRow
		sectionID    sql.NullString
		dueDate       sql.NullString
		dueTime       sql.NullString
		deadlineDate  sql.NullString
		recMode      sql.NullString
		recUnit      sql.NullString
		recInterval  sql.NullInt64
		recDay       sql.NullInt64
		recWeekdays  sql.NullString
		completedAt  sql.NullString
		deletedAt    sql.NullString
	)
	if err := sc.Scan(
		&row.ID,
		&row.ProjectID,
		&sectionID,
		&row.CreatedByUserID,
		&row.Title,
		&row.Description,
		&row.Priority,
		&row.LabelsJSON,
		&dueDate,
		&dueTime,
		&deadlineDate,
		&recMode,
		&recUnit,
		&recInterval,
		&recDay,
		&recWeekdays,
		&completedAt,
		&row.SortOrder,
		&row.CreatedAt,
		&row.UpdatedAt,
		&deletedAt,
	); err != nil {
		return TaskRow{}, err
	}
	row.MaybeSectionID = nullStringToPtr(sectionID)
	row.MaybeDueDate = nullStringToPtr(dueDate)
	row.MaybeDueTime = nullStringToPtr(dueTime)
	row.MaybeDeadline = nullStringToPtr(deadlineDate)
	row.MaybeRecurrenceMode = nullStringToPtr(recMode)
	row.MaybeRecurrenceUnit = nullStringToPtr(recUnit)
	row.MaybeRecurrenceInterval = nullIntToPtr(recInterval)
	row.MaybeRecurrenceDay = nullIntToPtr(recDay)
	row.MaybeRecurrenceWeekdays = nullStringToPtr(recWeekdays)
	row.MaybeCompletedAt = nullStringToPtr(completedAt)
	row.MaybeDeletedAt = nullStringToPtr(deletedAt)
	return row, nil
}

func nullableString(maybe *string) sql.NullString {
	if maybe == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *maybe, Valid: true}
}

func nullableInt(maybe *int) sql.NullInt64 {
	if maybe == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(*maybe), Valid: true}
}

func nullStringToPtr(v sql.NullString) *string {
	if !v.Valid {
		return nil
	}
	s := v.String
	return &s
}

func nullIntToPtr(v sql.NullInt64) *int {
	if !v.Valid {
		return nil
	}
	n := int(v.Int64)
	return &n
}

func isUniqueConstraintError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "UNIQUE constraint failed") || strings.Contains(msg, "constraint failed: UNIQUE")
}
