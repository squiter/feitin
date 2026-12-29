package logic

import (
	"strings"

	domainerrors "github.com/squiter/feitin/backend/internal/errors"
	"github.com/squiter/feitin/backend/internal/models"
)

const MaxSyncBatchSize = 100

// ValidateSyncBatchSize enforces bounded push batches.
func ValidateSyncBatchSize(count int) error {
	if count == 0 {
		return domainerrors.Wrap(domainerrors.ErrInvalidInput, "mutations batch must not be empty")
	}
	if count > MaxSyncBatchSize {
		return domainerrors.Wrap(domainerrors.ErrInvalidInput, "mutations batch exceeds maximum size of 100")
	}
	return nil
}

// ValidateSyncMutation checks required envelope fields on a client mutation.
func ValidateSyncMutation(m models.SyncMutation) error {
	if strings.TrimSpace(m.MutationID) == "" {
		return domainerrors.Wrap(domainerrors.ErrInvalidInput, "mutation_id is required")
	}
	if len(m.MutationID) > 128 {
		return domainerrors.Wrap(domainerrors.ErrInvalidInput, "mutation_id is too long")
	}
	if strings.TrimSpace(m.EntityID) == "" {
		return domainerrors.Wrap(domainerrors.ErrInvalidInput, "entity_id is required")
	}
	if len(m.EntityID) > 128 {
		return domainerrors.Wrap(domainerrors.ErrInvalidInput, "entity_id is too long")
	}

	switch m.Type {
	case models.SyncMutationProjectUpsert,
		models.SyncMutationProjectDelete,
		models.SyncMutationSectionUpsert,
		models.SyncMutationSectionDelete,
		models.SyncMutationTaskUpsert,
		models.SyncMutationTaskComplete,
		models.SyncMutationTaskReopen,
		models.SyncMutationTaskDelete,
		models.SyncMutationTaskRestore,
		models.SyncMutationCommentUpsert,
		models.SyncMutationCommentDelete:
		return nil
	default:
		return domainerrors.Wrap(domainerrors.ErrInvalidInput, "unsupported sync mutation type")
	}
}

// ValidateSyncCursor ensures the pull cursor is non-negative.
func ValidateSyncCursor(since int64) error {
	if since < 0 {
		return domainerrors.Wrap(domainerrors.ErrInvalidInput, "since cursor must be >= 0")
	}
	return nil
}
