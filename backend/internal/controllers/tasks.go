package controllers

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/squiter/feitin/backend/internal/adapters"
	authdb "github.com/squiter/feitin/backend/internal/db/auth"
	remindersdb "github.com/squiter/feitin/backend/internal/db/reminders"
	tasksdb "github.com/squiter/feitin/backend/internal/db/tasks"
	domainerrors "github.com/squiter/feitin/backend/internal/errors"
	"github.com/squiter/feitin/backend/internal/logic"
	"github.com/squiter/feitin/backend/internal/models"
)

// TaskDeps bundles dependencies injected into stateless task/project/section controllers.
type TaskDeps struct {
	Store         tasksdb.Store
	AuthStore     authdb.Store
	ReminderStore remindersdb.Store
	Location      *time.Location
	WriteLock     *sync.Mutex
	Publisher     SyncPublisher
	SeqReader     func(ctx context.Context) (int64, error)
	Now           func() time.Time
	NewID         func() string
}

// NewTaskDeps builds TaskDeps with production defaults.
func NewTaskDeps(store tasksdb.Store) TaskDeps {
	return TaskDeps{
		Store:     store,
		WriteLock: &sync.Mutex{},
		Now:       func() time.Time { return time.Now().UTC() },
		NewID:     func() string { return uuid.NewString() },
	}
}

func (d TaskDeps) lockWrite() func() {
	if d.WriteLock == nil {
		return func() {}
	}
	d.WriteLock.Lock()
	return d.WriteLock.Unlock
}

func (d TaskDeps) location() *time.Location {
	if d.Location != nil {
		return d.Location
	}
	return time.Local
}

// syncAutoReminder keeps a task's single automatic reminder (is_auto = true) aligned with
// its current due_date + due_time. Manual reminders are never touched.
func syncAutoReminder(ctx context.Context, actor models.User, task models.Task, deps TaskDeps) {
	if deps.ReminderStore == nil {
		return
	}
	now := deps.now()
	nowRFC3339 := now.Format(time.RFC3339)
	if task.MaybeCompletedAt != nil {
		_ = deps.ReminderStore.SoftDeletePendingAutoReminders(ctx, task.ID, actor.ID, nowRFC3339)
		return
	}
	remindAt, ok := logic.ComputeAutoRemindAt(task.MaybeDueDate, task.MaybeDueTime, deps.location(), now)
	if !ok {
		_ = deps.ReminderStore.SoftDeletePendingAutoReminders(ctx, task.ID, actor.ID, nowRFC3339)
		return
	}
	targetRFC3339 := remindAt.Format(time.RFC3339)
	existing, err := deps.ReminderStore.ListRemindersByTask(ctx, task.ID, actor.ID)
	if err == nil {
		for _, row := range existing {
			if row.MaybeSentAt == nil && row.RemindAt == targetRFC3339 {
				return
			}
		}
	}
	_ = deps.ReminderStore.SoftDeletePendingAutoReminders(ctx, task.ID, actor.ID, nowRFC3339)
	reminder := logic.NewReminder(deps.newID(), task.ID, actor.ID, remindAt, now)
	reminder.IsAuto = true
	_ = deps.ReminderStore.CreateReminder(ctx, adapters.ReminderModelToRow(reminder))
}

func (d TaskDeps) notifySync(ctx context.Context, visibility models.ProjectVisibility, ownerUserID string) {
	if d.Publisher == nil {
		return
	}
	var seq int64
	if d.SeqReader != nil {
		if s, err := d.SeqReader(ctx); err == nil {
			seq = s
		}
	}
	d.Publisher.PublishSyncCursor(seq, visibility, ownerUserID)
}

// EnsureInboxProject returns the actor's personal Inbox project, creating it idempotently if absent.
func EnsureInboxProject(ctx context.Context, actor models.User, deps TaskDeps) (models.Project, error) {
	maybeRow, err := deps.Store.MaybeGetInboxProject(ctx, actor.ID)
	if err != nil {
		return models.Project{}, err
	}
	if maybeRow != nil {
		return adapters.ProjectRowToModel(*maybeRow)
	}

	inbox := logic.NewInboxProject(deps.newID(), actor.ID, deps.now())
	if err := deps.Store.CreateProject(ctx, adapters.ProjectModelToRow(inbox), logic.TaskCodePrefix(inbox.Name)); err != nil {
		// Handle concurrent creation cleanly via unique index.
		maybeExisting, lookupErr := deps.Store.MaybeGetInboxProject(ctx, actor.ID)
		if lookupErr == nil && maybeExisting != nil {
			return adapters.ProjectRowToModel(*maybeExisting)
		}
		return models.Project{}, err
	}
	return inbox, nil
}

