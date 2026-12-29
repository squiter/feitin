package controllers

import (
	"context"
	"time"

	"github.com/squiter/feitin/backend/internal/adapters"
	domainerrors "github.com/squiter/feitin/backend/internal/errors"
	"github.com/squiter/feitin/backend/internal/logic"
	"github.com/squiter/feitin/backend/internal/models"
)

// AssignMissingTaskCodes gives codes to projects created before codes existed. It runs at startup
// and does nothing once every project has a prefix.
func AssignMissingTaskCodes(ctx context.Context, deps TaskDeps) error {
	rows, err := deps.Store.ListProjectsWithoutCodes(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if err := deps.Store.AssignProjectCodes(ctx, row.ID, row.OwnerUserID, logic.TaskCodePrefix(row.Name)); err != nil {
			return err
		}
	}
	return nil
}

// ListTaskComments returns the comments of an accessible task, oldest first.
func ListTaskComments(ctx context.Context, actor models.User, taskID string, deps TaskDeps) ([]models.Comment, error) {
	task, err := getAccessibleTask(ctx, actor, taskID, deps)
	if err != nil {
		return nil, err
	}
	rows, err := deps.Store.ListCommentsByTask(ctx, task.ID)
	if err != nil {
		return nil, err
	}
	out := make([]models.Comment, 0, len(rows))
	for _, row := range rows {
		comment, err := adapters.CommentRowToModel(row)
		if err != nil {
			return nil, err
		}
		out = append(out, comment)
	}
	return out, nil
}

// CreateComment adds a comment by actor to an accessible task.
func CreateComment(ctx context.Context, actor models.User, taskID string, rawBody string, deps TaskDeps) (models.Comment, error) {
	body, err := logic.ValidateCommentBody(rawBody)
	if err != nil {
		return models.Comment{}, err
	}
	unlock := deps.lockWrite()
	defer unlock()

	task, err := getAccessibleTask(ctx, actor, taskID, deps)
	if err != nil {
		return models.Comment{}, err
	}
	comment := logic.NewComment(deps.newID(), task.ID, actor, body, deps.now())
	if err := deps.Store.CreateComment(ctx, adapters.CommentModelToRow(comment)); err != nil {
		return models.Comment{}, err
	}
	notifyTaskProject(ctx, actor, task, deps)
	return comment, nil
}

// UpdateComment replaces the text of a comment written by actor.
func UpdateComment(ctx context.Context, actor models.User, commentID string, rawBody string, deps TaskDeps) (models.Comment, error) {
	body, err := logic.ValidateCommentBody(rawBody)
	if err != nil {
		return models.Comment{}, err
	}
	unlock := deps.lockWrite()
	defer unlock()

	comment, task, err := getAccessibleComment(ctx, actor, commentID, deps)
	if err != nil {
		return models.Comment{}, err
	}
	if err := logic.CanChangeComment(comment, actor); err != nil {
		return models.Comment{}, err
	}
	comment.Body = body
	comment.UpdatedAt = deps.now()
	if err := deps.Store.UpdateCommentBody(ctx, comment.ID, body, comment.UpdatedAt.Format(time.RFC3339)); err != nil {
		return models.Comment{}, err
	}
	notifyTaskProject(ctx, actor, task, deps)
	return comment, nil
}

// DeleteComment removes a comment written by actor.
func DeleteComment(ctx context.Context, actor models.User, commentID string, deps TaskDeps) error {
	unlock := deps.lockWrite()
	defer unlock()

	comment, task, err := getAccessibleComment(ctx, actor, commentID, deps)
	if err != nil {
		return err
	}
	if err := logic.CanChangeComment(comment, actor); err != nil {
		return err
	}
	if err := deps.Store.SoftDeleteComment(ctx, comment.ID, deps.now().Format(time.RFC3339)); err != nil {
		return err
	}
	notifyTaskProject(ctx, actor, task, deps)
	return nil
}

func getAccessibleComment(ctx context.Context, actor models.User, commentID string, deps TaskDeps) (models.Comment, models.Task, error) {
	row, err := deps.Store.GetCommentByID(ctx, commentID)
	if err != nil {
		return models.Comment{}, models.Task{}, err
	}
	comment, err := adapters.CommentRowToModel(row)
	if err != nil {
		return models.Comment{}, models.Task{}, err
	}
	task, err := getAccessibleTask(ctx, actor, comment.TaskID, deps)
	if err != nil {
		return models.Comment{}, models.Task{}, domainerrors.Wrap(domainerrors.ErrNotFound, "comment not found")
	}
	return comment, task, nil
}

func notifyTaskProject(ctx context.Context, actor models.User, task models.Task, deps TaskDeps) {
	if proj, err := getAccessibleProject(ctx, actor, task.ProjectID, deps); err == nil {
		deps.notifySync(ctx, proj.Visibility, proj.OwnerUserID)
	}
}
