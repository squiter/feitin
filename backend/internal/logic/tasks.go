package logic

import (
	"strings"
	"time"
	"unicode/utf8"

	domainerrors "github.com/squiter/feitin/backend/internal/errors"
	"github.com/squiter/feitin/backend/internal/models"
)

const (
	MaxProjectNameLength = 100
	MaxSectionNameLength = 100
	MaxTaskTitleLength   = 500
	DefaultInboxName     = "Inbox"
)

// CanAccessSharedProjects reports whether actor participates in the household's shared projects.
func CanAccessSharedProjects(actor models.User) bool {
	return actor.Scope == "" || actor.Scope == models.AccountScopeHousehold
}

// CanCreateProjectWithVisibility enforces that isolated accounts can only create personal projects.
func CanCreateProjectWithVisibility(actor models.User, visibility models.ProjectVisibility) error {
	if visibility == models.ProjectVisibilityShared && !CanAccessSharedProjects(actor) {
		return domainerrors.Wrap(domainerrors.ErrForbidden, "isolated accounts cannot create shared projects")
	}
	return nil
}

// CanAccessProject reports whether actor is permitted to read or mutate project.
func CanAccessProject(project models.Project, actor models.User) bool {
	if project.MaybeDeletedAt != nil {
		return false
	}
	if project.OwnerUserID == actor.ID {
		return true
	}
	return project.Visibility == models.ProjectVisibilityShared && CanAccessSharedProjects(actor)
}

// CanChangeProjectVisibility enforces that only the project owner can change visibility,
// Inbox stays personal, and isolated accounts cannot promote projects to shared.
func CanChangeProjectVisibility(project models.Project, actor models.User, next models.ProjectVisibility) error {
	if !CanAccessProject(project, actor) {
		return domainerrors.Wrap(domainerrors.ErrNotFound, "project not found")
	}
	if project.IsInbox && next != models.ProjectVisibilityPersonal {
		return domainerrors.Wrap(domainerrors.ErrForbidden, "inbox project must remain personal")
	}
	if next == models.ProjectVisibilityShared && !CanAccessSharedProjects(actor) {
		return domainerrors.Wrap(domainerrors.ErrForbidden, "isolated accounts cannot share projects")
	}
	if project.Visibility != next && project.OwnerUserID != actor.ID {
		return domainerrors.Wrap(domainerrors.ErrForbidden, "only the project owner can change project visibility")
	}
	return nil
}

// CanDeleteProject enforces that Inbox projects cannot be deleted and only the owner may delete a project.
func CanDeleteProject(project models.Project, actor models.User) error {
	if !CanAccessProject(project, actor) {
		return domainerrors.Wrap(domainerrors.ErrNotFound, "project not found")
	}
	if project.IsInbox {
		return domainerrors.Wrap(domainerrors.ErrForbidden, "inbox project cannot be deleted")
	}
	if project.OwnerUserID != actor.ID {
		return domainerrors.Wrap(domainerrors.ErrForbidden, "only the project owner can delete this project")
	}
	return nil
}

// CanManageProjectMetadata enforces that only the project owner can rename or update project metadata.
func CanManageProjectMetadata(project models.Project, actor models.User) error {
	if project.MaybeDeletedAt != nil {
		return domainerrors.Wrap(domainerrors.ErrNotFound, "project not found")
	}
	if project.OwnerUserID != actor.ID {
		return domainerrors.Wrap(domainerrors.ErrForbidden, "only the project owner can update this project")
	}
	return nil
}

// CanShareProject enforces that only the project owner can share a non-inbox project.
func CanShareProject(project models.Project, actor models.User) error {
	if project.MaybeDeletedAt != nil {
		return domainerrors.Wrap(domainerrors.ErrNotFound, "project not found")
	}
	if project.OwnerUserID != actor.ID {
		return domainerrors.Wrap(domainerrors.ErrForbidden, "only the project owner can share this project")
	}
	if project.IsInbox {
		return domainerrors.Wrap(domainerrors.ErrForbidden, "inbox project cannot be shared")
	}
	return nil
}

// CanRemoveProjectMember enforces that the owner can remove any member and a member can leave.
func CanRemoveProjectMember(project models.Project, actor models.User, targetUserID string) error {
	if project.MaybeDeletedAt != nil {
		return domainerrors.Wrap(domainerrors.ErrNotFound, "project not found")
	}
	if project.OwnerUserID == actor.ID || actor.ID == targetUserID {
		return nil
	}
	return domainerrors.Wrap(domainerrors.ErrForbidden, "only the project owner can remove members")
}

