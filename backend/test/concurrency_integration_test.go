package test_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func setupThreeUsers(t *testing.T, app *testApp) (*http.Client, *http.Client, *http.Client) {
	t.Helper()
	userA, userB := setupTwoUsers(t, app)
	userC := newBrowserClient(t)

	invRes := app.doJSON(t, userA, http.MethodPost, "/api/v1/auth/invites", nil, app.publicURL)
	if invRes.StatusCode != http.StatusCreated {
		t.Fatalf("create invite for user C status = %d, want 201", invRes.StatusCode)
	}
	inv := decodeBody[inviteResp](t, invRes)

	regC := app.doJSON(t, userC, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email":        "user-c@example.com",
		"display_name": "User C",
		"password":     "third-horse-battery",
		"invite_token": inv.Token,
	}, app.publicURL)
	if regC.StatusCode != http.StatusCreated {
		t.Fatalf("register user C status = %d, want 201", regC.StatusCode)
	}
	_ = regC.Body.Close()

	return userA, userB, userC
}

// 1. Concurrent bootstrap registration race: 8 users race to become the first admin.
// Exactly ONE must succeed with 201 (role=admin), all others must fail with 403.
func TestConcurrency_BootstrapRaceExactlyOneAdmin(t *testing.T) {
	t.Parallel()

	app := newTestApp(t, appOptions{
		publicURL: "http://localhost:8080",
		rateLimit: 200,
	})

	const contenders = 8
	start := make(chan struct{})
	var (
		wg        sync.WaitGroup
		created   atomic.Int32
		forbidden atomic.Int32
		other     atomic.Int32
	)

	for i := range contenders {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			client := newBrowserClient(t)
			<-start
			resp := app.doJSON(t, client, http.MethodPost, "/api/v1/auth/register", map[string]any{
				"email":        fmt.Sprintf("racer-%d@example.com", idx),
				"display_name": fmt.Sprintf("Racer %d", idx),
				"password":     "correct-horse-battery",
			}, app.publicURL)
			defer func() { _ = resp.Body.Close() }()
			switch resp.StatusCode {
			case http.StatusCreated:
				created.Add(1)
			case http.StatusForbidden:
				forbidden.Add(1)
			default:
				other.Add(1)
				t.Errorf("racer %d got unexpected status %d", idx, resp.StatusCode)
			}
		}(i)
	}

	close(start)
	wg.Wait()

	if created.Load() != 1 {
		t.Fatalf("bootstrap created = %d, want exactly 1 (forbidden=%d, other=%d)", created.Load(), forbidden.Load(), other.Load())
	}
	if forbidden.Load() != contenders-1 {
		t.Fatalf("bootstrap forbidden = %d, want %d", forbidden.Load(), contenders-1)
	}

	var userCount int
	if err := app.db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&userCount); err != nil {
		t.Fatalf("count users failed: %v", err)
	}
	if userCount != 1 {
		t.Fatalf("persisted users = %d, want 1", userCount)
	}
}

// 2. Concurrent single-use invite redemption race: 8 users race to redeem the exact same invite token.
// Exactly ONE must succeed; all others must get 403 and must NOT leave orphaned user rows.
func TestConcurrency_SingleUseInviteRace(t *testing.T) {
	t.Parallel()

	app := newTestApp(t, appOptions{
		publicURL: "http://localhost:8080",
		rateLimit: 200,
	})
	admin := newBrowserClient(t)

	reg := app.doJSON(t, admin, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email":        "admin@example.com",
		"display_name": "Admin",
		"password":     "correct-horse-battery",
	}, app.publicURL)
	if reg.StatusCode != http.StatusCreated {
		t.Fatalf("admin register = %d, want 201", reg.StatusCode)
	}
	_ = reg.Body.Close()

	invRes := app.doJSON(t, admin, http.MethodPost, "/api/v1/auth/invites", nil, app.publicURL)
	inv := decodeBody[inviteResp](t, invRes)

	const contenders = 8
	start := make(chan struct{})
	var (
		wg        sync.WaitGroup
		created   atomic.Int32
		forbidden atomic.Int32
	)

	for i := range contenders {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			client := newBrowserClient(t)
			<-start
			resp := app.doJSON(t, client, http.MethodPost, "/api/v1/auth/register", map[string]any{
				"email":        fmt.Sprintf("invitee-%d@example.com", idx),
				"display_name": fmt.Sprintf("Invitee %d", idx),
				"password":     "correct-horse-battery",
				"invite_token": inv.Token,
			}, app.publicURL)
			defer func() { _ = resp.Body.Close() }()
			switch resp.StatusCode {
			case http.StatusCreated:
				created.Add(1)
			case http.StatusForbidden:
				forbidden.Add(1)
			default:
				t.Errorf("invitee %d got unexpected status %d", idx, resp.StatusCode)
			}
		}(i)
	}

	close(start)
	wg.Wait()

	if created.Load() != 1 {
		t.Fatalf("invite created = %d, want exactly 1", created.Load())
	}
	if forbidden.Load() != contenders-1 {
		t.Fatalf("invite forbidden = %d, want %d", forbidden.Load(), contenders-1)
	}

	var userCount int
	if err := app.db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&userCount); err != nil {
		t.Fatalf("count users failed: %v", err)
	}
	if userCount != 2 {
		t.Fatalf("persisted users = %d, want 2 (no orphaned user from failed invite race)", userCount)
	}
}

