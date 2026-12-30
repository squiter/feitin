package authdb

// UserRow represents a persisted record in the users table.
type UserRow struct {
	ID           string
	Email        string
	DisplayName  string
	PasswordHash string
	Role         string
	Scope        string
	InviteQuota  int
	CreatedAt    string
	UpdatedAt    string
}

// UserActivityRow summarizes when a user last used the instance.
type UserActivityRow struct {
	User                UserRow
	MaybeLastSeenAt     *string
	MaybeLastTokenUseAt *string
	MaybeLastEditAt     *string
	ActiveDays          int
}

// SessionRow represents a persisted record in the sessions table.
type SessionRow struct {
	ID         string
	UserID     string
	TokenHash  string
	ExpiresAt  string
	CreatedAt  string
	LastSeenAt string
}

// InviteRow represents a persisted record in the invites table.
type InviteRow struct {
	ID                string
	TokenHash         string
	CreatedByUserID   string
	Scope             string
	MaybeProjectID    *string
	ExpiresAt         string
	MaybeUsedByUserID *string
	MaybeUsedAt       *string
	CreatedAt         string
}

// PasswordResetRow represents a persisted record in the password_resets table.
type PasswordResetRow struct {
	ID              string
	UserID          string
	TokenHash       string
	CreatedByUserID string
	ExpiresAt       string
	MaybeUsedAt     *string
	CreatedAt       string
}

// APITokenRow represents a persisted record in the api_tokens table.
type APITokenRow struct {
	ID              string
	UserID          string
	Name            string
	TokenHash       string
	MaybeLastUsedAt *string
	CreatedAt       string
	MaybeRevokedAt  *string
}

// PasskeyRow represents a persisted WebAuthn credential in the passkeys table.
type PasskeyRow struct {
	ID              string
	UserID          string
	Name            string
	CredentialID    string
	CredentialJSON  string
	CreatedAt       string
	MaybeLastUsedAt *string
}

// InviteRequestRow represents a pending invite request in the invite_requests table.
type InviteRequestRow struct {
	ID          string
	Email       string
	DisplayName string
	Note        string
	CreatedAt   string
}
