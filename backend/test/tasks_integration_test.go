package test_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/squiter/feitin/backend/internal/diplomat/mcp"
)

type projectJSON struct {
	ID          string `json:"id"`
	OwnerUserID string `json:"owner_user_id"`
	Name        string `json:"name"`
	Visibility  string `json:"visibility"`
	IsInbox     bool   `json:"is_inbox"`
	Color       string `json:"color"`
	SortOrder   int    `json:"sort_order"`
}

type sectionJSON struct {
	ID        string `json:"id"`
	ProjectID string `json:"project_id"`
	Name      string `json:"name"`
	SortOrder int    `json:"sort_order"`
}

type recurrenceJSON struct {
	Mode       string `json:"mode"`
	Unit       string `json:"unit"`
	Interval   int    `json:"interval"`
	DayOfMonth *int   `json:"day_of_month,omitempty"`
	Weekdays   []int  `json:"weekdays,omitempty"`
}

type taskJSON struct {
	ID              string          `json:"id"`
	ProjectID       string          `json:"project_id"`
	SectionID       *string         `json:"section_id,omitempty"`
	CreatedByUserID string          `json:"created_by_user_id"`
	Title           string          `json:"title"`
	DueDate         *string         `json:"due_date,omitempty"`
	DueTime         *string         `json:"due_time,omitempty"`
	Recurrence      *recurrenceJSON `json:"recurrence,omitempty"`
	CompletedAt     *string         `json:"completed_at,omitempty"`
	SortOrder       int             `json:"sort_order"`
}

func setupTwoUsers(t *testing.T, app *testApp) (*http.Client, *http.Client) {
	t.Helper()
	userA := newBrowserClient(t)
	userB := newBrowserClient(t)

	regA := app.doJSON(t, userA, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email":        "user-a@example.com",
		"display_name": "User A",
		"password":     "correct-horse-battery",
	}, app.publicURL)
	if regA.StatusCode != http.StatusCreated {
		t.Fatalf("register user A status = %d, want 201", regA.StatusCode)
	}
	_ = regA.Body.Close()

	invRes := app.doJSON(t, userA, http.MethodPost, "/api/v1/auth/invites", nil, app.publicURL)
	if invRes.StatusCode != http.StatusCreated {
		t.Fatalf("create invite status = %d, want 201", invRes.StatusCode)
	}
	inv := decodeBody[inviteResp](t, invRes)

	regB := app.doJSON(t, userB, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email":        "user-b@example.com",
		"display_name": "User B",
		"password":     "another-horse-battery",
		"invite_token": inv.Token,
	}, app.publicURL)
	if regB.StatusCode != http.StatusCreated {
		t.Fatalf("register user B status = %d, want 201", regB.StatusCode)
	}
	_ = regB.Body.Close()

	return userA, userB
}

func TestPersonalVsSharedProjectVisibilityIsolation(t *testing.T) {
	t.Parallel()

	app := newTestApp(t, appOptions{publicURL: "http://localhost:8080"})
	userA, userB := setupTwoUsers(t, app)

	// User A creates one personal project and one shared project.
	resPersonal := app.doJSON(t, userA, http.MethodPost, "/api/v1/projects", map[string]any{
		"name":       "Work Private",
		"visibility": "personal",
		"color":      "#3366ff",
	}, app.publicURL)
	if resPersonal.StatusCode != http.StatusCreated {
		t.Fatalf("create personal project status = %d, want 201", resPersonal.StatusCode)
	}
	personalProj := decodeBody[struct{ Project projectJSON }](t, resPersonal).Project

	resShared := app.doJSON(t, userA, http.MethodPost, "/api/v1/projects", map[string]any{
		"name":       "Groceries",
		"visibility": "shared",
		"color":      "#22aa66",
	}, app.publicURL)
	if resShared.StatusCode != http.StatusCreated {
		t.Fatalf("create shared project status = %d, want 201", resShared.StatusCode)
	}
	sharedProj := decodeBody[struct{ Project projectJSON }](t, resShared).Project

	// User A adds a task to each project.
	resPrivTask := app.doJSON(t, userA, http.MethodPost, "/api/v1/tasks", map[string]any{
		"project_id": personalProj.ID,
		"title":      "Prepare quarterly review",
		"due_date":   "2026-06-15",
	}, app.publicURL)
	if resPrivTask.StatusCode != http.StatusCreated {
		t.Fatalf("create personal task status = %d, want 201", resPrivTask.StatusCode)
	}
	privTask := decodeBody[struct{ Task taskJSON }](t, resPrivTask).Task

	resSharedTask := app.doJSON(t, userA, http.MethodPost, "/api/v1/tasks", map[string]any{
		"project_id": sharedProj.ID,
		"title":      "Buy coffee beans",
		"due_date":   "2026-06-15",
	}, app.publicURL)
	if resSharedTask.StatusCode != http.StatusCreated {
		t.Fatalf("create shared task status = %d, want 201", resSharedTask.StatusCode)
	}
	sharedTask := decodeBody[struct{ Task taskJSON }](t, resSharedTask).Task

	meB := decodeBody[struct {
		User struct {
			Email string `json:"email"`
		} `json:"user"`
	}](t, app.doJSON(t, userB, http.MethodGet, "/api/v1/auth/me", nil, ""))
	shareAndAcceptProject(t, app, userA, userB, sharedProj.ID, meB.User.Email)

	// User B lists projects: sees their own Inbox + Groceries, NEVER User A's personal project or Inbox.
	listBProjRes := app.doJSON(t, userB, http.MethodGet, "/api/v1/projects", nil, "")
	if listBProjRes.StatusCode != http.StatusOK {
		t.Fatalf("user B list projects status = %d, want 200", listBProjRes.StatusCode)
	}
	bProjects := decodeBody[struct{ Projects []projectJSON }](t, listBProjRes).Projects
	if len(bProjects) != 2 {
		t.Fatalf("user B projects count = %d, want 2 (own Inbox + Groceries): %+v", len(bProjects), bProjects)
	}
	for _, p := range bProjects {
		if p.ID == personalProj.ID {
			t.Fatal("user B must never see user A's personal project")
		}
	}

	// User B cannot fetch, update, or delete User A's personal task (all return 404).
	getPrivRes := app.doJSON(t, userB, http.MethodGet, "/api/v1/tasks/"+privTask.ID, nil, "")
	if getPrivRes.StatusCode != http.StatusNotFound {
		t.Fatalf("user B GET personal task status = %d, want 404", getPrivRes.StatusCode)
	}
	_ = getPrivRes.Body.Close()

	delPrivRes := app.doJSON(t, userB, http.MethodDelete, "/api/v1/tasks/"+privTask.ID, nil, app.publicURL)
	if delPrivRes.StatusCode != http.StatusNotFound {
		t.Fatalf("user B DELETE personal task status = %d, want 404", delPrivRes.StatusCode)
	}
	_ = delPrivRes.Body.Close()

	// User B's Today view returns only the shared task.
	todayBRes := app.doJSON(t, userB, http.MethodGet, "/api/v1/tasks?view=today", nil, "")
	if todayBRes.StatusCode != http.StatusOK {
		t.Fatalf("user B today view status = %d, want 200", todayBRes.StatusCode)
	}
	todayBTasks := decodeBody[struct{ Tasks []taskJSON }](t, todayBRes).Tasks
	if len(todayBTasks) != 1 || todayBTasks[0].ID != sharedTask.ID {
		t.Fatalf("user B today tasks = %+v, want only shared task %s", todayBTasks, sharedTask.ID)
	}

	// User B CAN complete the shared task, and User A observes it via fresh read.
	compRes := app.doJSON(t, userB, http.MethodPost, "/api/v1/tasks/"+sharedTask.ID+"/complete", nil, app.publicURL)
	if compRes.StatusCode != http.StatusOK {
		t.Fatalf("user B complete shared task status = %d, want 200", compRes.StatusCode)
	}
	_ = compRes.Body.Close()

	freshShared := app.doJSON(t, userA, http.MethodGet, "/api/v1/tasks/"+sharedTask.ID, nil, "")
	if freshShared.StatusCode != http.StatusOK {
		t.Fatalf("user A fresh read shared task status = %d, want 200", freshShared.StatusCode)
	}
	gotShared := decodeBody[struct{ Task taskJSON }](t, freshShared).Task
	if gotShared.CompletedAt == nil {
		t.Fatal("expected shared task to be completed after user B completed it")
	}

	// User A cannot delete their own Inbox (403).
	listAProjRes := app.doJSON(t, userA, http.MethodGet, "/api/v1/projects", nil, "")
	aProjects := decodeBody[struct{ Projects []projectJSON }](t, listAProjRes).Projects
	var inboxID string
	for _, p := range aProjects {
		if p.IsInbox {
			inboxID = p.ID
		}
	}
	if inboxID == "" {
		t.Fatal("expected user A to have an Inbox project")
	}
	delInboxRes := app.doJSON(t, userA, http.MethodDelete, "/api/v1/projects/"+inboxID, nil, app.publicURL)
	if delInboxRes.StatusCode != http.StatusForbidden {
		t.Fatalf("DELETE inbox status = %d, want 403", delInboxRes.StatusCode)
	}
	_ = delInboxRes.Body.Close()
}

