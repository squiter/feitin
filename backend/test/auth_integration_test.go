package test_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/squiter/feitin/backend/internal/components"
	"github.com/squiter/feitin/backend/internal/controllers"
	authdb "github.com/squiter/feitin/backend/internal/db/auth"
	remindersdb "github.com/squiter/feitin/backend/internal/db/reminders"
	syncdb "github.com/squiter/feitin/backend/internal/db/sync"
	tasksdb "github.com/squiter/feitin/backend/internal/db/tasks"
	httpin "github.com/squiter/feitin/backend/internal/diplomat/http_in"
	"github.com/squiter/feitin/backend/internal/logic"
	"github.com/squiter/feitin/backend/internal/models"
	"github.com/squiter/feitin/backend/migrations"
)

type testApp struct {
	server       *httptest.Server
	db           *sql.DB
	dbPath       string
	publicURL    string
	clock        *fakeClock
	reminderDeps controllers.ReminderDeps
}

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func newFakeClock(t time.Time) *fakeClock {
	return &fakeClock{now: t.UTC()}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type appOptions struct {
	publicURL         string
	registrationMode  models.RegistrationMode
	sessionTTL        time.Duration
	inviteTTL         time.Duration
	rateLimit         int
	rateWindow        time.Duration
	pushSender        controllers.PushSender
	vapidPublicKey    string
	allowLoopbackHTTP bool
}

func newTestApp(t *testing.T, opts appOptions) *testApp {
	t.Helper()

	if opts.publicURL == "" {
		opts.publicURL = "https://feitin.example.com"
	}
	if opts.registrationMode == "" {
		opts.registrationMode = models.RegistrationModeInvite
	}
	if opts.sessionTTL == 0 {
		opts.sessionTTL = 24 * time.Hour
	}
	if opts.inviteTTL == 0 {
		opts.inviteTTL = 2 * time.Hour
	}
	if opts.rateLimit == 0 {
		opts.rateLimit = 50
	}
	if opts.rateWindow == 0 {
		opts.rateWindow = time.Minute
	}

	dbPath := filepath.Join(t.TempDir(), "feitin-test.db")
	sqliteDB, err := components.OpenSQLite(context.Background(), dbPath, migrations.Files)
	if err != nil {
		t.Fatalf("OpenSQLite failed: %v", err)
	}
	t.Cleanup(func() { _ = sqliteDB.Close() })

	clock := newFakeClock(time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC))

	// Fast Argon2id parameters keep integration tests sub-second while testing the exact PHC format and flow.
	testArgon := logic.Argon2Params{
		MemoryKiB:   8 * 1024,
		Iterations:  1,
		Parallelism: 1,
		KeyLength:   32,
	}

	store := authdb.NewSQLiteStore(sqliteDB)
	authDeps, err := controllers.NewAuthDeps(
		store,
		opts.registrationMode,
		opts.sessionTTL,
		opts.inviteTTL,
		testArgon,
	)
	if err != nil {
		t.Fatalf("NewAuthDeps failed: %v", err)
	}
	authDeps.Now = clock.Now

	syncStore := syncdb.NewSQLiteStore(sqliteDB)
	syncBroker := components.NewSyncBroker()
	syncPublisher := httpin.SyncBrokerAdapter{Broker: syncBroker}

	remindersStore := remindersdb.NewSQLiteStore(sqliteDB)
	taskStore := tasksdb.NewSQLiteStore(sqliteDB)
	taskDeps := controllers.NewTaskDeps(taskStore)
	taskDeps.ReminderStore = remindersStore
	taskDeps.Location = time.UTC
	taskDeps.Now = clock.Now
	taskDeps.Publisher = syncPublisher
	taskDeps.SeqReader = syncStore.GetCurrentSeq

	syncDeps := controllers.SyncDeps{
		SyncStore: syncStore,
		TaskDeps:  taskDeps,
		Publisher: syncPublisher,
		Now:       clock.Now,
	}
	reminderDeps := controllers.ReminderDeps{
		Store:             remindersStore,
		TaskDeps:          taskDeps,
		PushSender:        opts.pushSender,
		VAPIDPublicKey:    opts.vapidPublicKey,
		AllowLoopbackHTTP: opts.allowLoopbackHTTP,
		Now:               clock.Now,
	}

	limiter := components.NewRateLimiter(opts.rateLimit, opts.rateWindow, clock.Now)
	discardLogger := slog.New(slog.NewTextHandler(io.Discard, nil))

	handler := httpin.NewServer(httpin.ServerOptions{
		PublicURL:      opts.publicURL,
		AndroidAPKPath: filepath.Join(filepath.Dir(dbPath), "android", "Feitin.apk"),
		SessionTTL:     opts.sessionTTL,
		AuthDeps:       authDeps,
		TaskDeps:       taskDeps,
		SyncDeps:       syncDeps,
		ReminderDeps:   reminderDeps,
		SyncBroker:     syncBroker,
		BackupManager:  components.NewSQLiteBackupManager(sqliteDB, filepath.Join(t.TempDir(), "backups"), 14),
		Passkeys:       mustPasskeyService(t, opts.publicURL),
		RateLimiter:    limiter,
		Logger:         discardLogger,
	})

	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	return &testApp{
		server:       srv,
		db:           sqliteDB,
		dbPath:       dbPath,
		publicURL:    opts.publicURL,
		clock:        clock,
		reminderDeps: reminderDeps,
	}
}

