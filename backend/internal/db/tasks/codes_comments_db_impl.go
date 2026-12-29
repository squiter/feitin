package tasksdb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"

	domainerrors "github.com/squiter/feitin/backend/internal/errors"
)

// freeCodePrefixTx returns base, or base plus the first free number (FED, FED2, FED3) when the
// owner already used it, including on deleted projects.
func freeCodePrefixTx(ctx context.Context, tx *sql.Tx, ownerUserID string, base string) (string, error) {
	prefix := base
	for n := 2; ; n++ {
		var taken bool
		if err := tx.QueryRowContext(
			ctx,
			`SELECT EXISTS (SELECT 1 FROM projects WHERE owner_user_id = ? AND code_prefix = ?)`,
			ownerUserID,
			prefix,
		).Scan(&taken); err != nil {
			return "", fmt.Errorf("check code prefix: %w", err)
		}
		if !taken {
			return prefix, nil
		}
		prefix = base + strconv.Itoa(n)
	}
}

// nextTaskCodeTx skips codes that a restored task brought into another project of the same owner.
func nextTaskCodeTx(ctx context.Context, tx *sql.Tx, projectID string) (string, error) {
	for {
		var code string
		if err := tx.QueryRowContext(
			ctx,
			`UPDATE projects SET last_task_number = last_task_number + 1 WHERE id = ?
			 RETURNING printf('%s-%02d', code_prefix, last_task_number)`,
			projectID,
		).Scan(&code); err != nil {
			return "", fmt.Errorf("next task code: %w", err)
		}
		taken, err := taskCodeTakenTx(ctx, tx, projectID, code)
		if err != nil {
			return "", err
		}
		if !taken {
			return code, nil
		}
	}
}

// taskCodeTakenTx reports whether a task in any project of projectID's owner uses code.
func taskCodeTakenTx(ctx context.Context, tx *sql.Tx, projectID string, code string) (bool, error) {
	var taken bool
	if err := tx.QueryRowContext(
		ctx,
		`SELECT EXISTS (
			 SELECT 1 FROM tasks t
			 INNER JOIN projects p ON p.id = t.project_id
			 WHERE t.code = ? AND t.deleted_at IS NULL
			   AND p.owner_user_id = (SELECT owner_user_id FROM projects WHERE id = ?)
		 )`,
		code,
		projectID,
	).Scan(&taken); err != nil {
		return false, fmt.Errorf("check task code: %w", err)
	}
	return taken, nil
}

