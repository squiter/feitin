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

// CollaboratorListRow is a list where a collaborator has tasks of their own.
type CollaboratorListRow struct {
	CollaboratorUserID string
	ProjectID          string
	Name               string
	Color              string
	SortOrder          int
}

// ProjectSplitRow moves the tasks NewProject's owner created in SourceProjectID to NewProject.
type ProjectSplitRow struct {
	SourceProjectID string
	NewProject      ProjectRow
	CodePrefixBase  string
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
	Code                    string // CreateTask keeps it when free and assigns the next one otherwise; updates ignore it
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

// CodeSequenceRow is the code prefix and last task number of a project.
type CodeSequenceRow struct {
	ProjectID      string
	CodePrefix     string
	LastTaskNumber int
}

// CommentRow represents a persisted record in the task_comments table.
type CommentRow struct {
	ID                string
	TaskID            string
	MaybeAuthorUserID *string
	AuthorName        string
	Body              string
	CreatedAt         string
	UpdatedAt         string
	MaybeDeletedAt    *string
}

// ProjectOwnerRow represents a project owner's summary fields.
type ProjectOwnerRow struct {
	UserID      string
	Email       string
	DisplayName string
}

// ProjectMemberRow represents a persisted record in project_members joined with user details.
type ProjectMemberRow struct {
	ProjectID   string
	UserID      string
	Email       string
	DisplayName string
	Role        string
	CreatedAt   string
}

// ProjectShareInviteRow represents a persisted record in project_share_invites joined with project/inviter details.
type ProjectShareInviteRow struct {
	ID               string
	ProjectID        string
	ProjectName      string
	ProjectColor     string
	InvitedByUserID  string
	InvitedByName    string
	InvitedByEmail   string
	InviteeEmail     string
	Status           string
	CreatedAt        string
	MaybeRespondedAt *string
}
