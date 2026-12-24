package httpin

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/squiter/feitin/backend/internal/controllers"
	domainerrors "github.com/squiter/feitin/backend/internal/errors"
	"github.com/squiter/feitin/backend/internal/models"
)

type webAuthnUser struct {
	user  models.User
	creds []webauthn.Credential
}

func (u webAuthnUser) WebAuthnID() []byte                         { return []byte(u.user.ID) }
func (u webAuthnUser) WebAuthnName() string                       { return u.user.Email }
func (u webAuthnUser) WebAuthnDisplayName() string                { return u.user.DisplayName }
func (u webAuthnUser) WebAuthnCredentials() []webauthn.Credential { return u.creds }

type passkeyWire struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	CreatedAt  string  `json:"created_at"`
	LastUsedAt *string `json:"last_used_at,omitempty"`
}

func (s *Server) registerPasskeyRoutes() {
	s.mux.HandleFunc("GET /api/v1/auth/passkeys", s.requireAuth(s.handleListPasskeys))
	s.mux.HandleFunc("POST /api/v1/auth/passkeys/register/begin", s.requireAuth(s.handleBeginPasskeyRegister))
	s.mux.HandleFunc("POST /api/v1/auth/passkeys/register/finish", s.requireAuth(s.handleFinishPasskeyRegister))
	s.mux.HandleFunc("DELETE /api/v1/auth/passkeys/{id}", s.requireAuth(s.handleDeletePasskey))
	s.mux.HandleFunc("POST /api/v1/auth/passkeys/login/begin", s.handleBeginPasskeyLogin)
	s.mux.HandleFunc("POST /api/v1/auth/passkeys/login/finish", s.handleFinishPasskeyLogin)
}

