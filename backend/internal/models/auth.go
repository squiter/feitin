package models

import "time"

// UserRole defines instance-level privilege within Feitin.
type UserRole string

const (
	UserRoleAdmin  UserRole = "admin"
	UserRoleMember UserRole = "member"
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
	CreatedAt    time.Time
	UpdatedAt    time.Time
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

// RegistrationStatus describes whether initial admin bootstrap is still needed.
type RegistrationStatus struct {
	NeedsBootstrap   bool
	RegistrationMode RegistrationMode
}