func (s *SQLiteStore) ListCodeSequences(ctx context.Context, ownerUserID string) ([]CodeSequenceRow, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, code_prefix, last_task_number FROM projects
		 WHERE owner_user_id = ? AND deleted_at IS NULL AND code_prefix IS NOT NULL`,
		ownerUserID,
	)
	if err != nil {
		return nil, fmt.Errorf("list code sequences: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []CodeSequenceRow
	for rows.Next() {
		var row CodeSequenceRow
		if err := rows.Scan(&row.ProjectID, &row.CodePrefix, &row.LastTaskNumber); err != nil {
			return nil, fmt.Errorf("scan code sequence: %w", err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// ClaimCodePrefix gives codePrefix to a restored project, continuing the numbering of the deleted
// project that had it. The project keeps its current prefix when an active one uses codePrefix.
func (s *SQLiteStore) ClaimCodePrefix(ctx context.Context, projectID string, ownerUserID string, codePrefix string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin claim code prefix tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var lastTaskNumber int
	err = tx.QueryRowContext(
		ctx,
		`UPDATE projects SET code_prefix = NULL
		 WHERE owner_user_id = ? AND code_prefix = ? AND deleted_at IS NOT NULL
		 RETURNING last_task_number`,
		ownerUserID,
		codePrefix,
	).Scan(&lastTaskNumber)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("release code prefix: %w", err)
	}
	if _, err := tx.ExecContext(
		ctx,
		`UPDATE projects SET code_prefix = ?, last_task_number = max(last_task_number, ?)
		 WHERE id = ? AND NOT EXISTS (SELECT 1 FROM projects WHERE owner_user_id = ? AND code_prefix = ?)`,
		codePrefix,
		lastTaskNumber,
		projectID,
		ownerUserID,
		codePrefix,
	); err != nil {
		return fmt.Errorf("claim code prefix: %w", err)
	}
	return tx.Commit()
}

// RaiseLastTaskNumber makes new codes with codePrefix start after lastTaskNumber.
func (s *SQLiteStore) RaiseLastTaskNumber(ctx context.Context, ownerUserID string, codePrefix string, lastTaskNumber int) error {
	if _, err := s.db.ExecContext(
		ctx,
		`UPDATE projects SET last_task_number = ?
		 WHERE owner_user_id = ? AND code_prefix = ? AND last_task_number < ?`,
		lastTaskNumber,
		ownerUserID,
		codePrefix,
		lastTaskNumber,
	); err != nil {
		return fmt.Errorf("raise last task number: %w", err)
	}
	return nil
}

func (s *SQLiteStore) ListProjectsWithoutCodes(ctx context.Context) ([]ProjectRow, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, owner_user_id, name, visibility, is_inbox, color, sort_order, created_at, updated_at, deleted_at
		 FROM projects
		 WHERE code_prefix IS NULL AND deleted_at IS NULL
		 ORDER BY created_at ASC, rowid ASC`,
	)
	if err != nil {
		return nil, fmt.Errorf("list projects without codes: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []ProjectRow
	for rows.Next() {
		row, err := scanProject(rows)
		if err != nil {
			return nil, fmt.Errorf("scan project without codes: %w", err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) AssignProjectCodes(ctx context.Context, projectID string, ownerUserID string, codePrefixBase string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin assign project codes tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	prefix, err := freeCodePrefixTx(ctx, tx, ownerUserID, codePrefixBase)
	if err != nil {
		return err
	}
	seq, err := nextSyncSeqTx(ctx, tx)
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(
		ctx,
		`UPDATE tasks
		 SET code = printf('%s-%02d', ?, numbered.n), sync_seq = ?
		 FROM (
			 SELECT id, ROW_NUMBER() OVER (ORDER BY created_at ASC, rowid ASC) AS n
			 FROM tasks
			 WHERE project_id = ? AND deleted_at IS NULL
		 ) AS numbered
		 WHERE tasks.id = numbered.id`,
		prefix,
		seq,
		projectID,
	)
	if err != nil {
		return fmt.Errorf("number project tasks: %w", err)
	}
	count, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("number project tasks rows affected: %w", err)
	}
	if _, err := tx.ExecContext(
		ctx,
		`UPDATE projects SET code_prefix = ?, last_task_number = ? WHERE id = ?`,
		prefix,
		count,
		projectID,
	); err != nil {
		return fmt.Errorf("set project code prefix: %w", err)
	}
	return tx.Commit()
}

func (s *SQLiteStore) GetVisibleTaskByCode(ctx context.Context, userID string, code string) (TaskRow, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT t.id, t.project_id, t.section_id, t.created_by_user_id, t.title, t.description, t.priority, t.labels,
		        t.due_date, t.due_time, t.deadline_date,
		        t.recurrence_mode, t.recurrence_unit, t.recurrence_interval, t.recurrence_day_of_month, t.recurrence_weekdays,
		        t.completed_at, t.sort_order, t.created_at, t.updated_at, t.deleted_at, COALESCE(t.code, '')
		 FROM tasks t
		 INNER JOIN projects p ON p.id = t.project_id
		 WHERE t.code = ? AND t.deleted_at IS NULL AND p.deleted_at IS NULL AND (
			 p.owner_user_id = ?
			 OR EXISTS (SELECT 1 FROM project_members pm WHERE pm.project_id = p.id AND pm.user_id = ?)
		 )
		 LIMIT 2`,
		code,
		userID,
		userID,
	)
	if err != nil {
		return TaskRow{}, fmt.Errorf("get task by code: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var found []TaskRow
	for rows.Next() {
		row, err := scanTask(rows)
		if err != nil {
			return TaskRow{}, fmt.Errorf("scan task by code: %w", err)
		}
		found = append(found, row)
	}
	if err := rows.Err(); err != nil {
		return TaskRow{}, fmt.Errorf("iterate tasks by code: %w", err)
	}
	switch len(found) {
	case 0:
		return TaskRow{}, domainerrors.Wrap(domainerrors.ErrNotFound, "task not found")
	case 1:
		return found[0], nil
	default:
		// Prefixes are unique per owner, so lists shared by different owners can repeat a code.
		return TaskRow{}, domainerrors.Wrap(domainerrors.ErrConflict, "code matches more than one task; use the task ID")
	}
}

func (s *SQLiteStore) CreateComment(ctx context.Context, row CommentRow) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin create comment tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	seq, err := nextSyncSeqTx(ctx, tx)
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(
		ctx,
		`INSERT INTO task_comments (id, task_id, author_user_id, author_name, body, created_at, updated_at, deleted_at, sync_seq)
		 SELECT ?, id, ?, ?, ?, ?, ?, NULL, ? FROM tasks WHERE id = ? AND deleted_at IS NULL`,
		row.ID,
		nullableString(row.MaybeAuthorUserID),
		row.AuthorName,
		row.Body,
		row.CreatedAt,
		row.UpdatedAt,
		seq,
		row.TaskID,
	)
	if err != nil {
		if isUniqueConstraintError(err) {
			return domainerrors.Wrap(domainerrors.ErrConflict, "comment already exists")
		}
		return fmt.Errorf("insert comment: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("insert comment rows affected: %w", err)
	}
	if affected == 0 {
		return domainerrors.Wrap(domainerrors.ErrNotFound, "task not found")
	}
	return tx.Commit()
}

func (s *SQLiteStore) GetCommentByID(ctx context.Context, commentID string) (CommentRow, error) {
	row, err := ScanComment(s.db.QueryRowContext(
		ctx,
		`SELECT id, task_id, author_user_id, author_name, body, created_at, updated_at, deleted_at
		 FROM task_comments
		 WHERE id = ? AND deleted_at IS NULL`,
		commentID,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return CommentRow{}, domainerrors.Wrap(domainerrors.ErrNotFound, "comment not found")
	}
	if err != nil {
		return CommentRow{}, fmt.Errorf("get comment by id: %w", err)
	}
	return row, nil
}

func (s *SQLiteStore) ListCommentsByTask(ctx context.Context, taskID string) ([]CommentRow, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, task_id, author_user_id, author_name, body, created_at, updated_at, deleted_at
		 FROM task_comments
		 WHERE task_id = ? AND deleted_at IS NULL
		 ORDER BY created_at ASC, rowid ASC`,
		taskID,
	)
	if err != nil {
		return nil, fmt.Errorf("list comments: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []CommentRow
	for rows.Next() {
		row, err := ScanComment(rows)
		if err != nil {
			return nil, fmt.Errorf("scan comment: %w", err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) UpdateCommentBody(ctx context.Context, commentID string, body string, updatedAtRFC3339 string) error {
	return s.changeComment(
		ctx,
		`UPDATE task_comments SET body = ?, updated_at = ?, sync_seq = ? WHERE id = ? AND deleted_at IS NULL`,
		commentID,
		body,
		updatedAtRFC3339,
	)
}

func (s *SQLiteStore) SoftDeleteComment(ctx context.Context, commentID string, deletedAtRFC3339 string) error {
	// The text is erased too: the tombstone only tells other devices to remove the comment.
	return s.changeComment(
		ctx,
		`UPDATE task_comments SET body = '', deleted_at = ?, updated_at = ?, sync_seq = ? WHERE id = ? AND deleted_at IS NULL`,
		commentID,
		deletedAtRFC3339,
		deletedAtRFC3339,
	)
}

// changeComment runs an update whose last two placeholders are sync_seq and id.
func (s *SQLiteStore) changeComment(ctx context.Context, query string, commentID string, args ...any) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin change comment tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	seq, err := nextSyncSeqTx(ctx, tx)
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, query, append(args, seq, commentID)...)
	if err != nil {
		return fmt.Errorf("change comment: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("change comment rows affected: %w", err)
	}
	if affected == 0 {
		return domainerrors.Wrap(domainerrors.ErrNotFound, "comment not found")
	}
	return tx.Commit()
}

// ScanComment reads id, task_id, author_user_id, author_name, body, created_at, updated_at and deleted_at.
func ScanComment(sc rowScanner) (CommentRow, error) {
	var (
		row       CommentRow
		authorID  sql.NullString
		deletedAt sql.NullString
	)
	if err := sc.Scan(
		&row.ID, &row.TaskID, &authorID, &row.AuthorName, &row.Body,
		&row.CreatedAt, &row.UpdatedAt, &deletedAt,
	); err != nil {
		return CommentRow{}, err
	}
	row.MaybeAuthorUserID = nullStringToPtr(authorID)
	row.MaybeDeletedAt = nullStringToPtr(deletedAt)
	return row, nil
}
