package controllers

import (
	"context"
	"crypto/rand"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/squiter/feitin/backend/internal/adapters"
	authdb "github.com/squiter/feitin/backend/internal/db/auth"
	tasksdb "github.com/squiter/feitin/backend/internal/db/tasks"
	domainerrors "github.com/squiter/feitin/backend/internal/errors"
	"github.com/squiter/feitin/backend/internal/logic"
	"github.com/squiter/feitin/backend/internal/models"
)

// AuthDeps bundles dependencies injected into stateless auth controller functions.
type AuthDeps struct {
	Store            authdb.Store
	RegistrationMode models.RegistrationMode
	SessionTTL       time.Duration
	InviteTTL        time.Duration
	Argon2Params     logic.Argon2Params
	DummyHash        string
	Now              func() time.Time
	NewID            func() string
	ReadRand         func([]byte) (int, error)
}

// NewAuthDeps builds AuthDeps with production defaults and a timing-equalization dummy hash.
func NewAuthDeps(
	store authdb.Store,
	registrationMode models.RegistrationMode,
	sessionTTL time.Duration,
	inviteTTL time.Duration,
	argon2Params logic.Argon2Params,
) (AuthDeps, error) {
	dummySalt := make([]byte, logic.PasswordSaltBytes)
	if _, err := rand.Read(dummySalt); err != nil {
		return AuthDeps{}, fmt.Errorf("generate dummy hash salt: %w", err)
	}
	dummyHash, err := logic.HashPassword("feitin-dummy-password-equalization", dummySalt, argon2Params)
	if err != nil {
		return AuthDeps{}, fmt.Errorf("build dummy password hash: %w", err)
	}
	return AuthDeps{
		Store:            store,
		RegistrationMode: registrationMode,
		SessionTTL:       sessionTTL,
		InviteTTL:        inviteTTL,
		Argon2Params:     argon2Params,
		DummyHash:        dummyHash,
		Now:              func() time.Time { return time.Now().UTC() },
		NewID:            func() string { return uuid.NewString() },
		ReadRand:         rand.Read,
	}, nil
}

// CheckHealth verifies SQLite connectivity.
func CheckHealth(ctx context.Context, deps AuthDeps) error {
	return deps.Store.Ping(ctx)
}

// GetRegistrationStatus reports whether initial admin bootstrap is still open.
func GetRegistrationStatus(ctx context.Context, deps AuthDeps) (models.RegistrationStatus, error) {
	count, err := deps.Store.CountUsers(ctx)
	if err != nil {
		return models.RegistrationStatus{}, err
	}
	return models.RegistrationStatus{
		NeedsBootstrap:   count == 0,
		RegistrationMode: deps.RegistrationMode,
	}, nil
}

// Register creates either the bootstrap admin user or an invited member, plus an initial session.
func Register(ctx context.Context, input models.RegisterInput, deps AuthDeps) (models.AuthResult, error) {
	email, err := logic.NormalizeEmail(input.Email)
	if err != nil {
		return models.AuthResult{}, err
	}
	displayName, err := logic.ValidateDisplayName(input.DisplayName)
	if err != nil {
		return models.AuthResult{}, err
	}
	if err := logic.ValidatePassword(input.Password); err != nil {
		return models.AuthResult{}, err
	}

	now := deps.now()
	userCount, err := deps.Store.CountUsers(ctx)
	if err != nil {
		return models.AuthResult{}, err
	}

	var maybeInvite *models.Invite
	var inviteTokenHash string
	if input.MaybeInviteToken != nil && strings.TrimSpace(*input.MaybeInviteToken) != "" {
		inviteTokenHash = logic.HashToken(strings.TrimSpace(*input.MaybeInviteToken))
		maybeInviteRow, err := deps.Store.MaybeGetInviteByTokenHash(ctx, inviteTokenHash)
		if err != nil {
			return models.AuthResult{}, err
		}
		if maybeInviteRow != nil {
			inv, err := adapters.InviteRowToModel(*maybeInviteRow)
			if err != nil {
				return models.AuthResult{}, err
			}
			maybeInvite = &inv
		}
	}

	role, err := logic.CanRegister(deps.RegistrationMode, userCount, maybeInvite, now)
	if err != nil {
		return models.AuthResult{}, err
	}

	salt, err := deps.randomBytes(logic.PasswordSaltBytes)
	if err != nil {
		return models.AuthResult{}, err
	}
	passwordHash, err := logic.HashPassword(input.Password, salt, deps.Argon2Params)
	if err != nil {
		return models.AuthResult{}, err
	}

	rawToken, err := deps.newOpaqueToken()
	if err != nil {
		return models.AuthResult{}, err
	}

	scope := models.AccountScopeHousehold
	if role != models.UserRoleAdmin && maybeInvite != nil && maybeInvite.Scope != "" {
		scope = maybeInvite.Scope
	}
	user := logic.NewUser(deps.newID(), email, displayName, passwordHash, role, scope, now)
	session := logic.NewSession(deps.newID(), user.ID, logic.HashToken(rawToken), deps.SessionTTL, now)

	userRow := adapters.UserModelToRow(user)
	sessionRow := adapters.SessionModelToRow(session)

	if role == models.UserRoleAdmin {
		if err := deps.Store.CreateBootstrapUserAndSession(ctx, userRow, sessionRow); err != nil {
			return models.AuthResult{}, err
		}
	} else {
		nowStr := now.UTC().Format(time.RFC3339)
		if _, err := deps.Store.RedeemInviteAndCreateUserAndSession(ctx, inviteTokenHash, nowStr, userRow, sessionRow); err != nil {
			return models.AuthResult{}, err
		}
	}

	return models.AuthResult{
		User:     user,
		Session:  session,
		RawToken: rawToken,
	}, nil
}

