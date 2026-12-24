package httpin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/squiter/feitin/backend/internal/components"
	"github.com/squiter/feitin/backend/internal/controllers"
	domainerrors "github.com/squiter/feitin/backend/internal/errors"
	"github.com/squiter/feitin/backend/internal/logic"
	"github.com/squiter/feitin/backend/internal/models"
)

const (
	SessionCookieName = "feitin_session"
	maxJSONBodyBytes  = 64 * 1024
)

// RateLimiter checks whether an incoming auth request is within its configured quota.
type RateLimiter interface {
	Allow(key string) bool
}

// ServerOptions configures HTTP boundary security and routing.
type ServerOptions struct {
	Version     string
	PublicURL   string
	SessionTTL  time.Duration
	WebDistDir  string
	AuthDeps    controllers.AuthDeps
	TaskDeps     controllers.TaskDeps
	SyncDeps     controllers.SyncDeps
	ReminderDeps controllers.ReminderDeps
	SyncBroker   *components.SyncBroker
	RateLimiter RateLimiter
	Logger      *slog.Logger
}

// Server is the HTTP diplomat adapter exposing Feitin's REST API.
type versionCheckCache struct {
	mu        sync.Mutex
	checkedAt time.Time
	latest    string
	releaseURL string
}

type Server struct {
	opts         ServerOptions
	mux          *http.ServeMux
	versionCache versionCheckCache
}

type contextKey string

const userContextKey contextKey = "authenticated_user"

// NewServer builds the HTTP handler tree with security headers and CSRF origin protection.
func NewServer(opts ServerOptions) *Server {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	s := &Server{
		opts: opts,
		mux:  http.NewServeMux(),
	}

	s.mux.HandleFunc("GET /healthz", s.handleHealthz)
	s.mux.HandleFunc("GET /api/v1/auth/status", s.handleAuthStatus)
	s.mux.HandleFunc("POST /api/v1/auth/register", s.handleRegister)
	s.mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	s.mux.HandleFunc("POST /api/v1/auth/logout", s.handleLogout)
	s.mux.HandleFunc("GET /api/v1/auth/me", s.requireAuth(s.handleMe))
	s.mux.HandleFunc("POST /api/v1/auth/invites", s.requireAuth(s.handleCreateInvite))
	s.mux.HandleFunc("POST /api/v1/auth/reset-password", s.handleResetPassword)
	s.mux.HandleFunc("GET /api/v1/auth/tokens", s.requireAuth(s.handleListAPITokens))
	s.mux.HandleFunc("POST /api/v1/auth/tokens", s.requireAuth(s.handleCreateAPIToken))
	s.mux.HandleFunc("DELETE /api/v1/auth/tokens/{id}", s.requireAuth(s.handleRevokeAPIToken))
	s.mux.HandleFunc("GET /api/v1/admin/users", s.requireAuth(s.handleAdminListUsers))
	s.mux.HandleFunc("DELETE /api/v1/admin/users/{id}", s.requireAuth(s.handleAdminDeleteUser))
	s.mux.HandleFunc("POST /api/v1/admin/users/{id}/reset-password", s.requireAuth(s.handleAdminCreatePasswordReset))
	s.mux.HandleFunc("GET /api/v1/admin/version", s.requireAuth(s.handleAdminVersion))

	if opts.TaskDeps.Store != nil {
		s.registerTaskRoutes()
	}
	if opts.SyncDeps.SyncStore != nil {
		s.registerSyncRoutes()
	}
	if opts.ReminderDeps.Store != nil {
		s.registerReminderRoutes()
	}
	if strings.TrimSpace(opts.WebDistDir) != "" {
		s.mux.Handle("/", spaFileHandler(opts.WebDistDir))
	}

	return s
}

func spaFileHandler(distDir string) http.Handler {
	cleanDir := filepath.Clean(distDir)
	fileServer := http.FileServer(http.Dir(cleanDir))
	indexPath := filepath.Join(cleanDir, "index.html")

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}
		rel := strings.TrimPrefix(filepath.Clean(r.URL.Path), "/")
		if rel != "" && rel != "." {
			candidate := filepath.Join(cleanDir, rel)
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				fileServer.ServeHTTP(w, r)
				return
			}
		}
		http.ServeFile(w, r, indexPath)
	})
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "same-origin")

	// Bearer PAT requests are immune to browser CSRF and come from non-browser clients (CLI / MCP).
	if isStateChangingMethod(r.Method) && extractBearerToken(r) == "" {
		if !logic.IsOriginAllowed(r.Header.Get("Origin"), s.opts.PublicURL) {
			writeError(w, domainerrors.Wrap(domainerrors.ErrForbidden, "invalid request origin"), s.opts.Logger)
			return
		}
	}

	s.mux.ServeHTTP(w, r)
}

