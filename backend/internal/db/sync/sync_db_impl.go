package syncdb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	tasksdb "github.com/squiter/feitin/backend/internal/db/tasks"
)

// SQLiteStore implements Store backed by SQLite.
type SQLiteStore struct {
	db *sql.DB
}

// NewSQLiteStore constructs a sync Store using db.
func NewSQLiteStore(db *sql.DB) *SQLiteStore {
	return &SQLiteStore{db: db}
}

func (s *SQLiteStore) GetCurrentSeq(ctx context.Context) (int64, error) {
	var seq int64
	if err := s.db.QueryRowContext(ctx, `SELECT current_seq FROM sync_meta WHERE id = 1`).Scan(&seq); err != nil {
		return 0, fmt.Errorf("get current sync_seq: %w", err)
	}
	return seq, nil
}

func (s *SQLiteStore) MaybeGetAppliedMutation(ctx context.Context, userID string, mutationID string) (*AppliedMutationRow, error) {
	var row AppliedMutationRow
	err := s.db.QueryRowContext(
		ctx,
		`SELECT mutation_id, user_id, entity_type, entity_id, sync_seq, applied_at
		 FROM applied_mutations WHERE user_id = ? AND mutation_id = ?`,
		userID,
		mutationID,
	).Scan(
		&row.MutationID,
		&row.UserID,
		&row.EntityType,
		&row.EntityID,
		&row.SyncSeq,
		&row.AppliedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get applied mutation: %w", err)
	}
	return &row, nil
}

