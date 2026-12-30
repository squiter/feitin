package tasksdb

import "context"

// Store defines SQLite persistence operations for projects, sections, and tasks.
type Store interface {
	// Projects
	MaybeGetInboxProject(ctx context.Context, ownerUserID string) (*ProjectRow, error)
	CreateProject(ctx context.Context, row ProjectRow, codePrefixBase string) error
	GetProjectByID(ctx context.Context, projectID string) (ProjectRow, error)
	ListVisibleProjects(ctx context.Context, userID string, includeShared bool) ([]ProjectRow, error)
	UpdateProject(ctx context.Context, row ProjectRow) error
	SoftDeleteProject(ctx context.Context, projectID string, deletedAtRFC3339 string) error

	// Sections
	CreateSection(ctx context.Context, row SectionRow) error
	GetSectionByID(ctx context.Context, sectionID string) (SectionRow, error)
	ListSectionsByProject(ctx context.Context, projectID string) ([]SectionRow, error)
	UpdateSection(ctx context.Context, row SectionRow) error
	SoftDeleteSection(ctx context.Context, sectionID string, deletedAtRFC3339 string) error

	// Tasks
	CreateTask(ctx context.Context, row TaskRow) (code string, err error)
	GetTaskByID(ctx context.Context, taskID string) (TaskRow, error)
	ListVisibleTasks(
		ctx context.Context,
		userID string,
		includeShared bool,
		maybeProjectID *string,
		maybeMaxDueDate *string,
		onlyWithDueDate bool,
		includeCompleted bool,
	) ([]TaskRow, error)
	UpdateTask(ctx context.Context, row TaskRow) error
	SoftDeleteTask(ctx context.Context, taskID string, deletedAtRFC3339 string) error
	GetDeletedTaskByID(ctx context.Context, taskID string) (TaskRow, error)
	RestoreTask(ctx context.Context, taskID string, updatedAtRFC3339 string) error

	// Task codes
	GetVisibleTaskByCode(ctx context.Context, userID string, code string) (TaskRow, error)
	ListProjectsWithoutCodes(ctx context.Context) ([]ProjectRow, error)
	AssignProjectCodes(ctx context.Context, projectID string, ownerUserID string, codePrefixBase string) error
	ListCodeSequences(ctx context.Context, ownerUserID string) ([]CodeSequenceRow, error)
	ClaimCodePrefix(ctx context.Context, projectID string, ownerUserID string, codePrefix string) error
	RaiseLastTaskNumber(ctx context.Context, ownerUserID string, codePrefix string, lastTaskNumber int) error

	// Comments
	CreateComment(ctx context.Context, row CommentRow) error
	GetCommentByID(ctx context.Context, commentID string) (CommentRow, error)
	ListCommentsByTask(ctx context.Context, taskID string) ([]CommentRow, error)
	UpdateCommentBody(ctx context.Context, commentID string, body string, updatedAtRFC3339 string) error
	SoftDeleteComment(ctx context.Context, commentID string, deletedAtRFC3339 string) error

	// Project sharing
	IsProjectMember(ctx context.Context, projectID string, userID string) (bool, error)
	ListProjectMemberIDs(ctx context.Context, projectID string) ([]string, error)
	ListProjectShares(ctx context.Context, projectID string) (ProjectOwnerRow, []ProjectMemberRow, []ProjectShareInviteRow, error)
	CreateProjectShareInvite(ctx context.Context, row ProjectShareInviteRow) error
	ListPendingProjectShareInvitesByEmail(ctx context.Context, email string) ([]ProjectShareInviteRow, error)
	GetProjectShareInviteByID(ctx context.Context, inviteID string) (ProjectShareInviteRow, error)
	AcceptProjectShareInvite(ctx context.Context, inviteID string, userID string, nowRFC3339 string) (string, error)
	DeclineProjectShareInvite(ctx context.Context, inviteID string, nowRFC3339 string) error
	RevokeProjectShareInvite(ctx context.Context, projectID string, inviteID string, nowRFC3339 string) error
	RemoveProjectMember(ctx context.Context, projectID string, userID string, nowRFC3339 string) error

	// Account deletion
	ListCollaboratorLists(ctx context.Context, ownerUserID string) ([]CollaboratorListRow, error)
	DeleteUser(ctx context.Context, userID string, commentAuthorName string, splits []ProjectSplitRow) (affectedUserIDs []string, err error)

	// Account reset
	ClearUserAccountData(ctx context.Context, ownerUserID string, deletedAtRFC3339 string) (deletedProjects int, deletedSections int, deletedTasks int, err error)
}
