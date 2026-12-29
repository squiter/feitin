package models

import "time"

// ProjectVisibility defines whether a project is private to its owner or shared with the household.
type ProjectVisibility string

const (
	ProjectVisibilityPersonal ProjectVisibility = "personal"
	ProjectVisibilityShared   ProjectVisibility = "shared"
)

// RecurrenceMode defines whether the next due date is anchored to the scheduled date or completion date.
type RecurrenceMode string

const (
	RecurrenceModeFixed           RecurrenceMode = "fixed"
	RecurrenceModeAfterCompletion RecurrenceMode = "after_completion"
)

// RecurrenceUnit defines the calendar unit for a repeating task.
type RecurrenceUnit string

const (
	RecurrenceUnitDay   RecurrenceUnit = "day"
	RecurrenceUnitWeek  RecurrenceUnit = "week"
	RecurrenceUnitMonth RecurrenceUnit = "month"
	RecurrenceUnitYear  RecurrenceUnit = "year"
)

// RecurrenceRule describes how a task repeats upon completion.
type RecurrenceRule struct {
	Mode            RecurrenceMode
	Unit            RecurrenceUnit
	Interval        int
	MaybeDayOfMonth *int
	Weekdays        []time.Weekday
}

// Project groups related tasks and defines visibility (personal vs. shared).
type Project struct {
	ID             string
	OwnerUserID    string
	Name           string
	Visibility     ProjectVisibility
	IsInbox        bool
	Color          string
	SortOrder      int
	CreatedAt      time.Time
	UpdatedAt      time.Time
	MaybeDeletedAt *time.Time
}

// ProjectMemberRole defines a collaborator's role in a shared project.
type ProjectMemberRole string

const (
	ProjectMemberRoleEditor ProjectMemberRole = "editor"
)

// ProjectMember represents a user who has been granted access to a project.
type ProjectMember struct {
	ProjectID   string
	UserID      string
	Email       string
	DisplayName string
	Role        ProjectMemberRole
	CreatedAt   time.Time
}

// ProjectShareInviteStatus represents the lifecycle state of a per-project share invite.
type ProjectShareInviteStatus string

const (
	ProjectShareInviteStatusPending  ProjectShareInviteStatus = "pending"
	ProjectShareInviteStatusAccepted ProjectShareInviteStatus = "accepted"
	ProjectShareInviteStatusDeclined ProjectShareInviteStatus = "declined"
	ProjectShareInviteStatusRevoked  ProjectShareInviteStatus = "revoked"
)

// ProjectShareInvite represents an invitation for an existing user to join a project.
type ProjectShareInvite struct {
	ID               string
	ProjectID        string
	ProjectName      string
	ProjectColor     string
	InvitedByUserID  string
	InvitedByName    string
	InvitedByEmail   string
	InviteeEmail     string
	Status           ProjectShareInviteStatus
	CreatedAt        time.Time
	MaybeRespondedAt *time.Time
}

// ProjectOwnerSummary identifies the owner of a shared project.
type ProjectOwnerSummary struct {
	UserID      string
	Email       string
	DisplayName string
}

// ProjectSharesSummary bundles the owner, active members, and pending invites for a project.
type ProjectSharesSummary struct {
	Owner          ProjectOwnerSummary
	Members        []ProjectMember
	PendingInvites []ProjectShareInvite
}

// ShareProjectResult represents the outcome of inviting someone to a project.
type ShareProjectResult struct {
	Kind                  string
	MaybeInvite           *ProjectShareInvite
	MaybeAccountInviteURL *string
	MaybeAccountToken     *string
	MaybeAccountExpiresAt *time.Time
	MaybeRemainingQuota   *int
}

// Section is a collapsible grouping of tasks inside a Project.
type Section struct {
	ID             string
	ProjectID      string
	Name           string
	SortOrder      int
	CreatedAt      time.Time
	UpdatedAt      time.Time
	MaybeDeletedAt *time.Time
}

