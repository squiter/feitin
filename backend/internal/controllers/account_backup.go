package controllers

import (
	"context"
	"errors"

	"github.com/squiter/feitin/backend/internal/adapters"
	domainerrors "github.com/squiter/feitin/backend/internal/errors"
	"github.com/squiter/feitin/backend/internal/logic"
	"github.com/squiter/feitin/backend/internal/models"
)

// ListCodeSequences returns the code sequence of each project owned by actor, by project ID.
func ListCodeSequences(ctx context.Context, actor models.User, deps TaskDeps) (map[string]models.CodeSequence, error) {
	rows, err := deps.Store.ListCodeSequences(ctx, actor.ID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]models.CodeSequence, len(rows))
	for _, row := range rows {
		out[row.ProjectID] = models.CodeSequence{Prefix: row.CodePrefix, LastNumber: row.LastTaskNumber}
	}
	return out, nil
}

// ImportAccountBackup restores what is missing from actor's account and leaves existing items
// untouched, so restoring the same backup again creates nothing. Invalid items are ignored.
// Restored tasks keep their codes, unless another task already uses them.
func ImportAccountBackup(ctx context.Context, actor models.User, backup models.AccountBackup, deps SyncDeps) (models.ImportAccountResult, error) {
	var result models.ImportAccountResult

	inbox, err := EnsureInboxProject(ctx, actor, deps.TaskDeps)
	if err != nil {
		return result, err
	}
	// Only items visible to actor count as existing.
	current, err := PullSync(ctx, actor, 0, deps)
	if err != nil {
		return result, err
	}

	projectIDs := make(map[string]string, len(backup.Projects))
	backupProjects := make([]logic.BackupItem, 0, len(backup.Projects))
	var restoredSequences []models.CodeSequence
	for _, p := range backup.Projects {
		if p.IsInbox {
			projectIDs[p.ID] = inbox.ID
			restoredSequences = append(restoredSequences, backup.CodeSequences[p.ID])
			continue
		}
		backupProjects = append(backupProjects, logic.BackupItem{ID: p.ID, Content: p.Name})
	}
	existingProjects := make([]logic.BackupItem, 0, len(current.Projects))
	for _, p := range current.Projects {
		if p.MaybeDeletedAt == nil && !p.IsInbox {
			existingProjects = append(existingProjects, logic.BackupItem{ID: p.ID, Content: p.Name})
		}
	}
	matchedProjects := logic.MatchBackupItems(backupProjects, existingProjects)
	for _, p := range backup.Projects {
		if p.IsInbox {
			continue
		}
		if existingID, ok := matchedProjects[p.ID]; ok {
			projectIDs[p.ID] = existingID
			result.SkippedProjects++
			continue
		}
		visibility := p.Visibility
		if !logic.CanAccessSharedProjects(actor) {
			visibility = models.ProjectVisibilityPersonal
		}
		created, err := CreateProject(ctx, actor, models.CreateProjectInput{
			Name:       p.Name,
			Visibility: visibility,
			Color:      p.Color,
			SortOrder:  p.SortOrder,
		}, deps.TaskDeps)
		if errors.Is(err, domainerrors.ErrInvalidInput) {
			continue
		}
		if err != nil {
			return result, err
		}
		projectIDs[p.ID] = created.ID
		result.ImportedProjects++

		sequence := backup.CodeSequences[p.ID]
		sequence.Prefix = logic.RestoredCodePrefix(sequence.Prefix, p.Name)
		if err := deps.TaskDeps.Store.ClaimCodePrefix(ctx, created.ID, actor.ID, sequence.Prefix); err != nil {
			return result, err
		}
		restoredSequences = append(restoredSequences, sequence)
	}

	sectionIDs := make(map[string]string, len(backup.Sections))
	backupSections := make([]logic.BackupItem, 0, len(backup.Sections))
	for _, sec := range backup.Sections {
		if projectID, ok := projectIDs[sec.ProjectID]; ok {
			backupSections = append(backupSections, logic.BackupItem{ID: sec.ID, Content: logic.SectionBackupContent(sec, projectID)})
		}
	}
	existingSections := make([]logic.BackupItem, 0, len(current.Sections))
	for _, sec := range current.Sections {
		if sec.MaybeDeletedAt == nil {
			existingSections = append(existingSections, logic.BackupItem{ID: sec.ID, Content: logic.SectionBackupContent(sec, sec.ProjectID)})
		}
	}
	matchedSections := logic.MatchBackupItems(backupSections, existingSections)
	for _, sec := range backup.Sections {
		projectID, ok := projectIDs[sec.ProjectID]
		if !ok {
			continue
		}
		if existingID, ok := matchedSections[sec.ID]; ok {
			sectionIDs[sec.ID] = existingID
			result.SkippedSections++
			continue
		}
		created, err := CreateSection(ctx, actor, models.CreateSectionInput{
			ProjectID: projectID,
			Name:      sec.Name,
			SortOrder: sec.SortOrder,
		}, deps.TaskDeps)
		if errors.Is(err, domainerrors.ErrInvalidInput) {
			continue
		}
		if err != nil {
			return result, err
		}
		sectionIDs[sec.ID] = created.ID
		result.ImportedSections++
	}

	target := func(t models.Task) (string, *string) {
		projectID, ok := projectIDs[t.ProjectID]
		if !ok {
			return inbox.ID, nil
		}
		if t.MaybeSectionID != nil {
			if sectionID, ok := sectionIDs[*t.MaybeSectionID]; ok {
				return projectID, &sectionID
			}
		}
		return projectID, nil
	}
	backupTasks := make([]logic.BackupItem, 0, len(backup.Tasks))
	for _, t := range backup.Tasks {
		projectID, maybeSectionID := target(t)
		backupTasks = append(backupTasks, logic.BackupItem{ID: t.ID, Content: logic.TaskBackupContent(t, projectID, maybeSectionID)})
	}
	existingTasks := make([]logic.BackupItem, 0, len(current.Tasks))
	for _, t := range current.Tasks {
		if t.MaybeDeletedAt == nil {
			existingTasks = append(existingTasks, logic.BackupItem{ID: t.ID, Content: logic.TaskBackupContent(t, t.ProjectID, t.MaybeSectionID)})
		}
	}
	matchedTasks := logic.MatchBackupItems(backupTasks, existingTasks)

	// Reserve every restored number first, so a task that needs a new code does not take one.
	missingTasks := make([]models.Task, 0, len(backup.Tasks))
	for _, t := range backup.Tasks {
		if _, ok := matchedTasks[t.ID]; !ok {
			missingTasks = append(missingTasks, t)
		}
	}
	for prefix, number := range logic.LastTaskNumbers(restoredSequences, missingTasks) {
		if err := deps.TaskDeps.Store.RaiseLastTaskNumber(ctx, actor.ID, prefix, number); err != nil {
			return result, err
		}
	}

	taskIDs := make(map[string]string, len(backup.Tasks))
	for _, t := range backup.Tasks {
		if existingID, ok := matchedTasks[t.ID]; ok {
			taskIDs[t.ID] = existingID
			result.SkippedTasks++
			continue
		}
		projectID, maybeSectionID := target(t)
		created, err := CreateTask(ctx, actor, models.CreateTaskInput{
			MaybeProjectID:  &projectID,
			MaybeSectionID:  maybeSectionID,
			Title:           t.Title,
			Description:     t.Description,
			Priority:        t.Priority,
			Labels:          t.Labels,
			MaybeDueDate:    t.MaybeDueDate,
			MaybeDueTime:    t.MaybeDueTime,
			MaybeDeadline:   t.MaybeDeadline,
			MaybeRecurrence: t.MaybeRecurrence,
			SortOrder:       t.SortOrder,
			MaybeCode:       &t.Code,
		}, deps.TaskDeps)
		if errors.Is(err, domainerrors.ErrInvalidInput) {
			continue
		}
		if err != nil {
			return result, err
		}
		if t.MaybeCompletedAt != nil {
			if _, err := CompleteTask(ctx, actor, created.ID, deps.TaskDeps); err != nil {
				return result, err
			}
		}
		taskIDs[t.ID] = created.ID
		result.ImportedTasks++
	}

	return importBackupComments(ctx, actor, backup, current.Comments, taskIDs, result, deps.TaskDeps)
}