func TestSectionsAndTaskViewsAndReschedule(t *testing.T) {
	t.Parallel()

	// Fake clock is at 2026-06-15 10:00 UTC.
	app := newTestApp(t, appOptions{publicURL: "http://localhost:8080"})
	userA, _ := setupTwoUsers(t, app)

	// Create project + section.
	projRes := app.doJSON(t, userA, http.MethodPost, "/api/v1/projects", map[string]any{
		"name":       "Home",
		"visibility": "shared",
	}, app.publicURL)
	proj := decodeBody[struct{ Project projectJSON }](t, projRes).Project

	secRes := app.doJSON(t, userA, http.MethodPost, "/api/v1/projects/"+proj.ID+"/sections", map[string]any{
		"name": "Kitchen",
	}, app.publicURL)
	if secRes.StatusCode != http.StatusCreated {
		t.Fatalf("create section status = %d, want 201", secRes.StatusCode)
	}
	sec := decodeBody[struct{ Section sectionJSON }](t, secRes).Section

	// Create 4 tasks: Inbox (no due), Overdue (2026-06-14), Today (2026-06-15), Upcoming (2026-06-20).
	inboxTaskRes := app.doJSON(t, userA, http.MethodPost, "/api/v1/tasks", map[string]any{
		"title": "Unscheduled inbox note",
	}, app.publicURL)
	if inboxTaskRes.StatusCode != http.StatusCreated {
		t.Fatalf("create inbox task status = %d, want 201", inboxTaskRes.StatusCode)
	}
	inboxTask := decodeBody[struct{ Task taskJSON }](t, inboxTaskRes).Task

	overdueRes := app.doJSON(t, userA, http.MethodPost, "/api/v1/tasks", map[string]any{
		"project_id": proj.ID,
		"section_id": sec.ID,
		"title":      "Clean coffee grinder",
		"due_date":   "2026-06-14",
	}, app.publicURL)
	overdueTask := decodeBody[struct{ Task taskJSON }](t, overdueRes).Task

	todayRes := app.doJSON(t, userA, http.MethodPost, "/api/v1/tasks", map[string]any{
		"project_id": proj.ID,
		"title":      "Pay water bill",
		"due_date":   "2026-06-15",
		"due_time":   "15:00",
	}, app.publicURL)
	_ = todayRes.Body.Close()

	futureRes := app.doJSON(t, userA, http.MethodPost, "/api/v1/tasks", map[string]any{
		"project_id": proj.ID,
		"title":      "Dentist appointment",
		"due_date":   "2026-06-20",
	}, app.publicURL)
	_ = futureRes.Body.Close()

	// Inbox view returns only the unscheduled inbox task.
	inboxViewRes := app.doJSON(t, userA, http.MethodGet, "/api/v1/tasks?view=inbox", nil, "")
	inboxTasks := decodeBody[struct{ Tasks []taskJSON }](t, inboxViewRes).Tasks
	if len(inboxTasks) != 1 || inboxTasks[0].ID != inboxTask.ID {
		t.Fatalf("inbox view = %+v, want only %s", inboxTasks, inboxTask.ID)
	}

	// Today view returns Overdue + Today (2 tasks), ordered by due_date ascending.
	todayViewRes := app.doJSON(t, userA, http.MethodGet, "/api/v1/tasks?view=today", nil, "")
	todayTasks := decodeBody[struct{ Tasks []taskJSON }](t, todayViewRes).Tasks
	if len(todayTasks) != 2 || todayTasks[0].ID != overdueTask.ID {
		t.Fatalf("today view = %+v, want 2 tasks starting with overdue", todayTasks)
	}

	// Upcoming view returns all 3 scheduled tasks.
	upcomingRes := app.doJSON(t, userA, http.MethodGet, "/api/v1/tasks?view=upcoming", nil, "")
	upcomingTasks := decodeBody[struct{ Tasks []taskJSON }](t, upcomingRes).Tasks
	if len(upcomingTasks) != 3 {
		t.Fatalf("upcoming view count = %d, want 3", len(upcomingTasks))
	}

	// Deleting the section detaches overdueTask from the section without deleting the task.
	delSecRes := app.doJSON(t, userA, http.MethodDelete, "/api/v1/sections/"+sec.ID, nil, app.publicURL)
	if delSecRes.StatusCode != http.StatusNoContent {
		t.Fatalf("delete section status = %d, want 204", delSecRes.StatusCode)
	}
	_ = delSecRes.Body.Close()

	freshOverdue := decodeBody[struct{ Task taskJSON }](t, app.doJSON(t, userA, http.MethodGet, "/api/v1/tasks/"+overdueTask.ID, nil, "")).Task
	if freshOverdue.SectionID != nil {
		t.Fatalf("expected section_id to be nil after section deletion, got %v", *freshOverdue.SectionID)
	}

	// Reschedule overdueTask to tomorrow and confirm it leaves the Today view.
	patchRes := app.doJSON(t, userA, http.MethodPatch, "/api/v1/tasks/"+overdueTask.ID, map[string]any{
		"due_date": "2026-06-16",
	}, app.publicURL)
	if patchRes.StatusCode != http.StatusOK {
		t.Fatalf("reschedule PATCH status = %d, want 200", patchRes.StatusCode)
	}
	_ = patchRes.Body.Close()

	todayAfterReschedule := decodeBody[struct{ Tasks []taskJSON }](t, app.doJSON(t, userA, http.MethodGet, "/api/v1/tasks?view=today", nil, "")).Tasks
	if len(todayAfterReschedule) != 1 {
		t.Fatalf("today view after reschedule count = %d, want 1", len(todayAfterReschedule))
	}
}

func TestRecurringTaskCompletionFixedAndAfterCompletion(t *testing.T) {
	t.Parallel()

	// Fake clock starts at 2026-06-15 10:00 UTC.
	app := newTestApp(t, appOptions{
		publicURL:  "http://localhost:8080",
		sessionTTL: 7 * 24 * time.Hour,
	})
	userA, _ := setupTwoUsers(t, app)

	// 1. Fixed monthly task ("todo dia 10"), overdue on 2026-06-10.
	day10 := 10
	fixedRes := app.doJSON(t, userA, http.MethodPost, "/api/v1/tasks", map[string]any{
		"title":    "Pay electricity bill",
		"due_date": "2026-06-10",
		"recurrence": map[string]any{
			"mode":         "fixed",
			"unit":         "month",
			"interval":     1,
			"day_of_month": day10,
		},
	}, app.publicURL)
	if fixedRes.StatusCode != http.StatusCreated {
		t.Fatalf("create fixed recurring task status = %d, want 201", fixedRes.StatusCode)
	}
	fixedTask := decodeBody[struct{ Task taskJSON }](t, fixedRes).Task

	compFixedRes := app.doJSON(t, userA, http.MethodPost, "/api/v1/tasks/"+fixedTask.ID+"/complete", nil, app.publicURL)
	if compFixedRes.StatusCode != http.StatusOK {
		t.Fatalf("complete fixed recurring task status = %d, want 200", compFixedRes.StatusCode)
	}
	_ = compFixedRes.Body.Close()

	// Fresh read verifies task stayed open and advanced to 2026-07-10.
	gotFixed := decodeBody[struct{ Task taskJSON }](t, app.doJSON(t, userA, http.MethodGet, "/api/v1/tasks/"+fixedTask.ID, nil, "")).Task
	if gotFixed.CompletedAt != nil {
		t.Fatal("recurring task must remain open after completion")
	}
	if gotFixed.DueDate == nil || *gotFixed.DueDate != "2026-07-10" {
		t.Fatalf("fixed recurring next due_date = %v, want 2026-07-10", gotFixed.DueDate)
	}

	// 2. Completion-relative task ("todo! 2 semanas"), originally due 2026-06-01, completed on 2026-06-15 -> 2026-06-29.
	relRes := app.doJSON(t, userA, http.MethodPost, "/api/v1/tasks", map[string]any{
		"title":    "Change water filter",
		"due_date": "2026-06-01",
		"recurrence": map[string]any{
			"mode":     "after_completion",
			"unit":     "week",
			"interval": 2,
		},
	}, app.publicURL)
	if relRes.StatusCode != http.StatusCreated {
		t.Fatalf("create relative recurring task status = %d, want 201", relRes.StatusCode)
	}
	relTask := decodeBody[struct{ Task taskJSON }](t, relRes).Task

	// Advance clock by 2 days (now 2026-06-17) and complete -> next due must be 2026-07-01.
	app.clock.Advance(48 * time.Hour)
	compRelRes := app.doJSON(t, userA, http.MethodPost, "/api/v1/tasks/"+relTask.ID+"/complete", nil, app.publicURL)
	if compRelRes.StatusCode != http.StatusOK {
		t.Fatalf("complete relative recurring task status = %d, want 200", compRelRes.StatusCode)
	}
	_ = compRelRes.Body.Close()

	gotRel := decodeBody[struct{ Task taskJSON }](t, app.doJSON(t, userA, http.MethodGet, "/api/v1/tasks/"+relTask.ID, nil, "")).Task
	if gotRel.CompletedAt != nil {
		t.Fatal("relative recurring task must remain open after completion")
	}
	if gotRel.DueDate == nil || *gotRel.DueDate != "2026-07-01" {
		t.Fatalf("relative recurring next due_date = %v, want 2026-07-01", gotRel.DueDate)
	}

	// 3. Non-recurring task completes and reopens cleanly.
	oneOffRes := app.doJSON(t, userA, http.MethodPost, "/api/v1/tasks", map[string]any{
		"title": "Mail package",
	}, app.publicURL)
	oneOff := decodeBody[struct{ Task taskJSON }](t, oneOffRes).Task

	_ = app.doJSON(t, userA, http.MethodPost, "/api/v1/tasks/"+oneOff.ID+"/complete", nil, app.publicURL).Body.Close()
	afterComp := decodeBody[struct{ Task taskJSON }](t, app.doJSON(t, userA, http.MethodGet, "/api/v1/tasks/"+oneOff.ID, nil, "")).Task
	if afterComp.CompletedAt == nil {
		t.Fatal("expected non-recurring task to have completed_at set")
	}

	reopenRes := app.doJSON(t, userA, http.MethodPost, "/api/v1/tasks/"+oneOff.ID+"/reopen", nil, app.publicURL)
	if reopenRes.StatusCode != http.StatusOK {
		t.Fatalf("reopen status = %d, want 200", reopenRes.StatusCode)
	}
	_ = reopenRes.Body.Close()

	afterReopen := decodeBody[struct{ Task taskJSON }](t, app.doJSON(t, userA, http.MethodGet, "/api/v1/tasks/"+oneOff.ID, nil, "")).Task
	if afterReopen.CompletedAt != nil {
		t.Fatal("expected reopened task to have nil completed_at")
	}
}

