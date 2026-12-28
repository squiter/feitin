package logic

import (
	"maps"
	"testing"
)

func TestMatchBackupItems(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		backup   []BackupItem
		existing []BackupItem
		want     map[string]string
	}{
		{
			name:     "same ID matches even after an edit",
			backup:   []BackupItem{{ID: "a", Content: "old title"}},
			existing: []BackupItem{{ID: "a", Content: "new title"}},
			want:     map[string]string{"a": "a"},
		},
		{
			name:     "item restored earlier matches by content",
			backup:   []BackupItem{{ID: "a", Content: "milk"}},
			existing: []BackupItem{{ID: "z", Content: "milk"}},
			want:     map[string]string{"a": "z"},
		},
		{
			name:     "identical backup items need one existing item each",
			backup:   []BackupItem{{ID: "a", Content: "milk"}, {ID: "b", Content: "milk"}},
			existing: []BackupItem{{ID: "z", Content: "milk"}},
			want:     map[string]string{"a": "z"},
		},
		{
			name:     "content never reuses an item matched by ID",
			backup:   []BackupItem{{ID: "a", Content: "milk"}, {ID: "b", Content: "milk"}},
			existing: []BackupItem{{ID: "b", Content: "milk"}},
			want:     map[string]string{"b": "b"},
		},
		{
			name:     "missing items stay unmatched",
			backup:   []BackupItem{{ID: "a", Content: "milk"}},
			existing: []BackupItem{{ID: "z", Content: "bread"}},
			want:     map[string]string{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := MatchBackupItems(tt.backup, tt.existing); !maps.Equal(got, tt.want) {
				t.Fatalf("MatchBackupItems() = %v, want %v", got, tt.want)
			}
		})
	}
}
