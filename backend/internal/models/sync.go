package models

// SyncMutationType identifies an offline-first client mutation kind.
type SyncMutationType string

const (
	SyncMutationProjectUpsert SyncMutationType = "project.upsert"
	SyncMutationProjectDelete SyncMutationType = "project.delete"
	SyncMutationSectionUpsert SyncMutationType = "section.upsert"
	SyncMutationSectionDelete SyncMutationType = "section.delete"
	SyncMutationTaskUpsert    SyncMutationType = "task.upsert"
	SyncMutationTaskComplete  SyncMutationType = "task.complete"
	SyncMutationTaskReopen    SyncMutationType = "task.reopen"
	SyncMutationTaskDelete    SyncMutationType = "task.delete"
	SyncMutationTaskRestore   SyncMutationType = "task.restore"
	SyncMutationCommentUpsert SyncMutationType = "comment.upsert"
	SyncMutationCommentDelete SyncMutationType = "comment.delete"
)

// SyncMutationStatus reports the idempotent outcome of one pushed mutation.
type SyncMutationStatus string

const (
	SyncStatusApplied        SyncMutationStatus = "applied"
	SyncStatusAlreadyApplied SyncMutationStatus = "already_applied"
	SyncStatusRejected       SyncMutationStatus = "rejected"
)

// SyncMutation carries one client-generated idempotent write operation.
type SyncMutation struct {
	MutationID string
	Type       SyncMutationType
	EntityID   string

	// Project fields
	MaybeProjectName       *string
	MaybeProjectVisibility *ProjectVisibility
	MaybeProjectColor      *string
	MaybeProjectSortOrder  *int

	// Section fields
	MaybeSectionProjectID *string
	MaybeSectionName      *string
	MaybeSectionSortOrder *int

	// Task fields
	MaybeTaskProjectID  *string
	MaybeTaskSectionID  *string
	ClearTaskSection    bool
	MaybeTaskTitle       *string
	MaybeTaskDescription *string
	MaybeTaskPriority    *int
	MaybeTaskLabels      *[]string
	MaybeTaskDueDate     *string
	MaybeTaskDueTime     *string
	ClearTaskDue         bool
	MaybeTaskDeadline    *string
	ClearTaskDeadline    bool
	MaybeTaskRecurrence *RecurrenceRule
	ClearTaskRecurrence bool
	MaybeTaskSortOrder  *int

	// Comment fields
	MaybeCommentTaskID *string
	MaybeCommentBody   *string
}

// SyncMutationResult describes the outcome of applying one SyncMutation.
type SyncMutationResult struct {
	MutationID string
	Status     SyncMutationStatus
	SyncSeq    int64
	Error      string
}

// SyncPushResult bundles outcomes for a batch push plus the latest server cursor.
type SyncPushResult struct {
	Cursor  int64
	Results []SyncMutationResult
}

// SyncPullResult contains all visible entity deltas (including tombstones) after a cursor.
type SyncPullResult struct {
	Cursor            int64
	Projects          []Project
	Sections          []Section
	Tasks             []Task
	Comments          []Comment
	RevokedProjectIDs []string
}
