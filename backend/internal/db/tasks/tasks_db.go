package tasksdb

import "context"

// Store defines SQLite persistence operations for projects, sections, and tasks.
type Store interface {
	// Projects
	MaybeGetInboxProject(ctx context.Context, ownerUserID string) (*ProjectRow, error)
	CreateProject(ctx context.Context, row ProjectRow) error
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
	CreateTask(ctx context.Context, row TaskRow) error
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

	// Account reset
	ClearUserAccountData(ctx context.Context, ownerUserID string, deletedAtRFC3339 string) (deletedProjects int, deletedSections int, deletedTasks int, err error)
}