// Login verifies email/password credentials and issues a new database-backed session.
func Login(ctx context.Context, input models.LoginInput, deps AuthDeps) (models.AuthResult, error) {
	email, err := logic.NormalizeEmail(input.Email)
	if err != nil {
		return models.AuthResult{}, domainerrors.Wrap(domainerrors.ErrUnauthorized, "invalid email or password")
	}

	maybeUserRow, err := deps.Store.MaybeGetUserByEmail(ctx, email)
	if err != nil {
		return models.AuthResult{}, err
	}
	if maybeUserRow == nil {
		// Equalize password verification timing when the email does not exist.
		if deps.DummyHash != "" {
			_, _ = logic.VerifyPassword(input.Password, deps.DummyHash)
		}
		return models.AuthResult{}, domainerrors.Wrap(domainerrors.ErrUnauthorized, "invalid email or password")
	}

	user, err := adapters.UserRowToModel(*maybeUserRow)
	if err != nil {
		return models.AuthResult{}, err
	}

	ok, err := logic.VerifyPassword(input.Password, user.PasswordHash)
	if err != nil || !ok {
		return models.AuthResult{}, domainerrors.Wrap(domainerrors.ErrUnauthorized, "invalid email or password")
	}

	rawToken, err := deps.newOpaqueToken()
	if err != nil {
		return models.AuthResult{}, err
	}
	now := deps.now()
	session := logic.NewSession(deps.newID(), user.ID, logic.HashToken(rawToken), deps.SessionTTL, now)

	if err := deps.Store.CreateSession(ctx, adapters.SessionModelToRow(session)); err != nil {
		return models.AuthResult{}, err
	}

	return models.AuthResult{
		User:     user,
		Session:  session,
		RawToken: rawToken,
	}, nil
}

// AuthenticateSession validates an opaque session token and returns its active user.
func AuthenticateSession(ctx context.Context, rawToken string, deps AuthDeps) (models.User, error) {
	trimmed := strings.TrimSpace(rawToken)
	if trimmed == "" {
		return models.User{}, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required")
	}

	tokenHash := logic.HashToken(trimmed)
	maybeSessionRow, err := deps.Store.MaybeGetSessionByTokenHash(ctx, tokenHash)
	if err != nil {
		return models.User{}, err
	}
	if maybeSessionRow == nil {
		return models.User{}, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required")
	}

	session, err := adapters.SessionRowToModel(*maybeSessionRow)
	if err != nil {
		return models.User{}, err
	}

	now := deps.now()
	if !logic.IsSessionActive(session, now) {
		_ = deps.Store.DeleteSessionByTokenHash(ctx, tokenHash)
		return models.User{}, domainerrors.Wrap(domainerrors.ErrUnauthorized, "session expired")
	}

	userRow, err := deps.Store.GetUserByID(ctx, session.UserID)
	if err != nil {
		return models.User{}, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required")
	}
	user, err := adapters.UserRowToModel(userRow)
	if err != nil {
		return models.User{}, err
	}

	_ = deps.Store.TouchSession(ctx, session.ID, now.UTC().Format(time.RFC3339))
	return user, nil
}