func mustPasskeyService(t *testing.T, publicURL string) *components.PasskeyService {
	t.Helper()
	svc, err := components.NewPasskeyService(publicURL, "")
	if err != nil {
		t.Fatalf("NewPasskeyService: %v", err)
	}
	return svc
}

func newBrowserClient(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar.New failed: %v", err)
	}
	return &http.Client{Jar: jar}
}

func (a *testApp) doJSON(
	t *testing.T,
	client *http.Client,
	method string,
	path string,
	body any,
	origin string,
) *http.Response {
	t.Helper()

	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("json.Marshal failed: %v", err)
		}
		reader = bytes.NewReader(encoded)
	}

	req, err := http.NewRequest(method, a.server.URL+path, reader)
	if err != nil {
		t.Fatalf("http.NewRequest failed: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}

	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("client.Do(%s %s) failed: %v", method, path, err)
	}
	return resp
}

func decodeBody[T any](t *testing.T, resp *http.Response) T {
	t.Helper()
	defer func() { _ = resp.Body.Close() }()
	var out T
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode response body failed: %v", err)
	}
	return out
}

type authResp struct {
	User struct {
		ID          string `json:"id"`
		Email       string `json:"email"`
		DisplayName string `json:"display_name"`
		Role        string `json:"role"`
		CreatedAt   string `json:"created_at"`
	} `json:"user"`
}

type statusResp struct {
	NeedsBootstrap   bool   `json:"needs_bootstrap"`
	RegistrationMode string `json:"registration_mode"`
}

type inviteResp struct {
	ID        string `json:"id"`
	Token     string `json:"token"`
	ExpiresAt string `json:"expires_at"`
}

type errorResp struct {
	Error string `json:"error"`
}

