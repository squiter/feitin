package tasksdb

import (
	"context"
	"database/sql"
	"fmt"

	domainerrors "github.com/squiter/feitin/backend/internal/errors"
)

// ListCollaboratorLists returns one row per current collaborator with active tasks of their own
// in a list owned by ownerUserID.
func (s *SQLiteStore) ListCollaboratorLists(ctx context.Context, ownerUserID string) ([]CollaboratorListRow, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT pm.user_id, p.id, p.name, p.color, p.sort_order
		 FROM projects p
		 INNER JOIN project_members pm ON pm.project_id = p.id
		 WHERE p.owner_user_id = ? AND p.deleted_at IS NULL AND pm.user_id != p.owner_user_id
		   AND EXISTS (
			   SELECT 1 FROM tasks t
			   WHERE t.project_id = p.id AND t.created_by_user_id = pm.user_id AND t.deleted_at IS NULL
		   )
		 ORDER BY p.created_at ASC, pm.created_at ASC`,
		ownerUserID,
	)
	if err != nil {
		return nil, fmt.Errorf("list collaborator lists: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []CollaboratorListRow
	for rows.Next() {
		var row CollaboratorListRow
		if err := rows.Scan(&row.CollaboratorUserID, &row.ProjectID, &row.Name, &row.Color, &row.SortOrder); err != nil {
			return nil, fmt.Errorf("scan collaborator list: %w", err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// DeleteUser erases an account and its lists. Collaborators' tasks move to the lists in splits, and
// tasks the user created in other people's lists stay there under the list owner. The user's comments
// on remaining tasks stay under commentAuthorName. It returns the other users whose data changed.
func (s *SQLiteStore) DeleteUser(ctx context.Context, userID string, commentAuthorName string, splits []ProjectSplitRow) ([]string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin delete user tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	seq, err := nextSyncSeqTx(ctx, tx)
	if err != nil {
		return nil, err
	}

	for _, split := range splits {
		if err := splitProjectTx(ctx, tx, split, seq); err != nil {
			return nil, err
		}
	}

	if _, err := tx.ExecContext(
		ctx,
		`UPDATE tasks
		 SET created_by_user_id = (SELECT owner_user_id FROM projects WHERE id = tasks.project_id), sync_seq = ?
		 WHERE created_by_user_id = ?
		   AND project_id IN (SELECT id FROM projects WHERE owner_user_id != ?)`,
		seq,
		userID,
		userID,
	); err != nil {
		return nil, fmt.Errorf("keep tasks in other users' projects: %w", err)
	}

	if _, err := tx.ExecContext(
		ctx,
		`UPDATE task_comments SET author_user_id = NULL, author_name = ?, sync_seq = ? WHERE author_user_id = ?`,
		commentAuthorName,
		seq,
		userID,
	); err != nil {
		return nil, fmt.Errorf("anonymize comments: %w", err)
	}

	if err := evictCollaboratorsTx(ctx, tx, userID, seq); err != nil {
		return nil, err
	}
	affectedUserIDs, err := listUsersAffectedByDeletionTx(ctx, tx, userID, seq)
	if err != nil {
		return nil, err
	}

	res, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, userID)
	if err != nil {
		return nil, fmt.Errorf("delete user: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("delete user rows affected: %w", err)
	}
	if affected == 0 {
		return nil, domainerrors.Wrap(domainerrors.ErrNotFound, "user not found")
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit delete user tx: %w", err)
	}
	return affectedUserIDs, nil
}

// splitProjectTx creates split.NewProject and moves its owner's tasks there. Tasks keep their codes, and
// the new project continues the numbering of the erased one so an old code never points to a different task.
func splitProjectTx(ctx context.Context, tx *sql.Tx, split ProjectSplitRow, seq int64) error {
	project := split.NewProject
	var sourcePrefix string
	if err := tx.QueryRowContext(ctx, `SELECT code_prefix FROM projects WHERE id = ?`, split.SourceProjectID).Scan(&sourcePrefix); err != nil {
		return fmt.Errorf("get source code prefix: %w", err)
	}
	prefix, err := freeCodePrefixTx(ctx, tx, project.OwnerUserID, sourcePrefix)
	if err != nil {
		return err
	}
	if prefix != sourcePrefix {
		prefix, err = freeCodePrefixTx(ctx, tx, project.OwnerUserID, split.CodePrefixBase)
		if err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO projects (id, owner_user_id, name, visibility, is_inbox, color, sort_order, created_at, updated_at, sync_seq, code_prefix, last_task_number)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, COALESCE((
			 SELECT last_task_number FROM projects
			 WHERE owner_user_id = (SELECT owner_user_id FROM projects WHERE id = ?) AND code_prefix = ?
		 ), 0))`,
		project.ID,
		project.OwnerUserID,
		project.Name,
		project.Visibility,
		project.IsInbox,
		project.Color,
		project.SortOrder,
		project.CreatedAt,
		project.UpdatedAt,
		seq,
		prefix,
		split.SourceProjectID,
		prefix,
	); err != nil {
		return fmt.Errorf("insert collaborator project: %w", err)
	}
	if _, err := tx.ExecContext(
		ctx,
		`UPDATE tasks SET project_id = ?, section_id = NULL, updated_at = ?, sync_seq = ?
		 WHERE project_id = ? AND created_by_user_id = ? AND deleted_at IS NULL`,
		project.ID,
		project.UpdatedAt,
		seq,
		split.SourceProjectID,
		project.OwnerUserID,
	); err != nil {
		return fmt.Errorf("move collaborator tasks: %w", err)
	}
	return nil
}

