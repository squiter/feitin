package tasksdb

// ProjectRow represents a persisted record in the projects table.
type ProjectRow struct {
	ID             string
	OwnerUserID    string
	Name           string
	Visibility     string
	IsInbox        int
	Color          string
	SortOrder      int
	CreatedAt      string
	UpdatedAt      string
	MaybeDeletedAt *string
}

// SectionRow represents a persisted record in the sections table.
type SectionRow struct {
	ID             string
	ProjectID      string
	Name           string
	SortOrder      int
	CreatedAt      string
	UpdatedAt      string
	MaybeDeletedAt *string
}

// TaskRow represents a persisted record in the tasks table.
type TaskRow struct {
	ID                      string
	ProjectID               string
	MaybeSectionID          *string
	CreatedByUserID         string
	Title                   string
	Description             string
	Priority                int
	LabelsJSON              string
	MaybeDueDate            *string
	MaybeDueTime            *string
	MaybeDeadline           *string
	MaybeRecurrenceMode     *string
	MaybeRecurrenceUnit     *string
	MaybeRecurrenceInterval *int
	MaybeRecurrenceDay      *int
	MaybeRecurrenceWeekdays *string
	MaybeCompletedAt        *string
	SortOrder               int
	CreatedAt               string
	UpdatedAt               string
	MaybeDeletedAt          *string
}