// 3. Concurrent Inbox auto-provisioning race: same newly registered user triggers 10 parallel
// ListProjects / sync/pull calls before their Inbox exists. Exactly ONE Inbox must be created.
func TestConcurrency_EnsureInboxSingleProvision(t *testing.T) {
	t.Parallel()

	app := newTestApp(t, appOptions{publicURL: "http://localhost:8080"})
	userA, _ := setupTwoUsers(t, app)

	const workers = 10
	start := make(chan struct{})
	var wg sync.WaitGroup
	inboxIDs := make([]string, workers)

	for i := range workers {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			resp := app.doJSON(t, userA, http.MethodGet, "/api/v1/projects", nil, "")
			if resp.StatusCode != http.StatusOK {
				t.Errorf("worker %d list projects status = %d, want 200", idx, resp.StatusCode)
				_ = resp.Body.Close()
				return
			}
			body := decodeBody[struct{ Projects []projectJSON }](t, resp)
			for _, p := range body.Projects {
				if p.IsInbox {
					inboxIDs[idx] = p.ID
				}
			}
		}(i)
	}

	close(start)
	wg.Wait()

	firstID := inboxIDs[0]
	if firstID == "" {
		t.Fatal("expected an Inbox ID")
	}
	for i, id := range inboxIDs {
		if id != firstID {
			t.Fatalf("worker %d saw divergent Inbox ID %q vs %q", i, id, firstID)
		}
	}
}