func (s *Server) handleListPasskeys(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	rows, err := controllers.ListPasskeys(r.Context(), actor, s.opts.AuthDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	out := make([]passkeyWire, 0, len(rows))
	for _, row := range rows {
		out = append(out, passkeyWire{
			ID:         row.ID,
			Name:       row.Name,
			CreatedAt:  row.CreatedAt,
			LastUsedAt: row.MaybeLastUsedAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"passkeys": out})
}

func (s *Server) handleBeginPasskeyRegister(w http.ResponseWriter, r *http.Request) {
	if s.opts.Passkeys == nil {
		writeError(w, domainerrors.Wrap(domainerrors.ErrInvalidInput, "passkeys are not configured"), s.opts.Logger)
		return
	}
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	rows, err := controllers.ListPasskeys(r.Context(), actor, s.opts.AuthDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	creds := make([]webauthn.Credential, 0, len(rows))
	exclusions := make([]protocol.CredentialDescriptor, 0, len(rows))
	for _, row := range rows {
		var c webauthn.Credential
		if json.Unmarshal([]byte(row.CredentialJSON), &c) == nil {
			creds = append(creds, c)
			exclusions = append(exclusions, c.Descriptor())
		}
	}

	options, sessionData, err := s.opts.Passkeys.WebAuthn().BeginRegistration(
		webAuthnUser{user: actor, creds: creds},
		webauthn.WithExclusions(exclusions),
	)
	if err != nil {
		writeError(w, domainerrors.Wrap(domainerrors.ErrInvalidInput, "failed to start passkey registration"), s.opts.Logger)
		return
	}
	challengeID, err := s.opts.Passkeys.SaveSession(*sessionData)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"challenge_id": challengeID,
		"options":      options,
	})
}

func (s *Server) handleFinishPasskeyRegister(w http.ResponseWriter, r *http.Request) {
	if s.opts.Passkeys == nil {
		writeError(w, domainerrors.Wrap(domainerrors.ErrInvalidInput, "passkeys are not configured"), s.opts.Logger)
		return
	}
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}

	var req struct {
		ChallengeID string          `json:"challenge_id"`
		Name        string          `json:"name"`
		Credential  json.RawMessage `json:"credential"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	sessionData, ok := s.opts.Passkeys.ConsumeSession(req.ChallengeID)
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrForbidden, "passkey registration session expired"), s.opts.Logger)
		return
	}

	parsed, err := protocol.ParseCredentialCreationResponseBody(bytes.NewReader(req.Credential))
	if err != nil {
		writeError(w, domainerrors.Wrap(domainerrors.ErrInvalidInput, "invalid passkey creation response"), s.opts.Logger)
		return
	}

	cred, err := s.opts.Passkeys.WebAuthn().CreateCredential(webAuthnUser{user: actor}, sessionData, parsed)
	if err != nil {
		writeError(w, domainerrors.Wrap(domainerrors.ErrForbidden, "passkey verification failed"), s.opts.Logger)
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "Passkey"
	}
	if len(name) > 80 {
		name = name[:80]
	}

	encodedCred, err := json.Marshal(cred)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	nowStr := time.Now().UTC().Format(time.RFC3339)
	id := base64.RawURLEncoding.EncodeToString(cred.ID)
	if len(id) > 64 {
		id = id[:64]
	}
	row := models.Passkey{
		ID:             id,
		UserID:         actor.ID,
		Name:           name,
		CredentialID:   base64.RawURLEncoding.EncodeToString(cred.ID),
		CredentialJSON: string(encodedCred),
		CreatedAt:      nowStr,
	}
	if err := controllers.SavePasskey(r.Context(), row, s.opts.AuthDeps); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"passkey": passkeyWire{
			ID:        row.ID,
			Name:      row.Name,
			CreatedAt: row.CreatedAt,
		},
	})
}

func (s *Server) handleDeletePasskey(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	if err := controllers.DeletePasskey(r.Context(), actor, r.PathValue("id"), s.opts.AuthDeps); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleBeginPasskeyLogin(w http.ResponseWriter, r *http.Request) {
	if s.opts.Passkeys == nil {
		writeError(w, domainerrors.Wrap(domainerrors.ErrInvalidInput, "passkeys are not configured"), s.opts.Logger)
		return
	}
	options, sessionData, err := s.opts.Passkeys.WebAuthn().BeginDiscoverableLogin()
	if err != nil {
		writeError(w, domainerrors.Wrap(domainerrors.ErrInvalidInput, "failed to start passkey login"), s.opts.Logger)
		return
	}
	challengeID, err := s.opts.Passkeys.SaveSession(*sessionData)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"challenge_id": challengeID,
		"options":      options,
	})
}

func (s *Server) handleFinishPasskeyLogin(w http.ResponseWriter, r *http.Request) {
	if s.opts.Passkeys == nil {
		writeError(w, domainerrors.Wrap(domainerrors.ErrInvalidInput, "passkeys are not configured"), s.opts.Logger)
		return
	}
	if !s.allowRateLimit("passkey:" + clientIP(r)) {
		writeError(w, domainerrors.Wrap(domainerrors.ErrRateLimited, "too many attempts, try again later"), s.opts.Logger)
		return
	}

	var req struct {
		ChallengeID string          `json:"challenge_id"`
		Credential  json.RawMessage `json:"credential"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	sessionData, ok := s.opts.Passkeys.ConsumeSession(req.ChallengeID)
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrForbidden, "passkey login session expired"), s.opts.Logger)
		return
	}

	parsed, err := protocol.ParseCredentialRequestResponseBody(io.NopCloser(bytes.NewReader(req.Credential)))
	if err != nil {
		writeError(w, domainerrors.Wrap(domainerrors.ErrInvalidInput, "invalid passkey assertion response"), s.opts.Logger)
		return
	}

	var matchedPK *models.Passkey
	var matchedUser models.User
	cred, err := s.opts.Passkeys.WebAuthn().ValidateDiscoverableLogin(
		func(rawID, _ []byte) (webauthn.User, error) {
			credID := base64.RawURLEncoding.EncodeToString(rawID)
			pk, user, err := controllers.FindPasskeyAndUserByCredentialID(r.Context(), credID, s.opts.AuthDeps)
			if err != nil {
				return nil, err
			}
			var c webauthn.Credential
			if err := json.Unmarshal([]byte(pk.CredentialJSON), &c); err != nil {
				return nil, err
			}
			matchedPK = &pk
			matchedUser = user
			return webAuthnUser{user: user, creds: []webauthn.Credential{c}}, nil
		},
		sessionData,
		parsed,
	)
	if err != nil || matchedPK == nil {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "passkey authentication failed"), s.opts.Logger)
		return
	}

	if updatedJSON, err := json.Marshal(cred); err == nil {
		_ = controllers.TouchPasskeyCredential(r.Context(), matchedPK.ID, string(updatedJSON), s.opts.AuthDeps)
	}

	result, err := controllers.CreateSessionForUser(r.Context(), matchedUser, s.opts.AuthDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	s.setSessionCookie(w, result.RawToken)
	writeJSON(w, http.StatusOK, authResponseWire{User: userModelToWire(result.User)})
}
