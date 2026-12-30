package logic

import (
	"strings"
	"time"
	"unicode/utf8"

	domainerrors "github.com/squiter/feitin/backend/internal/errors"
	"github.com/squiter/feitin/backend/internal/models"
)

// DeletedUserName replaces the author name on comments of a deleted account.
const DeletedUserName = "Usuário excluído"

// MaxCommentLength is the longest comment body, in characters.
const MaxCommentLength = 4000

// ValidateCommentBody trims and validates a comment body.
func ValidateCommentBody(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	n := utf8.RuneCountInString(trimmed)
	if n == 0 {
		return "", domainerrors.Wrap(domainerrors.ErrInvalidInput, "comment is required")
	}
	if n > MaxCommentLength {
		return "", domainerrors.Wrap(domainerrors.ErrInvalidInput, "comment must be 4000 characters or fewer")
	}
	return trimmed, nil
}

// CanChangeComment enforces that only the author edits or deletes a comment.
func CanChangeComment(comment models.Comment, actor models.User) error {
	if comment.MaybeAuthorUserID == nil || *comment.MaybeAuthorUserID != actor.ID {
		return domainerrors.Wrap(domainerrors.ErrForbidden, "only the author can change this comment")
	}
	return nil
}

// NewComment constructs a comment written by author.
func NewComment(id, taskID string, author models.User, body string, now time.Time) models.Comment {
	utcNow := now.UTC()
	return models.Comment{
		ID:                id,
		TaskID:            taskID,
		MaybeAuthorUserID: &author.ID,
		AuthorName:        author.DisplayName,
		Body:              body,
		CreatedAt:         utcNow,
		UpdatedAt:         utcNow,
	}
}

// RestoredComment rebuilds a backed-up comment on taskID, keeping its author name and dates.
// Only comments written by the account that made the backup belong to actor again.
func RestoredComment(id, taskID string, backup models.Comment, backupOwnerID string, actor models.User, now time.Time) models.Comment {
	restored := NewComment(id, taskID, actor, backup.Body, now)
	if backup.MaybeAuthorUserID == nil || *backup.MaybeAuthorUserID != backupOwnerID {
		restored.MaybeAuthorUserID = nil
		restored.AuthorName = backup.AuthorName
	}
	if !backup.CreatedAt.IsZero() {
		restored.CreatedAt = backup.CreatedAt.UTC()
		restored.UpdatedAt = restored.CreatedAt
	}
	if backup.UpdatedAt.After(restored.CreatedAt) {
		restored.UpdatedAt = backup.UpdatedAt.UTC()
	}
	return restored
}

// CommentBackupContent describes a comment on the task it belongs to after the restore.
func CommentBackupContent(comment models.Comment, taskID string) string {
	return backupContent(taskID, comment.Body, comment.CreatedAt.UTC().Format(time.RFC3339))
}