// 4. Multi-user concurrent sync/push & sync/pull stress with 3 users (shared + personal projects):
// Verifies zero SQLite SQLITE_BUSY/500 errors, zero cross-user privacy leaks, and exact entity counts.
func TestConcurrency_ThreeUsersParallelSyncPushPullAndIsolation(t *testing.T) {
	t.Parallel()

	app := newTestApp(t, appOptions{publicURL: "http://localhost:8080"})
	userA, userB, userC := setupThreeUsers(t, app)

	// Create 1 shared project and 1 personal project per user.
	resShared := app.doJSON(t, userA, http.MethodPost, "/api/v1/projects", map[string]any{
		"name":       "Household Shared",
		"visibility": "shared",
	}, app.publicURL)
	sharedProj := decodeBody[struct{ Project projectJSON }](t, resShared).Project

	users := []struct {
		name   string
		client *http.Client
		privID string
	}{
		{name: "A", client: userA},
		{name: "B", client: userB},
		{name: "C", client: userC},
	}

	for i := range users {
		res := app.doJSON(t, users[i].client, http.MethodPost, "/api/v1/projects", map[string]any{
			"name":       "Private " + users[i].name,
			"visibility": "personal",
		}, app.publicURL)
		if res.StatusCode != http.StatusCreated {
			t.Fatalf("create personal project %s status = %d", users[i].name, res.StatusCode)
		}
		users[i].privID = decodeBody[struct{ Project projectJSON }](t, res).Project.ID
	}

	for i := 1; i < len(users); i++ {
		me := decodeBody[struct {
			User struct {
				Email string `json:"email"`
			} `json:"user"`
		}](t, app.doJSON(t, users[i].client, http.MethodGet, "/api/v1/auth/me", nil, ""))
		shareAndAcceptProject(t, app, users[0].client, users[i].client, sharedProj.ID, me.User.Email)
	}

	const tasksPerUser = 15
	start := make(chan struct{})
	var wg sync.WaitGroup

	// Each user concurrently pushes shared tasks, private tasks, and pulls deltas.
	for _, u := range users {
		wg.Add(2)
		go func(u struct {
			name   string
			client *http.Client
			privID string
		}) {
			defer wg.Done()
			<-start
			for n := range tasksPerUser {
				resp := app.doJSON(t, u.client, http.MethodPost, "/api/v1/sync/push", map[string]any{
					"mutations": []map[string]any{
						{
							"mutation_id": fmt.Sprintf("mut-%s-shared-%d", u.name, n),
							"type":        "task.upsert",
							"entity_id":   fmt.Sprintf("task-%s-shared-%d", u.name, n),
							"project_id":  sharedProj.ID,
							"title":       fmt.Sprintf("Shared task %s-%d", u.name, n),
							"due_date":    "2026-06-15",
						},
						{
							"mutation_id": fmt.Sprintf("mut-%s-priv-%d", u.name, n),
							"type":        "task.upsert",
							"entity_id":   fmt.Sprintf("task-%s-priv-%d", u.name, n),
							"project_id":  u.privID,
							"title":       fmt.Sprintf("Private task %s-%d", u.name, n),
						},
					},
				}, app.publicURL)
				if resp.StatusCode != http.StatusOK {
					t.Errorf("user %s push %d status = %d, want 200", u.name, n, resp.StatusCode)
					_ = resp.Body.Close()
					continue
				}
				pushed := decodeBody[syncPushResp](t, resp)
				for _, r := range pushed.Results {
					if r.Status != "applied" {
						t.Errorf("user %s mutation %s status = %s (%s)", u.name, r.MutationID, r.Status, r.Error)
					}
				}
			}
		}(u)

		go func(u struct {
			name   string
			client *http.Client
			privID string
		}) {
			defer wg.Done()
			<-start
			var cursor int64
			for p := range 10 {
				resp := app.doJSON(t, u.client, http.MethodGet, fmt.Sprintf("/api/v1/sync/pull?since=%d", cursor), nil, "")
				if resp.StatusCode != http.StatusOK {
					t.Errorf("user %s pull %d status = %d", u.name, p, resp.StatusCode)
					_ = resp.Body.Close()
					continue
				}
				pulled := decodeBody[syncPullResp](t, resp)
				if pulled.Cursor < cursor {
					t.Errorf("user %s cursor regressed from %d to %d", u.name, cursor, pulled.Cursor)
				}
				cursor = pulled.Cursor
				for _, tk := range pulled.Tasks {
					if strings.HasPrefix(tk.ID, "task-") && strings.Contains(tk.ID, "-priv-") && !strings.HasPrefix(tk.ID, "task-"+u.name+"-") {
						t.Errorf("PRIVACY LEAK: user %s received foreign private task %s", u.name, tk.ID)
					}
				}
			}
		}(u)
	}

	close(start)
	wg.Wait()

	// Final consistent full pull for each user: must see ALL 45 shared tasks + ONLY their own 15 private tasks = 60 tasks.
	for _, u := range users {
		resp := app.doJSON(t, u.client, http.MethodGet, "/api/v1/sync/pull?since=0", nil, "")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("final pull user %s status = %d", u.name, resp.StatusCode)
		}
		pulled := decodeBody[syncPullResp](t, resp)
		wantTotal := tasksPerUser*len(users) + tasksPerUser
		if len(pulled.Tasks) != wantTotal {
			t.Fatalf("user %s final task count = %d, want %d", u.name, len(pulled.Tasks), wantTotal)
		}
		for _, tk := range pulled.Tasks {
			if strings.Contains(tk.ID, "-priv-") && !strings.HasPrefix(tk.ID, "task-"+u.name+"-") {
				t.Fatalf("PRIVACY LEAK in final pull: user %s saw %s", u.name, tk.ID)
			}
		}
	}
}