func findCookie(resp *http.Response, name string) *http.Cookie {
	for _, c := range resp.Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestHealthzAndSQLitePragmas(t *testing.T) {
	t.Parallel()

	app := newTestApp(t, appOptions{})
	client := newBrowserClient(t)

	resp := app.doJSON(t, client, http.MethodGet, "/healthz", nil, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /healthz status = %d, want 200", resp.StatusCode)
	}
	body := decodeBody[map[string]string](t, resp)
	if body["status"] != "ok" {
		t.Fatalf("GET /healthz body = %v, want status=ok", body)
	}

	var journalMode string
	if err := app.db.QueryRow(`PRAGMA journal_mode;`).Scan(&journalMode); err != nil {
		t.Fatalf("PRAGMA journal_mode failed: %v", err)
	}
	if !strings.EqualFold(journalMode, "wal") {
		t.Fatalf("journal_mode = %q, want wal", journalMode)
	}

	var fkEnabled int
	if err := app.db.QueryRow(`PRAGMA foreign_keys;`).Scan(&fkEnabled); err != nil {
		t.Fatalf("PRAGMA foreign_keys failed: %v", err)
	}
	if fkEnabled != 1 {
		t.Fatalf("foreign_keys = %d, want 1", fkEnabled)
	}

	// Reopening the same DB file must apply migrations idempotently without error.
	reopened, err := components.OpenSQLite(context.Background(), app.dbPath, migrations.Files)
	if err != nil {
		t.Fatalf("reopening migrated sqlite DB failed: %v", err)
	}
	_ = reopened.Close()
}

func TestBootstrapInviteAndMemberLifecycle(t *testing.T) {
	t.Parallel()

	app := newTestApp(t, appOptions{})
	adminClient := newBrowserClient(t)
	partnerClient := newBrowserClient(t)

	// 1. Fresh instance needs bootstrap.
	statusRes := app.doJSON(t, adminClient, http.MethodGet, "/api/v1/auth/status", nil, "")
	if statusRes.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/auth/status status = %d, want 200", statusRes.StatusCode)
	}
	st := decodeBody[statusResp](t, statusRes)
	if !st.NeedsBootstrap || st.RegistrationMode != "invite" {
		t.Fatalf("unexpected initial status: %+v", st)
	}

	// 2. First user becomes admin and receives an HttpOnly/Secure/SameSite=Lax session cookie.
	regRes := app.doJSON(t, adminClient, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email":        "Admin@Example.com",
		"display_name": "Alex",
		"password":     "super-secret-passphrase",
	}, app.publicURL)
	if regRes.StatusCode != http.StatusCreated {
		t.Fatalf("bootstrap register status = %d, want 201", regRes.StatusCode)
	}
	sessionCookie := findCookie(regRes, httpin.SessionCookieName)
	if sessionCookie == nil {
		t.Fatal("expected session cookie on register")
	}
	if !sessionCookie.HttpOnly || !sessionCookie.Secure || sessionCookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("unexpected cookie attributes: %+v", sessionCookie)
	}
	adminBody := decodeBody[authResp](t, regRes)
	if adminBody.User.Email != "admin@example.com" || adminBody.User.Role != "admin" {
		t.Fatalf("unexpected bootstrap user: %+v", adminBody.User)
	}

	// Verify DB only stores the SHA-256 hash, never the raw session token.
	var storedHash string
	if err := app.db.QueryRow(`SELECT token_hash FROM sessions WHERE user_id = ?`, adminBody.User.ID).Scan(&storedHash); err != nil {
		t.Fatalf("query session hash failed: %v", err)
	}
	if storedHash == sessionCookie.Value || storedHash != logic.HashToken(sessionCookie.Value) {
		t.Fatal("session token must be stored only as SHA-256 hash")
	}

	// 3. Status now reports bootstrap completed.
	statusRes2 := app.doJSON(t, adminClient, http.MethodGet, "/api/v1/auth/status", nil, "")
	st2 := decodeBody[statusResp](t, statusRes2)
	if st2.NeedsBootstrap {
		t.Fatal("expected needs_bootstrap=false after first user registered")
	}

	// 4. Fresh read via /api/v1/auth/me confirms session persistence.
	// Use explicit Cookie header because httptest uses http:// while Secure cookie is set for https publicURL.
	meReq, err := http.NewRequest(http.MethodGet, app.server.URL+"/api/v1/auth/me", nil)
	if err != nil {
		t.Fatalf("NewRequest failed: %v", err)
	}
	meReq.AddCookie(sessionCookie)
	meRes, err := http.DefaultClient.Do(meReq)
	if err != nil {
		t.Fatalf("GET /api/v1/auth/me failed: %v", err)
	}
	if meRes.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/auth/me status = %d, want 200", meRes.StatusCode)
	}
	meBody := decodeBody[authResp](t, meRes)
	if meBody.User.ID != adminBody.User.ID || meBody.User.Role != "admin" {
		t.Fatalf("unexpected /me user: %+v", meBody.User)
	}

	// 5. Uninvited second user is blocked with 403.
	uninvitedRes := app.doJSON(t, partnerClient, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email":        "partner@example.com",
		"display_name": "Sam",
		"password":     "another-secret-passphrase",
	}, app.publicURL)
	if uninvitedRes.StatusCode != http.StatusForbidden {
		t.Fatalf("uninvited register status = %d, want 403", uninvitedRes.StatusCode)
	}
	_ = uninvitedRes.Body.Close()

	// 6. Admin creates a one-time invite token.
	invReq, err := http.NewRequest(http.MethodPost, app.server.URL+"/api/v1/auth/invites", nil)
	if err != nil {
		t.Fatalf("NewRequest invite failed: %v", err)
	}
	invReq.Header.Set("Origin", app.publicURL)
	invReq.AddCookie(sessionCookie)
	invRes, err := http.DefaultClient.Do(invReq)
	if err != nil {
		t.Fatalf("POST /api/v1/auth/invites failed: %v", err)
	}
	if invRes.StatusCode != http.StatusCreated {
		t.Fatalf("POST /api/v1/auth/invites status = %d, want 201", invRes.StatusCode)
	}
	invite := decodeBody[inviteResp](t, invRes)
	if invite.Token == "" {
		t.Fatal("expected non-empty raw invite token")
	}

	// 7. Partner registers with the invite and receives role=member.
	partnerRegRes := app.doJSON(t, partnerClient, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email":        "partner@example.com",
		"display_name": "Sam",
		"password":     "another-secret-passphrase",
		"invite_token": invite.Token,
	}, app.publicURL)
	if partnerRegRes.StatusCode != http.StatusCreated {
		t.Fatalf("invited register status = %d, want 201", partnerRegRes.StatusCode)
	}
	partnerCookie := findCookie(partnerRegRes, httpin.SessionCookieName)
	partnerBody := decodeBody[authResp](t, partnerRegRes)
	if partnerBody.User.Role != "member" {
		t.Fatalf("partner role = %q, want member", partnerBody.User.Role)
	}

	// 8. Reusing the same invite token fails with 403.
	reuseRes := app.doJSON(t, newBrowserClient(t), http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email":        "third@example.com",
		"display_name": "Intruder",
		"password":     "third-secret-passphrase",
		"invite_token": invite.Token,
	}, app.publicURL)
	if reuseRes.StatusCode != http.StatusForbidden {
		t.Fatalf("reused invite status = %d, want 403", reuseRes.StatusCode)
	}
	_ = reuseRes.Body.Close()

	// 9. Member cannot create invites (403).
	memberInvReq, err := http.NewRequest(http.MethodPost, app.server.URL+"/api/v1/auth/invites", nil)
	if err != nil {
		t.Fatalf("NewRequest member invite failed: %v", err)
	}
	memberInvReq.Header.Set("Origin", app.publicURL)
	memberInvReq.AddCookie(partnerCookie)
	memberInvRes, err := http.DefaultClient.Do(memberInvReq)
	if err != nil {
		t.Fatalf("member POST /api/v1/auth/invites failed: %v", err)
	}
	if memberInvRes.StatusCode != http.StatusForbidden {
		t.Fatalf("member create invite status = %d, want 403", memberInvRes.StatusCode)
	}
	_ = memberInvRes.Body.Close()
}