func TestClearAccountDataIsolatesOtherUsersAndEmitsTombstones(t *testing.T) {
	t.Parallel()

	app := newTestApp(t, appOptions{publicURL: "http://localhost:8080"})
	userA, userB := setupTwoUsers(t, app)

	// User A creates 1 inbox task, 1 personal project + task, and 1 shared project + section + task.
	_ = app.doJSON(t, userA, http.MethodPost, "/api/v1/tasks", map[string]any{"title": "A Inbox"}, app.publicURL).Body.Close()
	aPriv := decodeBody[struct{ Project projectJSON }](t, app.doJSON(t, userA, http.MethodPost, "/api/v1/projects", map[string]any{
		"name": "A Private", "visibility": "personal",
	}, app.publicURL)).Project
	_ = app.doJSON(t, userA, http.MethodPost, "/api/v1/tasks", map[string]any{"project_id": aPriv.ID, "title": "A Priv Task"}, app.publicURL).Body.Close()

	aShared := decodeBody[struct{ Project projectJSON }](t, app.doJSON(t, userA, http.MethodPost, "/api/v1/projects", map[string]any{
		"name": "A Shared", "visibility": "shared",
	}, app.publicURL)).Project
	aSec := decodeBody[struct{ Section sectionJSON }](t, app.doJSON(t, userA, http.MethodPost, "/api/v1/projects/"+aShared.ID+"/sections", map[string]any{
		"name": "Sec A",
	}, app.publicURL)).Section
	_ = app.doJSON(t, userA, http.MethodPost, "/api/v1/tasks", map[string]any{"project_id": aShared.ID, "section_id": aSec.ID, "title": "A Shared Task"}, app.publicURL).Body.Close()

	// User B creates 1 personal project + task (must survive untouched).
	bPriv := decodeBody[struct{ Project projectJSON }](t, app.doJSON(t, userB, http.MethodPost, "/api/v1/projects", map[string]any{
		"name": "B Private", "visibility": "personal",
	}, app.publicURL)).Project
	_ = app.doJSON(t, userB, http.MethodPost, "/api/v1/tasks", map[string]any{"project_id": bPriv.ID, "title": "B Priv Task"}, app.publicURL).Body.Close()

	// User B syncs before reset to record cursor.
	meB := decodeBody[struct {
		User struct {
			Email string `json:"email"`
		} `json:"user"`
	}](t, app.doJSON(t, userB, http.MethodGet, "/api/v1/auth/me", nil, ""))
	shareAndAcceptProject(t, app, userA, userB, aShared.ID, meB.User.Email)

	pullBefore := decodeBody[syncPullResp](t, app.doJSON(t, userB, http.MethodGet, "/api/v1/sync/pull?since=0", nil, ""))

	// User A clears their account data.
	clearRes := app.doJSON(t, userA, http.MethodPost, "/api/v1/account/clear-data", nil, app.publicURL)
	if clearRes.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/v1/account/clear-data status = %d, want 200", clearRes.StatusCode)
	}
	cleared := decodeBody[struct {
		DeletedProjects int `json:"deleted_projects"`
		DeletedSections int `json:"deleted_sections"`
		DeletedTasks    int `json:"deleted_tasks"`
	}](t, clearRes)
	if cleared.DeletedProjects != 2 || cleared.DeletedSections != 1 || cleared.DeletedTasks != 3 {
		t.Fatalf("unexpected clear counts: %+v (want 2 projects, 1 section, 3 tasks)", cleared)
	}

	// User A still has their Inbox (empty) and 0 tasks.
	aProjs := decodeBody[struct{ Projects []projectJSON }](t, app.doJSON(t, userA, http.MethodGet, "/api/v1/projects", nil, "")).Projects
	if len(aProjs) != 1 || !aProjs[0].IsInbox {
		t.Fatalf("expected only empty Inbox for user A after clear, got %+v", aProjs)
	}
	aTasks := decodeBody[struct{ Tasks []taskJSON }](t, app.doJSON(t, userA, http.MethodGet, "/api/v1/tasks", nil, "")).Tasks
	if len(aTasks) != 0 {
		t.Fatalf("expected 0 tasks for user A after clear, got %d", len(aTasks))
	}

	// User B's personal project and task remain intact, and User B's delta pull gets tombstones for A Shared.
	bTasks := decodeBody[struct{ Tasks []taskJSON }](t, app.doJSON(t, userB, http.MethodGet, "/api/v1/tasks", nil, "")).Tasks
	if len(bTasks) != 1 || bTasks[0].Title != "B Priv Task" {
		t.Fatalf("expected User B's task untouched, got %+v", bTasks)
	}
	pullAfter := decodeBody[syncPullResp](t, app.doJSON(t, userB, http.MethodGet, fmt.Sprintf("/api/v1/sync/pull?since=%d", pullBefore.Cursor), nil, ""))
	foundTombstone := false
	for _, p := range pullAfter.Projects {
		if p.ID == aShared.ID && p.DeletedAt != nil {
			foundTombstone = true
		}
	}
	if !foundTombstone {
		t.Fatalf("expected tombstone for cleared shared project %s in User B delta pull, got %+v", aShared.ID, pullAfter.Projects)
	}
}

func TestTaskPriorityAndLabelsCRUDAndSync(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{publicURL: "http://localhost:8080"})
	user, _ := setupTwoUsers(t, app)

	// Create task with P1 and @labels
	createRes := app.doJSON(t, user, http.MethodPost, "/api/v1/tasks", map[string]any{
		"title":    "Pagar IPVA",
		"priority": 1,
		"labels":   []string{"@Finanças", "urgente", "finanças"},
	}, app.publicURL)
	if createRes.StatusCode != http.StatusCreated {
		t.Fatalf("create task status = %d, want 201", createRes.StatusCode)
	}
	created := decodeBody[struct {
		Task struct {
			ID       string   `json:"id"`
			Priority int      `json:"priority"`
			Labels   []string `json:"labels"`
		} `json:"task"`
	}](t, createRes).Task
	if created.Priority != 1 || len(created.Labels) != 2 || created.Labels[0] != "finanças" || created.Labels[1] != "urgente" {
		t.Fatalf("unexpected created task priority/labels: %+v", created)
	}

	// Update via PATCH to P2 and cleared labels
	patchRes := app.doJSON(t, user, http.MethodPatch, "/api/v1/tasks/"+created.ID, map[string]any{
		"priority": 2,
		"labels":   []string{"carro"},
	}, app.publicURL)
	if patchRes.StatusCode != http.StatusOK {
		t.Fatalf("patch task status = %d, want 200", patchRes.StatusCode)
	}
	patched := decodeBody[struct {
		Task struct {
			Priority int      `json:"priority"`
			Labels   []string `json:"labels"`
		} `json:"task"`
	}](t, patchRes).Task
	if patched.Priority != 2 || len(patched.Labels) != 1 || patched.Labels[0] != "carro" {
		t.Fatalf("unexpected patched task: %+v", patched)
	}

	// Sync push upsert with P3 and new labels
	pushRes := app.doJSON(t, user, http.MethodPost, "/api/v1/sync/push", map[string]any{
		"mutations": []map[string]any{{
			"mutation_id": "mut-prio-1",
			"type":        "task.upsert",
			"entity_id":   created.ID,
			"priority":    3,
			"labels":      []string{"@rotina", "carro"},
		}},
	}, app.publicURL)
	if pushRes.StatusCode != http.StatusOK {
		t.Fatalf("sync push status = %d, want 200", pushRes.StatusCode)
	}

	// Verify via sync pull
	pullRes := app.doJSON(t, user, http.MethodGet, "/api/v1/sync/pull?since=0", nil, "")
	if pullRes.StatusCode != http.StatusOK {
		t.Fatalf("sync pull status = %d, want 200", pullRes.StatusCode)
	}
	pulled := decodeBody[struct {
		Tasks []struct {
			ID       string   `json:"id"`
			Priority int      `json:"priority"`
			Labels   []string `json:"labels"`
		} `json:"tasks"`
	}](t, pullRes)
	found := false
	for _, tk := range pulled.Tasks {
		if tk.ID == created.ID {
			found = true
			if tk.Priority != 3 || len(tk.Labels) != 2 || tk.Labels[0] != "rotina" || tk.Labels[1] != "carro" {
				t.Fatalf("unexpected pulled task: %+v", tk)
			}
		}
	}
	if !found {
		t.Fatalf("task %s not found in sync pull", created.ID)
	}
}