type userWire struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
	Scope       string `json:"scope"`
	CreatedAt   string `json:"created_at"`
}

type authResponseWire struct {
	User userWire `json:"user"`
}

type authStatusWire struct {
	NeedsBootstrap   bool   `json:"needs_bootstrap"`
	RegistrationMode string `json:"registration_mode"`
}

type registerRequestWire struct {
	Email       string  `json:"email"`
	DisplayName string  `json:"display_name"`
	Password    string  `json:"password"`
	InviteToken *string `json:"invite_token,omitempty"`
}

type loginRequestWire struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type createInviteRequestWire struct {
	Scope string `json:"scope"`
}

type inviteResponseWire struct {
	ID        string `json:"id"`
	Token     string `json:"token"`
	Scope     string `json:"scope"`
	ExpiresAt string `json:"expires_at"`
}

type resetPasswordRequestWire struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

type passwordResetResponseWire struct {
	ID        string `json:"id"`
	Token     string `json:"token"`
	ExpiresAt string `json:"expires_at"`
}

type createAPITokenRequestWire struct {
	Name string `json:"name"`
}

type apiTokenWire struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	CreatedAt  string  `json:"created_at"`
	LastUsedAt *string `json:"last_used_at,omitempty"`
}

type createdAPITokenResponseWire struct {
	Token    apiTokenWire `json:"token"`
	RawToken string       `json:"raw_token"`
}

type errorWire struct {
	Error string `json:"error"`
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	if err := controllers.CheckHealth(r.Context(), s.opts.AuthDeps); err != nil {
		s.opts.Logger.Error("healthz check failed", "error", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	status, err := controllers.GetRegistrationStatus(r.Context(), s.opts.AuthDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	writeJSON(w, http.StatusOK, authStatusWire{
		NeedsBootstrap:   status.NeedsBootstrap,
		RegistrationMode: string(status.RegistrationMode),
	})
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	if !s.allowRateLimit("register:ip:" + clientIP(r)) {
		writeError(w, domainerrors.Wrap(domainerrors.ErrRateLimited, "too many attempts, try again later"), s.opts.Logger)
		return
	}

	var req registerRequestWire
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}

	result, err := controllers.Register(r.Context(), models.RegisterInput{
		Email:            req.Email,
		DisplayName:      req.DisplayName,
		Password:         req.Password,
		MaybeInviteToken: req.InviteToken,
	}, s.opts.AuthDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}

	s.setSessionCookie(w, result.RawToken)
	writeJSON(w, http.StatusCreated, authResponseWire{User: userModelToWire(result.User)})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !s.allowRateLimit("login:ip:" + clientIP(r)) {
		writeError(w, domainerrors.Wrap(domainerrors.ErrRateLimited, "too many attempts, try again later"), s.opts.Logger)
		return
	}

	var req loginRequestWire
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}

	if emailKey := strings.ToLower(strings.TrimSpace(req.Email)); emailKey != "" {
		if !s.allowRateLimit("login:email:" + emailKey) {
			writeError(w, domainerrors.Wrap(domainerrors.ErrRateLimited, "too many attempts, try again later"), s.opts.Logger)
			return
		}
	}

	result, err := controllers.Login(r.Context(), models.LoginInput{
		Email:    req.Email,
		Password: req.Password,
	}, s.opts.AuthDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}

	s.setSessionCookie(w, result.RawToken)
	writeJSON(w, http.StatusOK, authResponseWire{User: userModelToWire(result.User)})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(SessionCookieName); err == nil {
		if err := controllers.Logout(r.Context(), cookie.Value, s.opts.AuthDeps); err != nil {
			writeError(w, err, s.opts.Logger)
			return
		}
	}
	s.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	user, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	writeJSON(w, http.StatusOK, authResponseWire{User: userModelToWire(user)})
}

func (s *Server) handleCreateInvite(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}

	var req createInviteRequestWire
	if r.Body != nil && r.ContentLength != 0 {
		if err := decodeJSONBody(r, &req); err != nil && !errors.Is(err, io.EOF) {
			// Allow empty body (legacy clients calling POST /api/v1/auth/invites with no JSON body).
			if r.ContentLength > 0 {
				writeError(w, err, s.opts.Logger)
				return
			}
		}
	}

	created, err := controllers.CreateInvite(r.Context(), actor, req.Scope, s.opts.AuthDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}

	writeJSON(w, http.StatusCreated, inviteResponseWire{
		ID:        created.Invite.ID,
		Token:     created.RawToken,
		Scope:     string(created.Invite.Scope),
		ExpiresAt: created.Invite.ExpiresAt.UTC().Format(time.RFC3339),
	})
}