func TestInviteExpirationAndDuplicateEmail(t *testing.T) {
	t.Parallel()

	app := newTestApp(t, appOptions{
		publicURL: "http://localhost:8080", // http so CookieJar automatically sends cookie on httptest
		inviteTTL: time.Hour,
	})
	adminClient := newBrowserClient(t)

	regRes := app.doJSON(t, adminClient, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email":        "admin@example.com",
		"display_name": "Admin",
		"password":     "super-secret-passphrase",
	}, app.publicURL)
	if regRes.StatusCode != http.StatusCreated {
		t.Fatalf("bootstrap register status = %d, want 201", regRes.StatusCode)
	}
	_ = regRes.Body.Close()

	// Create two invites: one will test duplicate email, one will expire.
	inv1Res := app.doJSON(t, adminClient, http.MethodPost, "/api/v1/auth/invites", nil, app.publicURL)
	if inv1Res.StatusCode != http.StatusCreated {
		t.Fatalf("invite 1 status = %d, want 201", inv1Res.StatusCode)
	}
	inv1 := decodeBody[inviteResp](t, inv1Res)

	// Duplicate email returns 409 and does NOT consume the invite.
	dupRes := app.doJSON(t, newBrowserClient(t), http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email":        "ADMIN@example.com",
		"display_name": "Duplicate",
		"password":     "another-secret-passphrase",
		"invite_token": inv1.Token,
	}, app.publicURL)
	if dupRes.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate email status = %d, want 409", dupRes.StatusCode)
	}
	_ = dupRes.Body.Close()

	// Advance past invite TTL; redeeming inv1 must now fail with 403.
	app.clock.Advance(2 * time.Hour)
	expRes := app.doJSON(t, newBrowserClient(t), http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email":        "late@example.com",
		"display_name": "Late",
		"password":     "another-secret-passphrase",
		"invite_token": inv1.Token,
	}, app.publicURL)
	if expRes.StatusCode != http.StatusForbidden {
		t.Fatalf("expired invite status = %d, want 403", expRes.StatusCode)
	}
	_ = expRes.Body.Close()
}