// 5. Concurrent idempotent retry race: two simultaneous devices replay the EXACT SAME mutation_id
// for completing a recurring task (e.g., network retry or two tabs).
// Checks whether the recurring due_date advances ONCE or TWICE (TOCTOU in PushSync!).
func TestConcurrency_DuplicateMutationIDRaceOnRecurringTask(t *testing.T) {
	t.Parallel()

	app := newTestApp(t, appOptions{
		publicURL:  "http://localhost:8080",
		sessionTTL: 90 * 24 * time.Hour,
	})
	userA, _ := setupTwoUsers(t, app)

	// Create a recurring daily task due 2026-06-15 (fake clock is 2026-06-15).
	createRes := app.doJSON(t, userA, http.MethodPost, "/api/v1/tasks", map[string]any{
		"title":    "Take vitamins",
		"due_date": "2026-06-15",
		"recurrence": map[string]any{
			"mode":     "fixed",
			"unit":     "day",
			"interval": 1,
		},
	}, app.publicURL)
	if createRes.StatusCode != http.StatusCreated {
		t.Fatalf("create recurring task = %d", createRes.StatusCode)
	}
	task := decodeBody[struct{ Task taskJSON }](t, createRes).Task

	// Run 15 rounds of 4 concurrent requests sending the SAME mutation_id to provoke the TOCTOU window
	// between MaybeGetAppliedMutation -> CompleteTask -> RecordAppliedMutation.
	var multiAppliedRounds int
	var jumpedDaysRounds int
	for round := range 15 {
		mutID := fmt.Sprintf("same-complete-mut-%d", round)
		before := decodeBody[struct{ Task taskJSON }](t, app.doJSON(t, userA, http.MethodGet, "/api/v1/tasks/"+task.ID, nil, "")).Task
		beforeDate, _ := time.Parse(time.DateOnly, *before.DueDate)

		const parallel = 4
		start := make(chan struct{})
		var wg sync.WaitGroup
		var appliedCount atomic.Int32

		for range parallel {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				resp := app.doJSON(t, userA, http.MethodPost, "/api/v1/sync/push", map[string]any{
					"mutations": []map[string]any{
						{
							"mutation_id": mutID,
							"type":        "task.complete",
							"entity_id":   task.ID,
						},
					},
				}, app.publicURL)
				if resp.StatusCode != http.StatusOK {
					_ = resp.Body.Close()
					return
				}
				body := decodeBody[syncPushResp](t, resp)
				if len(body.Results) == 1 && body.Results[0].Status == "applied" {
					appliedCount.Add(1)
				}
			}()
		}
		close(start)
		wg.Wait()

		after := decodeBody[struct{ Task taskJSON }](t, app.doJSON(t, userA, http.MethodGet, "/api/v1/tasks/"+task.ID, nil, "")).Task
		afterDate, _ := time.Parse(time.DateOnly, *after.DueDate)
		dayDiff := int(afterDate.Sub(beforeDate).Hours() / 24)
		if appliedCount.Load() > 1 {
			multiAppliedRounds++
		}
		if dayDiff > 1 {
			jumpedDaysRounds++
		}
		if appliedCount.Load() != 1 || dayDiff != 1 {
			t.Fatalf("TOCTOU regression (round %d): duplicate mutation_id %q applied %d times, due_date jumped +%d days (%s -> %s)",
				round, mutID, appliedCount.Load(), dayDiff, *before.DueDate, *after.DueDate)
		}
		// Advance clock to match new due date so fixed recurrence advances +1 per completion next round.
		app.clock.Advance(24 * time.Hour)
	}

	if multiAppliedRounds != 0 || jumpedDaysRounds != 0 {
		t.Fatalf("expected 0 TOCTOU failures, got multiApplied=%d jumpedDays=%d", multiAppliedRounds, jumpedDaysRounds)
	}
}