// Task is the core actionable item in Feitin.
type Task struct {
	ID               string
	Code             string // short readable code such as FED-01, assigned on creation and never changed
	ProjectID        string
	MaybeSectionID   *string
	CreatedByUserID  string
	Title            string
	Description      string
	Priority         int      // 1 (P1 highest) .. 4 (P4 default)
	Labels           []string // normalized lowercase tag names without leading '@'
	MaybeDueDate     *string  // YYYY-MM-DD in user calendar date
	MaybeDueTime     *string  // HH:MM (24h), valid only when MaybeDueDate is set
	MaybeDeadline    *string  // YYYY-MM-DD hard deadline, separate from scheduled due_date
	MaybeRecurrence  *RecurrenceRule
	MaybeCompletedAt *time.Time
	SortOrder        int
	CreatedAt        time.Time
	UpdatedAt        time.Time
	MaybeDeletedAt   *time.Time
}

// Comment is a note written on a task.
type Comment struct {
	ID                string
	TaskID            string
	MaybeAuthorUserID *string // nil when the author's account is gone
	AuthorName        string
	Body              string
	CreatedAt         time.Time
	UpdatedAt         time.Time
	MaybeDeletedAt    *time.Time
}

// CreateProjectInput carries fields for creating a project.
type CreateProjectInput struct {
	Name       string
	Visibility ProjectVisibility
	Color      string
	SortOrder  int
}

// UpdateProjectInput carries partial updates for a project.
type UpdateProjectInput struct {
	MaybeName       *string
	MaybeVisibility *ProjectVisibility
	MaybeColor      *string
	MaybeSortOrder  *int
}

// CreateSectionInput carries fields for creating a section inside a project.
type CreateSectionInput struct {
	ProjectID string
	Name      string
	SortOrder int
}

// UpdateSectionInput carries partial updates for a section.
type UpdateSectionInput struct {
	MaybeName      *string
	MaybeSortOrder *int
}

// CreateTaskInput carries fields for creating a task.
type CreateTaskInput struct {
	MaybeProjectID  *string // nil defaults to the user's Inbox
	MaybeSectionID  *string
	Title           string
	Description     string
	Priority        int // 0 defaults to 4 (P4)
	Labels          []string
	MaybeDueDate    *string
	MaybeDueTime    *string
	MaybeDeadline   *string
	MaybeRecurrence *RecurrenceRule
	SortOrder       int
	MaybeCode       *string // only when restoring a backup; kept unless another task uses it
}

// UpdateTaskInput carries partial updates for a task.
type UpdateTaskInput struct {
	MaybeProjectID  *string
	MaybeSectionID  *string
	ClearSection    bool
	MaybeTitle       *string
	MaybeDescription *string
	MaybePriority    *int
	MaybeLabels      *[]string
	MaybeDueDate     *string
	MaybeDueTime     *string
	ClearDue         bool
	MaybeDeadline    *string
	ClearDeadline    bool
	MaybeRecurrence *RecurrenceRule
	ClearRecurrence bool
	MaybeSortOrder  *int
}

// ListTasksFilter scopes task queries by project, view, or completion status.
type ListTasksFilter struct {
	MaybeProjectID   *string
	View             string // "", "inbox", "today", "upcoming"
	IncludeCompleted bool
}

// CodeSequence is where a project is in handing out task codes: prefix FED and last number 12
// make the next code FED-13.
type CodeSequence struct {
	Prefix     string
	LastNumber int
}

// AccountBackup is the portable content of an account export.
type AccountBackup struct {
	Projects      []Project
	CodeSequences map[string]CodeSequence // by project ID
	Sections      []Section
	Tasks         []Task
	Comments      []Comment
}

// ImportAccountResult counts what a restore created and what it skipped because it already existed.
type ImportAccountResult struct {
	ImportedProjects int
	ImportedSections int
	ImportedTasks    int
	ImportedComments int
	SkippedProjects  int
	SkippedSections  int
	SkippedTasks     int
	SkippedComments  int
}

// ClearAccountResult reports how many user-owned items were soft-deleted during account data reset.
type ClearAccountResult struct {
	DeletedProjects int
	DeletedSections int
	DeletedTasks    int
}