func TestLoginLogoutAndSessionExpiry(t *testing.T) {
	t.Parallel()

	app := newTestApp(t, appOptions{
		publicURL:  "http://localhost:8080",
		sessionTTL: 2 * time.Hour,
	})
	client := newBrowserClient(t)

	regRes := app.doJSON(t, client, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email":        "alex@example.com",
		"display_name": "Alex",
		"password":     "correct-horse-battery",
	}, app.publicURL)
	if regRes.StatusCode != http.StatusCreated {
		t.Fatalf("register status = %d, want 201", regRes.StatusCode)
	}
	_ = regRes.Body.Close()

	// Logout revokes the server-side session in SQLite.
	logoutRes := app.doJSON(t, client, http.MethodPost, "/api/v1/auth/logout", nil, app.publicURL)
	if logoutRes.StatusCode != http.StatusNoContent {
		t.Fatalf("logout status = %d, want 204", logoutRes.StatusCode)
	}
	_ = logoutRes.Body.Close()

	meAfterLogout := app.doJSON(t, client, http.MethodGet, "/api/v1/auth/me", nil, "")
	if meAfterLogout.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /me after logout = %d, want 401", meAfterLogout.StatusCode)
	}
	_ = meAfterLogout.Body.Close()

	// Wrong password and unknown email must both return 401 with the same generic error message.
	badPassRes := app.doJSON(t, client, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email":    "alex@example.com",
		"password": "wrong-horse-battery",
	}, app.publicURL)
	if badPassRes.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong password status = %d, want 401", badPassRes.StatusCode)
	}
	badPassErr := decodeBody[errorResp](t, badPassRes)

	unknownEmailRes := app.doJSON(t, client, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email":    "nobody@example.com",
		"password": "wrong-horse-battery",
	}, app.publicURL)
	if unknownEmailRes.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unknown email status = %d, want 401", unknownEmailRes.StatusCode)
	}
	unknownEmailErr := decodeBody[errorResp](t, unknownEmailRes)
	if badPassErr.Error != unknownEmailErr.Error {
		t.Fatalf("login errors diverged (%q vs %q), leaking email existence", badPassErr.Error, unknownEmailErr.Error)
	}

	// Valid login succeeds and works until sessionTTL elapses.
	loginRes := app.doJSON(t, client, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email":    "ALEX@EXAMPLE.COM",
		"password": "correct-horse-battery",
	}, app.publicURL)
	if loginRes.StatusCode != http.StatusOK {
		t.Fatalf("valid login status = %d, want 200", loginRes.StatusCode)
	}
	_ = loginRes.Body.Close()

	meOk := app.doJSON(t, client, http.MethodGet, "/api/v1/auth/me", nil, "")
	if meOk.StatusCode != http.StatusOK {
		t.Fatalf("GET /me after login = %d, want 200", meOk.StatusCode)
	}
	_ = meOk.Body.Close()

	// Advance clock past session TTL; /me must reject with 401.
	app.clock.Advance(3 * time.Hour)
	meExpired := app.doJSON(t, client, http.MethodGet, "/api/v1/auth/me", nil, "")
	if meExpired.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /me after session expiry = %d, want 401", meExpired.StatusCode)
	}
	_ = meExpired.Body.Close()
}

