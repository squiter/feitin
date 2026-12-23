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

	user := logic.NewUser(deps.newID(), email, displayName, passwordHash, role, now)
	session := logic.NewSession(deps.newID(), user.ID, logic.HashToken(rawToken), deps.SessionTTL, now)

	userRow := adapters.UserModelToRow(user)
	sessionRow := adapters.SessionModelToRow(session)

	if role == models.UserRoleAdmin {
		if err := deps.Store.CreateBootstrapUserAndSession(ctx, userRow, sessionRow); err != nil {
			return models.AuthResult{}, err
		}
	} else {
		nowStr := now.UTC().Format(time.RFC3339)
		if err := deps.Store.RedeemInviteAndCreateUserAndSession(ctx, inviteTokenHash, nowStr, userRow, sessionRow); err != nil {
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
func CreateInvite(ctx context.Context, actor models.User, deps AuthDeps) (models.CreatedInvite, error) {
	if err := logic.CanCreateInvite(actor); err != nil {
		return models.CreatedInvite{}, err
	}

	rawToken, err := deps.newOpaqueToken()
	if err != nil {
		return models.CreatedInvite{}, err
	}

	now := deps.now()
	invite := logic.NewInvite(deps.newID(), actor.ID, logic.HashToken(rawToken), deps.InviteTTL, now)
	if err := deps.Store.CreateInvite(ctx, adapters.InviteModelToRow(invite)); err != nil {
		return models.CreatedInvite{}, err
	}

	return models.CreatedInvite{
		Invite:   invite,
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