func TestIsolatedUserInviteCannotSeeSharedProjectsOrTasks(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{publicURL: "http://localhost:8080"})
	admin, collaborator := setupTwoUsers(t, app)

	// Admin creates a shared project + task and a personal project + task.
	sharedProjRes := app.doJSON(t, admin, http.MethodPost, "/api/v1/projects", map[string]any{
		"name":       "Mercado Compartilhado",
		"visibility": "shared",
	}, app.publicURL)
	if sharedProjRes.StatusCode != http.StatusCreated {
		t.Fatalf("create shared project status = %d, want 201", sharedProjRes.StatusCode)
	}
	sharedProj := decodeBody[struct {
		Project projectJSON `json:"project"`
	}](t, sharedProjRes).Project

	sharedTaskRes := app.doJSON(t, admin, http.MethodPost, "/api/v1/tasks", map[string]any{
		"project_id": sharedProj.ID,
		"title":      "Comprar leite",
	}, app.publicURL)
	if sharedTaskRes.StatusCode != http.StatusCreated {
		t.Fatalf("create shared task status = %d, want 201", sharedTaskRes.StatusCode)
	}
	sharedTask := decodeBody[struct {
		Task taskJSON `json:"task"`
	}](t, sharedTaskRes).Task

	meCollab := decodeBody[struct {
		User struct {
			Email string `json:"email"`
		} `json:"user"`
	}](t, app.doJSON(t, collaborator, http.MethodGet, "/api/v1/auth/me", nil, ""))
	shareAndAcceptProject(t, app, admin, collaborator, sharedProj.ID, meCollab.User.Email)

	// Collaborator (household) MUST see Admin's shared project and task.
	collabProjRes := app.doJSON(t, collaborator, http.MethodGet, "/api/v1/projects", nil, "")
	collabProjs := decodeBody[struct {
		Projects []projectJSON `json:"projects"`
	}](t, collabProjRes).Projects
	collabSawShared := false
	for _, p := range collabProjs {
		if p.ID == sharedProj.ID {
			collabSawShared = true
		}
	}
	if !collabSawShared {
		t.Fatalf("household collaborator should see shared project %s", sharedProj.ID)
	}

	// Admin creates an ISOLATED invite for an independent guest account.
	isoInvRes := app.doJSON(t, admin, http.MethodPost, "/api/v1/auth/invites", map[string]any{
		"scope": "isolated",
	}, app.publicURL)
	if isoInvRes.StatusCode != http.StatusCreated {
		t.Fatalf("create isolated invite status = %d, want 201", isoInvRes.StatusCode)
	}
	isoInv := decodeBody[struct {
		Token string `json:"token"`
		Scope string `json:"scope"`
	}](t, isoInvRes)
	if isoInv.Scope != "isolated" {
		t.Fatalf("invite scope = %q, want isolated", isoInv.Scope)
	}

	guest := newBrowserClient(t)
	regRes := app.doJSON(t, guest, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email":        "guest@example.com",
		"display_name": "Guest",
		"password":     "guest-secure-passphrase",
		"invite_token": isoInv.Token,
	}, app.publicURL)
	if regRes.StatusCode != http.StatusCreated {
		t.Fatalf("register isolated guest status = %d, want 201", regRes.StatusCode)
	}
	regBody := decodeBody[struct {
		User struct {
			Scope string `json:"scope"`
		} `json:"user"`
	}](t, regRes)
	if regBody.User.Scope != "isolated" {
		t.Fatalf("guest user scope = %q, want isolated", regBody.User.Scope)
	}

	// Guest lists projects -> must see ONLY their own Inbox, NEVER Admin's shared project.
	guestProjRes := app.doJSON(t, guest, http.MethodGet, "/api/v1/projects", nil, "")
	guestProjs := decodeBody[struct {
		Projects []projectJSON `json:"projects"`
	}](t, guestProjRes).Projects
	if len(guestProjs) != 1 || !guestProjs[0].IsInbox {
		t.Fatalf("isolated guest projects = %+v, want only their own Inbox", guestProjs)
	}

	// Guest lists tasks -> 0 tasks from Admin.
	guestTasksRes := app.doJSON(t, guest, http.MethodGet, "/api/v1/tasks", nil, "")
	guestTasks := decodeBody[struct {
		Tasks []taskJSON `json:"tasks"`
	}](t, guestTasksRes).Tasks
	if len(guestTasks) != 0 {
		t.Fatalf("isolated guest tasks = %+v, want 0", guestTasks)
	}

	// Guest direct GET on Admin's shared task -> 404.
	directRes := app.doJSON(t, guest, http.MethodGet, "/api/v1/tasks/"+sharedTask.ID, nil, "")
	if directRes.StatusCode != http.StatusNotFound {
		t.Fatalf("isolated guest direct GET shared task status = %d, want 404", directRes.StatusCode)
	}
	_ = directRes.Body.Close()

	// Guest sync pull -> must see ONLY their own Inbox and 0 Admin tasks/projects.
	pullRes := app.doJSON(t, guest, http.MethodGet, "/api/v1/sync/pull?since=0", nil, "")
	pull := decodeBody[syncPullResp](t, pullRes)
	if len(pull.Projects) != 1 || !pull.Projects[0].IsInbox || len(pull.Tasks) != 0 || len(pull.RevokedProjectIDs) != 0 {
		t.Fatalf("isolated guest sync pull leaked data: %+v", pull)
	}

	// Guest CANNOT create a shared project -> 403 Forbidden.
	forbidCreateRes := app.doJSON(t, guest, http.MethodPost, "/api/v1/projects", map[string]any{
		"name":       "Attempt Shared",
		"visibility": "shared",
	}, app.publicURL)
	if forbidCreateRes.StatusCode != http.StatusForbidden {
		t.Fatalf("isolated guest create shared project status = %d, want 403", forbidCreateRes.StatusCode)
	}
	_ = forbidCreateRes.Body.Close()

	// Guest creates a personal project + task -> Admin cannot see it either.
	guestOwnProjRes := app.doJSON(t, guest, http.MethodPost, "/api/v1/projects", map[string]any{
		"name":       "Guest Private",
		"visibility": "personal",
	}, app.publicURL)
	if guestOwnProjRes.StatusCode != http.StatusCreated {
		t.Fatalf("guest create personal project status = %d, want 201", guestOwnProjRes.StatusCode)
	}
	guestOwnProj := decodeBody[struct {
		Project projectJSON `json:"project"`
	}](t, guestOwnProjRes).Project

	// Guest CANNOT promote personal project to shared -> 403 Forbidden.
	forbidPatchRes := app.doJSON(t, guest, http.MethodPatch, "/api/v1/projects/"+guestOwnProj.ID, map[string]any{
		"visibility": "shared",
	}, app.publicURL)
	if forbidPatchRes.StatusCode != http.StatusForbidden {
		t.Fatalf("isolated guest promote project to shared status = %d, want 403", forbidPatchRes.StatusCode)
	}
	_ = forbidPatchRes.Body.Close()

	// Admin cannot see Guest's personal project.
	adminProjRes := app.doJSON(t, admin, http.MethodGet, "/api/v1/projects", nil, "")
	adminProjs := decodeBody[struct {
		Projects []projectJSON `json:"projects"`
	}](t, adminProjRes).Projects
	for _, p := range adminProjs {
		if p.ID == guestOwnProj.ID {
			t.Fatalf("admin should not see isolated guest project %s", guestOwnProj.ID)
		}
	}
}

func TestAdminUsersListResetPasswordAndDelete(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{publicURL: "http://localhost:8080"})
	admin, member := setupTwoUsers(t, app)

	// Non-admin cannot list users -> 403.
	memberListRes := app.doJSON(t, member, http.MethodGet, "/api/v1/admin/users", nil, "")
	if memberListRes.StatusCode != http.StatusForbidden {
		t.Fatalf("member GET /api/v1/admin/users status = %d, want 403", memberListRes.StatusCode)
	}
	_ = memberListRes.Body.Close()

	// Admin lists users -> sees both admin and member.
	listRes := app.doJSON(t, admin, http.MethodGet, "/api/v1/admin/users", nil, "")
	if listRes.StatusCode != http.StatusOK {
		t.Fatalf("admin GET /api/v1/admin/users status = %d, want 200", listRes.StatusCode)
	}
	listed := decodeBody[struct {
		Users []struct {
			ID    string `json:"id"`
			Email string `json:"email"`
			Role  string `json:"role"`
		} `json:"users"`
	}](t, listRes).Users
	if len(listed) != 2 {
		t.Fatalf("listed users = %d, want 2", len(listed))
	}

	var adminID, memberID string
	for _, u := range listed {
		if u.Role == "admin" {
			adminID = u.ID
		} else {
			memberID = u.ID
		}
	}

	// Admin cannot delete themselves -> 403.
	selfDelRes := app.doJSON(t, admin, http.MethodDelete, "/api/v1/admin/users/"+adminID, nil, app.publicURL)
	if selfDelRes.StatusCode != http.StatusForbidden {
		t.Fatalf("admin self-delete status = %d, want 403", selfDelRes.StatusCode)
	}
	_ = selfDelRes.Body.Close()

	// Admin issues password reset token for member.
	resetIssueRes := app.doJSON(t, admin, http.MethodPost, "/api/v1/admin/users/"+memberID+"/reset-password", nil, app.publicURL)
	if resetIssueRes.StatusCode != http.StatusCreated {
		t.Fatalf("issue password reset status = %d, want 201", resetIssueRes.StatusCode)
	}
	resetTok := decodeBody[struct {
		Token string `json:"token"`
	}](t, resetIssueRes).Token

	// Member redeems reset token on a fresh browser client -> sets new password & logs in.
	freshClient := newBrowserClient(t)
	redeemRes := app.doJSON(t, freshClient, http.MethodPost, "/api/v1/auth/reset-password", map[string]any{
		"token":    resetTok,
		"password": "brand-new-strong-password-123",
	}, app.publicURL)
	if redeemRes.StatusCode != http.StatusOK {
		t.Fatalf("redeem password reset status = %d, want 200", redeemRes.StatusCode)
	}
	_ = redeemRes.Body.Close()

	// Reusing the same reset token fails -> 403.
	reuseRes := app.doJSON(t, freshClient, http.MethodPost, "/api/v1/auth/reset-password", map[string]any{
		"token":    resetTok,
		"password": "another-strong-password-456",
	}, app.publicURL)
	if reuseRes.StatusCode != http.StatusForbidden {
		t.Fatalf("reusing password reset token status = %d, want 403", reuseRes.StatusCode)
	}
	_ = reuseRes.Body.Close()

	// Old member session was revoked -> 401.
	oldMeRes := app.doJSON(t, member, http.MethodGet, "/api/v1/auth/me", nil, "")
	if oldMeRes.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old member session after reset status = %d, want 401", oldMeRes.StatusCode)
	}
	_ = oldMeRes.Body.Close()

	// Admin deletes member -> 204, and user list now has 1 user.
	delRes := app.doJSON(t, admin, http.MethodDelete, "/api/v1/admin/users/"+memberID, nil, app.publicURL)
	if delRes.StatusCode != http.StatusNoContent {
		t.Fatalf("admin delete member status = %d, want 204", delRes.StatusCode)
	}
	_ = delRes.Body.Close()

	listAfterRes := app.doJSON(t, admin, http.MethodGet, "/api/v1/admin/users", nil, "")
	listedAfter := decodeBody[struct {
		Users []struct{ ID string `json:"id"` } `json:"users"`
	}](t, listAfterRes).Users
	if len(listedAfter) != 1 {
		t.Fatalf("listed users after delete = %d, want 1", len(listedAfter))
	}
}