func TestOriginCSRFGuardAndSecurityHeaders(t *testing.T) {
	t.Parallel()

	app := newTestApp(t, appOptions{publicURL: "https://feitin.example.com"})
	client := newBrowserClient(t)

	// Missing Origin on POST fails closed with 403.
	missingOrigin := app.doJSON(t, client, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email":    "alex@example.com",
		"password": "correct-horse-battery",
	}, "")
	if missingOrigin.StatusCode != http.StatusForbidden {
		t.Fatalf("missing Origin status = %d, want 403", missingOrigin.StatusCode)
	}
	if missingOrigin.Header.Get("X-Content-Type-Options") != "nosniff" || missingOrigin.Header.Get("X-Frame-Options") != "DENY" {
		t.Fatalf("missing expected security headers: %+v", missingOrigin.Header)
	}
	_ = missingOrigin.Body.Close()

	// Cross-site Origin on POST fails closed with 403.
	evilOrigin := app.doJSON(t, client, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email":    "alex@example.com",
		"password": "correct-horse-battery",
	}, "https://evil.example.com")
	if evilOrigin.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-site Origin status = %d, want 403", evilOrigin.StatusCode)
	}
	_ = evilOrigin.Body.Close()
}

func TestLoginRateLimitingAndClosedRegistrationMode(t *testing.T) {
	t.Parallel()

	app := newTestApp(t, appOptions{
		publicURL:        "http://localhost:8080",
		registrationMode: models.RegistrationModeClosed,
		rateLimit:        3,
		rateWindow:       time.Minute,
	})
	client := newBrowserClient(t)

	// Closed registration blocks even the first user.
	closedRes := app.doJSON(t, client, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email":        "first@example.com",
		"display_name": "First",
		"password":     "correct-horse-battery",
	}, app.publicURL)
	if closedRes.StatusCode != http.StatusForbidden {
		t.Fatalf("closed mode register status = %d, want 403", closedRes.StatusCode)
	}
	_ = closedRes.Body.Close()

	// First 3 login attempts reach auth (401); 4th is rejected with 429.
	for i := 1; i <= 3; i++ {
		res := app.doJSON(t, client, http.MethodPost, "/api/v1/auth/login", map[string]any{
			"email":    "user@example.com",
			"password": "wrong-horse-battery",
		}, app.publicURL)
		if res.StatusCode != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d, want 401", i, res.StatusCode)
		}
		_ = res.Body.Close()
	}

	limitedRes := app.doJSON(t, client, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email":    "user@example.com",
		"password": "wrong-horse-battery",
	}, app.publicURL)
	if limitedRes.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("4th attempt status = %d, want 429", limitedRes.StatusCode)
	}
	_ = limitedRes.Body.Close()

	// Advancing past the window allows requests again.
	app.clock.Advance(61 * time.Second)
	afterWindow := app.doJSON(t, client, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email":    "user@example.com",
		"password": "wrong-horse-battery",
	}, app.publicURL)
	if afterWindow.StatusCode != http.StatusUnauthorized {
		t.Fatalf("after rate window status = %d, want 401", afterWindow.StatusCode)
	}
	_ = afterWindow.Body.Close()
}