func (s *Server) handleAdminListUsers(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	users, err := controllers.ListUsers(r.Context(), actor, s.opts.AuthDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	out := make([]userWire, 0, len(users))
	for _, u := range users {
		out = append(out, userModelToWire(u))
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": out})
}

func (s *Server) handleAdminDeleteUser(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	targetID := strings.TrimSpace(r.PathValue("id"))
	if err := controllers.DeleteUser(r.Context(), actor, targetID, s.opts.AuthDeps); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAdminVersion(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	if err := logic.CanManageUsers(actor); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}

	current := strings.TrimSpace(s.opts.Version)
	if current == "" {
		current = "dev"
	}

	latest, releaseURL := s.fetchLatestReleaseCached(r.Context())
	normCur := strings.TrimPrefix(current, "v")
	normLat := strings.TrimPrefix(latest, "v")
	updateAvailable := normLat != "" && normCur != "dev" && normCur != "main" && normCur != normLat

	writeJSON(w, http.StatusOK, map[string]any{
		"current":          current,
		"latest":           latest,
		"update_available": updateAvailable,
		"release_url":      releaseURL,
	})
}

func (s *Server) fetchLatestReleaseCached(ctx context.Context) (string, string) {
	s.versionCache.mu.Lock()
	if time.Since(s.versionCache.checkedAt) < time.Hour && s.versionCache.latest != "" {
		lat, rel := s.versionCache.latest, s.versionCache.releaseURL
		s.versionCache.mu.Unlock()
		return lat, rel
	}
	s.versionCache.mu.Unlock()

	reqCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, "https://api.github.com/repos/squiter/feitin/releases/latest", nil)
	if err != nil {
		return "", ""
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "feitin-version-check")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", ""
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", ""
	}
	var payload struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32*1024)).Decode(&payload); err != nil {
		return "", ""
	}

	s.versionCache.mu.Lock()
	s.versionCache.checkedAt = time.Now()
	s.versionCache.latest = strings.TrimSpace(payload.TagName)
	s.versionCache.releaseURL = strings.TrimSpace(payload.HTMLURL)
	s.versionCache.mu.Unlock()
	return payload.TagName, payload.HTMLURL
}