// 6. Concurrent edits on DIFFERENT fields of the SAME shared task by User A (title) and User B (due_date):
// Demonstrates Read-Modify-Write lost update under concurrent PATCH / sync/push!
func TestConcurrency_LostUpdateOnSharedTaskConcurrentFieldEdits(t *testing.T) {
	t.Parallel()

	app := newTestApp(t, appOptions{publicURL: "http://localhost:8080"})
	userA, userB := setupTwoUsers(t, app)

	projRes := app.doJSON(t, userA, http.MethodPost, "/api/v1/projects", map[string]any{
		"name":       "Shared List",
		"visibility": "shared",
	}, app.publicURL)
	proj := decodeBody[struct{ Project projectJSON }](t, projRes).Project

	meB := decodeBody[struct {
		User struct {
			Email string `json:"email"`
		} `json:"user"`
	}](t, app.doJSON(t, userB, http.MethodGet, "/api/v1/auth/me", nil, ""))
	shareAndAcceptProject(t, app, userA, userB, proj.ID, meB.User.Email)

	var lostUpdates int
	for round := range 30 {
		tRes := app.doJSON(t, userA, http.MethodPost, "/api/v1/tasks", map[string]any{
			"project_id": proj.ID,
			"title":      "Original title",
		}, app.publicURL)
		task := decodeBody[struct{ Task taskJSON }](t, tRes).Task

		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(2)

		// User A updates ONLY title
		go func() {
			defer wg.Done()
			<-start
			r := app.doJSON(t, userA, http.MethodPatch, "/api/v1/tasks/"+task.ID, map[string]any{
				"title": "Edited by User A",
			}, app.publicURL)
			_ = r.Body.Close()
		}()

		// User B updates ONLY due_date
		go func() {
			defer wg.Done()
			<-start
			r := app.doJSON(t, userB, http.MethodPatch, "/api/v1/tasks/"+task.ID, map[string]any{
				"due_date": "2026-06-20",
			}, app.publicURL)
			_ = r.Body.Close()
		}()

		close(start)
		wg.Wait()

		fresh := decodeBody[struct{ Task taskJSON }](t, app.doJSON(t, userA, http.MethodGet, "/api/v1/tasks/"+task.ID, nil, "")).Task
		if fresh.Title != "Edited by User A" || fresh.DueDate == nil || *fresh.DueDate != "2026-06-20" {
			lostUpdates++
			dueStr := "<nil>"
			if fresh.DueDate != nil {
				dueStr = *fresh.DueDate
			}
			t.Logf("LOST UPDATE (round %d): title=%q, due_date=%s (expected both User A's title and User B's due_date)", round, fresh.Title, dueStr)
		}
	}

	if lostUpdates > 0 {
		t.Fatalf("LOST UPDATE regression: %d/30 rounds lost one user's disjoint field edit", lostUpdates)
	}
}

// 7. Visibility flip (shared -> personal) while User B already had the shared project cached:
// Checks whether User B's incremental sync/pull receives a deletion/revocation or keeps stale ghost data forever!
func TestConcurrency_VisibilityDowngradeSharedToPersonalLeavesGhostOnOtherUser(t *testing.T) {
	t.Parallel()

	app := newTestApp(t, appOptions{publicURL: "http://localhost:8080"})
	userA, userB := setupTwoUsers(t, app)

	// 1. User A creates a shared project with a task.
	pRes := app.doJSON(t, userA, http.MethodPost, "/api/v1/projects", map[string]any{
		"name":       "Was Shared",
		"visibility": "shared",
	}, app.publicURL)
	proj := decodeBody[struct{ Project projectJSON }](t, pRes).Project

	tRes := app.doJSON(t, userA, http.MethodPost, "/api/v1/tasks", map[string]any{
		"project_id": proj.ID,
		"title":      "Sensitive item",
	}, app.publicURL)
	task := decodeBody[struct{ Task taskJSON }](t, tRes).Task

	meB := decodeBody[struct {
		User struct {
			Email string `json:"email"`
		} `json:"user"`
	}](t, app.doJSON(t, userB, http.MethodGet, "/api/v1/auth/me", nil, ""))
	shareAndAcceptProject(t, app, userA, userB, proj.ID, meB.User.Email)

	// 2. User B pulls and caches the shared project + task.
	pullB1 := decodeBody[syncPullResp](t, app.doJSON(t, userB, http.MethodGet, "/api/v1/sync/pull?since=0", nil, ""))
	sawProj := false
	for _, p := range pullB1.Projects {
		if p.ID == proj.ID {
			sawProj = true
		}
	}
	if !sawProj {
		t.Fatal("expected User B to see shared project on initial pull")
	}

	// 3. User A changes project visibility from shared -> personal.
	updRes := app.doJSON(t, userA, http.MethodPatch, "/api/v1/projects/"+proj.ID, map[string]any{
		"visibility": "personal",
	}, app.publicURL)
	if updRes.StatusCode != http.StatusOK {
		t.Fatalf("visibility change status = %d, want 200", updRes.StatusCode)
	}
	_ = updRes.Body.Close()

	// 4. User B does incremental sync/pull since pullB1.Cursor and MUST receive proj.ID in revoked_project_ids.
	pullB2 := decodeBody[syncPullResp](t, app.doJSON(t, userB, http.MethodGet, fmt.Sprintf("/api/v1/sync/pull?since=%d", pullB1.Cursor), nil, ""))
	foundRevoked := false
	for _, rid := range pullB2.RevokedProjectIDs {
		if rid == proj.ID {
			foundRevoked = true
		}
	}
	if !foundRevoked {
		t.Fatalf("expected revoked_project_ids to contain %s, got %+v", proj.ID, pullB2.RevokedProjectIDs)
	}

	// Confirm User B can no longer read the task directly via REST (404).
	getB := app.doJSON(t, userB, http.MethodGet, "/api/v1/tasks/"+task.ID, nil, "")
	if getB.StatusCode != http.StatusNotFound {
		t.Fatalf("User B direct GET after downgrade = %d, want 404", getB.StatusCode)
	}
	_ = getB.Body.Close()

	// 5. Non-owner User B must receive 403 when attempting to change visibility or delete User A's shared project.
	_ = app.doJSON(t, userA, http.MethodPatch, "/api/v1/projects/"+proj.ID, map[string]any{"visibility": "shared"}, app.publicURL).Body.Close()
	hijackRes := app.doJSON(t, userB, http.MethodPatch, "/api/v1/projects/"+proj.ID, map[string]any{"visibility": "personal"}, app.publicURL)
	if hijackRes.StatusCode != http.StatusForbidden {
		t.Fatalf("User B (non-owner) PATCH visibility -> personal = %d, want 403", hijackRes.StatusCode)
	}
	_ = hijackRes.Body.Close()

	delByNonOwner := app.doJSON(t, userB, http.MethodDelete, "/api/v1/projects/"+proj.ID, nil, app.publicURL)
	if delByNonOwner.StatusCode != http.StatusForbidden {
		t.Fatalf("User B (non-owner) DELETE shared project = %d, want 403", delByNonOwner.StatusCode)
	}
	_ = delByNonOwner.Body.Close()
}