func TestPersonalAccessTokenLifecycleAndBearerAuth(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{publicURL: "http://localhost:8080"})
	admin, _ := setupTwoUsers(t, app)

	// Create PAT while logged in with session cookie.
	createRes := app.doJSON(t, admin, http.MethodPost, "/api/v1/auth/tokens", map[string]any{
		"name": "MacBook CLI",
	}, app.publicURL)
	if createRes.StatusCode != http.StatusCreated {
		t.Fatalf("create PAT status = %d, want 201", createRes.StatusCode)
	}
	created := decodeBody[struct {
		Token struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"token"`
		RawToken string `json:"raw_token"`
	}](t, createRes)
	if created.Token.Name != "MacBook CLI" || !strings.HasPrefix(created.RawToken, "ftn_") {
		t.Fatalf("unexpected created PAT: %+v", created)
	}

	// Non-browser client uses Bearer PAT with NO Origin header and NO cookies to create & list a task.
	bearerClient := &http.Client{}
	reqBody := strings.NewReader(`{"title":"Created via CLI PAT","priority":2,"labels":["cli"]}`)
	postReq, err := http.NewRequest(http.MethodPost, app.server.URL+"/api/v1/tasks", reqBody)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	postReq.Header.Set("Content-Type", "application/json")
	postReq.Header.Set("Authorization", "Bearer "+created.RawToken)
	postRes, err := bearerClient.Do(postReq)
	if err != nil {
		t.Fatalf("bearer POST /api/v1/tasks: %v", err)
	}
	if postRes.StatusCode != http.StatusCreated {
		t.Fatalf("bearer POST /api/v1/tasks status = %d, want 201", postRes.StatusCode)
	}
	_ = postRes.Body.Close()

	// List tokens -> sees the active token with last_used_at populated.
	listRes := app.doJSON(t, admin, http.MethodGet, "/api/v1/auth/tokens", nil, "")
	listed := decodeBody[struct {
		Tokens []struct {
			ID         string  `json:"id"`
			Name       string  `json:"name"`
			LastUsedAt *string `json:"last_used_at"`
		} `json:"tokens"`
	}](t, listRes).Tokens
	if len(listed) != 1 || listed[0].LastUsedAt == nil {
		t.Fatalf("expected 1 active token with last_used_at, got %+v", listed)
	}

	// Revoke token -> subsequent Bearer call fails with 401.
	revRes := app.doJSON(t, admin, http.MethodDelete, "/api/v1/auth/tokens/"+created.Token.ID, nil, app.publicURL)
	if revRes.StatusCode != http.StatusNoContent {
		t.Fatalf("revoke PAT status = %d, want 204", revRes.StatusCode)
	}
	_ = revRes.Body.Close()

	meReq, _ := http.NewRequest(http.MethodGet, app.server.URL+"/api/v1/auth/me", nil)
	meReq.Header.Set("Authorization", "Bearer "+created.RawToken)
	meRes, err := bearerClient.Do(meReq)
	if err != nil {
		t.Fatalf("bearer GET /api/v1/auth/me after revoke: %v", err)
	}
	if meRes.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoked PAT status = %d, want 401", meRes.StatusCode)
	}
	_ = meRes.Body.Close()
}

func TestAutoReminderCreatedWhenTaskHasDueTime(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{publicURL: "http://localhost:8080"})
	admin, _ := setupTwoUsers(t, app)

	// 1. Creating a task with future due_date + due_time automatically creates a reminder.
	createRes := app.doJSON(t, admin, http.MethodPost, "/api/v1/tasks", map[string]any{
		"title":    "Ligar para o dentista",
		"due_date": "2027-06-15",
		"due_time": "14:30",
	}, app.publicURL)
	if createRes.StatusCode != http.StatusCreated {
		t.Fatalf("create task status = %d, want 201", createRes.StatusCode)
	}
	created := decodeBody[struct {
		Task taskJSON `json:"task"`
	}](t, createRes).Task

	remRes := app.doJSON(t, admin, http.MethodGet, "/api/v1/tasks/"+created.ID+"/reminders", nil, "")
	if remRes.StatusCode != http.StatusOK {
		t.Fatalf("list reminders status = %d, want 200", remRes.StatusCode)
	}
	rems := decodeBody[struct {
		Reminders []struct {
			ID       string `json:"id"`
			RemindAt string `json:"remind_at"`
		} `json:"reminders"`
	}](t, remRes).Reminders
	if len(rems) != 1 || rems[0].RemindAt != "2027-06-15T14:30:00Z" {
		t.Fatalf("expected 1 auto reminder at 2027-06-15T14:30:00Z, got %+v", rems)
	}

	// 2. Updating the same due_date + due_time does NOT duplicate the reminder.
	patchSame := app.doJSON(t, admin, http.MethodPatch, "/api/v1/tasks/"+created.ID, map[string]any{
		"due_date": "2027-06-15",
		"due_time": "14:30",
	}, app.publicURL)
	_ = patchSame.Body.Close()

	remRes2 := app.doJSON(t, admin, http.MethodGet, "/api/v1/tasks/"+created.ID+"/reminders", nil, "")
	rems2 := decodeBody[struct {
		Reminders []struct{ ID string `json:"id"` } `json:"reminders"`
	}](t, remRes2).Reminders
	if len(rems2) != 1 {
		t.Fatalf("expected no duplicate auto reminder, got %d", len(rems2))
	}

	// 3. Creating a task WITHOUT due_time creates 0 reminders.
	noTimeRes := app.doJSON(t, admin, http.MethodPost, "/api/v1/tasks", map[string]any{
		"title":    "Sem horario",
		"due_date": "2027-06-15",
	}, app.publicURL)
	noTimeTask := decodeBody[struct {
		Task taskJSON `json:"task"`
	}](t, noTimeRes).Task
	noTimeRemsRes := app.doJSON(t, admin, http.MethodGet, "/api/v1/tasks/"+noTimeTask.ID+"/reminders", nil, "")
	noTimeRems := decodeBody[struct {
		Reminders []struct{ ID string `json:"id"` } `json:"reminders"`
	}](t, noTimeRemsRes).Reminders
	if len(noTimeRems) != 0 {
		t.Fatalf("expected 0 auto reminders for task without due_time, got %d", len(noTimeRems))
	}

	// 4. Rescheduling replaces the old auto reminder while preserving manual reminders.
	manRes := app.doJSON(t, admin, http.MethodPost, "/api/v1/tasks/"+created.ID+"/reminders", map[string]any{
		"remind_at": "2027-06-15T14:00:00Z",
	}, app.publicURL)
	if manRes.StatusCode != http.StatusCreated {
		t.Fatalf("create manual reminder status = %d, want 201", manRes.StatusCode)
	}
	_ = manRes.Body.Close()

	reschedRes := app.doJSON(t, admin, http.MethodPatch, "/api/v1/tasks/"+created.ID, map[string]any{
		"due_date": "2027-06-15",
		"due_time": "16:00",
	}, app.publicURL)
	if reschedRes.StatusCode != http.StatusOK {
		t.Fatalf("reschedule task status = %d, want 200", reschedRes.StatusCode)
	}
	_ = reschedRes.Body.Close()

	remRes3 := app.doJSON(t, admin, http.MethodGet, "/api/v1/tasks/"+created.ID+"/reminders", nil, "")
	rems3 := decodeBody[struct {
		Reminders []struct {
			RemindAt string `json:"remind_at"`
		} `json:"reminders"`
	}](t, remRes3).Reminders
	if len(rems3) != 2 || rems3[0].RemindAt != "2027-06-15T14:00:00Z" || rems3[1].RemindAt != "2027-06-15T16:00:00Z" {
		t.Fatalf("expected manual (14:00) + new auto (16:00) only, got %+v", rems3)
	}

	// 5. Daily digest preferences GET & PATCH.
	prefGet := app.doJSON(t, admin, http.MethodGet, "/api/v1/push/preferences", nil, "")
	prefs0 := decodeBody[struct {
		DailyDigestEnabled bool   `json:"daily_digest_enabled"`
		DailyDigestTime    string `json:"daily_digest_time"`
	}](t, prefGet)
	if prefs0.DailyDigestEnabled || prefs0.DailyDigestTime != "08:00" {
		t.Fatalf("default push preferences = %+v, want disabled at 08:00", prefs0)
	}

	prefPatch := app.doJSON(t, admin, http.MethodPatch, "/api/v1/push/preferences", map[string]any{
		"daily_digest_enabled": true,
		"daily_digest_time":    "07:30",
	}, app.publicURL)
	if prefPatch.StatusCode != http.StatusOK {
		t.Fatalf("patch push preferences status = %d, want 200", prefPatch.StatusCode)
	}
	prefs1 := decodeBody[struct {
		DailyDigestEnabled bool   `json:"daily_digest_enabled"`
		DailyDigestTime    string `json:"daily_digest_time"`
	}](t, prefPatch)
	if !prefs1.DailyDigestEnabled || prefs1.DailyDigestTime != "07:30" {
		t.Fatalf("updated push preferences = %+v, want enabled at 07:30", prefs1)
	}
}

func TestTaskDescriptionAndDeadlineCRUDAndSync(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{publicURL: "http://localhost:8080"})
	admin, _ := setupTwoUsers(t, app)

	createRes := app.doJSON(t, admin, http.MethodPost, "/api/v1/tasks", map[string]any{
		"title":         "Entregar IRPF",
		"description":   "Separar informes de rendimento e recibos médicos",
		"due_date":      "2027-04-10",
		"deadline_date": "2027-04-30",
	}, app.publicURL)
	if createRes.StatusCode != http.StatusCreated {
		t.Fatalf("create task status = %d, want 201", createRes.StatusCode)
	}
	created := decodeBody[struct {
		Task struct {
			ID           string  `json:"id"`
			Description  string  `json:"description"`
			DeadlineDate *string `json:"deadline_date"`
		} `json:"task"`
	}](t, createRes).Task
	if created.Description != "Separar informes de rendimento e recibos médicos" || created.DeadlineDate == nil || *created.DeadlineDate != "2027-04-30" {
		t.Fatalf("unexpected created task description/deadline: %+v", created)
	}

	patchRes := app.doJSON(t, admin, http.MethodPatch, "/api/v1/tasks/"+created.ID, map[string]any{
		"description":    "Atualizado com recibo novo",
		"clear_deadline": true,
	}, app.publicURL)
	if patchRes.StatusCode != http.StatusOK {
		t.Fatalf("patch task status = %d, want 200", patchRes.StatusCode)
	}
	patched := decodeBody[struct {
		Task struct {
			Description  string  `json:"description"`
			DeadlineDate *string `json:"deadline_date"`
		} `json:"task"`
	}](t, patchRes).Task
	if patched.Description != "Atualizado com recibo novo" || patched.DeadlineDate != nil {
		t.Fatalf("unexpected patched task: %+v", patched)
	}
}

func TestAccountExportImportAndAdminSQLiteBackups(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{publicURL: "http://localhost:8080"})
	admin, _ := setupTwoUsers(t, app)

	// Create a project + task with description & deadline.
	projRes := app.doJSON(t, admin, http.MethodPost, "/api/v1/projects", map[string]any{
		"name":       "Viagem",
		"visibility": "personal",
	}, app.publicURL)
	proj := decodeBody[struct {
		Project projectJSON `json:"project"`
	}](t, projRes).Project

	taskRes := app.doJSON(t, admin, http.MethodPost, "/api/v1/tasks", map[string]any{
		"project_id":    proj.ID,
		"title":         "Renovar passaporte",
		"description":   "Levar comprovante de residência",
		"priority":      1,
		"labels":        []string{"docs"},
		"deadline_date": "2027-08-01",
	}, app.publicURL)
	_ = taskRes.Body.Close()

	// Export account JSON.
	expRes := app.doJSON(t, admin, http.MethodGet, "/api/v1/account/export", nil, "")
	if expRes.StatusCode != http.StatusOK {
		t.Fatalf("export status = %d, want 200", expRes.StatusCode)
	}
	var exported map[string]any
	if err := json.NewDecoder(expRes.Body).Decode(&exported); err != nil {
		t.Fatalf("decode export: %v", err)
	}
	_ = expRes.Body.Close()

	// Clear account, then restore from exported JSON.
	clearRes := app.doJSON(t, admin, http.MethodPost, "/api/v1/account/clear-data", nil, app.publicURL)
	if clearRes.StatusCode != http.StatusOK {
		t.Fatalf("clear-data status = %d, want 200", clearRes.StatusCode)
	}
	_ = clearRes.Body.Close()

	impRes := app.doJSON(t, admin, http.MethodPost, "/api/v1/account/import", exported, app.publicURL)
	if impRes.StatusCode != http.StatusOK {
		t.Fatalf("import status = %d, want 200", impRes.StatusCode)
	}
	impSummary := decodeBody[struct {
		ImportedProjects int `json:"imported_projects"`
		ImportedTasks    int `json:"imported_tasks"`
	}](t, impRes)
	if impSummary.ImportedProjects != 1 || impSummary.ImportedTasks != 1 {
		t.Fatalf("unexpected restore summary: %+v", impSummary)
	}

	// Admin creates an online SQLite snapshot via VACUUM INTO and lists it.
	bkCreate := app.doJSON(t, admin, http.MethodPost, "/api/v1/admin/backups", nil, app.publicURL)
	if bkCreate.StatusCode != http.StatusCreated {
		t.Fatalf("create sqlite backup status = %d, want 201", bkCreate.StatusCode)
	}
	_ = bkCreate.Body.Close()

	bkList := app.doJSON(t, admin, http.MethodGet, "/api/v1/admin/backups", nil, "")
	if bkList.StatusCode != http.StatusOK {
		t.Fatalf("list sqlite backups status = %d, want 200", bkList.StatusCode)
	}
	listed := decodeBody[struct {
		Backups []struct {
			Filename  string `json:"filename"`
			SizeBytes int64  `json:"size_bytes"`
		} `json:"backups"`
	}](t, bkList).Backups
	if len(listed) != 1 || listed[0].SizeBytes <= 0 {
		t.Fatalf("expected 1 non-empty sqlite backup, got %+v", listed)
	}
}

func TestAccountImportSkipsExistingItems(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{publicURL: "http://localhost:8080"})
	user, _ := setupTwoUsers(t, app)

	post := func(path string, body any) map[string]any {
		t.Helper()
		res := app.doJSON(t, user, http.MethodPost, path, body, app.publicURL)
		if res.StatusCode >= 300 {
			t.Fatalf("POST %s status = %d", path, res.StatusCode)
		}
		return decodeBody[map[string]any](t, res)
	}
	export := func() map[string]any {
		t.Helper()
		return decodeBody[map[string]any](t, app.doJSON(t, user, http.MethodGet, "/api/v1/account/export", nil, ""))
	}
	wantCounts := func(got map[string]any, want map[string]float64) {
		t.Helper()
		for key, value := range want {
			if got[key] != value {
				t.Fatalf("%s = %v, want %v (summary %v)", key, got[key], value, got)
			}
		}
	}

	projectID := post("/api/v1/projects", map[string]any{"name": "Casa", "visibility": "personal"})["project"].(map[string]any)["id"].(string)
	sectionID := post("/api/v1/projects/"+projectID+"/sections", map[string]any{"name": "Feira"})["section"].(map[string]any)["id"].(string)
	newTask := func(title string, extra map[string]any) string {
		body := map[string]any{"project_id": projectID, "title": title}
		for key, value := range extra {
			body[key] = value
		}
		return post("/api/v1/tasks", body)["task"].(map[string]any)["id"].(string)
	}
	// Two identical tasks are legitimate and must both survive.
	newTask("Leite", map[string]any{"section_id": sectionID, "labels": []string{"mercado"}})
	newTask("Leite", map[string]any{"section_id": sectionID, "labels": []string{"mercado"}})
	newTask("Lixo", map[string]any{"due_date": "2027-01-04", "recurrence": map[string]any{"mode": "fixed", "unit": "week", "interval": 1, "weekdays": []int{1}}})
	deletedID := newTask("Conta de luz", nil)
	backup := export()

	wantCounts(post("/api/v1/account/import", backup), map[string]float64{
		"imported_projects": 0, "imported_sections": 0, "imported_tasks": 0,
		"skipped_projects": 1, "skipped_sections": 1, "skipped_tasks": 4,
	})

	// Only what is missing comes back.
	if res := app.doJSON(t, user, http.MethodDelete, "/api/v1/tasks/"+deletedID, nil, app.publicURL); res.StatusCode >= 300 {
		t.Fatalf("delete task status = %d", res.StatusCode)
	}
	wantCounts(post("/api/v1/account/import", backup), map[string]float64{"imported_projects": 0, "imported_tasks": 1, "skipped_tasks": 3})

	// Restored items have new IDs, and a second restore still recognizes them.
	post("/api/v1/account/clear-data", nil)
	wantCounts(post("/api/v1/account/import", backup), map[string]float64{"imported_projects": 1, "imported_sections": 1, "imported_tasks": 4})
	wantCounts(post("/api/v1/account/import", backup), map[string]float64{"imported_projects": 0, "imported_sections": 0, "imported_tasks": 0, "skipped_tasks": 4})
	if tasks := export()["tasks"].([]any); len(tasks) != 4 {
		t.Fatalf("tasks after repeated restores = %d, want 4", len(tasks))
	}
}

func TestPasskeyBeginRegistrationAndDiscoverableLoginOptions(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{publicURL: "http://localhost:8080"})
	admin, _ := setupTwoUsers(t, app)

	// List passkeys starts empty.
	listRes := app.doJSON(t, admin, http.MethodGet, "/api/v1/auth/passkeys", nil, "")
	if listRes.StatusCode != http.StatusOK {
		t.Fatalf("list passkeys status = %d, want 200", listRes.StatusCode)
	}
	_ = listRes.Body.Close()

	// Begin registration returns challenge_id + portable ResidentKey=required options with NO platform lock-in.
	beginReg := app.doJSON(t, admin, http.MethodPost, "/api/v1/auth/passkeys/register/begin", nil, app.publicURL)
	if beginReg.StatusCode != http.StatusOK {
		t.Fatalf("begin passkey register status = %d, want 200", beginReg.StatusCode)
	}
	regBody := decodeBody[struct {
		ChallengeID string `json:"challenge_id"`
		Options     struct {
			PublicKey struct {
				AuthenticatorSelection struct {
					AuthenticatorAttachment string `json:"authenticatorAttachment"`
					ResidentKey             string `json:"residentKey"`
				} `json:"authenticatorSelection"`
			} `json:"publicKey"`
		} `json:"options"`
	}](t, beginReg)
	if regBody.ChallengeID == "" {
		t.Fatal("expected non-empty challenge_id")
	}
	if regBody.Options.PublicKey.AuthenticatorSelection.AuthenticatorAttachment != "" {
		t.Fatalf("authenticatorAttachment = %q, want empty (portable/no vendor lock-in)", regBody.Options.PublicKey.AuthenticatorSelection.AuthenticatorAttachment)
	}
	if regBody.Options.PublicKey.AuthenticatorSelection.ResidentKey != "required" {
		t.Fatalf("residentKey = %q, want required", regBody.Options.PublicKey.AuthenticatorSelection.ResidentKey)
	}

	// Begin discoverable login works unauthenticated.
	anon := newBrowserClient(t)
	beginLogin := app.doJSON(t, anon, http.MethodPost, "/api/v1/auth/passkeys/login/begin", nil, app.publicURL)
	if beginLogin.StatusCode != http.StatusOK {
		t.Fatalf("begin passkey login status = %d, want 200", beginLogin.StatusCode)
	}
	_ = beginLogin.Body.Close()
}

func TestRemoteHTTPMCPEndpoint(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{publicURL: "http://localhost:8080"})
	admin, _ := setupTwoUsers(t, app)

	tokRes := app.doJSON(t, admin, http.MethodPost, "/api/v1/auth/tokens", map[string]any{"name": "Remote MCP"}, app.publicURL)
	rawToken := decodeBody[struct {
		RawToken string `json:"raw_token"`
	}](t, tokRes).RawToken

	bearerClient := &http.Client{}
	callMCP := func(body string) *http.Response {
		req, err := http.NewRequest(http.MethodPost, app.server.URL+"/api/v1/mcp", strings.NewReader(body))
		if err != nil {
			t.Fatalf("new mcp req: %v", err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+rawToken)
		resp, err := bearerClient.Do(req)
		if err != nil {
			t.Fatalf("do mcp req: %v", err)
		}
		return resp
	}

	// 1. initialize
	initRes := callMCP(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`)
	if initRes.StatusCode != http.StatusOK {
		t.Fatalf("mcp initialize status = %d, want 200", initRes.StatusCode)
	}
	_ = initRes.Body.Close()

	// 2. notification returns 202 Accepted
	notifRes := callMCP(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	if notifRes.StatusCode != http.StatusAccepted {
		t.Fatalf("mcp notification status = %d, want 202", notifRes.StatusCode)
	}
	_ = notifRes.Body.Close()

	// 3. tools/list exposes recurrence on create_task and recurrence + clear_recurrence on update_task
	listRes := callMCP(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	if listRes.StatusCode != http.StatusOK {
		t.Fatalf("mcp tools/list status = %d, want 200", listRes.StatusCode)
	}
	var listBody struct {
		Result struct {
			Tools []struct {
				Name        string         `json:"name"`
				InputSchema map[string]any `json:"inputSchema"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.NewDecoder(listRes.Body).Decode(&listBody); err != nil {
		t.Fatalf("decode mcp tools/list: %v", err)
	}
	_ = listRes.Body.Close()

	schemas := make(map[string]map[string]any, len(listBody.Result.Tools))
	for _, tool := range listBody.Result.Tools {
		schemas[tool.Name] = tool.InputSchema
	}
	createProps := schemas["create_task"]["properties"].(map[string]any)
	recSchema, ok := createProps["recurrence"].(map[string]any)
	if !ok {
		t.Fatalf("create_task inputSchema missing recurrence: %+v", createProps)
	}
	recProps := recSchema["properties"].(map[string]any)
	for _, field := range []string{"mode", "unit", "interval", "day_of_month", "weekdays"} {
		if _, exists := recProps[field]; !exists {
			t.Fatalf("recurrence schema missing %q field: %+v", field, recProps)
		}
	}
	updateProps := schemas["update_task"]["properties"].(map[string]any)
	if _, ok := updateProps["recurrence"]; !ok {
		t.Fatalf("update_task inputSchema missing recurrence")
	}
	if _, ok := updateProps["clear_recurrence"]; !ok {
		t.Fatalf("update_task inputSchema missing clear_recurrence")
	}

	// 4. tools/call create_task (with 6-month recurrence) -> fresh read via search_tasks
	createRes := callMCP(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"create_task","arguments":{"title":"Remote MCP task","priority":1,"labels":["remote"],"due_date":"2026-06-15","recurrence":{"mode":"fixed","unit":"month","interval":6,"day_of_month":15}}}}`)
	if createRes.StatusCode != http.StatusOK {
		t.Fatalf("mcp create_task status = %d, want 200", createRes.StatusCode)
	}
	var createBody struct {
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.NewDecoder(createRes.Body).Decode(&createBody); err != nil {
		t.Fatalf("decode mcp create_task: %v", err)
	}
	_ = createRes.Body.Close()
	if createBody.Result.IsError || len(createBody.Result.Content) == 0 {
		t.Fatalf("mcp create_task returned error: %+v", createBody.Result)
	}
	var createdTask struct {
		ID         string `json:"id"`
		Recurrence *struct {
			Mode       string `json:"mode"`
			Unit       string `json:"unit"`
			Interval   int    `json:"interval"`
			DayOfMonth *int   `json:"day_of_month"`
		} `json:"recurrence"`
	}
	if err := json.Unmarshal([]byte(createBody.Result.Content[0].Text), &createdTask); err != nil {
		t.Fatalf("unmarshal created task: %v", err)
	}
	if createdTask.Recurrence == nil || createdTask.Recurrence.Mode != "fixed" || createdTask.Recurrence.Unit != "month" || createdTask.Recurrence.Interval != 6 || createdTask.Recurrence.DayOfMonth == nil || *createdTask.Recurrence.DayOfMonth != 15 {
		t.Fatalf("unexpected recurrence on created task: %+v", createdTask.Recurrence)
	}

	searchRes := callMCP(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"search_tasks","arguments":{"query":"Remote MCP"}}}`)
	var searchBody map[string]any
	if err := json.NewDecoder(searchRes.Body).Decode(&searchBody); err != nil {
		t.Fatalf("decode mcp search_tasks: %v", err)
	}
	_ = searchRes.Body.Close()
	encoded, _ := json.Marshal(searchBody)
	if !strings.Contains(string(encoded), "Remote MCP task") || !strings.Contains(string(encoded), `\"interval\": 6`) {
		t.Fatalf("expected Remote MCP task with recurrence in search_tasks response, got %s", string(encoded))
	}

	// 5. tools/call update_task updates recurrence and clear_recurrence removes it (verified on fresh GET)
	updRes := callMCP(`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"update_task","arguments":{"task_id":"` + createdTask.ID + `","recurrence":{"mode":"after_completion","unit":"week","interval":2,"weekdays":[1,3,5]}}}}`)
	if updRes.StatusCode != http.StatusOK {
		t.Fatalf("mcp update_task status = %d, want 200", updRes.StatusCode)
	}
	_ = updRes.Body.Close()

	getRes := app.doJSON(t, admin, http.MethodGet, "/api/v1/tasks/"+createdTask.ID, nil, "")
	fetched := decodeBody[struct {
		Task struct {
			Recurrence *struct {
				Mode     string `json:"mode"`
				Unit     string `json:"unit"`
				Interval int    `json:"interval"`
				Weekdays []int  `json:"weekdays"`
			} `json:"recurrence"`
		} `json:"task"`
	}](t, getRes).Task
	if fetched.Recurrence == nil || fetched.Recurrence.Mode != "after_completion" || fetched.Recurrence.Unit != "week" || fetched.Recurrence.Interval != 2 || len(fetched.Recurrence.Weekdays) != 3 {
		t.Fatalf("persisted updated recurrence mismatch: %+v", fetched.Recurrence)
	}

	clearRes := callMCP(`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"update_task","arguments":{"task_id":"` + createdTask.ID + `","clear_recurrence":true}}}`)
	if clearRes.StatusCode != http.StatusOK {
		t.Fatalf("mcp clear_recurrence status = %d, want 200", clearRes.StatusCode)
	}
	_ = clearRes.Body.Close()

	getClearedRes := app.doJSON(t, admin, http.MethodGet, "/api/v1/tasks/"+createdTask.ID, nil, "")
	cleared := decodeBody[struct {
		Task struct {
			Recurrence any `json:"recurrence"`
		} `json:"task"`
	}](t, getClearedRes).Task
	if cleared.Recurrence != nil {
		t.Fatalf("expected recurrence to be cleared, got %+v", cleared.Recurrence)
	}

	// 6. Projects, sections, section_id/clear_section, get_task, and reminders via MCP
	callMCPJSON := func(id int, tool string, args map[string]any) (string, bool) {
		payload, err := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      id,
			"method":  "tools/call",
			"params":  map[string]any{"name": tool, "arguments": args},
		})
		if err != nil {
			t.Fatalf("marshal mcp call %s: %v", tool, err)
		}
		res := callMCP(string(payload))
		defer func() { _ = res.Body.Close() }()
		if res.StatusCode != http.StatusOK {
			t.Fatalf("mcp %s status = %d, want 200", tool, res.StatusCode)
		}
		var body struct {
			Result struct {
				IsError bool `json:"isError"`
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"result"`
		}
		if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
			t.Fatalf("decode mcp %s: %v", tool, err)
		}
		text := ""
		if len(body.Result.Content) > 0 {
			text = body.Result.Content[0].Text
		}
		return text, body.Result.IsError
	}

	projText, isErr := callMCPJSON(7, "create_project", map[string]any{"name": "MCP Project", "color": "#b362ff"})
	if isErr {
		t.Fatalf("create_project failed: %s", projText)
	}
	var mcpProj struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal([]byte(projText), &mcpProj); err != nil || mcpProj.ID == "" {
		t.Fatalf("unmarshal create_project: %v (%s)", err, projText)
	}

	if txt, isErr := callMCPJSON(8, "update_project", map[string]any{"project_id": mcpProj.ID, "name": "MCP Project Renamed"}); isErr || !strings.Contains(txt, "MCP Project Renamed") {
		t.Fatalf("update_project failed: isErr=%v body=%s", isErr, txt)
	}

	secText, isErr := callMCPJSON(9, "create_section", map[string]any{"project_id": mcpProj.ID, "name": "Phase 1"})
	if isErr {
		t.Fatalf("create_section failed: %s", secText)
	}
	var mcpSec struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(secText), &mcpSec); err != nil || mcpSec.ID == "" {
		t.Fatalf("unmarshal create_section: %v (%s)", err, secText)
	}

	if txt, isErr := callMCPJSON(10, "list_sections", map[string]any{"project_id": mcpProj.ID}); isErr || !strings.Contains(txt, mcpSec.ID) {
		t.Fatalf("list_sections failed: isErr=%v body=%s", isErr, txt)
	}
	if txt, isErr := callMCPJSON(11, "update_section", map[string]any{"section_id": mcpSec.ID, "name": "Phase 1 Updated"}); isErr || !strings.Contains(txt, "Phase 1 Updated") {
		t.Fatalf("update_section failed: isErr=%v body=%s", isErr, txt)
	}

	secTaskText, isErr := callMCPJSON(12, "create_task", map[string]any{
		"title":      "Sectioned task",
		"project_id": mcpProj.ID,
		"section_id": mcpSec.ID,
	})
	if isErr {
		t.Fatalf("create_task with section_id failed: %s", secTaskText)
	}
	var secTask struct {
		ID        string  `json:"id"`
		SectionID *string `json:"section_id"`
	}
	if err := json.Unmarshal([]byte(secTaskText), &secTask); err != nil || secTask.SectionID == nil || *secTask.SectionID != mcpSec.ID {
		t.Fatalf("expected section_id=%s, got %+v (%s)", mcpSec.ID, secTask, secTaskText)
	}

	if txt, isErr := callMCPJSON(13, "get_task", map[string]any{"task_id": secTask.ID}); isErr || !strings.Contains(txt, "Sectioned task") {
		t.Fatalf("get_task failed: isErr=%v body=%s", isErr, txt)
	}

	if txt, isErr := callMCPJSON(14, "update_task", map[string]any{"task_id": secTask.ID, "clear_section": true}); isErr || strings.Contains(txt, mcpSec.ID) {
		t.Fatalf("update_task clear_section failed: isErr=%v body=%s", isErr, txt)
	}

	remText, isErr := callMCPJSON(15, "create_task_reminder", map[string]any{
		"task_id":   secTask.ID,
		"remind_at": "2027-06-15T12:00:00Z",
	})
	if isErr {
		t.Fatalf("create_task_reminder failed: %s", remText)
	}
	var mcpRem struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(remText), &mcpRem); err != nil || mcpRem.ID == "" {
		t.Fatalf("unmarshal create_task_reminder: %v (%s)", err, remText)
	}
	if txt, isErr := callMCPJSON(16, "list_task_reminders", map[string]any{"task_id": secTask.ID}); isErr || !strings.Contains(txt, mcpRem.ID) {
		t.Fatalf("list_task_reminders failed: isErr=%v body=%s", isErr, txt)
	}
	if txt, isErr := callMCPJSON(17, "delete_reminder", map[string]any{"reminder_id": mcpRem.ID}); isErr {
		t.Fatalf("delete_reminder failed: %s", txt)
	}
	if txt, isErr := callMCPJSON(18, "delete_section", map[string]any{"section_id": mcpSec.ID}); isErr {
		t.Fatalf("delete_section failed: %s", txt)
	}
	if txt, isErr := callMCPJSON(19, "delete_project", map[string]any{"project_id": mcpProj.ID}); isErr {
		t.Fatalf("delete_project failed: %s", txt)
	}

	// 7. Invalid recurrence returns MCP tool isError=true
	if _, isErr := callMCPJSON(20, "create_task", map[string]any{
		"title":      "Bad recurrence",
		"recurrence": map[string]any{"mode": "fixed", "unit": "week", "interval": 1, "day_of_month": 10},
	}); !isErr {
		t.Fatalf("expected isError=true for invalid recurrence rule")
	}
}

func TestRemoteHTTPMCPStateless(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{publicURL: "http://localhost:8080"})
	admin, _ := setupTwoUsers(t, app)
	tokRes := app.doJSON(t, admin, http.MethodPost, "/api/v1/auth/tokens", map[string]any{"name": "Remote MCP"}, app.publicURL)
	rawToken := decodeBody[struct {
		RawToken string `json:"raw_token"`
	}](t, tokRes).RawToken

	type reply struct {
		Result struct {
			SupportedVersions []string `json:"supportedVersions"`
			ResultType        string   `json:"resultType"`
			TTLMs             *int     `json:"ttlMs"`
			CacheScope        string   `json:"cacheScope"`
			IsError           bool     `json:"isError"`
			Tools             []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
		Error *struct {
			Code int `json:"code"`
			Data struct {
				Supported []string `json:"supported"`
			} `json:"data"`
		} `json:"error"`
	}
	call := func(headers map[string]string, body string) (int, reply) {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, app.server.URL+"/api/v1/mcp", strings.NewReader(body))
		if err != nil {
			t.Fatalf("new mcp req: %v", err)
		}
		req.Header.Set("Authorization", "Bearer "+rawToken)
		for name, value := range headers {
			req.Header.Set(name, value)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("do mcp req: %v", err)
		}
		defer func() { _ = res.Body.Close() }()
		var out reply
		if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
			t.Fatalf("decode mcp reply: %v", err)
		}
		return res.StatusCode, out
	}
	headers := func(version, method, name string) map[string]string {
		h := map[string]string{"MCP-Protocol-Version": version, "Mcp-Method": method}
		if name != "" {
			h["Mcp-Name"] = name
		}
		return h
	}
	body := func(version, method, params string) string {
		return `{"jsonrpc":"2.0","id":1,"method":"` + method + `","params":{` + params +
			`"_meta":{"io.modelcontextprotocol/protocolVersion":"` + version + `","io.modelcontextprotocol/clientCapabilities":{}}}}`
	}
	const v = "2026-07-28"

	status, discover := call(headers(v, "server/discover", ""), body(v, "server/discover", ""))
	if status != http.StatusOK || len(discover.Result.SupportedVersions) == 0 || discover.Result.SupportedVersions[0] != v || discover.Result.TTLMs == nil {
		t.Fatalf("server/discover: status=%d result=%+v", status, discover.Result)
	}

	status, list := call(headers(v, "tools/list", ""), body(v, "tools/list", ""))
	if status != http.StatusOK || list.Result.ResultType != "complete" || list.Result.TTLMs == nil || *list.Result.TTLMs != 7_200_000 || list.Result.CacheScope != "public" || len(list.Result.Tools) != len(mcp.Tools()) {
		t.Fatalf("tools/list: status=%d result=%+v", status, list.Result)
	}

	// Every listed tool is implemented: empty arguments may fail, but never as an unknown tool.
	for _, tool := range list.Result.Tools {
		if status, res := call(headers(v, "tools/call", tool.Name), body(v, "tools/call", `"name":"`+tool.Name+`",`)); status != http.StatusOK || res.Error != nil {
			t.Errorf("tools/call %s: status=%d error=%+v", tool.Name, status, res.Error)
		}
	}
	if status, res := call(headers(v, "tools/call", "=?base64?bGlzdF9wcm9qZWN0cw==?="), body(v, "tools/call", `"name":"list_projects",`)); status != http.StatusOK || res.Result.IsError {
		t.Errorf("base64 Mcp-Name: status=%d reply=%+v", status, res)
	}

	rejected := []struct {
		name       string
		headers    map[string]string
		body       string
		wantStatus int
		wantCode   int
	}{
		{"missing headers", nil, body(v, "tools/list", ""), 400, -32020},
		{"version mismatch", headers("2025-06-18", "tools/list", ""), body(v, "tools/list", ""), 400, -32020},
		{"method mismatch", headers(v, "tools/call", ""), body(v, "tools/list", ""), 400, -32020},
		{"tool name mismatch", headers(v, "tools/call", "list_projects"), body(v, "tools/call", `"name":"delete_task",`), 400, -32020},
		{"unsupported version", headers("2099-01-01", "tools/list", ""), body("2099-01-01", "tools/list", ""), 400, -32022},
		{"missing _meta", headers(v, "tools/list", ""), `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, 400, -32602},
		{"missing capabilities", headers(v, "tools/list", ""), `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`, 400, -32602},
		{"unknown tool", headers(v, "tools/call", "nope"), body(v, "tools/call", `"name":"nope",`), 400, -32602},
		{"unknown method", headers(v, "ping", ""), body(v, "ping", ""), 404, -32601},
	}
	for _, tc := range rejected {
		status, res := call(tc.headers, tc.body)
		if status != tc.wantStatus || res.Error == nil || res.Error.Code != tc.wantCode {
			t.Errorf("%s: status=%d error=%+v, want %d and %d", tc.name, status, res.Error, tc.wantStatus, tc.wantCode)
		}
	}

	// Handshake-era clients send only the version header after initialize.
	if status, res := call(map[string]string{"MCP-Protocol-Version": "2025-06-18"}, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`); status != http.StatusOK || len(res.Result.Tools) != len(mcp.Tools()) || res.Result.TTLMs != nil {
		t.Errorf("handshake-era tools/list: status=%d reply=%+v", status, res)
	}
}

func TestPublicInviteRequestAndAdminManagement(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{publicURL: "http://localhost:8080"})
	admin, member := setupTwoUsers(t, app)

	// Unauthenticated user submits an invite request from the login screen.
	anon := newBrowserClient(t)
	reqRes := app.doJSON(t, anon, http.MethodPost, "/api/v1/auth/invite-requests", map[string]any{
		"display_name": "New User",
		"email":        "newuser@example.com",
		"note":         "Downloaded from the App Store",
	}, app.publicURL)
	if reqRes.StatusCode != http.StatusCreated {
		t.Fatalf("POST /api/v1/auth/invite-requests status = %d, want 201", reqRes.StatusCode)
	}
	created := decodeBody[struct {
		Request struct {
			ID string `json:"id"`
		} `json:"request"`
	}](t, reqRes).Request

	// Non-admin cannot list invite requests -> 403.
	memberList := app.doJSON(t, member, http.MethodGet, "/api/v1/admin/invite-requests", nil, "")
	if memberList.StatusCode != http.StatusForbidden {
		t.Fatalf("member GET /api/v1/admin/invite-requests status = %d, want 403", memberList.StatusCode)
	}
	_ = memberList.Body.Close()

	// Admin lists and dismisses the request.
	adminList := app.doJSON(t, admin, http.MethodGet, "/api/v1/admin/invite-requests", nil, "")
	if adminList.StatusCode != http.StatusOK {
		t.Fatalf("admin GET /api/v1/admin/invite-requests status = %d, want 200", adminList.StatusCode)
	}
	listed := decodeBody[struct {
		Requests []struct {
			ID    string `json:"id"`
			Email string `json:"email"`
		} `json:"requests"`
	}](t, adminList).Requests
	if len(listed) != 1 || listed[0].Email != "newuser@example.com" {
		t.Fatalf("unexpected invite requests: %+v", listed)
	}

	delRes := app.doJSON(t, admin, http.MethodDelete, "/api/v1/admin/invite-requests/"+created.ID, nil, app.publicURL)
	if delRes.StatusCode != http.StatusNoContent {
		t.Fatalf("admin DELETE invite request status = %d, want 204", delRes.StatusCode)
	}
	_ = delRes.Body.Close()
}
