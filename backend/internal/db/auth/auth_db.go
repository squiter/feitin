package authdb

import "context"

// Store defines SQLite persistence operations for authentication, sessions, and invites.
type Store interface {
	Ping(ctx context.Context) error
	CountUsers(ctx context.Context) (int, error)
	GetUserByID(ctx context.Context, userID string) (UserRow, error)
	MaybeGetUserByEmail(ctx context.Context, normalizedEmail string) (*UserRow, error)
	CreateBootstrapUserAndSession(ctx context.Context, user UserRow, session SessionRow) error
	RedeemInviteAndCreateUserAndSession(
		ctx context.Context,
		inviteTokenHash string,
		nowRFC3339 string,
		user UserRow,
		session SessionRow,
	) (*string, error)
	CreateSession(ctx context.Context, session SessionRow) error
	MaybeGetSessionByTokenHash(ctx context.Context, tokenHash string) (*SessionRow, error)
	TouchSession(ctx context.Context, sessionID string, lastSeenAtRFC3339 string) error
	DeleteSessionByTokenHash(ctx context.Context, tokenHash string) error
	CreateInvite(ctx context.Context, invite InviteRow) error
	CountInvitesByUser(ctx context.Context, userID string) (int, error)
	MaybeGetInviteByTokenHash(ctx context.Context, tokenHash string) (*InviteRow, error)
	ListUsers(ctx context.Context) ([]UserRow, error)
	DeleteUserByID(ctx context.Context, userID string) error
	CreatePasswordReset(ctx context.Context, reset PasswordResetRow) error
	RedeemPasswordResetAndCreateSession(
		ctx context.Context,
		tokenHash string,
		newPasswordHash string,
		nowRFC3339 string,
		session SessionRow,
	) (UserRow, error)
	CreateAPIToken(ctx context.Context, row APITokenRow) error
	ListActiveAPITokensByUser(ctx context.Context, userID string) ([]APITokenRow, error)
	MaybeGetActiveAPITokenByHash(ctx context.Context, tokenHash string) (*APITokenRow, error)
	TouchAPIToken(ctx context.Context, tokenID string, lastUsedAtRFC3339 string) error
	RevokeAPIToken(ctx context.Context, userID string, tokenID string, revokedAt string) error
	CreatePasskey(ctx context.Context, row PasskeyRow) error
	ListPasskeysByUser(ctx context.Context, userID string) ([]PasskeyRow, error)
	MaybeGetPasskeyByCredentialID(ctx context.Context, credentialID string) (*PasskeyRow, error)
	UpdatePasskeyCredential(ctx context.Context, id string, credentialJSON string, lastUsedAt string) error
	DeletePasskey(ctx context.Context, userID string, passkeyID string) error
	CreateInviteRequest(ctx context.Context, row InviteRequestRow) error
	ListInviteRequests(ctx context.Context) ([]InviteRequestRow, error)
	DeleteInviteRequest(ctx context.Context, id string) error
}