// CanCreateAccountInvite checks whether actor has remaining invite quota and returns the remaining quota after creating one invite (-1 for admin).
func CanCreateAccountInvite(actor models.User, createdCount int) (int, error) {
	if actor.Role == models.UserRoleAdmin {
		return -1, nil
	}
	if createdCount >= actor.InviteQuota {
		return 0, domainerrors.Wrap(domainerrors.ErrForbidden, "invite quota exhausted")
	}
	return actor.InviteQuota - createdCount - 1, nil
}

// ValidateProjectName trims and validates a project name.
func ValidateProjectName(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	n := utf8.RuneCountInString(trimmed)
	if n == 0 {
		return "", domainerrors.Wrap(domainerrors.ErrInvalidInput, "project name is required")
	}
	if n > MaxProjectNameLength {
		return "", domainerrors.Wrap(domainerrors.ErrInvalidInput, "project name must be at most 100 characters")
	}
	return trimmed, nil
}

// ValidateProjectVisibility checks that visibility is personal or shared.
func ValidateProjectVisibility(vis models.ProjectVisibility) (models.ProjectVisibility, error) {
	switch vis {
	case models.ProjectVisibilityPersonal, models.ProjectVisibilityShared:
		return vis, nil
	case "":
		return models.ProjectVisibilityPersonal, nil
	default:
		return "", domainerrors.Wrap(domainerrors.ErrInvalidInput, "visibility must be 'personal' or 'shared'")
	}
}

// ValidateSectionName trims and validates a section name.
func ValidateSectionName(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	n := utf8.RuneCountInString(trimmed)
	if n == 0 {
		return "", domainerrors.Wrap(domainerrors.ErrInvalidInput, "section name is required")
	}
	if n > MaxSectionNameLength {
		return "", domainerrors.Wrap(domainerrors.ErrInvalidInput, "section name must be at most 100 characters")
	}
	return trimmed, nil
}

// ValidateTaskTitle trims and validates a task title.
func ValidateTaskTitle(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	n := utf8.RuneCountInString(trimmed)
	if n == 0 {
		return "", domainerrors.Wrap(domainerrors.ErrInvalidInput, "task title is required")
	}
	if n > MaxTaskTitleLength {
		return "", domainerrors.Wrap(domainerrors.ErrInvalidInput, "task title must be at most 500 characters")
	}
	return trimmed, nil
}

// ValidateDueDateAndTime validates optional YYYY-MM-DD due date and HH:MM due time.
// due_time requires due_date to be present.
func ValidateDueDateAndTime(maybeDueDate, maybeDueTime *string) (*string, *string, error) {
	var cleanDate *string
	if maybeDueDate != nil && strings.TrimSpace(*maybeDueDate) != "" {
		raw := strings.TrimSpace(*maybeDueDate)
		parsed, err := time.Parse(time.DateOnly, raw)
		if err != nil || parsed.Format(time.DateOnly) != raw {
			return nil, nil, domainerrors.Wrap(domainerrors.ErrInvalidInput, "due_date must be YYYY-MM-DD")
		}
		cleanDate = &raw
	}

	var cleanTime *string
	if maybeDueTime != nil && strings.TrimSpace(*maybeDueTime) != "" {
		if cleanDate == nil {
			return nil, nil, domainerrors.Wrap(domainerrors.ErrInvalidInput, "due_time requires due_date")
		}
		raw := strings.TrimSpace(*maybeDueTime)
		parsed, err := time.Parse("15:04", raw)
		if err != nil || parsed.Format("15:04") != raw {
			return nil, nil, domainerrors.Wrap(domainerrors.ErrInvalidInput, "due_time must be HH:MM (24-hour)")
		}
		cleanTime = &raw
	}

	return cleanDate, cleanTime, nil
}

// NewInboxProject constructs a user's default personal Inbox project.
func NewInboxProject(id, ownerUserID string, now time.Time) models.Project {
	utcNow := now.UTC()
	return models.Project{
		ID:          id,
		OwnerUserID: ownerUserID,
		Name:        DefaultInboxName,
		Visibility:  models.ProjectVisibilityPersonal,
		IsInbox:     true,
		SortOrder:   0,
		CreatedAt:   utcNow,
		UpdatedAt:   utcNow,
	}
}

// NewProject constructs a validated domain Project.
func NewProject(
	id string,
	ownerUserID string,
	name string,
	visibility models.ProjectVisibility,
	color string,
	sortOrder int,
	now time.Time,
) models.Project {
	utcNow := now.UTC()
	return models.Project{
		ID:          id,
		OwnerUserID: ownerUserID,
		Name:        name,
		Visibility:  visibility,
		IsInbox:     false,
		Color:       strings.TrimSpace(color),
		SortOrder:   sortOrder,
		CreatedAt:   utcNow,
		UpdatedAt:   utcNow,
	}
}