// 8. Concurrent SSE multi-user fan-out, slow consumer, and disconnect race under -race.
func TestConcurrency_SSEMultiUserFanoutAndDisconnect(t *testing.T) {
	t.Parallel()

	app := newTestApp(t, appOptions{publicURL: "http://localhost:8080"})
	userA, userB, userC := setupThreeUsers(t, app)

	// Create a shared project so all 3 users receive SSE nudges.
	pRes := app.doJSON(t, userA, http.MethodPost, "/api/v1/projects", map[string]any{
		"name":       "Live Sync",
		"visibility": "shared",
	}, app.publicURL)
	sharedProj := decodeBody[struct{ Project projectJSON }](t, pRes).Project

	// Connect User B (active reader) and User C (connects and disconnects mid-storm).
	ctxB, cancelB := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelB()
	reqB, _ := http.NewRequestWithContext(ctxB, http.MethodGet, app.server.URL+"/api/v1/sync/events", nil)
	respB, err := userB.Do(reqB)
	if err != nil {
		t.Fatalf("User B SSE connect failed: %v", err)
	}
	defer func() { _ = respB.Body.Close() }()

	ctxC, cancelC := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelC()
	reqC, _ := http.NewRequestWithContext(ctxC, http.MethodGet, app.server.URL+"/api/v1/sync/events", nil)
	respC, err := userC.Do(reqC)
	if err != nil {
		t.Fatalf("User C SSE connect failed: %v", err)
	}

	var receivedCursors []int64
	var recvMu sync.Mutex
	readyB := make(chan struct{})
	doneB := make(chan struct{})

	go func() {
		defer close(doneB)
		scanner := bufio.NewScanner(respB.Body)
		var eventName string
		readySent := false
		for scanner.Scan() {
			line := scanner.Text()
			if v, ok := strings.CutPrefix(line, "event: "); ok {
				eventName = v
			} else if v, ok := strings.CutPrefix(line, "data: "); ok {
				if eventName == "ready" && !readySent {
					readySent = true
					close(readyB)
				} else if eventName == "sync" {
					var payload struct {
						Cursor int64 `json:"cursor"`
					}
					if json.Unmarshal([]byte(v), &payload) == nil {
						recvMu.Lock()
						receivedCursors = append(receivedCursors, payload.Cursor)
						recvMu.Unlock()
					}
				}
			}
		}
	}()

	select {
	case <-readyB:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for User B SSE ready event")
	}

	// Burst 20 concurrent sync/push writes (overflows channel buffer of 8 on slow/unreading User C)
	// and abruptly disconnect User C mid-burst!
	var wg sync.WaitGroup
	for i := range 20 {
		if i == 5 {
			cancelC()
			_ = respC.Body.Close()
		}
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			r := app.doJSON(t, userA, http.MethodPost, "/api/v1/sync/push", map[string]any{
				"mutations": []map[string]any{
					{
						"mutation_id": fmt.Sprintf("sse-storm-%d", idx),
						"type":        "task.upsert",
						"entity_id":   fmt.Sprintf("sse-task-%d", idx),
						"project_id":  sharedProj.ID,
						"title":       fmt.Sprintf("Storm task %d", idx),
					},
				},
			}, app.publicURL)
			_ = r.Body.Close()
		}(i)
	}
	wg.Wait()

	// Also verify whether REST POST /api/v1/tasks notifies SSE clients at all!
	recvMu.Lock()
	countBeforeREST := len(receivedCursors)
	recvMu.Unlock()

	restRes := app.doJSON(t, userA, http.MethodPost, "/api/v1/tasks", map[string]any{
		"project_id": sharedProj.ID,
		"title":      "Created via REST endpoint",
	}, app.publicURL)
	_ = restRes.Body.Close()

	time.Sleep(150 * time.Millisecond)
	cancelB()
	<-doneB

	recvMu.Lock()
	countAfterREST := len(receivedCursors)
	recvMu.Unlock()

	if countBeforeREST == 0 {
		t.Fatal("User B received zero SSE sync nudges during sync/push storm")
	}
	if countAfterREST <= countBeforeREST {
		t.Fatalf("expected REST POST /api/v1/tasks to emit SSE nudge (before=%d, after=%d)", countBeforeREST, countAfterREST)
	}
}

