package controllers

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/squiter/feitin/backend/internal/adapters"
	syncdb "github.com/squiter/feitin/backend/internal/db/sync"
	domainerrors "github.com/squiter/feitin/backend/internal/errors"
	"github.com/squiter/feitin/backend/internal/logic"
	"github.com/squiter/feitin/backend/internal/models"
)

// SyncPublisher delivers lightweight cursor nudges to connected SSE clients.
type SyncPublisher interface {
	PublishSyncCursor(cursor int64, visibility models.ProjectVisibility, ownerUserID string)
}

// SyncDeps bundles dependencies injected into stateless sync controllers.
type SyncDeps struct {
	SyncStore syncdb.Store
	TaskDeps  TaskDeps
	Publisher SyncPublisher
	Now       func() time.Time
}

// PullSync returns all visible projects, sections, tasks, and comments (including tombstones) changed after sinceSeq.
func PullSync(ctx context.Context, actor models.User, sinceSeq int64, deps SyncDeps) (models.SyncPullResult, error) {
	if err := logic.ValidateSyncCursor(sinceSeq); err != nil {
		return models.SyncPullResult{}, err
	}

	// Ensure the actor has a personal Inbox on initial pull so offline clients always receive it.
	if sinceSeq == 0 {
		if _, err := EnsureInboxProject(ctx, actor, deps.TaskDeps); err != nil {
			return models.SyncPullResult{}, err
		}
	}

	delta, err := deps.SyncStore.PullVisibleChanges(ctx, actor.ID, logic.CanAccessSharedProjects(actor), sinceSeq)
	if err != nil {
		return models.SyncPullResult{}, err
	}

	projects := make([]models.Project, 0, len(delta.Projects))
	for _, row := range delta.Projects {
		p, err := adapters.ProjectRowToModel(row)
		if err != nil {
			return models.SyncPullResult{}, err
		}
		projects = append(projects, p)
	}

	sections := make([]models.Section, 0, len(delta.Sections))
	for _, row := range delta.Sections {
		s, err := adapters.SectionRowToModel(row)
		if err != nil {
			return models.SyncPullResult{}, err
		}
		sections = append(sections, s)
	}

	tasks := make([]models.Task, 0, len(delta.Tasks))
	for _, row := range delta.Tasks {
		t, err := adapters.TaskRowToModel(row)
		if err != nil {
			return models.SyncPullResult{}, err
		}
		tasks = append(tasks, t)
	}

	comments := make([]models.Comment, 0, len(delta.Comments))
	for _, row := range delta.Comments {
		c, err := adapters.CommentRowToModel(row)
		if err != nil {
			return models.SyncPullResult{}, err
		}
		comments = append(comments, c)
	}

	return models.SyncPullResult{
		Cursor:            delta.Cursor,
		Projects:          projects,
		Sections:          sections,
		Tasks:             tasks,
		Comments:          comments,
		RevokedProjectIDs: delta.RevokedProjectIDs,
	}, nil
}

// PushSync applies a batch of client-generated idempotent mutations in order.
// Each mutation executes atomically under TaskDeps.WriteLock so duplicate mutation_ids
// and concurrent field updates never race (no TOCTOU / double recurrence advance).
func PushSync(ctx context.Context, actor models.User, mutations []models.SyncMutation, deps SyncDeps) (models.SyncPushResult, error) {
	if err := logic.ValidateSyncBatchSize(len(mutations)); err != nil {
		return models.SyncPushResult{}, err
	}

	// Internal TaskDeps copy without lock/publisher to avoid re-entrant locking and duplicate SSE nudges.
	innerDeps := deps
	innerDeps.TaskDeps.WriteLock = nil
	innerDeps.TaskDeps.Publisher = nil

	results := make([]models.SyncMutationResult, 0, len(mutations))
	for _, m := range mutations {
		if err := logic.ValidateSyncMutation(m); err != nil {
			results = append(results, models.SyncMutationResult{
				MutationID: m.MutationID,
				Status:     models.SyncStatusRejected,
				Error:      domainerrors.PublicMessage(err, "invalid mutation"),
			})
			continue
		}

		res, scopeVis, scopeOwner, notify, err := executeAtomicSyncMutation(ctx, actor, m, deps, innerDeps)
		if err != nil {
			return models.SyncPushResult{}, err
		}
		if notify && deps.Publisher != nil {
			deps.Publisher.PublishSyncCursor(res.SyncSeq, scopeVis, scopeOwner)
		}
		results = append(results, res)
	}

	cursor, err := deps.SyncStore.GetCurrentSeq(ctx)
	if err != nil {
		return models.SyncPushResult{}, err
	}

	return models.SyncPushResult{
		Cursor:  cursor,
		Results: results,
	}, nil
}

