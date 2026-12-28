package logic

import (
	"encoding/json"

	"github.com/squiter/feitin/backend/internal/models"
)

// BackupItem identifies a backed-up or existing item by ID and by what the user sees in it.
type BackupItem struct {
	ID      string
	Content string
}

// MatchBackupItems maps each backup ID to the existing item it already corresponds to.
// The same ID always wins. Items restored earlier have new IDs, so the rest match by content,
// using each existing item once: identical items inside a backup stay separate.
func MatchBackupItems(backup, existing []BackupItem) map[string]string {
	existingIDs := make(map[string]bool, len(existing))
	for _, item := range existing {
		existingIDs[item.ID] = true
	}

	matches := make(map[string]string, len(backup))
	for _, item := range backup {
		if existingIDs[item.ID] {
			matches[item.ID] = item.ID
		}
	}

	available := make(map[string][]string, len(existing))
	for _, item := range existing {
		if _, taken := matches[item.ID]; !taken {
			available[item.Content] = append(available[item.Content], item.ID)
		}
	}
	for _, item := range backup {
		if _, matched := matches[item.ID]; matched {
			continue
		}
		if ids := available[item.Content]; len(ids) > 0 {
			matches[item.ID] = ids[0]
			available[item.Content] = ids[1:]
		}
	}
	return matches
}

// SectionBackupContent describes a section inside the project it belongs to after the restore.
func SectionBackupContent(section models.Section, projectID string) string {
	return backupContent(projectID, section.Name)
}

// TaskBackupContent describes a task inside its restored project and section. Completion and
// manual order are left out: changing them does not make it a different task.
func TaskBackupContent(task models.Task, projectID string, maybeSectionID *string) string {
	labels := task.Labels
	if len(labels) == 0 {
		labels = nil
	}
	recurrence := task.MaybeRecurrence
	if recurrence != nil && len(recurrence.Weekdays) == 0 {
		normalized := *recurrence
		normalized.Weekdays = nil
		recurrence = &normalized
	}
	return backupContent(
		projectID, maybeSectionID, task.Title, task.Description, task.Priority, labels,
		task.MaybeDueDate, task.MaybeDueTime, task.MaybeDeadline, recurrence,
	)
}

func backupContent(parts ...any) string {
	// Only strings, integers, slices and plain structs are passed in, which always encode.
	encoded, _ := json.Marshal(parts)
	return string(encoded)
}