// Logout revokes the session associated with rawToken (no-op if absent).
func Logout(ctx context.Context, rawToken string, deps AuthDeps) error {
	trimmed := strings.TrimSpace(rawToken)
	if trimmed == "" {
		return nil
	}
	return deps.Store.DeleteSessionByTokenHash(ctx, logic.HashToken(trimmed))
}

// CreateInvite issues a single-use onboarding token for an authenticated admin.
func CreateInvite(ctx context.Context, actor models.User, rawScope string, deps AuthDeps) (models.CreatedInvite, error) {
	if err := logic.CanCreateInvite(actor); err != nil {
		return models.CreatedInvite{}, err
	}
	scope, err := logic.ValidateAccountScope(rawScope)
	if err != nil {
		return models.CreatedInvite{}, err
	}

	rawToken, err := deps.newOpaqueToken()
	if err != nil {
		return models.CreatedInvite{}, err
	}

	now := deps.now()
	invite := logic.NewInvite(deps.newID(), actor.ID, scope, logic.HashToken(rawToken), deps.InviteTTL, now)
	if err := deps.Store.CreateInvite(ctx, adapters.InviteModelToRow(invite)); err != nil {
		return models.CreatedInvite{}, err
	}

	return models.CreatedInvite{
		Invite:   invite,
		RawToken: rawToken,
	}, nil
}

// ListUsers returns all accounts on the instance and their activity for an authenticated admin.
func ListUsers(ctx context.Context, actor models.User, deps AuthDeps) ([]models.UserActivity, error) {
	if err := logic.CanManageUsers(actor); err != nil {
		return nil, err
	}
	rows, err := deps.Store.ListUserActivity(ctx, logic.ActivityWindowStart(deps.now()))
	if err != nil {
		return nil, err
	}
	out := make([]models.UserActivity, 0, len(rows))
	for _, row := range rows {
		u, err := adapters.UserRowToModel(row.User)
		if err != nil {
			return nil, err
		}
		out = append(out, models.UserActivity{
			User:                u,
			MaybeLastSeenAt:     row.MaybeLastSeenAt,
			MaybeLastTokenUseAt: row.MaybeLastTokenUseAt,
			MaybeLastEditAt:     row.MaybeLastEditAt,
			ActiveDays30:        row.ActiveDays,
		})
	}
	return out, nil
}

// DeleteUser deletes a non-self account and its lists on behalf of an admin. Each collaborator
// keeps the tasks they created there in a new personal list with the same name.
func DeleteUser(ctx context.Context, actor models.User, targetUserID string, deps TaskDeps) error {
	if err := logic.CanDeleteUser(actor, targetUserID); err != nil {
		return err
	}
	unlock := deps.lockWrite()
	defer unlock()

	lists, err := deps.Store.ListCollaboratorLists(ctx, targetUserID)
	if err != nil {
		return err
	}
	now := deps.now().Format(time.RFC3339)
	splits := make([]tasksdb.ProjectSplitRow, 0, len(lists))
	for _, list := range lists {
		splits = append(splits, tasksdb.ProjectSplitRow{
			SourceProjectID: list.ProjectID,
			CodePrefixBase:  logic.TaskCodePrefix(list.Name),
			NewProject: tasksdb.ProjectRow{
				ID:          deps.newID(),
				OwnerUserID: list.CollaboratorUserID,
				Name:        list.Name,
				Visibility:  string(models.ProjectVisibilityPersonal),
				Color:       list.Color,
				SortOrder:   list.SortOrder,
				CreatedAt:   now,
				UpdatedAt:   now,
			},
		})
	}
	affectedUserIDs, err := deps.Store.DeleteUser(ctx, targetUserID, logic.DeletedUserName, splits)
	if err != nil {
		return err
	}
	for _, userID := range affectedUserIDs {
		deps.notifySync(ctx, models.ProjectVisibilityPersonal, userID)
	}
	return nil
}

