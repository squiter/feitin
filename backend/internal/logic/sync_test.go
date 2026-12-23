package logic_test

import (
	"errors"
	"strings"
	"testing"

	domainerrors "github.com/squiter/feitin/backend/internal/errors"
	"github.com/squiter/feitin/backend/internal/logic"
	"github.com/squiter/feitin/backend/internal/models"
)

func TestValidateSyncMutationAndBatch(t *testing.T) {
	t.Parallel()

	if err := logic.ValidateSyncBatchSize(0); !errors.Is(err, domainerrors.ErrInvalidInput) {
		t.Fatalf("batch size 0 err = %v, want ErrInvalidInput", err)
	}
	if err := logic.ValidateSyncBatchSize(logic.MaxSyncBatchSize + 1); !errors.Is(err, domainerrors.ErrInvalidInput) {
		t.Fatalf("oversized batch err = %v, want ErrInvalidInput", err)
	}
	if err := logic.ValidateSyncBatchSize(1); err != nil {
		t.Fatalf("batch size 1 unexpected err: %v", err)
	}

	if err := logic.ValidateSyncCursor(-1); !errors.Is(err, domainerrors.ErrInvalidInput) {
		t.Fatalf("negative cursor err = %v, want ErrInvalidInput", err)
	}
	if err := logic.ValidateSyncCursor(0); err != nil {
		t.Fatalf("zero cursor unexpected err: %v", err)
	}

	cases := []struct {
		name    string
		m       models.SyncMutation
		wantErr error
	}{
		{
			name: "valid task upsert",
			m: models.SyncMutation{
				MutationID: "mut-1",
				Type:       models.SyncMutationTaskUpsert,
				EntityID:   "task-1",
			},
		},
		{
			name: "missing mutation_id",
			m: models.SyncMutation{
				Type:     models.SyncMutationTaskDelete,
				EntityID: "task-1",
			},
			wantErr: domainerrors.ErrInvalidInput,
		},
		{
			name: "missing entity_id",
			m: models.SyncMutation{
				MutationID: "mut-1",
				Type:       models.SyncMutationTaskDelete,
			},
			wantErr: domainerrors.ErrInvalidInput,
		},
		{
			name: "unknown mutation type",
			m: models.SyncMutation{
				MutationID: "mut-1",
				Type:       models.SyncMutationType("task.explode"),
				EntityID:   "task-1",
			},
			wantErr: domainerrors.ErrInvalidInput,
		},
		{
			name: "overlong mutation_id",
			m: models.SyncMutation{
				MutationID: strings.Repeat("m", 129),
				Type:       models.SyncMutationTaskDelete,
				EntityID:   "task-1",
			},
			wantErr: domainerrors.ErrInvalidInput,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := logic.ValidateSyncMutation(tc.m)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("ValidateSyncMutation err = %v, want %v", err, tc.wantErr)
			}
		})
	}
}