func (s *SQLiteStore) RecordAppliedMutation(ctx context.Context, row AppliedMutationRow) error {
	_, err := s.db.ExecContext(
		ctx,
		`INSERT OR IGNORE INTO applied_mutations (mutation_id, user_id, entity_type, entity_id, sync_seq, applied_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		row.MutationID,
		row.UserID,
		row.EntityType,
		row.EntityID,
		row.SyncSeq,
		row.AppliedAt,
	)
	if err != nil {
		return fmt.Errorf("record applied mutation: %w", err)
	}
	return nil
}

func (s *SQLiteStore) PullVisibleChanges(ctx context.Context, userID string, includeShared bool, sinceSeq int64) (PullDelta, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return PullDelta{}, fmt.Errorf("begin pull tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var cursor int64
	if err := tx.QueryRowContext(ctx, `SELECT current_seq FROM sync_meta WHERE id = 1`).Scan(&cursor); err != nil {
		return PullDelta{}, fmt.Errorf("read current_seq: %w", err)
	}

	projects, err := queryDeltaProjects(ctx, tx, userID, includeShared, sinceSeq)
	if err != nil {
		return PullDelta{}, err
	}
	sections, err := queryDeltaSections(ctx, tx, userID, includeShared, sinceSeq)
	if err != nil {
		return PullDelta{}, err
	}
	tasks, err := queryDeltaTasks(ctx, tx, userID, includeShared, sinceSeq)
	if err != nil {
		return PullDelta{}, err
	}
	comments, err := queryDeltaComments(ctx, tx, userID, sinceSeq)
	if err != nil {
		return PullDelta{}, err
	}
	var revokedIDs []string
	if includeShared {
		revokedIDs, err = queryRevokedProjectIDs(ctx, tx, userID, sinceSeq)
		if err != nil {
			return PullDelta{}, err
		}
	}

	evictedIDs, err := queryEvictedProjectIDs(ctx, tx, userID, sinceSeq)
	if err != nil {
		return PullDelta{}, err
	}
	revokedIDs = append(revokedIDs, evictedIDs...)

	return PullDelta{
		Cursor:            cursor,
		Projects:          projects,
		Sections:          sections,
		Tasks:             tasks,
		Comments:          comments,
		RevokedProjectIDs: revokedIDs,
	}, nil
}

func queryRevokedProjectIDs(ctx context.Context, tx *sql.Tx, userID string, sinceSeq int64) ([]string, error) {
	rows, err := tx.QueryContext(
		ctx,
		`SELECT DISTINCT r.project_id
		 FROM project_revocations r
		 INNER JOIN projects p ON p.id = r.project_id
		 WHERE r.sync_seq > ?
		   AND p.owner_user_id != ?
		   AND (
			   p.visibility != 'shared'
			   OR NOT EXISTS (
				   SELECT 1 FROM project_members pm
				   WHERE pm.project_id = r.project_id AND pm.user_id = ?
			   )
		   )
		 ORDER BY r.project_id ASC`,
		sinceSeq,
		userID,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("pull revoked project ids: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan revoked project id: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func queryEvictedProjectIDs(ctx context.Context, tx *sql.Tx, userID string, sinceSeq int64) ([]string, error) {
	rows, err := tx.QueryContext(
		ctx,
		`SELECT e.project_id
		 FROM project_evictions e
		 WHERE e.user_id = ? AND e.sync_seq > ?
		   AND NOT EXISTS (
			   SELECT 1 FROM projects p
			   WHERE p.id = e.project_id AND (
				   p.owner_user_id = e.user_id
				   OR EXISTS (SELECT 1 FROM project_members pm WHERE pm.project_id = p.id AND pm.user_id = e.user_id)
			   )
		   )
		 ORDER BY e.project_id ASC`,
		userID,
		sinceSeq,
	)
	if err != nil {
		return nil, fmt.Errorf("pull evicted project ids: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan evicted project id: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func queryDeltaProjects(ctx context.Context, tx *sql.Tx, userID string, _ bool, sinceSeq int64) ([]tasksdb.ProjectRow, error) {
	rows, err := tx.QueryContext(
		ctx,
		`SELECT id, owner_user_id, name, visibility, is_inbox, color, sort_order, created_at, updated_at, deleted_at
		 FROM projects
		 WHERE sync_seq > ? AND (
			 owner_user_id = ?
			 OR EXISTS (SELECT 1 FROM project_members pm WHERE pm.project_id = projects.id AND pm.user_id = ?)
		 )
		 ORDER BY sync_seq ASC`,
		sinceSeq,
		userID,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("pull delta projects: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []tasksdb.ProjectRow
	for rows.Next() {
		var (
			row       tasksdb.ProjectRow
			deletedAt sql.NullString
		)
		if err := rows.Scan(
			&row.ID, &row.OwnerUserID, &row.Name, &row.Visibility, &row.IsInbox,
			&row.Color, &row.SortOrder, &row.CreatedAt, &row.UpdatedAt, &deletedAt,
		); err != nil {
			return nil, fmt.Errorf("scan delta project: %w", err)
		}
		if deletedAt.Valid {
			v := deletedAt.String
			row.MaybeDeletedAt = &v
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func queryDeltaSections(ctx context.Context, tx *sql.Tx, userID string, _ bool, sinceSeq int64) ([]tasksdb.SectionRow, error) {
	rows, err := tx.QueryContext(
		ctx,
		`SELECT s.id, s.project_id, s.name, s.sort_order, s.created_at, s.updated_at, s.deleted_at
		 FROM sections s
		 INNER JOIN projects p ON p.id = s.project_id
		 WHERE s.sync_seq > ? AND (
			 p.owner_user_id = ?
			 OR EXISTS (SELECT 1 FROM project_members pm WHERE pm.project_id = p.id AND pm.user_id = ?)
		 )
		 ORDER BY s.sync_seq ASC`,
		sinceSeq,
		userID,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("pull delta sections: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []tasksdb.SectionRow
	for rows.Next() {
		var (
			row       tasksdb.SectionRow
			deletedAt sql.NullString
		)
		if err := rows.Scan(
			&row.ID, &row.ProjectID, &row.Name, &row.SortOrder,
			&row.CreatedAt, &row.UpdatedAt, &deletedAt,
		); err != nil {
			return nil, fmt.Errorf("scan delta section: %w", err)
		}
		if deletedAt.Valid {
			v := deletedAt.String
			row.MaybeDeletedAt = &v
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func queryDeltaTasks(ctx context.Context, tx *sql.Tx, userID string, _ bool, sinceSeq int64) ([]tasksdb.TaskRow, error) {
	rows, err := tx.QueryContext(
		ctx,
		`SELECT t.id, t.project_id, t.section_id, t.created_by_user_id, t.title, t.description, t.priority, t.labels,
		        t.due_date, t.due_time, t.deadline_date,
		        t.recurrence_mode, t.recurrence_unit, t.recurrence_interval, t.recurrence_day_of_month, t.recurrence_weekdays,
		        t.completed_at, t.sort_order, t.created_at, t.updated_at, t.deleted_at, COALESCE(t.code, '')
		 FROM tasks t
		 INNER JOIN projects p ON p.id = t.project_id
		 WHERE t.sync_seq > ? AND (
			 p.owner_user_id = ?
			 OR EXISTS (SELECT 1 FROM project_members pm WHERE pm.project_id = p.id AND pm.user_id = ?)
		 )
		 ORDER BY t.sync_seq ASC`,
		sinceSeq,
		userID,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("pull delta tasks: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []tasksdb.TaskRow
	for rows.Next() {
		var (
			row           tasksdb.TaskRow
			sectionID     sql.NullString
			dueDate       sql.NullString
			dueTime       sql.NullString
			deadlineDate  sql.NullString
			recMode     sql.NullString
			recUnit     sql.NullString
			recInterval sql.NullInt64
			recDay      sql.NullInt64
			recWeekdays sql.NullString
			completedAt sql.NullString
			deletedAt   sql.NullString
		)
		if err := rows.Scan(
			&row.ID, &row.ProjectID, &sectionID, &row.CreatedByUserID, &row.Title, &row.Description, &row.Priority, &row.LabelsJSON,
			&dueDate, &dueTime, &deadlineDate,
			&recMode, &recUnit, &recInterval, &recDay, &recWeekdays,
			&completedAt, &row.SortOrder, &row.CreatedAt, &row.UpdatedAt, &deletedAt, &row.Code,
		); err != nil {
			return nil, fmt.Errorf("scan delta task: %w", err)
		}
		row.MaybeSectionID = nullStr(sectionID)
		row.MaybeDueDate = nullStr(dueDate)
		row.MaybeDueTime = nullStr(dueTime)
		row.MaybeDeadline = nullStr(deadlineDate)
		row.MaybeRecurrenceMode = nullStr(recMode)
		row.MaybeRecurrenceUnit = nullStr(recUnit)
		row.MaybeRecurrenceInterval = nullInt(recInterval)
		row.MaybeRecurrenceDay = nullInt(recDay)
		row.MaybeRecurrenceWeekdays = nullStr(recWeekdays)
		row.MaybeCompletedAt = nullStr(completedAt)
		row.MaybeDeletedAt = nullStr(deletedAt)
		out = append(out, row)
	}
	return out, rows.Err()
}

func queryDeltaComments(ctx context.Context, tx *sql.Tx, userID string, sinceSeq int64) ([]tasksdb.CommentRow, error) {
	rows, err := tx.QueryContext(
		ctx,
		`SELECT c.id, c.task_id, c.author_user_id, c.author_name, c.body, c.created_at, c.updated_at, c.deleted_at
		 FROM task_comments c
		 INNER JOIN tasks t ON t.id = c.task_id
		 INNER JOIN projects p ON p.id = t.project_id
		 WHERE c.sync_seq > ? AND t.deleted_at IS NULL AND (
			 p.owner_user_id = ?
			 OR EXISTS (SELECT 1 FROM project_members pm WHERE pm.project_id = p.id AND pm.user_id = ?)
		 )
		 ORDER BY c.sync_seq ASC, c.created_at ASC, c.rowid ASC`,
		sinceSeq,
		userID,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("pull delta comments: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []tasksdb.CommentRow
	for rows.Next() {
		row, err := tasksdb.ScanComment(rows)
		if err != nil {
			return nil, fmt.Errorf("scan delta comment: %w", err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func nullStr(v sql.NullString) *string {
	if !v.Valid {
		return nil
	}
	s := v.String
	return &s
}

func nullInt(v sql.NullInt64) *int {
	if !v.Valid {
		return nil
	}
	n := int(v.Int64)
	return &n
}