// CreatePasswordReset issues a single-use 24h password reset link token for targetUserID.
func CreatePasswordReset(ctx context.Context, actor models.User, targetUserID string, deps AuthDeps) (models.CreatedPasswordReset, error) {
	if err := logic.CanManageUsers(actor); err != nil {
		return models.CreatedPasswordReset{}, err
	}
	if _, err := deps.Store.GetUserByID(ctx, targetUserID); err != nil {
		return models.CreatedPasswordReset{}, err
	}
	rawToken, err := deps.newOpaqueToken()
	if err != nil {
		return models.CreatedPasswordReset{}, err
	}
	now := deps.now()
	ttl := 24 * time.Hour
	reset := models.PasswordReset{
		ID:              deps.newID(),
		UserID:          targetUserID,
		TokenHash:       logic.HashToken(rawToken),
		CreatedByUserID: actor.ID,
		ExpiresAt:       now.Add(ttl),
		CreatedAt:       now,
	}
	if err := deps.Store.CreatePasswordReset(ctx, authdb.PasswordResetRow{
		ID:              reset.ID,
		UserID:          reset.UserID,
		TokenHash:       reset.TokenHash,
		CreatedByUserID: reset.CreatedByUserID,
		ExpiresAt:       reset.ExpiresAt.UTC().Format(time.RFC3339),
		CreatedAt:       reset.CreatedAt.UTC().Format(time.RFC3339),
	}); err != nil {
		return models.CreatedPasswordReset{}, err
	}
	return models.CreatedPasswordReset{
		Reset:    reset,
		RawToken: rawToken,
	}, nil
}

// ResetPassword redeems a single-use password reset token, updates the password, revokes old sessions, and logs the user in.
func ResetPassword(ctx context.Context, rawResetToken string, newPassword string, deps AuthDeps) (models.AuthResult, error) {
	trimmed := strings.TrimSpace(rawResetToken)
	if trimmed == "" {
		return models.AuthResult{}, domainerrors.Wrap(domainerrors.ErrInvalidInput, "reset token is required")
	}
	if err := logic.ValidatePassword(newPassword); err != nil {
		return models.AuthResult{}, err
	}
	salt, err := deps.randomBytes(logic.PasswordSaltBytes)
	if err != nil {
		return models.AuthResult{}, err
	}
	passwordHash, err := logic.HashPassword(newPassword, salt, deps.Argon2Params)
	if err != nil {
		return models.AuthResult{}, err
	}
	rawSessionToken, err := deps.newOpaqueToken()
	if err != nil {
		return models.AuthResult{}, err
	}
	now := deps.now()
	session := logic.NewSession(deps.newID(), "", logic.HashToken(rawSessionToken), deps.SessionTTL, now)
	userRow, err := deps.Store.RedeemPasswordResetAndCreateSession(
		ctx,
		logic.HashToken(trimmed),
		passwordHash,
		now.UTC().Format(time.RFC3339),
		adapters.SessionModelToRow(session),
	)
	if err != nil {
		return models.AuthResult{}, err
	}
	user, err := adapters.UserRowToModel(userRow)
	if err != nil {
		return models.AuthResult{}, err
	}
	session.UserID = user.ID
	return models.AuthResult{
		User:     user,
		Session:  session,
		RawToken: rawSessionToken,
	}, nil
}

// CreateAPIToken generates a revocable Personal Access Token (ftn_<opaque>) for actor.
func CreateAPIToken(ctx context.Context, actor models.User, rawName string, deps AuthDeps) (models.CreatedAPIToken, error) {
	name, err := logic.ValidateAPITokenName(rawName)
	if err != nil {
		return models.CreatedAPIToken{}, err
	}
	opaque, err := deps.newOpaqueToken()
	if err != nil {
		return models.CreatedAPIToken{}, err
	}
	rawToken := logic.APITokenPrefix + opaque
	now := deps.now()
	tok := models.APIToken{
		ID:        deps.newID(),
		UserID:    actor.ID,
		Name:      name,
		TokenHash: logic.HashToken(rawToken),
		CreatedAt: now,
	}
	if err := deps.Store.CreateAPIToken(ctx, authdb.APITokenRow{
		ID:        tok.ID,
		UserID:    tok.UserID,
		Name:      tok.Name,
		TokenHash: tok.TokenHash,
		CreatedAt: tok.CreatedAt.UTC().Format(time.RFC3339),
	}); err != nil {
		return models.CreatedAPIToken{}, err
	}
	return models.CreatedAPIToken{
		Token:    tok,
		RawToken: rawToken,
	}, nil
}

// ListAPITokens returns all active Personal Access Tokens owned by actor.
func ListAPITokens(ctx context.Context, actor models.User, deps AuthDeps) ([]models.APIToken, error) {
	rows, err := deps.Store.ListActiveAPITokensByUser(ctx, actor.ID)
	if err != nil {
		return nil, err
	}
	out := make([]models.APIToken, 0, len(rows))
	for _, r := range rows {
		createdAt, err := time.Parse(time.RFC3339, r.CreatedAt)
		if err != nil {
			return nil, fmt.Errorf("parse api token created_at: %w", err)
		}
		var lastUsed *time.Time
		if r.MaybeLastUsedAt != nil {
			if parsed, err := time.Parse(time.RFC3339, *r.MaybeLastUsedAt); err == nil {
				u := parsed.UTC()
				lastUsed = &u
			}
		}
		out = append(out, models.APIToken{
			ID:              r.ID,
			UserID:          r.UserID,
			Name:            r.Name,
			TokenHash:       r.TokenHash,
			MaybeLastUsedAt: lastUsed,
			CreatedAt:       createdAt.UTC(),
		})
	}
	return out, nil
}