// ListProjects ensures the actor has an Inbox and returns all visible projects (personal + shared).
func ListProjects(ctx context.Context, actor models.User, deps TaskDeps) ([]models.Project, error) {
	if _, err := EnsureInboxProject(ctx, actor, deps); err != nil {
		return nil, err
	}
	rows, err := deps.Store.ListVisibleProjects(ctx, actor.ID, logic.CanAccessSharedProjects(actor))
	if err != nil {
		return nil, err
	}
	out := make([]models.Project, 0, len(rows))
	for _, row := range rows {
		p, err := adapters.ProjectRowToModel(row)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// CreateProject creates a personal or shared project owned by actor.
func CreateProject(ctx context.Context, actor models.User, input models.CreateProjectInput, deps TaskDeps) (models.Project, error) {
	name, err := logic.ValidateProjectName(input.Name)
	if err != nil {
		return models.Project{}, err
	}
	visibility, err := logic.ValidateProjectVisibility(input.Visibility)
	if err != nil {
		return models.Project{}, err
	}
	if err := logic.CanCreateProjectWithVisibility(actor, visibility); err != nil {
		return models.Project{}, err
	}

	unlock := deps.lockWrite()
	project := logic.NewProject(deps.newID(), actor.ID, name, visibility, input.Color, input.SortOrder, deps.now())
	err = deps.Store.CreateProject(ctx, adapters.ProjectModelToRow(project), logic.TaskCodePrefix(project.Name))
	unlock()
	if err != nil {
		return models.Project{}, err
	}
	deps.notifySync(ctx, project.Visibility, project.OwnerUserID)
	return project, nil
}

// UpdateProject applies partial updates to a visible project atomically.
func UpdateProject(ctx context.Context, actor models.User, projectID string, input models.UpdateProjectInput, deps TaskDeps) (models.Project, error) {
	unlock := deps.lockWrite()
	defer unlock()

	project, err := getAccessibleProject(ctx, actor, projectID, deps)
	if err != nil {
		return models.Project{}, err
	}
	if err := logic.CanManageProjectMetadata(project, actor); err != nil {
		return models.Project{}, err
	}
	prevVisibility := project.Visibility

	if input.MaybeName != nil {
		name, err := logic.ValidateProjectName(*input.MaybeName)
		if err != nil {
			return models.Project{}, err
		}
		project.Name = name
	}
	if input.MaybeVisibility != nil {
		vis, err := logic.ValidateProjectVisibility(*input.MaybeVisibility)
		if err != nil {
			return models.Project{}, err
		}
		if err := logic.CanChangeProjectVisibility(project, actor, vis); err != nil {
			return models.Project{}, err
		}
		project.Visibility = vis
	}
	if input.MaybeColor != nil {
		project.Color = strings.TrimSpace(*input.MaybeColor)
	}
	if input.MaybeSortOrder != nil {
		project.SortOrder = *input.MaybeSortOrder
	}
	project.UpdatedAt = deps.now()

	if err := deps.Store.UpdateProject(ctx, adapters.ProjectModelToRow(project)); err != nil {
		return models.Project{}, err
	}
	// If visibility downgraded from shared -> personal, nudge shared subscribers so they pull the revocation.
	notifyVis := project.Visibility
	if prevVisibility == models.ProjectVisibilityShared {
		notifyVis = models.ProjectVisibilityShared
	}
	deps.notifySync(ctx, notifyVis, project.OwnerUserID)
	return project, nil
}

// DeleteProject soft-deletes a non-inbox project (and its sections/tasks) if owned by actor.
func DeleteProject(ctx context.Context, actor models.User, projectID string, deps TaskDeps) error {
	unlock := deps.lockWrite()
	defer unlock()

	project, err := getAccessibleProject(ctx, actor, projectID, deps)
	if err != nil {
		return err
	}
	if err := logic.CanDeleteProject(project, actor); err != nil {
		return err
	}
	if err := deps.Store.SoftDeleteProject(ctx, project.ID, deps.now().Format(time.RFC3339)); err != nil {
		return err
	}
	deps.notifySync(ctx, project.Visibility, project.OwnerUserID)
	return nil
}

// ListSections returns active sections inside an accessible project.
func ListSections(ctx context.Context, actor models.User, projectID string, deps TaskDeps) ([]models.Section, error) {
	if _, err := getAccessibleProject(ctx, actor, projectID, deps); err != nil {
		return nil, err
	}
	rows, err := deps.Store.ListSectionsByProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	out := make([]models.Section, 0, len(rows))
	for _, row := range rows {
		s, err := adapters.SectionRowToModel(row)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

// CreateSection creates a section inside an accessible project.
func CreateSection(ctx context.Context, actor models.User, input models.CreateSectionInput, deps TaskDeps) (models.Section, error) {
	unlock := deps.lockWrite()
	defer unlock()

	proj, err := getAccessibleProject(ctx, actor, input.ProjectID, deps)
	if err != nil {
		return models.Section{}, err
	}
	name, err := logic.ValidateSectionName(input.Name)
	if err != nil {
		return models.Section{}, err
	}
	section := logic.NewSection(deps.newID(), input.ProjectID, name, input.SortOrder, deps.now())
	if err := deps.Store.CreateSection(ctx, adapters.SectionModelToRow(section)); err != nil {
		return models.Section{}, err
	}
	deps.notifySync(ctx, proj.Visibility, proj.OwnerUserID)
	return section, nil
}

// UpdateSection applies partial updates to a section inside an accessible project.
func UpdateSection(ctx context.Context, actor models.User, sectionID string, input models.UpdateSectionInput, deps TaskDeps) (models.Section, error) {
	unlock := deps.lockWrite()
	defer unlock()

	section, err := getAccessibleSection(ctx, actor, sectionID, deps)
	if err != nil {
		return models.Section{}, err
	}
	proj, err := getAccessibleProject(ctx, actor, section.ProjectID, deps)
	if err != nil {
		return models.Section{}, err
	}
	if input.MaybeName != nil {
		name, err := logic.ValidateSectionName(*input.MaybeName)
		if err != nil {
			return models.Section{}, err
		}
		section.Name = name
	}
	if input.MaybeSortOrder != nil {
		section.SortOrder = *input.MaybeSortOrder
	}
	section.UpdatedAt = deps.now()

	if err := deps.Store.UpdateSection(ctx, adapters.SectionModelToRow(section)); err != nil {
		return models.Section{}, err
	}
	deps.notifySync(ctx, proj.Visibility, proj.OwnerUserID)
	return section, nil
}

// DeleteSection soft-deletes a section inside an accessible project, keeping its tasks in the project.
func DeleteSection(ctx context.Context, actor models.User, sectionID string, deps TaskDeps) error {
	unlock := deps.lockWrite()
	defer unlock()

	section, err := getAccessibleSection(ctx, actor, sectionID, deps)
	if err != nil {
		return err
	}
	proj, err := getAccessibleProject(ctx, actor, section.ProjectID, deps)
	if err != nil {
		return err
	}
	if err := deps.Store.SoftDeleteSection(ctx, section.ID, deps.now().Format(time.RFC3339)); err != nil {
		return err
	}
	deps.notifySync(ctx, proj.Visibility, proj.OwnerUserID)
	return nil
}

// CreateTask creates a task inside an accessible project (defaulting to the actor's Inbox).
func CreateTask(ctx context.Context, actor models.User, input models.CreateTaskInput, deps TaskDeps) (models.Task, error) {
	title, err := logic.ValidateTaskTitle(input.Title)
	if err != nil {
		return models.Task{}, err
	}
	description, err := logic.ValidateTaskDescription(input.Description)
	if err != nil {
		return models.Task{}, err
	}
	priority, err := logic.ValidatePriority(input.Priority)
	if err != nil {
		return models.Task{}, err
	}
	labels, err := logic.NormalizeLabels(input.Labels)
	if err != nil {
		return models.Task{}, err
	}
	dueDate, dueTime, err := logic.ValidateDueDateAndTime(input.MaybeDueDate, input.MaybeDueTime)
	if err != nil {
		return models.Task{}, err
	}
	deadlineDate, err := logic.ValidateDeadlineDate(input.MaybeDeadline)
	if err != nil {
		return models.Task{}, err
	}

	var maybeRecurrence *models.RecurrenceRule
	if input.MaybeRecurrence != nil {
		rule, err := logic.ValidateRecurrenceRule(*input.MaybeRecurrence)
		if err != nil {
			return models.Task{}, err
		}
		maybeRecurrence = &rule
	}

	unlock := deps.lockWrite()
	defer unlock()

	var targetProject models.Project
	if input.MaybeProjectID == nil || strings.TrimSpace(*input.MaybeProjectID) == "" {
		inbox, err := EnsureInboxProject(ctx, actor, deps)
		if err != nil {
			return models.Task{}, err
		}
		targetProject = inbox
	} else {
		project, err := getAccessibleProject(ctx, actor, strings.TrimSpace(*input.MaybeProjectID), deps)
		if err != nil {
			return models.Task{}, err
		}
		targetProject = project
	}

	var maybeSectionID *string
	if input.MaybeSectionID != nil && strings.TrimSpace(*input.MaybeSectionID) != "" {
		secID := strings.TrimSpace(*input.MaybeSectionID)
		sec, err := getAccessibleSection(ctx, actor, secID, deps)
		if err != nil {
			return models.Task{}, err
		}
		if sec.ProjectID != targetProject.ID {
			return models.Task{}, domainerrors.Wrap(domainerrors.ErrInvalidInput, "section does not belong to target project")
		}
		maybeSectionID = &sec.ID
	}

	task := logic.NewTask(
		deps.newID(),
		targetProject.ID,
		maybeSectionID,
		actor.ID,
		title,
		priority,
		labels,
		dueDate,
		dueTime,
		maybeRecurrence,
		input.SortOrder,
		deps.now(),
	)
	task.Description = description
	task.MaybeDeadline = deadlineDate
	if input.MaybeCode != nil {
		if maybeCode := logic.MaybeNormalizeTaskCode(*input.MaybeCode); maybeCode != nil {
			task.Code = *maybeCode
		}
	}
	task.Code, err = deps.Store.CreateTask(ctx, adapters.TaskModelToRow(task))
	if err != nil {
		return models.Task{}, err
	}
	syncAutoReminder(ctx, actor, task, deps)
	deps.notifySync(ctx, targetProject.Visibility, targetProject.OwnerUserID)
	return task, nil
}

// GetTask returns a single task if its owning project is accessible to actor.
func GetTask(ctx context.Context, actor models.User, taskID string, deps TaskDeps) (models.Task, error) {
	return getAccessibleTask(ctx, actor, taskID, deps)
}

// ListTasks returns tasks visible to actor filtered by view or project.
func ListTasks(ctx context.Context, actor models.User, filter models.ListTasksFilter, deps TaskDeps) ([]models.Task, error) {
	var (
		maybeProjectID  = filter.MaybeProjectID
		maybeMaxDueDate *string
		onlyWithDueDate bool
	)

	switch strings.ToLower(strings.TrimSpace(filter.View)) {
	case "":
		if maybeProjectID != nil && strings.TrimSpace(*maybeProjectID) != "" {
			project, err := getAccessibleProject(ctx, actor, strings.TrimSpace(*maybeProjectID), deps)
			if err != nil {
				return nil, err
			}
			maybeProjectID = &project.ID
		}
	case "inbox":
		inbox, err := EnsureInboxProject(ctx, actor, deps)
		if err != nil {
			return nil, err
		}
		maybeProjectID = &inbox.ID
	case "today":
		today := deps.now().Format(time.DateOnly)
		maybeMaxDueDate = &today
	case "upcoming":
		onlyWithDueDate = true
	default:
		return nil, domainerrors.Wrap(domainerrors.ErrInvalidInput, "view must be inbox, today, or upcoming")
	}

	rows, err := deps.Store.ListVisibleTasks(
		ctx,
		actor.ID,
		logic.CanAccessSharedProjects(actor),
		maybeProjectID,
		maybeMaxDueDate,
		onlyWithDueDate,
		filter.IncludeCompleted,
	)
	if err != nil {
		return nil, err
	}

	out := make([]models.Task, 0, len(rows))
	for _, row := range rows {
		t, err := adapters.TaskRowToModel(row)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

// UpdateTask applies partial updates (including reschedule and moving between projects/sections) atomically.
func UpdateTask(ctx context.Context, actor models.User, taskID string, input models.UpdateTaskInput, deps TaskDeps) (models.Task, error) {
	unlock := deps.lockWrite()
	defer unlock()

	task, err := getAccessibleTask(ctx, actor, taskID, deps)
	if err != nil {
		return models.Task{}, err
	}

	if input.MaybeTitle != nil {
		title, err := logic.ValidateTaskTitle(*input.MaybeTitle)
		if err != nil {
			return models.Task{}, err
		}
		task.Title = title
	}

	if input.MaybeProjectID != nil {
		targetProject, err := getAccessibleProject(ctx, actor, strings.TrimSpace(*input.MaybeProjectID), deps)
		if err != nil {
			return models.Task{}, err
		}
		if targetProject.ID != task.ProjectID {
			task.ProjectID = targetProject.ID
			task.MaybeSectionID = nil
		}
	}

	if input.ClearSection {
		task.MaybeSectionID = nil
	} else if input.MaybeSectionID != nil {
		sec, err := getAccessibleSection(ctx, actor, strings.TrimSpace(*input.MaybeSectionID), deps)
		if err != nil {
			return models.Task{}, err
		}
		if sec.ProjectID != task.ProjectID {
			return models.Task{}, domainerrors.Wrap(domainerrors.ErrInvalidInput, "section does not belong to target project")
		}
		task.MaybeSectionID = &sec.ID
	}

	if input.ClearDue {
		task.MaybeDueDate = nil
		task.MaybeDueTime = nil
	} else if input.MaybeDueDate != nil || input.MaybeDueTime != nil {
		nextDate := task.MaybeDueDate
		if input.MaybeDueDate != nil {
			nextDate = input.MaybeDueDate
		}
		nextTime := task.MaybeDueTime
		if input.MaybeDueTime != nil {
			nextTime = input.MaybeDueTime
		}
		cleanDate, cleanTime, err := logic.ValidateDueDateAndTime(nextDate, nextTime)
		if err != nil {
			return models.Task{}, err
		}
		task.MaybeDueDate = cleanDate
		task.MaybeDueTime = cleanTime
	}

	if input.ClearRecurrence {
		task.MaybeRecurrence = nil
	} else if input.MaybeRecurrence != nil {
		rule, err := logic.ValidateRecurrenceRule(*input.MaybeRecurrence)
		if err != nil {
			return models.Task{}, err
		}
		task.MaybeRecurrence = &rule
	}

	if input.MaybeDescription != nil {
		desc, err := logic.ValidateTaskDescription(*input.MaybeDescription)
		if err != nil {
			return models.Task{}, err
		}
		task.Description = desc
	}

	if input.ClearDeadline {
		task.MaybeDeadline = nil
	} else if input.MaybeDeadline != nil {
		dl, err := logic.ValidateDeadlineDate(input.MaybeDeadline)
		if err != nil {
			return models.Task{}, err
		}
		task.MaybeDeadline = dl
	}

	if input.MaybePriority != nil {
		priority, err := logic.ValidatePriority(*input.MaybePriority)
		if err != nil {
			return models.Task{}, err
		}
		task.Priority = priority
	}

	if input.MaybeLabels != nil {
		labels, err := logic.NormalizeLabels(*input.MaybeLabels)
		if err != nil {
			return models.Task{}, err
		}
		task.Labels = labels
	}

	if input.MaybeSortOrder != nil {
		task.SortOrder = *input.MaybeSortOrder
	}

	task.UpdatedAt = deps.now()
	if err := deps.Store.UpdateTask(ctx, adapters.TaskModelToRow(task)); err != nil {
		return models.Task{}, err
	}
	if input.ClearDue || input.MaybeDueDate != nil || input.MaybeDueTime != nil {
		syncAutoReminder(ctx, actor, task, deps)
	}
	if proj, projErr := getAccessibleProject(ctx, actor, task.ProjectID, deps); projErr == nil {
		deps.notifySync(ctx, proj.Visibility, proj.OwnerUserID)
	}
	return task, nil
}

// CompleteTask completes a non-recurring task or advances a recurring task to its next occurrence atomically.
func CompleteTask(ctx context.Context, actor models.User, taskID string, deps TaskDeps) (models.Task, error) {
	unlock := deps.lockWrite()
	defer unlock()

	task, err := getAccessibleTask(ctx, actor, taskID, deps)
	if err != nil {
		return models.Task{}, err
	}
	updated, err := logic.ApplyTaskCompletion(task, deps.now())
	if err != nil {
		return models.Task{}, err
	}
	if err := deps.Store.UpdateTask(ctx, adapters.TaskModelToRow(updated)); err != nil {
		return models.Task{}, err
	}
	// If this was a recurring task with a due time, schedule the reminder for its next occurrence.
	if updated.MaybeCompletedAt == nil {
		syncAutoReminder(ctx, actor, updated, deps)
	}
	if proj, projErr := getAccessibleProject(ctx, actor, updated.ProjectID, deps); projErr == nil {
		deps.notifySync(ctx, proj.Visibility, proj.OwnerUserID)
	}
	return updated, nil
}

// ReopenTask clears completed_at on a completed task atomically.
func ReopenTask(ctx context.Context, actor models.User, taskID string, deps TaskDeps) (models.Task, error) {
	unlock := deps.lockWrite()
	defer unlock()

	task, err := getAccessibleTask(ctx, actor, taskID, deps)
	if err != nil {
		return models.Task{}, err
	}
	task.MaybeCompletedAt = nil
	task.UpdatedAt = deps.now()
	if err := deps.Store.UpdateTask(ctx, adapters.TaskModelToRow(task)); err != nil {
		return models.Task{}, err
	}
	if proj, projErr := getAccessibleProject(ctx, actor, task.ProjectID, deps); projErr == nil {
		deps.notifySync(ctx, proj.Visibility, proj.OwnerUserID)
	}
	return task, nil
}

// DeleteTask soft-deletes an accessible task atomically.
func DeleteTask(ctx context.Context, actor models.User, taskID string, deps TaskDeps) error {
	unlock := deps.lockWrite()
	defer unlock()

	task, err := getAccessibleTask(ctx, actor, taskID, deps)
	if err != nil {
		return err
	}
	proj, projErr := getAccessibleProject(ctx, actor, task.ProjectID, deps)
	if err := deps.Store.SoftDeleteTask(ctx, task.ID, deps.now().Format(time.RFC3339)); err != nil {
		return err
	}
	if projErr == nil {
		deps.notifySync(ctx, proj.Visibility, proj.OwnerUserID)
	}
	return nil
}

// RestoreTask brings back a deleted task with its code, comments and reminders.
// A task that is not deleted is returned unchanged.
func RestoreTask(ctx context.Context, actor models.User, taskID string, deps TaskDeps) (models.Task, error) {
	unlock := deps.lockWrite()
	defer unlock()

	row, err := deps.Store.GetDeletedTaskByID(ctx, taskID)
	if errors.Is(err, domainerrors.ErrNotFound) {
		return getAccessibleTask(ctx, actor, taskID, deps)
	}
	if err != nil {
		return models.Task{}, err
	}
	project, err := getAccessibleProject(ctx, actor, row.ProjectID, deps)
	if err != nil {
		return models.Task{}, domainerrors.Wrap(domainerrors.ErrNotFound, "task not found")
	}
	if err := deps.Store.RestoreTask(ctx, row.ID, deps.now().Format(time.RFC3339)); err != nil {
		return models.Task{}, err
	}
	deps.notifySync(ctx, project.Visibility, project.OwnerUserID)
	return getAccessibleTask(ctx, actor, row.ID, deps)
}

// ClearAccountData soft-deletes all non-Inbox projects, sections, tasks, and reminders owned by actor,
// preserving actor's account, Inbox project, and every other user's data.
func ClearAccountData(ctx context.Context, actor models.User, deps TaskDeps) (models.ClearAccountResult, error) {
	unlock := deps.lockWrite()
	defer unlock()

	delProjs, delSecs, delTasks, err := deps.Store.ClearUserAccountData(ctx, actor.ID, deps.now().Format(time.RFC3339))
	if err != nil {
		return models.ClearAccountResult{}, err
	}
	notifyVis := models.ProjectVisibilityPersonal
	if logic.CanAccessSharedProjects(actor) {
		notifyVis = models.ProjectVisibilityShared
	}
	deps.notifySync(ctx, notifyVis, actor.ID)
	return models.ClearAccountResult{
		DeletedProjects: delProjs,
		DeletedSections: delSecs,
		DeletedTasks:    delTasks,
	}, nil
}

func getAccessibleProject(ctx context.Context, actor models.User, projectID string, deps TaskDeps) (models.Project, error) {
	row, err := deps.Store.GetProjectByID(ctx, projectID)
	if err != nil {
		return models.Project{}, err
	}
	project, err := adapters.ProjectRowToModel(row)
	if err != nil {
		return models.Project{}, err
	}
	if project.MaybeDeletedAt != nil {
		return models.Project{}, domainerrors.Wrap(domainerrors.ErrNotFound, "project not found")
	}
	if project.OwnerUserID == actor.ID {
		return project, nil
	}
	if project.Visibility != models.ProjectVisibilityShared {
		return models.Project{}, domainerrors.Wrap(domainerrors.ErrNotFound, "project not found")
	}
	isMember, err := deps.Store.IsProjectMember(ctx, project.ID, actor.ID)
	if err != nil {
		return models.Project{}, err
	}
	if !isMember {
		return models.Project{}, domainerrors.Wrap(domainerrors.ErrNotFound, "project not found")
	}
	return project, nil
}

func getAccessibleSection(ctx context.Context, actor models.User, sectionID string, deps TaskDeps) (models.Section, error) {
	row, err := deps.Store.GetSectionByID(ctx, sectionID)
	if err != nil {
		return models.Section{}, err
	}
	section, err := adapters.SectionRowToModel(row)
	if err != nil {
		return models.Section{}, err
	}
	if _, err := getAccessibleProject(ctx, actor, section.ProjectID, deps); err != nil {
		return models.Section{}, domainerrors.Wrap(domainerrors.ErrNotFound, "section not found")
	}
	return section, nil
}

// getAccessibleTask finds a task by ID or, when there is none, by its code (FED-01).
func getAccessibleTask(ctx context.Context, actor models.User, taskRef string, deps TaskDeps) (models.Task, error) {
	row, err := deps.Store.GetTaskByID(ctx, taskRef)
	if errors.Is(err, domainerrors.ErrNotFound) {
		if maybeCode := logic.MaybeNormalizeTaskCode(taskRef); maybeCode != nil {
			row, err = deps.Store.GetVisibleTaskByCode(ctx, actor.ID, *maybeCode)
		}
	}
	if err != nil {
		return models.Task{}, err
	}
	task, err := adapters.TaskRowToModel(row)
	if err != nil {
		return models.Task{}, err
	}
	if _, err := getAccessibleProject(ctx, actor, task.ProjectID, deps); err != nil {
		return models.Task{}, domainerrors.Wrap(domainerrors.ErrNotFound, "task not found")
	}
	return task, nil
}

func (d TaskDeps) now() time.Time {
	if d.Now != nil {
		return d.Now().UTC()
	}
	return time.Now().UTC()
}

func (d TaskDeps) newID() string {
	if d.NewID != nil {
		return d.NewID()
	}
	return uuid.NewString()
}

// ListProjectShares returns the owner, active collaborators, and pending invites for an accessible project.
func ListProjectShares(ctx context.Context, actor models.User, projectID string, deps TaskDeps) (models.ProjectSharesSummary, error) {
	if _, err := getAccessibleProject(ctx, actor, projectID, deps); err != nil {
		return models.ProjectSharesSummary{}, err
	}
	ownerRow, memberRows, inviteRows, err := deps.Store.ListProjectShares(ctx, projectID)
	if err != nil {
		return models.ProjectSharesSummary{}, err
	}
	members := make([]models.ProjectMember, 0, len(memberRows))
	for _, r := range memberRows {
		m, err := adapters.ProjectMemberFromRow(r)
		if err != nil {
			return models.ProjectSharesSummary{}, err
		}
		members = append(members, m)
	}
	invites := make([]models.ProjectShareInvite, 0, len(inviteRows))
	for _, r := range inviteRows {
		inv, err := adapters.ProjectShareInviteFromRow(r)
		if err != nil {
			return models.ProjectSharesSummary{}, err
		}
		invites = append(invites, inv)
	}
	return models.ProjectSharesSummary{
		Owner:          adapters.ProjectOwnerFromRow(ownerRow),
		Members:        members,
		PendingInvites: invites,
	}, nil
}

// ShareProject invites an existing user to collaborate on a project or generates an account invite link bound to the project.
func ShareProject(
	ctx context.Context,
	actor models.User,
	projectID string,
	rawEmail string,
	publicURL string,
	deps TaskDeps,
) (models.ShareProjectResult, error) {
	project, err := getAccessibleProject(ctx, actor, projectID, deps)
	if err != nil {
		return models.ShareProjectResult{}, err
	}
	if err := logic.CanShareProject(project, actor); err != nil {
		return models.ShareProjectResult{}, err
	}
	email, err := logic.NormalizeEmail(rawEmail)
	if err != nil {
		return models.ShareProjectResult{}, err
	}
	if strings.EqualFold(email, actor.Email) {
		return models.ShareProjectResult{}, domainerrors.Wrap(domainerrors.ErrInvalidInput, "cannot share a project with yourself")
	}

	existingUser, err := deps.AuthStore.MaybeGetUserByEmail(ctx, email)
	if err != nil {
		return models.ShareProjectResult{}, err
	}

	now := deps.now()
	nowStr := now.UTC().Format(time.RFC3339)

	if existingUser != nil {
		isMember, err := deps.Store.IsProjectMember(ctx, project.ID, existingUser.ID)
		if err != nil {
			return models.ShareProjectResult{}, err
		}
		if isMember {
			return models.ShareProjectResult{}, domainerrors.Wrap(domainerrors.ErrConflict, "user is already a member of this project")
		}
		row := tasksdb.ProjectShareInviteRow{
			ID:              deps.newID(),
			ProjectID:       project.ID,
			ProjectName:     project.Name,
			ProjectColor:    project.Color,
			InvitedByUserID: actor.ID,
			InvitedByName:   actor.DisplayName,
			InvitedByEmail:  actor.Email,
			InviteeEmail:    email,
			Status:          string(models.ProjectShareInviteStatusPending),
			CreatedAt:       nowStr,
		}
		if err := deps.Store.CreateProjectShareInvite(ctx, row); err != nil {
			return models.ShareProjectResult{}, err
		}
		inv, err := adapters.ProjectShareInviteFromRow(row)
		if err != nil {
			return models.ShareProjectResult{}, err
		}
		return models.ShareProjectResult{
			Kind:        "project_invite",
			MaybeInvite: &inv,
		}, nil
	}

	createdCount, err := deps.AuthStore.CountInvitesByUser(ctx, actor.ID)
	if err != nil {
		return models.ShareProjectResult{}, err
	}
	remainingQuota, err := logic.CanCreateAccountInvite(actor, createdCount)
	if err != nil {
		return models.ShareProjectResult{}, err
	}

	rawBytes := make([]byte, 32)
	if _, err := rand.Read(rawBytes); err != nil {
		return models.ShareProjectResult{}, err
	}
	rawToken, err := logic.EncodeOpaqueToken(rawBytes)
	if err != nil {
		return models.ShareProjectResult{}, err
	}
	tokenHash := logic.HashToken(rawToken)
	expiresAt := now.Add(7 * 24 * time.Hour).UTC()
	invite := models.Invite{
		ID:              deps.newID(),
		TokenHash:       tokenHash,
		CreatedByUserID: actor.ID,
		Scope:           models.AccountScopeIsolated,
		MaybeProjectID:  &project.ID,
		ExpiresAt:       expiresAt,
		CreatedAt:       now,
	}
	if err := deps.AuthStore.CreateInvite(ctx, adapters.InviteModelToRow(invite)); err != nil {
		return models.ShareProjectResult{}, err
	}
	inviteURL := strings.TrimRight(publicURL, "/") + "/register?invite=" + rawToken
	return models.ShareProjectResult{
		Kind:                  "account_invite",
		MaybeAccountInviteURL: &inviteURL,
		MaybeAccountToken:     &rawToken,
		MaybeAccountExpiresAt: &expiresAt,
		MaybeRemainingQuota:   &remainingQuota,
	}, nil
}

// RemoveProjectMember removes a collaborator from a project (or allows a collaborator to leave).
func RemoveProjectMember(ctx context.Context, actor models.User, projectID string, targetUserID string, deps TaskDeps) error {
	project, err := getAccessibleProject(ctx, actor, projectID, deps)
	if err != nil {
		return err
	}
	if err := logic.CanRemoveProjectMember(project, actor, targetUserID); err != nil {
		return err
	}
	if targetUserID == project.OwnerUserID {
		return domainerrors.Wrap(domainerrors.ErrForbidden, "project owner cannot be removed")
	}
	if err := deps.Store.RemoveProjectMember(ctx, project.ID, targetUserID, deps.now().UTC().Format(time.RFC3339)); err != nil {
		return err
	}
	deps.notifySync(ctx, models.ProjectVisibilityShared, project.OwnerUserID)
	return nil
}

// RevokeProjectShareInvite revokes a pending project share invite. Only the project owner may revoke.
func RevokeProjectShareInvite(ctx context.Context, actor models.User, projectID string, inviteID string, deps TaskDeps) error {
	project, err := getAccessibleProject(ctx, actor, projectID, deps)
	if err != nil {
		return err
	}
	if err := logic.CanShareProject(project, actor); err != nil {
		return err
	}
	return deps.Store.RevokeProjectShareInvite(ctx, project.ID, inviteID, deps.now().UTC().Format(time.RFC3339))
}

// ListPendingProjectInvites lists all pending project share invites addressed to actor's email.
func ListPendingProjectInvites(ctx context.Context, actor models.User, deps TaskDeps) ([]models.ProjectShareInvite, error) {
	rows, err := deps.Store.ListPendingProjectShareInvitesByEmail(ctx, actor.Email)
	if err != nil {
		return nil, err
	}
	out := make([]models.ProjectShareInvite, 0, len(rows))
	for _, r := range rows {
		inv, err := adapters.ProjectShareInviteFromRow(r)
		if err != nil {
			return nil, err
		}
		out = append(out, inv)
	}
	return out, nil
}

// AcceptProjectShareInvite accepts a pending project share invite addressed to actor.
func AcceptProjectShareInvite(ctx context.Context, actor models.User, inviteID string, deps TaskDeps) (string, error) {
	inv, err := deps.Store.GetProjectShareInviteByID(ctx, inviteID)
	if err != nil {
		return "", err
	}
	if !strings.EqualFold(inv.InviteeEmail, actor.Email) {
		return "", domainerrors.Wrap(domainerrors.ErrForbidden, "invite is not addressed to you")
	}
	if inv.Status != string(models.ProjectShareInviteStatusPending) {
		return "", domainerrors.Wrap(domainerrors.ErrConflict, "invite is no longer pending")
	}
	projectID, err := deps.Store.AcceptProjectShareInvite(ctx, inviteID, actor.ID, deps.now().UTC().Format(time.RFC3339))
	if err != nil {
		return "", err
	}
	deps.notifySync(ctx, models.ProjectVisibilityShared, inv.InvitedByUserID)
	return projectID, nil
}

// DeclineProjectShareInvite declines a pending project share invite addressed to actor.
func DeclineProjectShareInvite(ctx context.Context, actor models.User, inviteID string, deps TaskDeps) error {
	inv, err := deps.Store.GetProjectShareInviteByID(ctx, inviteID)
	if err != nil {
		return err
	}
	if !strings.EqualFold(inv.InviteeEmail, actor.Email) {
		return domainerrors.Wrap(domainerrors.ErrForbidden, "invite is not addressed to you")
	}
	return deps.Store.DeclineProjectShareInvite(ctx, inviteID, deps.now().UTC().Format(time.RFC3339))
}