func TestAppleAppSiteAssociation(t *testing.T) {
	t.Parallel()

	// Unset: 404
	appUnset := newTestApp(t, appOptions{})
	client := appUnset.server.Client()
	res, err := client.Get(appUnset.server.URL + "/.well-known/apple-app-site-association")
	if err != nil {
		t.Fatalf("GET AASA (unset): %v", err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("AASA unset status = %d, want 404", res.StatusCode)
	}

	// Set: 200 with webcredentials.apps
	srv := httpin.NewServer(httpin.ServerOptions{
		PublicURL:  "https://feitin.example.com",
		AppleAppID: "TEAMID.com.example.feitin",
	})
	ts := httptest.NewServer(srv)
	defer ts.Close()

	res2, err := ts.Client().Get(ts.URL + "/.well-known/apple-app-site-association")
	if err != nil {
		t.Fatalf("GET AASA (set): %v", err)
	}
	defer res2.Body.Close()
	if res2.StatusCode != http.StatusOK {
		t.Fatalf("AASA set status = %d, want 200", res2.StatusCode)
	}
	if ct := res2.Header.Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("AASA Content-Type = %q, want application/json", ct)
	}
	var body struct {
		WebCredentials struct {
			Apps []string `json:"apps"`
		} `json:"webcredentials"`
	}
	if err := json.NewDecoder(res2.Body).Decode(&body); err != nil {
		t.Fatalf("decode AASA: %v", err)
	}
	if len(body.WebCredentials.Apps) != 1 || body.WebCredentials.Apps[0] != "TEAMID.com.example.feitin" {
		t.Fatalf("AASA apps = %#v, want [TEAMID.com.example.feitin]", body.WebCredentials.Apps)
	}
}