func executeAtomicSyncMutation(
	ctx context.Context,
	actor models.User,
	m models.SyncMutation,
	deps SyncDeps,
	innerDeps SyncDeps,
) (models.SyncMutationResult, models.ProjectVisibility, string, bool, error) {
	unlock := deps.TaskDeps.lockWrite()
	defer unlock()

	maybeApplied, err := deps.SyncStore.MaybeGetAppliedMutation(ctx, actor.ID, m.MutationID)
	if err != nil {
		return models.SyncMutationResult{}, "", "", false, err
	}
	if maybeApplied != nil {
		return models.SyncMutationResult{
			MutationID: m.MutationID,
			Status:     models.SyncStatusAlreadyApplied,
			SyncSeq:    maybeApplied.SyncSeq,
		}, "", "", false, nil
	}

	scopeVis, scopeOwner, entityType, err := applyOneSyncMutation(ctx, actor, m, innerDeps)
	if err != nil {
		if isDomainRejection(err) {
			return models.SyncMutationResult{
				MutationID: m.MutationID,
				Status:     models.SyncStatusRejected,
				Error:      domainerrors.PublicMessage(err, "mutation rejected"),
			}, "", "", false, nil
		}
		return models.SyncMutationResult{}, "", "", false, err
	}

	seq, err := deps.SyncStore.GetCurrentSeq(ctx)
	if err != nil {
		return models.SyncMutationResult{}, "", "", false, err
	}

	if err := deps.SyncStore.RecordAppliedMutation(ctx, syncdb.AppliedMutationRow{
		MutationID: m.MutationID,
		UserID:     actor.ID,
		EntityType: entityType,
		EntityID:   m.EntityID,
		SyncSeq:    seq,
		AppliedAt:  deps.now().Format(time.RFC3339),
	}); err != nil {
		return models.SyncMutationResult{}, "", "", false, err
	}

	return models.SyncMutationResult{
		MutationID: m.MutationID,
		Status:     models.SyncStatusApplied,
		SyncSeq:    seq,
	}, scopeVis, scopeOwner, true, nil
}