func importBackupComments(
	ctx context.Context,
	actor models.User,
	backup models.AccountBackup,
	current []models.Comment,
	taskIDs map[string]string,
	result models.ImportAccountResult,
	deps TaskDeps,
) (models.ImportAccountResult, error) {
	// Every account has exactly one Inbox, so its owner is who made the backup.
	backupOwnerID := ""
	for _, p := range backup.Projects {
		if p.IsInbox {
			backupOwnerID = p.OwnerUserID
		}
	}

	backupComments := make([]logic.BackupItem, 0, len(backup.Comments))
	for _, c := range backup.Comments {
		if taskID, ok := taskIDs[c.TaskID]; ok {
			backupComments = append(backupComments, logic.BackupItem{ID: c.ID, Content: logic.CommentBackupContent(c, taskID)})
		}
	}
	existingComments := make([]logic.BackupItem, 0, len(current))
	for _, c := range current {
		if c.MaybeDeletedAt == nil {
			existingComments = append(existingComments, logic.BackupItem{ID: c.ID, Content: logic.CommentBackupContent(c, c.TaskID)})
		}
	}
	matched := logic.MatchBackupItems(backupComments, existingComments)

	unlock := deps.lockWrite()
	defer unlock()
	for _, c := range backup.Comments {
		taskID, ok := taskIDs[c.TaskID]
		if !ok {
			continue
		}
		if _, ok := matched[c.ID]; ok {
			result.SkippedComments++
			continue
		}
		body, err := logic.ValidateCommentBody(c.Body)
		if err != nil {
			continue
		}
		c.Body = body
		restored := logic.RestoredComment(deps.newID(), taskID, c, backupOwnerID, actor, deps.now())
		if err := deps.Store.CreateComment(ctx, adapters.CommentModelToRow(restored)); err != nil {
			return result, err
		}
		result.ImportedComments++
	}
	if result.ImportedComments > 0 {
		deps.notifySync(ctx, models.ProjectVisibilityShared, actor.ID)
	}
	return result, nil
}