func TestAndroidAssetLinks(t *testing.T) {
	t.Parallel()

	// Unset: 404
	appUnset := newTestApp(t, appOptions{})
	res, err := appUnset.server.Client().Get(appUnset.server.URL + "/.well-known/assetlinks.json")
	if err != nil {
		t.Fatalf("GET assetlinks (unset): %v", err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("assetlinks unset status = %d, want 404", res.StatusCode)
	}

	// Malformed: 404
	srvBad := httpin.NewServer(httpin.ServerOptions{
		PublicURL:                    "https://feitin.example.com",
		AndroidSHA256CertFingerprint: "not-a-valid-fingerprint",
	})
	tsBad := httptest.NewServer(srvBad)
	defer tsBad.Close()
	resBad, err := tsBad.Client().Get(tsBad.URL + "/.well-known/assetlinks.json")
	if err != nil {
		t.Fatalf("GET assetlinks (malformed): %v", err)
	}
	_ = resBad.Body.Close()
	if resBad.StatusCode != http.StatusNotFound {
		t.Fatalf("assetlinks malformed status = %d, want 404", resBad.StatusCode)
	}

	// Valid: 200 with common.get_login_creds and app.feitin
	const fpLower = "14:6d:e9:83:c5:73:06:50:d8:ee:b9:95:2f:34:fc:64:16:a0:83:42:e6:1d:be:a8:8a:04:96:b2:3f:cf:44:e5"
	const fpUpper = "14:6D:E9:83:C5:73:06:50:D8:EE:B9:95:2F:34:FC:64:16:A0:83:42:E6:1D:BE:A8:8A:04:96:B2:3F:CF:44:E5"
	srv := httpin.NewServer(httpin.ServerOptions{
		PublicURL:                    "https://feitin.example.com",
		AndroidSHA256CertFingerprint: fpLower,
	})
	ts := httptest.NewServer(srv)
	defer ts.Close()

	res2, err := ts.Client().Get(ts.URL + "/.well-known/assetlinks.json")
	if err != nil {
		t.Fatalf("GET assetlinks (set): %v", err)
	}
	defer res2.Body.Close()
	if res2.StatusCode != http.StatusOK {
		t.Fatalf("assetlinks set status = %d, want 200", res2.StatusCode)
	}
	if ct := res2.Header.Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("assetlinks Content-Type = %q, want application/json", ct)
	}
	var body []struct {
		Relation []string `json:"relation"`
		Target   struct {
			Namespace              string   `json:"namespace"`
			PackageName            string   `json:"package_name"`
			SHA256CertFingerprints []string `json:"sha256_cert_fingerprints"`
		} `json:"target"`
	}
	if err := json.NewDecoder(res2.Body).Decode(&body); err != nil {
		t.Fatalf("decode assetlinks: %v", err)
	}
	if len(body) != 1 ||
		len(body[0].Relation) != 1 || body[0].Relation[0] != "delegate_permission/common.get_login_creds" ||
		body[0].Target.Namespace != "android_app" ||
		body[0].Target.PackageName != "app.feitin" ||
		len(body[0].Target.SHA256CertFingerprints) != 1 ||
		body[0].Target.SHA256CertFingerprints[0] != fpUpper {
		t.Fatalf("unexpected assetlinks payload: %#v", body)
	}
}

func TestPasskeyServiceAndroidOrigin(t *testing.T) {
	t.Parallel()

	const publicURL = "https://feitin.example.com"
	const fp = "14:6D:E9:83:C5:73:06:50:D8:EE:B9:95:2F:34:FC:64:16:A0:83:42:E6:1D:BE:A8:8A:04:96:B2:3F:CF:44:E5"
	const wantOrigin = "android:apk-key-hash:FG3pg8VzBlDY7rmVLzT8ZBagg0LmHb6oigSWsj_PROU"

	svcDisabled, err := components.NewPasskeyService(publicURL, "")
	if err != nil {
		t.Fatalf("NewPasskeyService disabled: %v", err)
	}
	if got := svcDisabled.WebAuthn().Config.RPOrigins; len(got) != 1 || got[0] != publicURL {
		t.Fatalf("disabled RPOrigins = %#v, want [%s]", got, publicURL)
	}

	svcEnabled, err := components.NewPasskeyService(publicURL, fp)
	if err != nil {
		t.Fatalf("NewPasskeyService enabled: %v", err)
	}
	if got := svcEnabled.WebAuthn().Config.RPOrigins; len(got) != 2 || got[0] != publicURL || got[1] != wantOrigin {
		t.Fatalf("enabled RPOrigins = %#v, want [%s %s]", got, publicURL, wantOrigin)
	}

	for _, bad := range []string{
		"146DE983C5730650D8EEB9952F34FC6416A08342E61DBEA88A0496B23FCF44E5",
		"14:6D:E9",
		"ZZ:6D:E9:83:C5:73:06:50:D8:EE:B9:95:2F:34:FC:64:16:A0:83:42:E6:1D:BE:A8:8A:04:96:B2:3F:CF:44:E5",
		fp + "," + fp,
	} {
		if _, err := components.NewPasskeyService(publicURL, bad); err == nil {
			t.Fatalf("NewPasskeyService(%q) succeeded, want error", bad)
		}
	}
}
