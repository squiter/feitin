package httpin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	// A full batch of long descriptions or comments, which clients send without splitting by size.
	maxSyncPushBodyBytes = 4 * 1024 * 1024
)

// RateLimiter checks whether an incoming auth request is within its configured quota.
type RateLimiter interface {
	Allow(key string) bool
}

// ServerOptions configures HTTP boundary security and routing.
type ServerOptions struct {
	Version                      string
	PublicURL                    string
	SessionTTL                   time.Duration
	WebDistDir                   string
	AppleAppID                   string
	AndroidSHA256CertFingerprint string
	AndroidAPKPath               string
	AuthDeps                     controllers.AuthDeps
	TaskDeps                     controllers.TaskDeps
	SyncDeps                     controllers.SyncDeps
	ReminderDeps                 controllers.ReminderDeps
	SyncBroker                   *components.SyncBroker
	BackupManager                *components.SQLiteBackupManager
	Passkeys                     *components.PasskeyService
	RateLimiter                  RateLimiter
	Logger                       *slog.Logger
}

// Server is the HTTP diplomat adapter exposing Feitin's REST API.
type versionCheckCache struct {
	mu         sync.Mutex
	checkedAt  time.Time
	latest     string
	releaseURL string
}

type Server struct {
	opts         ServerOptions
	mux          *http.ServeMux
	versionCache versionCheckCache
}

type contextKey string

const userContextKey contextKey = "authenticated_user"

func (s *Server) handleAppleAppSiteAssociation(w http.ResponseWriter, _ *http.Request) {
	if s.opts.AppleAppID == "" {
		http.NotFound(w, nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"webcredentials": map[string]any{
			"apps": []string{s.opts.AppleAppID},
		},
	})
}

func (s *Server) handleAndroidAssetLinks(w http.ResponseWriter, _ *http.Request) {
	fp := strings.TrimSpace(s.opts.AndroidSHA256CertFingerprint)
	if fp == "" {
		http.NotFound(w, nil)
		return
	}
	if _, err := components.ParseAndroidSHA256Fingerprint(fp); err != nil {
		http.NotFound(w, nil)
		return
	}
	writeJSON(w, http.StatusOK, []map[string]any{
		{
			"relation": []string{"delegate_permission/common.get_login_creds"},
			"target": map[string]any{
				"namespace":                "android_app",
				"package_name":             "app.feitin",
				"sha256_cert_fingerprints": []string{strings.ToUpper(fp)},
			},
		},
	})
}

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
	s.mux.HandleFunc("GET /.well-known/apple-app-site-association", s.handleAppleAppSiteAssociation)
	s.mux.HandleFunc("GET /.well-known/assetlinks.json", s.handleAndroidAssetLinks)
	s.mux.HandleFunc("GET /api/v1/android/download", s.requireAuth(s.handleAndroidDownload))
	s.mux.HandleFunc("GET /api/v1/auth/status", s.handleAuthStatus)
	s.mux.HandleFunc("POST /api/v1/auth/register", s.handleRegister)
	s.mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	s.mux.HandleFunc("POST /api/v1/auth/logout", s.handleLogout)
	s.mux.HandleFunc("GET /api/v1/auth/me", s.requireAuth(s.handleMe))
	s.mux.HandleFunc("POST /api/v1/auth/invites", s.requireAuth(s.handleCreateInvite))
	s.mux.HandleFunc("POST /api/v1/auth/invite-requests", s.handleCreateInviteRequest)
	s.mux.HandleFunc("GET /api/v1/admin/invite-requests", s.requireAuth(s.handleAdminListInviteRequests))
	s.mux.HandleFunc("DELETE /api/v1/admin/invite-requests/{id}", s.requireAuth(s.handleAdminDeleteInviteRequest))
	s.mux.HandleFunc("POST /api/v1/auth/reset-password", s.handleResetPassword)
	s.mux.HandleFunc("GET /api/v1/auth/tokens", s.requireAuth(s.handleListAPITokens))
	s.mux.HandleFunc("POST /api/v1/auth/tokens", s.requireAuth(s.handleCreateAPIToken))
	s.mux.HandleFunc("DELETE /api/v1/auth/tokens/{id}", s.requireAuth(s.handleRevokeAPIToken))
	s.mux.HandleFunc("GET /api/v1/admin/users", s.requireAuth(s.handleAdminListUsers))
	s.mux.HandleFunc("DELETE /api/v1/admin/users/{id}", s.requireAuth(s.handleAdminDeleteUser))
	s.mux.HandleFunc("POST /api/v1/admin/users/{id}/reset-password", s.requireAuth(s.handleAdminCreatePasswordReset))
	s.mux.HandleFunc("GET /api/v1/admin/version", s.requireAuth(s.handleAdminVersion))
	s.mux.HandleFunc("GET /api/v1/admin/backups", s.requireAuth(s.handleAdminListBackups))
	s.mux.HandleFunc("POST /api/v1/admin/backups", s.requireAuth(s.handleAdminCreateBackup))
	s.mux.HandleFunc("GET /api/v1/admin/backups/download", s.requireAuth(s.handleAdminDownloadBackup))
	s.mux.HandleFunc("GET /api/v1/account/export", s.requireAuth(s.handleAccountExport))
	s.mux.HandleFunc("POST /api/v1/account/import", s.requireAuth(s.handleAccountImport))

	if s.opts.TaskDeps.AuthStore == nil {
		s.opts.TaskDeps.AuthStore = opts.AuthDeps.Store
	}
	if opts.TaskDeps.Store != nil {
		s.registerTaskRoutes()
		s.registerCommentRoutes()
	}
	if opts.SyncDeps.SyncStore != nil {
		s.registerSyncRoutes()
	}
	if opts.ReminderDeps.Store != nil {
		s.registerReminderRoutes()
	}
	if opts.Passkeys != nil {
		s.registerPasskeyRoutes()
	}
	if opts.TaskDeps.Store != nil {
		s.registerMCPRoutes()
	}
	if strings.TrimSpace(opts.WebDistDir) != "" {
		s.mux.Handle("/", spaFileHandler(opts.WebDistDir))
	}

	return s
}