// 9. Cross-user mutation_id collision check:
// User A uses mutation_id "m1" to create a task in their private project;
// User B sends the same mutation_id "m1" (non-UUID or collided client ID).
// Does applied_mutations treat mutation_id globally instead of scoped by user_id?
func TestConcurrency_CrossUserMutationIDCollision(t *testing.T) {
	t.Parallel()

	app := newTestApp(t, appOptions{publicURL: "http://localhost:8080"})
	userA, userB := setupTwoUsers(t, app)

	resA := app.doJSON(t, userA, http.MethodPost, "/api/v1/sync/push", map[string]any{
		"mutations": []map[string]any{
			{
				"mutation_id": "shared-mut-id-1",
				"type":        "task.upsert",
				"entity_id":   "task-a-1",
				"title":       "Task from A",
			},
		},
	}, app.publicURL)
	if resA.StatusCode != http.StatusOK {
		t.Fatalf("user A push status = %d", resA.StatusCode)
	}
	_ = resA.Body.Close()

	// User B sends a completely different task with the same mutation_id.
	resB := app.doJSON(t, userB, http.MethodPost, "/api/v1/sync/push", map[string]any{
		"mutations": []map[string]any{
			{
				"mutation_id": "shared-mut-id-1",
				"type":        "task.upsert",
				"entity_id":   "task-b-1",
				"title":       "Task from B",
			},
		},
	}, app.publicURL)
	if resB.StatusCode != http.StatusOK {
		t.Fatalf("user B push status = %d", resB.StatusCode)
	}
	pushB := decodeBody[syncPushResp](t, resB)
	if pushB.Results[0].Status != "applied" {
		t.Fatalf("expected User B's mutation_id to be scoped to User B (status=applied), got %+v", pushB.Results[0])
	}

	// User B's task must exist and be readable!
	getB := app.doJSON(t, userB, http.MethodGet, "/api/v1/tasks/task-b-1", nil, "")
	if getB.StatusCode != http.StatusOK {
		t.Fatalf("GET User B's task-b-1 after same mutation_id = %d, want 200", getB.StatusCode)
	}
	_ = getB.Body.Close()
}