func (s *Server) handleAdminCreatePasswordReset(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	targetID := strings.TrimSpace(r.PathValue("id"))
	created, err := controllers.CreatePasswordReset(r.Context(), actor, targetID, s.opts.AuthDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	writeJSON(w, http.StatusCreated, passwordResetResponseWire{
		ID:        created.Reset.ID,
		Token:     created.RawToken,
		ExpiresAt: created.Reset.ExpiresAt.UTC().Format(time.RFC3339),
	})
}

func (s *Server) handleResetPassword(w http.ResponseWriter, r *http.Request) {
	if !s.allowRateLimit("reset:" + clientIP(r)) {
		writeError(w, domainerrors.Wrap(domainerrors.ErrRateLimited, "too many attempts, try again later"), s.opts.Logger)
		return
	}
	var req resetPasswordRequestWire
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	result, err := controllers.ResetPassword(r.Context(), req.Token, req.Password, s.opts.AuthDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	s.setSessionCookie(w, result.RawToken)
	writeJSON(w, http.StatusOK, authResponseWire{User: userModelToWire(result.User)})
}

func extractBearerToken(r *http.Request) string {
	raw := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(raw) < 7 || !strings.EqualFold(raw[:7], "Bearer ") {
		return ""
	}
	return strings.TrimSpace(raw[7:])
}

func (s *Server) handleListAPITokens(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	tokens, err := controllers.ListAPITokens(r.Context(), actor, s.opts.AuthDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	out := make([]apiTokenWire, 0, len(tokens))
	for _, t := range tokens {
		var lastUsed *string
		if t.MaybeLastUsedAt != nil {
			s := t.MaybeLastUsedAt.UTC().Format(time.RFC3339)
			lastUsed = &s
		}
		out = append(out, apiTokenWire{
			ID:         t.ID,
			Name:       t.Name,
			CreatedAt:  t.CreatedAt.UTC().Format(time.RFC3339),
			LastUsedAt: lastUsed,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"tokens": out})
}

func (s *Server) handleCreateAPIToken(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	var req createAPITokenRequestWire
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	created, err := controllers.CreateAPIToken(r.Context(), actor, req.Name, s.opts.AuthDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	writeJSON(w, http.StatusCreated, createdAPITokenResponseWire{
		Token: apiTokenWire{
			ID:        created.Token.ID,
			Name:      created.Token.Name,
			CreatedAt: created.Token.CreatedAt.UTC().Format(time.RFC3339),
		},
		RawToken: created.RawToken,
	})
}

func (s *Server) handleRevokeAPIToken(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	tokenID := strings.TrimSpace(r.PathValue("id"))
	if err := controllers.RevokeAPIToken(r.Context(), actor, tokenID, s.opts.AuthDeps); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if bearer := extractBearerToken(r); bearer != "" {
			user, err := controllers.AuthenticateAPIToken(r.Context(), bearer, s.opts.AuthDeps)
			if err != nil {
				writeError(w, err, s.opts.Logger)
				return
			}
			ctx := context.WithValue(r.Context(), userContextKey, user)
			next(w, r.WithContext(ctx))
			return
		}

		cookie, err := r.Cookie(SessionCookieName)
		if err != nil {
			writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
			return
		}

		user, err := controllers.AuthenticateSession(r.Context(), cookie.Value, s.opts.AuthDeps)
		if err != nil {
			writeError(w, err, s.opts.Logger)
			return
		}

		ctx := context.WithValue(r.Context(), userContextKey, user)
		next(w, r.WithContext(ctx))
	}
}

func userFromContext(ctx context.Context) (models.User, bool) {
	user, ok := ctx.Value(userContextKey).(models.User)
	return user, ok
}

func (s *Server) setSessionCookie(w http.ResponseWriter, rawToken string) {
	maxAge := int(s.opts.SessionTTL.Seconds())
	if maxAge <= 0 {
		maxAge = int((30 * 24 * time.Hour).Seconds())
	}
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    rawToken,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   logic.IsHTTPSURL(s.opts.PublicURL),
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   logic.IsHTTPSURL(s.opts.PublicURL),
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) allowRateLimit(key string) bool {
	if s.opts.RateLimiter == nil {
		return true
	}
	return s.opts.RateLimiter.Allow(key)
}

func userModelToWire(user models.User) userWire {
	scope := user.Scope
	if scope == "" {
		scope = models.AccountScopeHousehold
	}
	return userWire{
		ID:          user.ID,
		Email:       user.Email,
		DisplayName: user.DisplayName,
		Role:        string(user.Role),
		Scope:       string(scope),
		CreatedAt:   user.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func decodeJSONBody(r *http.Request, dst any) error {
	limited := io.LimitReader(r.Body, maxJSONBodyBytes+1)
	dec := json.NewDecoder(limited)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		return domainerrors.Wrap(domainerrors.ErrInvalidInput, "invalid JSON request body")
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return domainerrors.Wrap(domainerrors.ErrInvalidInput, "request body must contain a single JSON object")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// Central domain error -> HTTP status mapping (central-error-mapping).
func writeError(w http.ResponseWriter, err error, logger *slog.Logger) {
	status, fallback := mapDomainError(err)
	if status == http.StatusInternalServerError && logger != nil {
		logger.Error("unhandled server error", "error", err)
	}
	writeJSON(w, status, errorWire{Error: domainerrors.PublicMessage(err, fallback)})
}

func mapDomainError(err error) (int, string) {
	switch {
	case errors.Is(err, domainerrors.ErrInvalidInput):
		return http.StatusBadRequest, "invalid request"
	case errors.Is(err, domainerrors.ErrUnauthorized):
		return http.StatusUnauthorized, "unauthorized"
	case errors.Is(err, domainerrors.ErrForbidden):
		return http.StatusForbidden, "forbidden"
	case errors.Is(err, domainerrors.ErrNotFound):
		return http.StatusNotFound, "not found"
	case errors.Is(err, domainerrors.ErrConflict):
		return http.StatusConflict, "conflict"
	case errors.Is(err, domainerrors.ErrRateLimited):
		return http.StatusTooManyRequests, "too many requests"
	default:
		return http.StatusInternalServerError, "internal server error"
	}
}

func isStateChangingMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}