// NewSection constructs a validated domain Section.
func NewSection(id, projectID, name string, sortOrder int, now time.Time) models.Section {
	utcNow := now.UTC()
	return models.Section{
		ID:        id,
		ProjectID: projectID,
		Name:      name,
		SortOrder: sortOrder,
		CreatedAt: utcNow,
		UpdatedAt: utcNow,
	}
}

const (
	DefaultTaskPriority    = 4
	MaxTaskLabels          = 10
	MaxTaskLabelLength     = 32
	MaxTaskDescriptionLen  = 4000
)

// ValidateTaskDescription trims trailing whitespace and enforces a reasonable max length.
func ValidateTaskDescription(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if utf8.RuneCountInString(trimmed) > MaxTaskDescriptionLen {
		return "", domainerrors.Wrap(domainerrors.ErrInvalidInput, "description must be 4000 characters or fewer")
	}
	return trimmed, nil
}

// ValidateDeadlineDate validates an optional YYYY-MM-DD deadline date.
func ValidateDeadlineDate(maybeDeadline *string) (*string, error) {
	if maybeDeadline == nil {
		return nil, nil
	}
	d := strings.TrimSpace(*maybeDeadline)
	if d == "" {
		return nil, nil
	}
	if _, err := time.Parse("2006-01-02", d); err != nil {
		return nil, domainerrors.Wrap(domainerrors.ErrInvalidInput, "deadline_date must be YYYY-MM-DD")
	}
	return &d, nil
}

// ValidatePriority validates task priority (1=P1 highest .. 4=P4 default; 0 defaults to 4).
func ValidatePriority(p int) (int, error) {
	if p == 0 {
		return DefaultTaskPriority, nil
	}
	if p < 1 || p > 4 {
		return 0, domainerrors.Wrap(domainerrors.ErrInvalidInput, "priority must be between 1 and 4")
	}
	return p, nil
}

// NormalizeLabels trims, strips leading '@', lowercases, deduplicates, and validates task labels.
func NormalizeLabels(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return []string{}, nil
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		clean := strings.TrimSpace(item)
		clean = strings.TrimPrefix(clean, "@")
		clean = strings.ToLower(strings.TrimSpace(clean))
		if clean == "" {
			continue
		}
		if strings.ContainsAny(clean, " \t\r\n") {
			return nil, domainerrors.Wrap(domainerrors.ErrInvalidInput, "label cannot contain whitespace")
		}
		if utf8.RuneCountInString(clean) > MaxTaskLabelLength {
			return nil, domainerrors.Wrap(domainerrors.ErrInvalidInput, "label must be 32 characters or fewer")
		}
		if _, dup := seen[clean]; dup {
			continue
		}
		seen[clean] = struct{}{}
		out = append(out, clean)
		if len(out) > MaxTaskLabels {
			return nil, domainerrors.Wrap(domainerrors.ErrInvalidInput, "task cannot have more than 10 labels")
		}
	}
	return out, nil
}

// NewTask constructs a validated domain Task.
func NewTask(
	id string,
	projectID string,
	maybeSectionID *string,
	createdByUserID string,
	title string,
	priority int,
	labels []string,
	maybeDueDate *string,
	maybeDueTime *string,
	maybeRecurrence *models.RecurrenceRule,
	sortOrder int,
	now time.Time,
) models.Task {
	utcNow := now.UTC()
	if priority < 1 || priority > 4 {
		priority = DefaultTaskPriority
	}
	if labels == nil {
		labels = []string{}
	}
	return models.Task{
		ID:              id,
		ProjectID:       projectID,
		MaybeSectionID:  maybeSectionID,
		CreatedByUserID: createdByUserID,
		Title:           title,
		Priority:        priority,
		Labels:          labels,
		MaybeDueDate:    maybeDueDate,
		MaybeDueTime:    maybeDueTime,
		MaybeRecurrence: maybeRecurrence,
		SortOrder:       sortOrder,
		CreatedAt:       utcNow,
		UpdatedAt:       utcNow,
	}
}

// ApplyTaskCompletion returns the updated Task after completing it at completedAt.
// Non-recurring tasks get MaybeCompletedAt stamped.
// Recurring tasks advance MaybeDueDate to the next occurrence and remain open (MaybeCompletedAt == nil).
func ApplyTaskCompletion(task models.Task, completedAt time.Time) (models.Task, error) {
	utcNow := completedAt.UTC()
	updated := task
	updated.UpdatedAt = utcNow

	if task.MaybeRecurrence == nil {
		updated.MaybeCompletedAt = &utcNow
		return updated, nil
	}

	nextDate, err := ComputeNextDueDate(*task.MaybeRecurrence, task.MaybeDueDate, utcNow)
	if err != nil {
		return models.Task{}, err
	}
	updated.MaybeDueDate = &nextDate
	updated.MaybeCompletedAt = nil
	return updated, nil
}
