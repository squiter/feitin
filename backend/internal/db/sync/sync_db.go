package syncdb

import (
	"context"

	tasksdb "github.com/squiter/feitin/backend/internal/db/tasks"
)

// AppliedMutationRow records a deduplicated client mutation in SQLite.
type AppliedMutationRow struct {
	MutationID string
	UserID     string
	EntityType string
	EntityID   string
	SyncSeq    int64
	AppliedAt  string
}

// PullDelta holds raw SQLite rows changed after a sync cursor (including tombstones).
type PullDelta struct {
	Cursor            int64
	Projects          []tasksdb.ProjectRow
	Sections          []tasksdb.SectionRow
	Tasks             []tasksdb.TaskRow
	Comments          []tasksdb.CommentRow
	RevokedProjectIDs []string
}

// Store defines SQLite persistence operations for offline-first delta sync.
type Store interface {
	GetCurrentSeq(ctx context.Context) (int64, error)
	MaybeGetAppliedMutation(ctx context.Context, userID string, mutationID string) (*AppliedMutationRow, error)
	RecordAppliedMutation(ctx context.Context, row AppliedMutationRow) error
	PullVisibleChanges(ctx context.Context, userID string, includeShared bool, sinceSeq int64) (PullDelta, error)
}