func (s *Server) handleAndroidDownload(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if s.opts.AndroidAPKPath == "" {
		http.NotFound(w, r)
		return
	}
	// Keep the open file across an atomic release swap, including on slow connections.
	file, err := os.Open(s.opts.AndroidAPKPath)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(10 * time.Minute))
	w.Header().Set("Content-Type", "application/vnd.android.package-archive")
	w.Header().Set("Content-Disposition", `attachment; filename="Feitin.apk"`)
	http.ServeContent(w, r, "Feitin.apk", info.ModTime(), file)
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

type adminUserWire struct {
	userWire
	LastSeenAt     *string `json:"last_seen_at"`
	LastTokenUseAt *string `json:"last_token_use_at"`
	LastEditAt     *string `json:"last_edit_at"`
	ActiveDays30   int     `json:"active_days_30d"`
}

type authResponseWire struct {
	User         userWire `json:"user"`
	SessionToken string   `json:"session_token,omitempty"`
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

	s.writeAuthSessionResponse(w, r, http.StatusCreated, result)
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

	s.writeAuthSessionResponse(w, r, http.StatusOK, result)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if bearer := extractBearerToken(r); bearer != "" && !strings.HasPrefix(bearer, "ftn_") {
		if err := controllers.Logout(r.Context(), bearer, s.opts.AuthDeps); err != nil {
			writeError(w, err, s.opts.Logger)
			return
		}
	} else if cookie, err := r.Cookie(SessionCookieName); err == nil {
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

func (s *Server) handleCreateInviteRequest(w http.ResponseWriter, r *http.Request) {
	if !s.allowRateLimit("invite-req:" + clientIP(r)) {
		writeError(w, domainerrors.Wrap(domainerrors.ErrRateLimited, "too many attempts, try again later"), s.opts.Logger)
		return
	}
	var req struct {
		Email       string `json:"email"`
		DisplayName string `json:"display_name"`
		Note        string `json:"note"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	created, err := controllers.CreateInviteRequest(r.Context(), req.Email, req.DisplayName, req.Note, s.opts.AuthDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"request": map[string]string{
			"id":           created.ID,
			"email":        created.Email,
			"display_name": created.DisplayName,
			"note":         created.Note,
			"created_at":   created.CreatedAt,
		},
	})
}

func (s *Server) handleAdminListInviteRequests(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	reqs, err := controllers.ListInviteRequests(r.Context(), actor, s.opts.AuthDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	out := make([]map[string]string, 0, len(reqs))
	for _, item := range reqs {
		out = append(out, map[string]string{
			"id":           item.ID,
			"email":        item.Email,
			"display_name": item.DisplayName,
			"note":         item.Note,
			"created_at":   item.CreatedAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"requests": out})
}

func (s *Server) handleAdminDeleteInviteRequest(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	if err := controllers.DeleteInviteRequest(r.Context(), actor, r.PathValue("id"), s.opts.AuthDeps); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	w.WriteHeader(http.StatusNoContent)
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
	writeJSON(w, http.StatusOK, map[string]any{"users": userActivityToWire(users)})
}

func (s *Server) handleAdminDeleteUser(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	targetID := strings.TrimSpace(r.PathValue("id"))
	if err := controllers.DeleteUser(r.Context(), actor, targetID, s.opts.TaskDeps); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAdminListBackups(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	if err := logic.CanManageUsers(actor); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	if s.opts.BackupManager == nil {
		writeJSON(w, http.StatusOK, map[string]any{"backups": []any{}})
		return
	}
	files, err := s.opts.BackupManager.ListSnapshots()
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"backups": files})
}

func (s *Server) handleAdminCreateBackup(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	if err := logic.CanManageUsers(actor); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	if s.opts.BackupManager == nil {
		writeError(w, domainerrors.Wrap(domainerrors.ErrInvalidInput, "backup manager not configured"), s.opts.Logger)
		return
	}
	info, err := s.opts.BackupManager.CreateSnapshot(r.Context(), time.Now())
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"backup": info})
}

func (s *Server) handleAdminDownloadBackup(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	if err := logic.CanManageUsers(actor); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	if s.opts.BackupManager == nil {
		writeError(w, domainerrors.Wrap(domainerrors.ErrInvalidInput, "backup manager not configured"), s.opts.Logger)
		return
	}
	tmpPath, err := s.opts.BackupManager.CreateTempSnapshot(r.Context())
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	defer func() { _ = os.Remove(tmpPath) }()

	filename := fmt.Sprintf("feitin-%s.db", time.Now().Format("2006-01-02"))
	w.Header().Set("Content-Type", "application/x-sqlite3")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	http.ServeFile(w, r, tmpPath)
}

type accountBackupPayload struct {
	SchemaVersion int                 `json:"schema_version"`
	ExportedAt    string              `json:"exported_at"`
	Projects      []backupProjectWire `json:"projects"`
	Sections      []sectionWire       `json:"sections"`
	Tasks         []taskWire          `json:"tasks"`
	Comments      []commentWire       `json:"comments"`
}

type backupProjectWire struct {
	projectWire
	CodePrefix     string `json:"code_prefix,omitempty"`
	LastTaskNumber int    `json:"last_task_number,omitempty"`
}

func (s *Server) handleAccountExport(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	pull, err := controllers.PullSync(r.Context(), actor, 0, s.opts.SyncDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	sequences, err := controllers.ListCodeSequences(r.Context(), actor, s.opts.TaskDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	projects := make([]backupProjectWire, 0, len(pull.Projects))
	for _, p := range pull.Projects {
		if p.MaybeDeletedAt == nil {
			sequence := sequences[p.ID]
			projects = append(projects, backupProjectWire{
				projectWire:    projectModelToWire(p),
				CodePrefix:     sequence.Prefix,
				LastTaskNumber: sequence.LastNumber,
			})
		}
	}
	sections := make([]sectionWire, 0, len(pull.Sections))
	for _, sec := range pull.Sections {
		if sec.MaybeDeletedAt == nil {
			sections = append(sections, sectionModelToWire(sec))
		}
	}
	tasks := make([]taskWire, 0, len(pull.Tasks))
	for _, t := range pull.Tasks {
		if t.MaybeDeletedAt == nil {
			tasks = append(tasks, taskModelToWire(t))
		}
	}

	comments := make([]commentWire, 0, len(pull.Comments))
	for _, c := range pull.Comments {
		if c.MaybeDeletedAt == nil {
			comments = append(comments, commentModelToWire(c))
		}
	}

	filename := fmt.Sprintf("feitin-backup-%s.json", time.Now().Format("2006-01-02"))
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	writeJSON(w, http.StatusOK, accountBackupPayload{
		SchemaVersion: 1,
		ExportedAt:    time.Now().UTC().Format(time.RFC3339),
		Projects:      projects,
		Sections:      sections,
		Tasks:         tasks,
		Comments:      comments,
	})
}

func (s *Server) handleAccountImport(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	// Allow larger backup payloads (up to 8 MiB).
	r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
	var payload accountBackupPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, domainerrors.Wrap(domainerrors.ErrInvalidInput, "invalid backup JSON"), s.opts.Logger)
		return
	}
	if payload.SchemaVersion != 1 {
		writeError(w, domainerrors.Wrap(domainerrors.ErrInvalidInput, "unsupported backup schema_version"), s.opts.Logger)
		return
	}

	result, err := controllers.ImportAccountBackup(r.Context(), actor, accountBackupWireToModel(payload), s.opts.SyncDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{
		"imported_projects": result.ImportedProjects,
		"imported_sections": result.ImportedSections,
		"imported_tasks":    result.ImportedTasks,
		"imported_comments": result.ImportedComments,
		"skipped_projects":  result.SkippedProjects,
		"skipped_sections":  result.SkippedSections,
		"skipped_tasks":     result.SkippedTasks,
		"skipped_comments":  result.SkippedComments,
	})
}

func accountBackupWireToModel(w accountBackupPayload) models.AccountBackup {
	backup := models.AccountBackup{
		Projects:      make([]models.Project, 0, len(w.Projects)),
		CodeSequences: make(map[string]models.CodeSequence, len(w.Projects)),
		Sections:      make([]models.Section, 0, len(w.Sections)),
		Tasks:         make([]models.Task, 0, len(w.Tasks)),
		Comments:      make([]models.Comment, 0, len(w.Comments)),
	}
	for _, p := range w.Projects {
		backup.CodeSequences[p.ID] = models.CodeSequence{Prefix: p.CodePrefix, LastNumber: p.LastTaskNumber}
		backup.Projects = append(backup.Projects, models.Project{
			ID:          p.ID,
			OwnerUserID: p.OwnerUserID,
			Name:        p.Name,
			Visibility:  models.ProjectVisibility(p.Visibility),
			IsInbox:     p.IsInbox,
			Color:       p.Color,
			SortOrder:   p.SortOrder,
		})
	}
	for _, sec := range w.Sections {
		backup.Sections = append(backup.Sections, models.Section{
			ID:        sec.ID,
			ProjectID: sec.ProjectID,
			Name:      sec.Name,
			SortOrder: sec.SortOrder,
		})
	}
	for _, t := range w.Tasks {
		var maybeCompletedAt *time.Time
		if t.CompletedAt != nil {
			// Restoring only needs to know that the task was completed.
			completedAt, _ := time.Parse(time.RFC3339, *t.CompletedAt)
			maybeCompletedAt = &completedAt
		}
		backup.Tasks = append(backup.Tasks, models.Task{
			ID:               t.ID,
			Code:             t.Code,
			ProjectID:        t.ProjectID,
			MaybeSectionID:   t.SectionID,
			Title:            t.Title,
			Description:      t.Description,
			Priority:         t.Priority,
			Labels:           t.Labels,
			MaybeDueDate:     t.DueDate,
			MaybeDueTime:     t.DueTime,
			MaybeDeadline:    t.DeadlineDate,
			MaybeRecurrence:  recurrenceWireToModel(t.Recurrence),
			MaybeCompletedAt: maybeCompletedAt,
			SortOrder:        t.SortOrder,
		})
	}
	for _, c := range w.Comments {
		// A missing or invalid date stays zero and the restore uses the current time.
		createdAt, _ := time.Parse(time.RFC3339, c.CreatedAt)
		updatedAt, _ := time.Parse(time.RFC3339, c.UpdatedAt)
		backup.Comments = append(backup.Comments, models.Comment{
			ID:                c.ID,
			TaskID:            c.TaskID,
			MaybeAuthorUserID: c.AuthorUserID,
			AuthorName:        c.AuthorName,
			Body:              c.Body,
			CreatedAt:         createdAt,
			UpdatedAt:         updatedAt,
		})
	}
	return backup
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
	s.writeAuthSessionResponse(w, r, http.StatusOK, result)
}

func (s *Server) writeAuthSessionResponse(w http.ResponseWriter, r *http.Request, status int, result models.AuthResult) {
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Feitin-Session-Mode")), "bearer") {
		writeJSON(w, status, authResponseWire{
			User:         userModelToWire(result.User),
			SessionToken: result.RawToken,
		})
		return
	}
	s.setSessionCookie(w, result.RawToken)
	writeJSON(w, status, authResponseWire{User: userModelToWire(result.User)})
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
			var (
				user models.User
				err  error
			)
			if strings.HasPrefix(bearer, "ftn_") {
				user, err = controllers.AuthenticateAPIToken(r.Context(), bearer, s.opts.AuthDeps)
			} else {
				user, err = controllers.AuthenticateSession(r.Context(), bearer, s.opts.AuthDeps)
			}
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

func userActivityToWire(users []models.UserActivity) []adminUserWire {
	out := make([]adminUserWire, 0, len(users))
	for _, u := range users {
		out = append(out, adminUserWire{
			userWire:       userModelToWire(u.User),
			LastSeenAt:     u.MaybeLastSeenAt,
			LastTokenUseAt: u.MaybeLastTokenUseAt,
			LastEditAt:     u.MaybeLastEditAt,
			ActiveDays30:   u.ActiveDays30,
		})
	}
	return out
}

func decodeJSONBody(r *http.Request, dst any) error {
	return decodeJSONBodyUpTo(r, dst, maxJSONBodyBytes)
}

func decodeJSONBodyUpTo(r *http.Request, dst any, maxBytes int64) error {
	limited := io.LimitReader(r.Body, maxBytes+1)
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