// RevokeAPIToken revokes a Personal Access Token owned by actor.
func RevokeAPIToken(ctx context.Context, actor models.User, tokenID string, deps AuthDeps) error {
	return deps.Store.RevokeAPIToken(ctx, actor.ID, strings.TrimSpace(tokenID), deps.now().Format(time.RFC3339))
}

// AuthenticateAPIToken validates a raw Bearer PAT and returns its owning User.
func AuthenticateAPIToken(ctx context.Context, rawToken string, deps AuthDeps) (models.User, error) {
	trimmed := strings.TrimSpace(rawToken)
	if !strings.HasPrefix(trimmed, logic.APITokenPrefix) {
		return models.User{}, domainerrors.Wrap(domainerrors.ErrUnauthorized, "invalid bearer token")
	}
	row, err := deps.Store.MaybeGetActiveAPITokenByHash(ctx, logic.HashToken(trimmed))
	if err != nil {
		return models.User{}, err
	}
	if row == nil {
		return models.User{}, domainerrors.Wrap(domainerrors.ErrUnauthorized, "invalid or revoked bearer token")
	}
	userRow, err := deps.Store.GetUserByID(ctx, row.UserID)
	if err != nil {
		return models.User{}, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required")
	}
	user, err := adapters.UserRowToModel(userRow)
	if err != nil {
		return models.User{}, err
	}
	_ = deps.Store.TouchAPIToken(ctx, row.ID, deps.now().Format(time.RFC3339))
	return user, nil
}

// ListPasskeys returns all WebAuthn passkeys registered by actor.
func ListPasskeys(ctx context.Context, actor models.User, deps AuthDeps) ([]models.Passkey, error) {
	rows, err := deps.Store.ListPasskeysByUser(ctx, actor.ID)
	if err != nil {
		return nil, err
	}
	out := make([]models.Passkey, 0, len(rows))
	for _, r := range rows {
		out = append(out, models.Passkey{
			ID:              r.ID,
			UserID:          r.UserID,
			Name:            r.Name,
			CredentialID:    r.CredentialID,
			CredentialJSON:  r.CredentialJSON,
			CreatedAt:       r.CreatedAt,
			MaybeLastUsedAt: r.MaybeLastUsedAt,
		})
	}
	return out, nil
}

// SavePasskey persists a newly verified WebAuthn passkey for actor.
func SavePasskey(ctx context.Context, pk models.Passkey, deps AuthDeps) error {
	return deps.Store.CreatePasskey(ctx, authdb.PasskeyRow{
		ID:              pk.ID,
		UserID:          pk.UserID,
		Name:            pk.Name,
		CredentialID:    pk.CredentialID,
		CredentialJSON:  pk.CredentialJSON,
		CreatedAt:       pk.CreatedAt,
		MaybeLastUsedAt: pk.MaybeLastUsedAt,
	})
}

// DeletePasskey removes a passkey owned by actor.
func DeletePasskey(ctx context.Context, actor models.User, passkeyID string, deps AuthDeps) error {
	return deps.Store.DeletePasskey(ctx, actor.ID, strings.TrimSpace(passkeyID))
}

// FindPasskeyAndUserByCredentialID resolves a discoverable passkey credential to its record and owner.
func FindPasskeyAndUserByCredentialID(ctx context.Context, credentialID string, deps AuthDeps) (models.Passkey, models.User, error) {
	row, err := deps.Store.MaybeGetPasskeyByCredentialID(ctx, credentialID)
	if err != nil || row == nil {
		return models.Passkey{}, models.User{}, domainerrors.Wrap(domainerrors.ErrUnauthorized, "unknown passkey")
	}
	userRow, err := deps.Store.GetUserByID(ctx, row.UserID)
	if err != nil {
		return models.Passkey{}, models.User{}, domainerrors.Wrap(domainerrors.ErrUnauthorized, "unknown user")
	}
	user, err := adapters.UserRowToModel(userRow)
	if err != nil {
		return models.Passkey{}, models.User{}, err
	}
	return models.Passkey{
		ID:              row.ID,
		UserID:          row.UserID,
		Name:            row.Name,
		CredentialID:    row.CredentialID,
		CredentialJSON:  row.CredentialJSON,
		CreatedAt:       row.CreatedAt,
		MaybeLastUsedAt: row.MaybeLastUsedAt,
	}, user, nil
}