// 10. Concurrent CreateTask vs DeleteProject / DeleteSection race:
// User A creates tasks in a shared project/section while User B deletes the project/section concurrently.
// Checks whether any race leaks an unhandled HTTP 500 or leaves an orphaned active task under a deleted project!
func TestConcurrency_CreateTaskVsDeleteProjectAndSectionRace(t *testing.T) {
	t.Parallel()

	app := newTestApp(t, appOptions{publicURL: "http://localhost:8080"})
	userA, userB := setupTwoUsers(t, app)

	var (
		status500s          atomic.Int32
		orphanedActiveTasks int
		detachedBrokenTasks int
	)

	for round := range 20 {
		pRes := app.doJSON(t, userA, http.MethodPost, "/api/v1/projects", map[string]any{
			"name":       fmt.Sprintf("RaceProj-%d", round),
			"visibility": "shared",
		}, app.publicURL)
		proj := decodeBody[struct{ Project projectJSON }](t, pRes).Project

		sRes := app.doJSON(t, userA, http.MethodPost, "/api/v1/projects/"+proj.ID+"/sections", map[string]any{
			"name": "Sec",
		}, app.publicURL)
		sec := decodeBody[struct{ Section sectionJSON }](t, sRes).Section

		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(4)

		// 3 goroutines for User A creating tasks in proj/sec
		for n := range 3 {
			go func(idx int) {
				defer wg.Done()
				<-start
				r := app.doJSON(t, userA, http.MethodPost, "/api/v1/tasks", map[string]any{
					"project_id": proj.ID,
					"section_id": sec.ID,
					"title":      fmt.Sprintf("Task %d-%d", round, idx),
				}, app.publicURL)
				if r.StatusCode >= 500 {
					status500s.Add(1)
				}
				_ = r.Body.Close()
			}(n)
		}

		// Owner User A deletes the project (even rounds) or User B deletes the section (odd rounds) concurrently
		go func() {
			defer wg.Done()
			<-start
			deleter := userA
			path := "/api/v1/projects/" + proj.ID
			if round%2 == 1 {
				deleter = userB
				path = "/api/v1/sections/" + sec.ID
			}
			r := app.doJSON(t, deleter, http.MethodDelete, path, nil, app.publicURL)
			if r.StatusCode >= 500 {
				status500s.Add(1)
			}
			_ = r.Body.Close()
		}()

		close(start)
		wg.Wait()

		if round%2 == 0 {
			// Check DB directly for active (non-deleted) tasks inside the soft-deleted project!
			var count int
			_ = app.db.QueryRow(
				`SELECT COUNT(*) FROM tasks t JOIN projects p ON p.id = t.project_id WHERE p.id = ? AND p.deleted_at IS NOT NULL AND t.deleted_at IS NULL`,
				proj.ID,
			).Scan(&count)
			if count > 0 {
				orphanedActiveTasks += count
			}
		} else {
			// Check DB directly for active tasks still pointing to a soft-deleted section!
			var count int
			_ = app.db.QueryRow(
				`SELECT COUNT(*) FROM tasks t JOIN sections s ON s.id = t.section_id WHERE s.id = ? AND s.deleted_at IS NOT NULL AND t.deleted_at IS NULL`,
				sec.ID,
			).Scan(&count)
			if count > 0 {
				detachedBrokenTasks += count
			}
		}
	}

	if status500s.Load() != 0 || orphanedActiveTasks != 0 || detachedBrokenTasks != 0 {
		t.Fatalf("CreateTask vs Delete race failed: HTTP 500s=%d, orphanedActiveTasks=%d, detachedBrokenTasks=%d",
			status500s.Load(), orphanedActiveTasks, detachedBrokenTasks)
	}
}

// 11. Duplicate client-generated EntityID race in sync/push (same user sends same task ID from 2 devices with different mutation_ids):
// Checks if concurrent CreateTask with the same EntityID yields HTTP 500 (UNIQUE constraint on tasks.id not mapped to ErrConflict!).
func TestConcurrency_DuplicateEntityIDPushReturns500(t *testing.T) {
	t.Parallel()

	app := newTestApp(t, appOptions{publicURL: "http://localhost:8080"})
	userA, _ := setupTwoUsers(t, app)

	pRes := app.doJSON(t, userA, http.MethodPost, "/api/v1/projects", map[string]any{
		"name":       "Shared",
		"visibility": "shared",
	}, app.publicURL)
	proj := decodeBody[struct{ Project projectJSON }](t, pRes).Project

	var status500s atomic.Int32
	for round := range 20 {
		entityID := fmt.Sprintf("same-entity-%d", round)
		start := make(chan struct{})
		var wg sync.WaitGroup
		for k := range 4 {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				<-start
				r := app.doJSON(t, userA, http.MethodPost, "/api/v1/sync/push", map[string]any{
					"mutations": []map[string]any{
						{
							"mutation_id": fmt.Sprintf("mut-%d-%d", round, idx),
							"type":        "task.upsert",
							"entity_id":   entityID,
							"project_id":  proj.ID,
							"title":       fmt.Sprintf("Title %d", idx),
						},
					},
				}, app.publicURL)
				if r.StatusCode >= 500 {
					status500s.Add(1)
				}
				_ = r.Body.Close()
			}(k)
		}
		close(start)
		wg.Wait()
	}

	if status500s.Load() != 0 {
		t.Fatalf("Duplicate EntityID concurrent sync/push leaked %d HTTP 500 responses, want 0", status500s.Load())
	}
}
