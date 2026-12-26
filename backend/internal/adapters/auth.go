package adapters

import (
	"fmt"
	"time"

	authdb "github.com/squiter/feitin/backend/internal/db/auth"
	"github.com/squiter/feitin/backend/internal/models"
)

// UserRowToModel converts a persisted UserRow to a domain User.
func UserRowToModel(row authdb.UserRow) (models.User, error) {
	createdAt, err := time.Parse(time.RFC3339, row.CreatedAt)
	if err != nil {
		return models.User{}, fmt.Errorf("parse user created_at: %w", err)
	}
	updatedAt, err := time.Parse(time.RFC3339, row.UpdatedAt)
	if err != nil {
		return models.User{}, fmt.Errorf("parse user updated_at: %w", err)
	}
	scope := models.AccountScope(row.Scope)
	if scope == "" {
		scope = models.AccountScopeHousehold
	}
	return models.User{
		ID:           row.ID,
		Email:        row.Email,
		DisplayName:  row.DisplayName,
		PasswordHash: row.PasswordHash,
		Role:         models.UserRole(row.Role),
		Scope:        scope,
		InviteQuota:  row.InviteQuota,
		CreatedAt:    createdAt.UTC(),
		UpdatedAt:    updatedAt.UTC(),
	}, nil
}

// UserModelToRow converts a domain User to a SQLite UserRow.
func UserModelToRow(user models.User) authdb.UserRow {
	scope := user.Scope
	if scope == "" {
		scope = models.AccountScopeHousehold
	}
	return authdb.UserRow{
		ID:           user.ID,
		Email:        user.Email,
		DisplayName:  user.DisplayName,
		PasswordHash: user.PasswordHash,
		Role:         string(user.Role),
		Scope:        string(scope),
		InviteQuota:  user.InviteQuota,
		CreatedAt:    user.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:    user.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

// SessionRowToModel converts a persisted SessionRow to a domain Session.
func SessionRowToModel(row authdb.SessionRow) (models.Session, error) {
	expiresAt, err := time.Parse(time.RFC3339, row.ExpiresAt)
	if err != nil {
		return models.Session{}, fmt.Errorf("parse session expires_at: %w", err)
	}
	createdAt, err := time.Parse(time.RFC3339, row.CreatedAt)
	if err != nil {
		return models.Session{}, fmt.Errorf("parse session created_at: %w", err)
	}
	lastSeenAt, err := time.Parse(time.RFC3339, row.LastSeenAt)
	if err != nil {
		return models.Session{}, fmt.Errorf("parse session last_seen_at: %w", err)
	}
	return models.Session{
		ID:         row.ID,
		UserID:     row.UserID,
		TokenHash:  row.TokenHash,
		ExpiresAt:  expiresAt.UTC(),
		CreatedAt:  createdAt.UTC(),
		LastSeenAt: lastSeenAt.UTC(),
	}, nil
}

// SessionModelToRow converts a domain Session to a SQLite SessionRow.
func SessionModelToRow(session models.Session) authdb.SessionRow {
	return authdb.SessionRow{
		ID:         session.ID,
		UserID:     session.UserID,
		TokenHash:  session.TokenHash,
		ExpiresAt:  session.ExpiresAt.UTC().Format(time.RFC3339),
		CreatedAt:  session.CreatedAt.UTC().Format(time.RFC3339),
		LastSeenAt: session.LastSeenAt.UTC().Format(time.RFC3339),
	}
}

// InviteRowToModel converts a persisted InviteRow to a domain Invite.
func InviteRowToModel(row authdb.InviteRow) (models.Invite, error) {
	expiresAt, err := time.Parse(time.RFC3339, row.ExpiresAt)
	if err != nil {
		return models.Invite{}, fmt.Errorf("parse invite expires_at: %w", err)
	}
	createdAt, err := time.Parse(time.RFC3339, row.CreatedAt)
	if err != nil {
		return models.Invite{}, fmt.Errorf("parse invite created_at: %w", err)
	}

	var maybeUsedAt *time.Time
	if row.MaybeUsedAt != nil {
		parsed, err := time.Parse(time.RFC3339, *row.MaybeUsedAt)
		if err != nil {
			return models.Invite{}, fmt.Errorf("parse invite used_at: %w", err)
		}
		utc := parsed.UTC()
		maybeUsedAt = &utc
	}

	var maybeUsedBy *string
	if row.MaybeUsedByUserID != nil {
		v := *row.MaybeUsedByUserID
		maybeUsedBy = &v
	}

	scope := models.AccountScope(row.Scope)
	if scope == "" {
		scope = models.AccountScopeHousehold
	}
	return models.Invite{
		ID:              row.ID,
		TokenHash:       row.TokenHash,
		CreatedByUserID: row.CreatedByUserID,
		Scope:           scope,
		MaybeProjectID:  row.MaybeProjectID,
		ExpiresAt:       expiresAt.UTC(),
		MaybeUsedByID:   maybeUsedBy,
		MaybeUsedAt:     maybeUsedAt,
		CreatedAt:       createdAt.UTC(),
	}, nil
}

// InviteModelToRow converts a domain Invite to a SQLite InviteRow.
func InviteModelToRow(invite models.Invite) authdb.InviteRow {
	var maybeUsedAt *string
	if invite.MaybeUsedAt != nil {
		formatted := invite.MaybeUsedAt.UTC().Format(time.RFC3339)
		maybeUsedAt = &formatted
	}

	var maybeUsedBy *string
	if invite.MaybeUsedByID != nil {
		v := *invite.MaybeUsedByID
		maybeUsedBy = &v
	}

	scope := invite.Scope
	if scope == "" {
		scope = models.AccountScopeHousehold
	}

	return authdb.InviteRow{
		ID:                invite.ID,
		TokenHash:         invite.TokenHash,
		CreatedByUserID:   invite.CreatedByUserID,
		Scope:             string(scope),
		MaybeProjectID:    invite.MaybeProjectID,
		ExpiresAt:         invite.ExpiresAt.UTC().Format(time.RFC3339),
		MaybeUsedByUserID: maybeUsedBy,
		MaybeUsedAt:       maybeUsedAt,
		CreatedAt:         invite.CreatedAt.UTC().Format(time.RFC3339),
	}
}
