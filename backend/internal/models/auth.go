package models

import "time"

// UserRole defines instance-level privilege within Feitin.
type UserRole string

const (
	UserRoleAdmin  UserRole = "admin"
	UserRoleMember UserRole = "member"
)

// AccountScope controls whether a user participates in the household's shared projects
// or operates as a fully isolated independent account on the same server.
type AccountScope string

const (
	AccountScopeHousehold AccountScope = "household"
	AccountScopeIsolated  AccountScope = "isolated"
)

// RegistrationMode controls who may create an account on the instance.
type RegistrationMode string

const (
	RegistrationModeInvite RegistrationMode = "invite"
	RegistrationModeClosed RegistrationMode = "closed"
)

// User represents an authenticated household/instance member.
type User struct {
	ID           string
	Email        string
	DisplayName  string
	PasswordHash string
	Role         UserRole
	Scope        AccountScope
	InviteQuota  int
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// UserActivity tells an admin when a user last used the instance.
type UserActivity struct {
	User                User
	MaybeLastSeenAt     *string
	MaybeLastTokenUseAt *string
	MaybeLastEditAt     *string
	ActiveDays30        int
}

// Session represents a server-side authenticated session backed by an opaque cookie token.
type Session struct {
	ID         string
	UserID     string
	TokenHash  string
	ExpiresAt  time.Time
	CreatedAt  time.Time
	LastSeenAt time.Time
}

// Invite represents a single-use, expiring onboarding token created by an admin.
type Invite struct {
	ID              string
	TokenHash       string
	CreatedByUserID string
	Scope           AccountScope
	MaybeProjectID  *string
	ExpiresAt       time.Time
	MaybeUsedByID   *string
	MaybeUsedAt     *time.Time
	CreatedAt       time.Time
}

// RegisterInput carries validated registration parameters into the auth controller.
type RegisterInput struct {
	Email            string
	DisplayName      string
	Password         string
	MaybeInviteToken *string
}

// LoginInput carries login credentials into the auth controller.
type LoginInput struct {
	Email    string
	Password string
}

// AuthResult bundles an authenticated user with the raw opaque session token to set as a cookie.
type AuthResult struct {
	User       User
	Session    Session
	RawToken   string
}

// CreatedInvite bundles a persisted invite record with the raw single-use token returned once.
type CreatedInvite struct {
	Invite   Invite
	RawToken string
}

// PasswordReset represents an admin-issued single-use password reset token.
type PasswordReset struct {
	ID              string
	UserID          string
	TokenHash       string
	CreatedByUserID string
	ExpiresAt       time.Time
	MaybeUsedAt     *time.Time
	CreatedAt       time.Time
}

// CreatedPasswordReset bundles a persisted reset record with the raw single-use token returned once.
type CreatedPasswordReset struct {
	Reset    PasswordReset
	RawToken string
}

// APIToken represents a revocable Personal Access Token for non-browser clients (CLI / MCP).
type APIToken struct {
	ID              string
	UserID          string
	Name            string
	TokenHash       string
	MaybeLastUsedAt *time.Time
	CreatedAt       time.Time
	MaybeRevokedAt  *time.Time
}

// CreatedAPIToken bundles a persisted APIToken with the raw secret returned once.
type CreatedAPIToken struct {
	Token    APIToken
	RawToken string
}

// Passkey represents a user's WebAuthn passkey credential.
type Passkey struct {
	ID              string
	UserID          string
	Name            string
	CredentialID    string
	CredentialJSON  string
	CreatedAt       string
	MaybeLastUsedAt *string
}

// InviteRequest represents a public request for an invite submitted from the login screen.
type InviteRequest struct {
	ID          string
	Email       string
	DisplayName string
	Note        string
	CreatedAt   string
}

// RegistrationStatus describes whether initial admin bootstrap is still needed.
type RegistrationStatus struct {
	NeedsBootstrap   bool
	RegistrationMode RegistrationMode
}