// TouchPasskeyCredential updates the stored WebAuthn credential state (sign counter) and last_used_at.
func TouchPasskeyCredential(ctx context.Context, passkeyID string, credentialJSON string, deps AuthDeps) error {
	return deps.Store.UpdatePasskeyCredential(ctx, passkeyID, credentialJSON, deps.now().Format(time.RFC3339))
}

// CreateInviteRequest validates and stores a public invite request submitted from the login screen.
func CreateInviteRequest(ctx context.Context, rawEmail, rawName, rawNote string, deps AuthDeps) (models.InviteRequest, error) {
	email, err := logic.NormalizeEmail(rawEmail)
	if err != nil {
		return models.InviteRequest{}, err
	}
	name, err := logic.ValidateDisplayName(rawName)
	if err != nil {
		return models.InviteRequest{}, err
	}
	note := strings.TrimSpace(rawNote)
	if len(note) > 500 {
		note = note[:500]
	}
	req := models.InviteRequest{
		ID:          deps.newID(),
		Email:       email,
		DisplayName: name,
		Note:        note,
		CreatedAt:   deps.now().Format(time.RFC3339),
	}
	if err := deps.Store.CreateInviteRequest(ctx, authdb.InviteRequestRow{
		ID:          req.ID,
		Email:       req.Email,
		DisplayName: req.DisplayName,
		Note:        req.Note,
		CreatedAt:   req.CreatedAt,
	}); err != nil {
		return models.InviteRequest{}, err
	}
	return req, nil
}

// ListInviteRequests returns pending invite requests for an authenticated admin.
func ListInviteRequests(ctx context.Context, actor models.User, deps AuthDeps) ([]models.InviteRequest, error) {
	if err := logic.CanManageUsers(actor); err != nil {
		return nil, err
	}
	rows, err := deps.Store.ListInviteRequests(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]models.InviteRequest, 0, len(rows))
	for _, r := range rows {
		out = append(out, models.InviteRequest{
			ID:          r.ID,
			Email:       r.Email,
			DisplayName: r.DisplayName,
			Note:        r.Note,
			CreatedAt:   r.CreatedAt,
		})
	}
	return out, nil
}

// DeleteInviteRequest dismisses an invite request for an authenticated admin.
func DeleteInviteRequest(ctx context.Context, actor models.User, id string, deps AuthDeps) error {
	if err := logic.CanManageUsers(actor); err != nil {
		return err
	}
	return deps.Store.DeleteInviteRequest(ctx, strings.TrimSpace(id))
}

// CreateSessionForUser issues a new database-backed session for an already verified user (e.g. WebAuthn Passkey).
func CreateSessionForUser(ctx context.Context, user models.User, deps AuthDeps) (models.AuthResult, error) {
	rawToken, err := deps.newOpaqueToken()
	if err != nil {
		return models.AuthResult{}, err
	}
	now := deps.now()
	session := logic.NewSession(deps.newID(), user.ID, logic.HashToken(rawToken), deps.SessionTTL, now)
	if err := deps.Store.CreateSession(ctx, adapters.SessionModelToRow(session)); err != nil {
		return models.AuthResult{}, err
	}
	return models.AuthResult{
		User:     user,
		Session:  session,
		RawToken: rawToken,
	}, nil
}

func (d AuthDeps) now() time.Time {
	if d.Now != nil {
		return d.Now().UTC()
	}
	return time.Now().UTC()
}

func (d AuthDeps) newID() string {
	if d.NewID != nil {
		return d.NewID()
	}
	return uuid.NewString()
}

func (d AuthDeps) randomBytes(n int) ([]byte, error) {
	buf := make([]byte, n)
	reader := d.ReadRand
	if reader == nil {
		reader = rand.Read
	}
	if _, err := reader(buf); err != nil {
		return nil, fmt.Errorf("read random bytes: %w", err)
	}
	return buf, nil
}

func (d AuthDeps) newOpaqueToken() (string, error) {
	buf, err := d.randomBytes(logic.OpaqueTokenBytes)
	if err != nil {
		return "", err
	}
	return logic.EncodeOpaqueToken(buf)
}