func applyOneSyncMutation(
	ctx context.Context,
	actor models.User,
	m models.SyncMutation,
	deps SyncDeps,
) (models.ProjectVisibility, string, string, error) {
	switch m.Type {
	case models.SyncMutationProjectUpsert:
		existing, err := getAccessibleProject(ctx, actor, m.EntityID, deps.TaskDeps)
		if err == nil {
			prevVis := existing.Visibility
			updated, err := UpdateProject(ctx, actor, existing.ID, models.UpdateProjectInput{
				MaybeName:       m.MaybeProjectName,
				MaybeVisibility: m.MaybeProjectVisibility,
				MaybeColor:      m.MaybeProjectColor,
				MaybeSortOrder:  m.MaybeProjectSortOrder,
			}, deps.TaskDeps)
			if err != nil {
				return "", "", "", err
			}
			notifyVis := updated.Visibility
			if prevVis == models.ProjectVisibilityShared {
				notifyVis = models.ProjectVisibilityShared
			}
			return notifyVis, updated.OwnerUserID, "project", nil
		}
		if !errors.Is(err, domainerrors.ErrNotFound) {
			return "", "", "", err
		}
		// Verify the entity ID doesn't belong to another user's private project.
		if _, rawErr := deps.TaskDeps.Store.GetProjectByID(ctx, m.EntityID); rawErr == nil {
			return "", "", "", domainerrors.Wrap(domainerrors.ErrNotFound, "project not found")
		}

		name := ""
		if m.MaybeProjectName != nil {
			name = *m.MaybeProjectName
		}
		vis := models.ProjectVisibilityPersonal
		if m.MaybeProjectVisibility != nil {
			vis = *m.MaybeProjectVisibility
		}
		color := ""
		if m.MaybeProjectColor != nil {
			color = *m.MaybeProjectColor
		}
		sortOrder := 0
		if m.MaybeProjectSortOrder != nil {
			sortOrder = *m.MaybeProjectSortOrder
		}

		taskDepsWithID := deps.TaskDeps
		taskDepsWithID.NewID = func() string { return m.EntityID }
		created, err := CreateProject(ctx, actor, models.CreateProjectInput{
			Name:       name,
			Visibility: vis,
			Color:      color,
			SortOrder:  sortOrder,
		}, taskDepsWithID)
		if err != nil {
			return "", "", "", err
		}
		return created.Visibility, created.OwnerUserID, "project", nil

	case models.SyncMutationProjectDelete:
		proj, err := getAccessibleProject(ctx, actor, m.EntityID, deps.TaskDeps)
		if err != nil {
			return "", "", "", err
		}
		if err := DeleteProject(ctx, actor, proj.ID, deps.TaskDeps); err != nil {
			return "", "", "", err
		}
		return proj.Visibility, proj.OwnerUserID, "project", nil

	case models.SyncMutationSectionUpsert:
		existing, err := getAccessibleSection(ctx, actor, m.EntityID, deps.TaskDeps)
		if err == nil {
			proj, err := getAccessibleProject(ctx, actor, existing.ProjectID, deps.TaskDeps)
			if err != nil {
				return "", "", "", err
			}
			if _, err := UpdateSection(ctx, actor, existing.ID, models.UpdateSectionInput{
				MaybeName:      m.MaybeSectionName,
				MaybeSortOrder: m.MaybeSectionSortOrder,
			}, deps.TaskDeps); err != nil {
				return "", "", "", err
			}
			return proj.Visibility, proj.OwnerUserID, "section", nil
		}
		if !errors.Is(err, domainerrors.ErrNotFound) {
			return "", "", "", err
		}
		if m.MaybeSectionProjectID == nil || strings.TrimSpace(*m.MaybeSectionProjectID) == "" {
			return "", "", "", domainerrors.Wrap(domainerrors.ErrInvalidInput, "project_id is required for section creation")
		}
		proj, err := getAccessibleProject(ctx, actor, strings.TrimSpace(*m.MaybeSectionProjectID), deps.TaskDeps)
		if err != nil {
			return "", "", "", err
		}
		name := ""
		if m.MaybeSectionName != nil {
			name = *m.MaybeSectionName
		}
		sortOrder := 0
		if m.MaybeSectionSortOrder != nil {
			sortOrder = *m.MaybeSectionSortOrder
		}
		taskDepsWithID := deps.TaskDeps
		taskDepsWithID.NewID = func() string { return m.EntityID }
		if _, err := CreateSection(ctx, actor, models.CreateSectionInput{
			ProjectID: proj.ID,
			Name:      name,
			SortOrder: sortOrder,
		}, taskDepsWithID); err != nil {
			return "", "", "", err
		}
		return proj.Visibility, proj.OwnerUserID, "section", nil

	case models.SyncMutationSectionDelete:
		sec, err := getAccessibleSection(ctx, actor, m.EntityID, deps.TaskDeps)
		if err != nil {
			return "", "", "", err
		}
		proj, err := getAccessibleProject(ctx, actor, sec.ProjectID, deps.TaskDeps)
		if err != nil {
			return "", "", "", err
		}
		if err := DeleteSection(ctx, actor, sec.ID, deps.TaskDeps); err != nil {
			return "", "", "", err
		}
		return proj.Visibility, proj.OwnerUserID, "section", nil

	case models.SyncMutationTaskUpsert:
		existing, err := getAccessibleTask(ctx, actor, m.EntityID, deps.TaskDeps)
		if err == nil {
			updated, err := UpdateTask(ctx, actor, existing.ID, models.UpdateTaskInput{
				MaybeProjectID:  m.MaybeTaskProjectID,
				MaybeSectionID:  m.MaybeTaskSectionID,
				ClearSection:    m.ClearTaskSection,
				MaybeTitle:       m.MaybeTaskTitle,
				MaybeDescription: m.MaybeTaskDescription,
				MaybePriority:    m.MaybeTaskPriority,
				MaybeLabels:      m.MaybeTaskLabels,
				MaybeDueDate:     m.MaybeTaskDueDate,
				MaybeDueTime:     m.MaybeTaskDueTime,
				ClearDue:         m.ClearTaskDue,
				MaybeDeadline:    m.MaybeTaskDeadline,
				ClearDeadline:    m.ClearTaskDeadline,
				MaybeRecurrence: m.MaybeTaskRecurrence,
				ClearRecurrence: m.ClearTaskRecurrence,
				MaybeSortOrder:  m.MaybeTaskSortOrder,
			}, deps.TaskDeps)
			if err != nil {
				return "", "", "", err
			}
			proj, err := getAccessibleProject(ctx, actor, updated.ProjectID, deps.TaskDeps)
			if err != nil {
				return "", "", "", err
			}
			return proj.Visibility, proj.OwnerUserID, "task", nil
		}
		if !errors.Is(err, domainerrors.ErrNotFound) {
			return "", "", "", err
		}
		// Prevent overwriting another user's private task by guessing its UUID.
		if _, rawErr := deps.TaskDeps.Store.GetTaskByID(ctx, m.EntityID); rawErr == nil {
			return "", "", "", domainerrors.Wrap(domainerrors.ErrNotFound, "task not found")
		}

		title := ""
		if m.MaybeTaskTitle != nil {
			title = *m.MaybeTaskTitle
		}
		priority := 0
		if m.MaybeTaskPriority != nil {
			priority = *m.MaybeTaskPriority
		}
		var labels []string
		if m.MaybeTaskLabels != nil {
			labels = *m.MaybeTaskLabels
		}
		sortOrder := 0
		if m.MaybeTaskSortOrder != nil {
			sortOrder = *m.MaybeTaskSortOrder
		}
		taskDepsWithID := deps.TaskDeps
		taskDepsWithID.NewID = func() string { return m.EntityID }
		description := ""
		if m.MaybeTaskDescription != nil {
			description = *m.MaybeTaskDescription
		}
		created, err := CreateTask(ctx, actor, models.CreateTaskInput{
			MaybeProjectID:  m.MaybeTaskProjectID,
			MaybeSectionID:  m.MaybeTaskSectionID,
			Title:           title,
			Description:     description,
			Priority:        priority,
			Labels:          labels,
			MaybeDueDate:    m.MaybeTaskDueDate,
			MaybeDueTime:    m.MaybeTaskDueTime,
			MaybeDeadline:   m.MaybeTaskDeadline,
			MaybeRecurrence: m.MaybeTaskRecurrence,
			SortOrder:       sortOrder,
		}, taskDepsWithID)
		if err != nil {
			return "", "", "", err
		}
		proj, err := getAccessibleProject(ctx, actor, created.ProjectID, deps.TaskDeps)
		if err != nil {
			return "", "", "", err
		}
		return proj.Visibility, proj.OwnerUserID, "task", nil

	case models.SyncMutationTaskComplete:
		updated, err := CompleteTask(ctx, actor, m.EntityID, deps.TaskDeps)
		if err != nil {
			return "", "", "", err
		}
		proj, err := getAccessibleProject(ctx, actor, updated.ProjectID, deps.TaskDeps)
		if err != nil {
			return "", "", "", err
		}
		return proj.Visibility, proj.OwnerUserID, "task", nil

	case models.SyncMutationTaskReopen:
		updated, err := ReopenTask(ctx, actor, m.EntityID, deps.TaskDeps)
		if err != nil {
			return "", "", "", err
		}
		proj, err := getAccessibleProject(ctx, actor, updated.ProjectID, deps.TaskDeps)
		if err != nil {
			return "", "", "", err
		}
		return proj.Visibility, proj.OwnerUserID, "task", nil

	case models.SyncMutationTaskDelete:
		task, err := getAccessibleTask(ctx, actor, m.EntityID, deps.TaskDeps)
		if err != nil {
			return "", "", "", err
		}
		proj, err := getAccessibleProject(ctx, actor, task.ProjectID, deps.TaskDeps)
		if err != nil {
			return "", "", "", err
		}
		if err := DeleteTask(ctx, actor, task.ID, deps.TaskDeps); err != nil {
			return "", "", "", err
		}
		return proj.Visibility, proj.OwnerUserID, "task", nil

	case models.SyncMutationTaskRestore:
		restored, err := RestoreTask(ctx, actor, m.EntityID, deps.TaskDeps)
		if err != nil {
			return "", "", "", err
		}
		proj, err := getAccessibleProject(ctx, actor, restored.ProjectID, deps.TaskDeps)
		if err != nil {
			return "", "", "", err
		}
		return proj.Visibility, proj.OwnerUserID, "task", nil

	case models.SyncMutationCommentUpsert:
		body := ""
		if m.MaybeCommentBody != nil {
			body = *m.MaybeCommentBody
		}
		_, task, err := getAccessibleComment(ctx, actor, m.EntityID, deps.TaskDeps)
		if err == nil {
			if _, err := UpdateComment(ctx, actor, m.EntityID, body, deps.TaskDeps); err != nil {
				return "", "", "", err
			}
		} else {
			if !errors.Is(err, domainerrors.ErrNotFound) {
				return "", "", "", err
			}
			// An ID that belongs to a comment actor cannot see fails as a conflict on insert.
			taskID := ""
			if m.MaybeCommentTaskID != nil {
				taskID = strings.TrimSpace(*m.MaybeCommentTaskID)
			}
			task, err = getAccessibleTask(ctx, actor, taskID, deps.TaskDeps)
			if err != nil {
				return "", "", "", err
			}
			taskDepsWithID := deps.TaskDeps
			taskDepsWithID.NewID = func() string { return m.EntityID }
			if _, err := CreateComment(ctx, actor, task.ID, body, taskDepsWithID); err != nil {
				return "", "", "", err
			}
		}
		proj, err := getAccessibleProject(ctx, actor, task.ProjectID, deps.TaskDeps)
		if err != nil {
			return "", "", "", err
		}
		return proj.Visibility, proj.OwnerUserID, "comment", nil

	case models.SyncMutationCommentDelete:
		_, task, err := getAccessibleComment(ctx, actor, m.EntityID, deps.TaskDeps)
		if err != nil {
			return "", "", "", err
		}
		proj, err := getAccessibleProject(ctx, actor, task.ProjectID, deps.TaskDeps)
		if err != nil {
			return "", "", "", err
		}
		if err := DeleteComment(ctx, actor, m.EntityID, deps.TaskDeps); err != nil {
			return "", "", "", err
		}
		return proj.Visibility, proj.OwnerUserID, "comment", nil

	default:
		return "", "", "", domainerrors.Wrap(domainerrors.ErrInvalidInput, "unsupported sync mutation type")
	}
}

func isDomainRejection(err error) bool {
	return errors.Is(err, domainerrors.ErrInvalidInput) ||
		errors.Is(err, domainerrors.ErrForbidden) ||
		errors.Is(err, domainerrors.ErrNotFound) ||
		errors.Is(err, domainerrors.ErrConflict)
}

func (d SyncDeps) now() time.Time {
	if d.Now != nil {
		return d.Now().UTC()
	}
	return time.Now().UTC()
}