// evictCollaboratorsTx records which users must drop ownerUserID's projects. A revocation does not say who
// lost access and is erased with the project, so a project that has one is evicted for every other user.
func evictCollaboratorsTx(ctx context.Context, tx *sql.Tx, ownerUserID string, seq int64) error {
	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO project_evictions (user_id, project_id, sync_seq)
		 SELECT u.id, p.id, ?
		 FROM projects p
		 INNER JOIN users u ON u.id != p.owner_user_id
		 WHERE p.owner_user_id = ? AND (
			 EXISTS (SELECT 1 FROM project_members pm WHERE pm.project_id = p.id AND pm.user_id = u.id)
			 OR EXISTS (SELECT 1 FROM project_revocations r WHERE r.project_id = p.id)
		 )
		 ON CONFLICT (user_id, project_id) DO UPDATE SET sync_seq = excluded.sync_seq`,
		seq,
		ownerUserID,
	); err != nil {
		return fmt.Errorf("evict collaborators: %w", err)
	}
	return nil
}

// listUsersAffectedByDeletionTx returns everyone but deletedUserID who has something to pull at seq.
func listUsersAffectedByDeletionTx(ctx context.Context, tx *sql.Tx, deletedUserID string, seq int64) ([]string, error) {
	rows, err := tx.QueryContext(
		ctx,
		`WITH changed AS (
			 SELECT project_id FROM tasks WHERE sync_seq = ?
			 UNION
			 SELECT t.project_id FROM task_comments c INNER JOIN tasks t ON t.id = c.task_id WHERE c.sync_seq = ?
		 ), affected AS (
			 SELECT user_id FROM project_evictions WHERE sync_seq = ?
			 UNION
			 SELECT owner_user_id FROM projects WHERE id IN (SELECT project_id FROM changed)
			 UNION
			 SELECT user_id FROM project_members WHERE project_id IN (SELECT project_id FROM changed)
		 )
		 SELECT user_id FROM affected WHERE user_id != ?`,
		seq,
		seq,
		seq,
		deletedUserID,
	)
	if err != nil {
		return nil, fmt.Errorf("list users affected by deletion: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []string
	for rows.Next() {
		var userID string
		if err := rows.Scan(&userID); err != nil {
			return nil, fmt.Errorf("scan user affected by deletion: %w", err)
		}
		out = append(out, userID)
	}
	return out, rows.Err()
}
