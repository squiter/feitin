package test_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/squiter/feitin/backend/internal/controllers"
)

type codedTaskJSON struct {
	ID        string  `json:"id"`
	Code      string  `json:"code"`
	ProjectID string  `json:"project_id"`
	Title     string  `json:"title"`
	DeletedAt *string `json:"deleted_at"`
}

type commentJSON struct {
	ID           string  `json:"id"`
	TaskID       string  `json:"task_id"`
	AuthorUserID *string `json:"author_user_id"`
	AuthorName   string  `json:"author_name"`
	Body         string  `json:"body"`
	CreatedAt    string  `json:"created_at"`
	UpdatedAt    string  `json:"updated_at"`
	DeletedAt    *string `json:"deleted_at"`
}

type commentPullJSON struct {
	Cursor   int64           `json:"cursor"`
	Tasks    []codedTaskJSON `json:"tasks"`
	Comments []commentJSON   `json:"comments"`
}

func call[T any](t *testing.T, app *testApp, client *http.Client, method, path string, body any, wantStatus int) T {
	t.Helper()
	res := app.doJSON(t, client, method, path, body, app.publicURL)
	if res.StatusCode != wantStatus {
		t.Fatalf("%s %s status = %d, want %d", method, path, res.StatusCode, wantStatus)
	}
	var out T
	if wantStatus == http.StatusNoContent {
		_ = res.Body.Close()
		return out
	}
	return decodeBody[T](t, res)
}

func createCodedProject(t *testing.T, app *testApp, client *http.Client, name string) string {
	t.Helper()
	return call[struct{ Project projectJSON }](t, app, client, http.MethodPost, "/api/v1/projects", map[string]any{"name": name}, http.StatusCreated).Project.ID
}

func createCodedTask(t *testing.T, app *testApp, client *http.Client, projectID, title string) codedTaskJSON {
	t.Helper()
	return call[struct{ Task codedTaskJSON }](t, app, client, http.MethodPost, "/api/v1/tasks", map[string]any{"title": title, "project_id": projectID}, http.StatusCreated).Task
}

func addComment(t *testing.T, app *testApp, client *http.Client, taskRef, body string) commentJSON {
	t.Helper()
	return call[struct{ Comment commentJSON }](t, app, client, http.MethodPost, "/api/v1/tasks/"+taskRef+"/comments", map[string]any{"body": body}, http.StatusCreated).Comment
}

func pullSince(t *testing.T, app *testApp, client *http.Client, since int64) commentPullJSON {
	t.Helper()
	return call[commentPullJSON](t, app, client, http.MethodGet, fmt.Sprintf("/api/v1/sync/pull?since=%d", since), nil, http.StatusOK)
}

func userEmail(t *testing.T, app *testApp, client *http.Client) string {
	t.Helper()
	return call[struct {
		User struct{ Email string }
	}](t, app, client, http.MethodGet, "/api/v1/auth/me", nil, http.StatusOK).User.Email
}

func TestTaskCodes_AreSequentialStableAndNeverReused(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{})
	user, _ := setupTwoUsers(t, app)

	dev := createCodedProject(t, app, user, "Feitin Dev")
	twin := createCodedProject(t, app, user, "Feitin Dev")
	first := createCodedTask(t, app, user, dev, "First")
	second := createCodedTask(t, app, user, dev, "Second")
	other := createCodedTask(t, app, user, twin, "Other")
	if first.Code != "FED-01" || second.Code != "FED-02" || other.Code != "FED2-01" {
		t.Fatalf("codes = %q, %q, %q; want FED-01, FED-02, FED2-01", first.Code, second.Code, other.Code)
	}

	// A deleted task does not free its number.
	call[struct{}](t, app, user, http.MethodDelete, "/api/v1/tasks/"+second.ID, nil, http.StatusNoContent)
	if third := createCodedTask(t, app, user, dev, "Third"); third.Code != "FED-03" {
		t.Fatalf("code after a delete = %q, want FED-03", third.Code)
	}

	// Moving and editing keep the code, and the code finds the task.
	moved := call[struct{ Task codedTaskJSON }](t, app, user, http.MethodPatch, "/api/v1/tasks/fed-1", map[string]any{"project_id": twin, "title": "Moved"}, http.StatusOK).Task
	if moved.ID != first.ID || moved.ProjectID != twin || moved.Code != "FED-01" {
		t.Fatalf("moved task = %+v, want the same task and code in the other project", moved)
	}
	if next := createCodedTask(t, app, user, twin, "Next"); next.Code != "FED2-02" {
		t.Fatalf("code in the target project = %q, want FED2-02", next.Code)
	}
	call[struct{}](t, app, user, http.MethodPost, "/api/v1/tasks/FED-01/reminders", map[string]any{"remind_at": "2026-06-16T10:00:00Z"}, http.StatusCreated)
	reminders := call[struct{ Reminders []struct{ ID string } }](t, app, user, http.MethodGet, "/api/v1/tasks/FED-01/reminders", nil, http.StatusOK)
	if len(reminders.Reminders) != 1 {
		t.Fatalf("reminders found by code = %d, want 1", len(reminders.Reminders))
	}

	// Deleting a project keeps its prefix reserved.
	call[struct{}](t, app, user, http.MethodDelete, "/api/v1/projects/"+dev, nil, http.StatusNoContent)
	if task := createCodedTask(t, app, user, createCodedProject(t, app, user, "Feitin Dev"), "New"); task.Code != "FED3-01" {
		t.Fatalf("code in a recreated project = %q, want FED3-01", task.Code)
	}
}

func TestTaskCodes_BackfillNumbersExistingTasksOnce(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{})
	user, _ := setupTwoUsers(t, app)
	dev := createCodedProject(t, app, user, "Feitin Dev")
	var ids []string
	for _, title := range []string{"One", "Two", "Three", "Four"} {
		ids = append(ids, createCodedTask(t, app, user, dev, title).ID)
		app.clock.Advance(time.Minute)
	}
	call[struct{}](t, app, user, http.MethodPost, "/api/v1/tasks/"+ids[1]+"/complete", nil, http.StatusOK)
	call[struct{}](t, app, user, http.MethodDelete, "/api/v1/tasks/"+ids[2], nil, http.StatusNoContent)

	// Recreate the state of a database that predates codes.
	if _, err := app.db.Exec(`UPDATE projects SET code_prefix = NULL, last_task_number = 0; UPDATE tasks SET code = NULL;`); err != nil {
		t.Fatal(err)
	}
	before := pullSince(t, app, user, 0).Cursor
	for range 2 {
		if err := controllers.AssignMissingTaskCodes(context.Background(), app.reminderDeps.TaskDeps); err != nil {
			t.Fatal(err)
		}
	}

	got := map[string]string{}
	for _, task := range pullSince(t, app, user, before).Tasks {
		got[task.ID] = task.Code
	}
	if len(got) != 3 || got[ids[0]] != "FED-01" || got[ids[1]] != "FED-02" || got[ids[3]] != "FED-03" {
		t.Fatalf("backfilled codes = %v, want FED-01..03 in creation order, completed included", got)
	}
	if next := createCodedTask(t, app, user, dev, "Five"); next.Code != "FED-04" {
		t.Fatalf("code after the backfill = %q, want FED-04", next.Code)
	}
}

func TestTaskCodes_AreScopedToVisibleTasks(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{})
	owner, other := setupTwoUsers(t, app)
	shared := createCodedProject(t, app, owner, "Feitin Dev")
	secret := createCodedTask(t, app, owner, shared, "Owner task")
	call[struct{}](t, app, other, http.MethodGet, "/api/v1/tasks/"+secret.Code, nil, http.StatusNotFound)

	mine := createCodedTask(t, app, other, createCodedProject(t, app, other, "Feitin Dev"), "My task")
	found := call[struct{ Task codedTaskJSON }](t, app, other, http.MethodGet, "/api/v1/tasks/FED-01", nil, http.StatusOK).Task
	if found.ID != mine.ID {
		t.Fatalf("FED-01 resolved to %s, want the user's own task %s", found.ID, mine.ID)
	}

	// Once both lists are visible the code is ambiguous, so nothing is guessed.
	shareAndAcceptProject(t, app, owner, other, shared, userEmail(t, app, other))
	call[struct{}](t, app, other, http.MethodPost, "/api/v1/tasks/FED-01/complete", nil, http.StatusConflict)
}

func TestComments_AuthorshipSharingAndSync(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{})
	owner, collab := setupTwoUsers(t, app)
	project := createCodedProject(t, app, owner, "Feitin Dev")
	task := createCodedTask(t, app, owner, project, "Task")
	comment := addComment(t, app, owner, task.Code, "  first line\nsecond line  ")
	if comment.Body != "first line\nsecond line" || comment.AuthorName != "User A" || comment.TaskID != task.ID {
		t.Fatalf("comment = %+v", comment)
	}
	for _, body := range []string{" \n ", strings.Repeat("a", 4001)} {
		call[struct{}](t, app, owner, http.MethodPost, "/api/v1/tasks/"+task.ID+"/comments", map[string]any{"body": body}, http.StatusBadRequest)
	}

	// Invisible until the list is shared; then an already synced collaborator receives it.
	call[struct{}](t, app, collab, http.MethodGet, "/api/v1/tasks/"+task.ID+"/comments", nil, http.StatusNotFound)
	call[struct{}](t, app, collab, http.MethodPatch, "/api/v1/comments/"+comment.ID, map[string]any{"body": "x"}, http.StatusNotFound)
	synced := pullSince(t, app, collab, 0)
	if len(synced.Comments) != 0 {
		t.Fatalf("collaborator pulled %d comments before sharing", len(synced.Comments))
	}
	shareAndAcceptProject(t, app, owner, collab, project, userEmail(t, app, collab))
	delta := pullSince(t, app, collab, synced.Cursor)
	if len(delta.Comments) != 1 || delta.Comments[0].ID != comment.ID {
		t.Fatalf("comments after sharing = %+v, want the existing one", delta.Comments)
	}

	// Only the author changes a comment, even against the list owner.
	reply := addComment(t, app, collab, task.ID, "reply")
	call[struct{}](t, app, collab, http.MethodPatch, "/api/v1/comments/"+comment.ID, map[string]any{"body": "x"}, http.StatusForbidden)
	call[struct{}](t, app, owner, http.MethodDelete, "/api/v1/comments/"+reply.ID, nil, http.StatusForbidden)

	app.clock.Advance(time.Minute)
	edited := call[struct{ Comment commentJSON }](t, app, owner, http.MethodPatch, "/api/v1/comments/"+comment.ID, map[string]any{"body": "edited"}, http.StatusOK).Comment
	if edited.Body != "edited" || edited.CreatedAt != comment.CreatedAt || edited.UpdatedAt == comment.UpdatedAt {
		t.Fatalf("edited comment = %+v", edited)
	}

	cursor := pullSince(t, app, collab, 0).Cursor
	call[struct{}](t, app, owner, http.MethodDelete, "/api/v1/comments/"+comment.ID, nil, http.StatusNoContent)
	delta = pullSince(t, app, collab, cursor)
	if len(delta.Comments) != 1 || delta.Comments[0].DeletedAt == nil || delta.Comments[0].Body != "" {
		t.Fatalf("delete delta = %+v, want one tombstone without text", delta.Comments)
	}
	listed := call[struct{ Comments []commentJSON }](t, app, owner, http.MethodGet, "/api/v1/tasks/"+task.ID+"/comments", nil, http.StatusOK).Comments
	if len(listed) != 1 || listed[0].ID != reply.ID {
		t.Fatalf("listed comments = %+v, want only the reply", listed)
	}

	// Moving a private task into the shared list brings its older comments along.
	private := createCodedTask(t, app, owner, createCodedProject(t, app, owner, "Private"), "Private task")
	note := addComment(t, app, owner, private.ID, "note")
	cursor = pullSince(t, app, collab, 0).Cursor
	call[struct{}](t, app, owner, http.MethodPatch, "/api/v1/tasks/"+private.ID, map[string]any{"project_id": project}, http.StatusOK)
	delta = pullSince(t, app, collab, cursor)
	if len(delta.Comments) != 1 || delta.Comments[0].ID != note.ID {
		t.Fatalf("comments after the move = %+v, want the older note", delta.Comments)
	}
}

func TestComments_OfflinePushIsIdempotentAndAuthorized(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{})
	owner, other := setupTwoUsers(t, app)
	project := createCodedProject(t, app, owner, "Feitin Dev")
	push := func(client *http.Client, mutations ...map[string]any) []string {
		t.Helper()
		res := call[syncPushResp](t, app, client, http.MethodPost, "/api/v1/sync/push", map[string]any{"mutations": mutations}, http.StatusOK)
		var statuses []string
		for _, r := range res.Results {
			statuses = append(statuses, r.Status)
		}
		return statuses
	}

	// A task and its comment, both created offline, arrive in one batch and may be retried.
	batch := []map[string]any{
		{"mutation_id": "m1", "type": "task.upsert", "entity_id": "task-1", "project_id": project, "title": "Offline"},
		{"mutation_id": "m2", "type": "comment.upsert", "entity_id": "comment-1", "task_id": "task-1", "body": "offline note"},
	}
	if got := push(owner, batch...); got[0] != "applied" || got[1] != "applied" {
		t.Fatalf("first push = %v", got)
	}
	if got := push(owner, batch...); got[0] != "already_applied" || got[1] != "already_applied" {
		t.Fatalf("retried push = %v", got)
	}
	pulled := pullSince(t, app, owner, 0)
	if len(pulled.Comments) != 1 || pulled.Comments[0].Body != "offline note" || len(pulled.Tasks) != 1 || pulled.Tasks[0].Code != "FED-01" {
		t.Fatalf("pull after push = %+v", pulled)
	}

	// Another user can neither write on the task nor take over the comment through its ID.
	foreign := createCodedTask(t, app, other, createCodedProject(t, app, other, "Mine"), "Mine")
	for i, m := range []map[string]any{
		{"type": "comment.upsert", "entity_id": "comment-2", "task_id": "task-1", "body": "x"},
		{"type": "comment.upsert", "entity_id": "comment-1", "task_id": foreign.ID, "body": "x"},
		{"type": "comment.delete", "entity_id": "comment-1"},
	} {
		m["mutation_id"] = fmt.Sprintf("x%d", i)
		if got := push(other, m); got[0] != "rejected" {
			t.Fatalf("mutation %v = %v, want rejected", m, got)
		}
	}
	if got := push(owner,
		map[string]any{"mutation_id": "m3", "type": "comment.upsert", "entity_id": "comment-1", "task_id": "task-1", "body": "changed"},
		map[string]any{"mutation_id": "m4", "type": "comment.upsert", "entity_id": "comment-3", "body": "no task"},
	); got[0] != "applied" || got[1] != "rejected" {
		t.Fatalf("edit and invalid create = %v", got)
	}
	if c := pullSince(t, app, owner, 0).Comments; len(c) != 1 || c[0].Body != "changed" {
		t.Fatalf("comments = %+v, want the owner's edit only", c)
	}
	if got := push(owner, map[string]any{"mutation_id": "m5", "type": "comment.delete", "entity_id": "comment-1"}); got[0] != "applied" {
		t.Fatalf("delete = %v", got)
	}
}

func TestSyncPush_RestoreTaskKeepsCodeCommentsAndReminders(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{})
	owner, other := setupTwoUsers(t, app)
	project := createCodedProject(t, app, owner, "Feitin Dev")
	task := createCodedTask(t, app, owner, project, "Task")
	addComment(t, app, owner, task.ID, "log")
	call[struct{}](t, app, owner, http.MethodPost, "/api/v1/tasks/"+task.ID+"/reminders", map[string]any{"remind_at": "2026-06-16T10:00:00Z"}, http.StatusCreated)
	push := func(client *http.Client, id, kind string) string {
		t.Helper()
		return call[syncPushResp](t, app, client, http.MethodPost, "/api/v1/sync/push", map[string]any{
			"mutations": []map[string]any{{"mutation_id": id, "type": kind, "entity_id": task.ID}},
		}, http.StatusOK).Results[0].Status
	}

	push(owner, "d1", "task.delete")
	whileDeleted := pullSince(t, app, owner, 0)
	if got := push(other, "r0", "task.restore"); got != "rejected" {
		t.Fatalf("restore by another user = %q, want rejected", got)
	}
	for _, id := range []string{"r1", "r2"} {
		if got := push(owner, id, "task.restore"); got != "applied" {
			t.Fatalf("restore %s = %q, want applied", id, got)
		}
	}

	delta := pullSince(t, app, owner, whileDeleted.Cursor)
	if len(delta.Tasks) != 1 || delta.Tasks[0].Code != "FED-01" || delta.Tasks[0].DeletedAt != nil {
		t.Fatalf("restored task = %+v", delta.Tasks)
	}
	if len(whileDeleted.Comments) != 0 || len(delta.Comments) != 1 {
		t.Fatalf("comments = %d while deleted, %d after the restore; want 0 and 1", len(whileDeleted.Comments), len(delta.Comments))
	}
	reminders := call[struct{ Reminders []struct{ ID string } }](t, app, owner, http.MethodGet, "/api/v1/tasks/FED-01/reminders", nil, http.StatusOK).Reminders
	if len(reminders) != 1 {
		t.Fatalf("reminders after the restore = %d, want 1", len(reminders))
	}

	// A project deleted in the meantime takes the task with it.
	push(owner, "d2", "task.delete")
	call[struct{}](t, app, owner, http.MethodDelete, "/api/v1/projects/"+project, nil, http.StatusNoContent)
	if got := push(owner, "r3", "task.restore"); got != "rejected" {
		t.Fatalf("restore into a deleted project = %q, want rejected", got)
	}
}

func TestSyncPush_AcceptsAFullBatchOfLongComments(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{})
	user, _ := setupTwoUsers(t, app)
	task := createCodedTask(t, app, user, createCodedProject(t, app, user, "Feitin Dev"), "Task")
	var mutations []map[string]any
	for i := range 100 {
		mutations = append(mutations, map[string]any{
			"mutation_id": fmt.Sprintf("m%d", i), "type": "comment.upsert", "entity_id": fmt.Sprintf("c%d", i),
			"task_id": task.ID, "body": strings.Repeat("🛒", 4000),
		})
	}
	call[syncPushResp](t, app, user, http.MethodPost, "/api/v1/sync/push", map[string]any{"mutations": mutations}, http.StatusOK)
	if got := len(pullSince(t, app, user, 0).Comments); got != 100 {
		t.Fatalf("stored comments = %d, want 100", got)
	}
}

func TestComments_BackupRestoreKeepsAuthorsAndDoesNotDuplicate(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{})
	owner, collab := setupTwoUsers(t, app)
	project := createCodedProject(t, app, owner, "Feitin Dev")
	task := createCodedTask(t, app, owner, project, "Task")
	original := addComment(t, app, owner, task.ID, "mine")
	shareAndAcceptProject(t, app, owner, collab, project, userEmail(t, app, collab))
	app.clock.Advance(time.Hour)
	addComment(t, app, collab, task.ID, "theirs")

	backup := call[json.RawMessage](t, app, owner, http.MethodGet, "/api/v1/account/export", nil, http.StatusOK)
	call[json.RawMessage](t, app, owner, http.MethodPost, "/api/v1/account/clear-data", nil, http.StatusOK)
	app.clock.Advance(time.Hour)
	for i, want := range []map[string]int{{"imported_comments": 2, "skipped_comments": 0}, {"imported_comments": 0, "skipped_comments": 2}} {
		got := call[map[string]int](t, app, owner, http.MethodPost, "/api/v1/account/import", backup, http.StatusOK)
		if got["imported_comments"] != want["imported_comments"] || got["skipped_comments"] != want["skipped_comments"] {
			t.Fatalf("restore %d = %v, want %v", i+1, got, want)
		}
	}

	comments := pullSince(t, app, owner, 0).Comments
	byBody := map[string]commentJSON{}
	for _, c := range comments {
		byBody[c.Body] = c
	}
	mine, theirs := byBody["mine"], byBody["theirs"]
	if mine.AuthorUserID == nil || mine.CreatedAt != original.CreatedAt {
		t.Fatalf("own restored comment = %+v, want its author and original date", mine)
	}
	if theirs.AuthorUserID != nil || theirs.AuthorName != "User B" {
		t.Fatalf("other author's restored comment = %+v, want the name without an account", theirs)
	}
}

func TestTaskCodes_SurviveBackupRestore(t *testing.T) {
	t.Parallel()
	source := newTestApp(t, appOptions{})
	user, _ := setupTwoUsers(t, source)
	dev := createCodedProject(t, source, user, "Feitin Dev")
	home := createCodedProject(t, source, user, "Casa")
	gap := createCodedTask(t, source, user, dev, "Deleted in the middle")
	createCodedTask(t, source, user, dev, "Kept")
	moved := createCodedTask(t, source, user, dev, "Moved")
	last := createCodedTask(t, source, user, dev, "Deleted last")
	call[struct{}](t, source, user, http.MethodPatch, "/api/v1/tasks/"+moved.ID, map[string]any{"project_id": home}, http.StatusOK)
	call[struct{}](t, source, user, http.MethodPatch, "/api/v1/projects/"+dev, map[string]any{"name": "Renamed"}, http.StatusOK)
	for _, id := range []string{gap.ID, last.ID} {
		call[struct{}](t, source, user, http.MethodDelete, "/api/v1/tasks/"+id, nil, http.StatusNoContent)
	}
	call[struct{}](t, source, user, http.MethodPost, "/api/v1/tasks", map[string]any{"title": "Inbox task"}, http.StatusCreated)
	backup := call[map[string]any](t, source, user, http.MethodGet, "/api/v1/account/export", nil, http.StatusOK)

	restore := func(app *testApp, client *http.Client, backup map[string]any) {
		t.Helper()
		call[json.RawMessage](t, app, client, http.MethodPost, "/api/v1/account/import", backup, http.StatusOK)
	}
	liveCodes := func(app *testApp, client *http.Client) map[string]string {
		t.Helper()
		codes := map[string]string{}
		for _, task := range pullSince(t, app, client, 0).Tasks {
			if task.DeletedAt == nil {
				codes[task.Title] = task.Code
			}
		}
		return codes
	}
	projectNamed := func(app *testApp, client *http.Client, name string) string {
		t.Helper()
		for _, p := range call[struct{ Projects []projectJSON }](t, app, client, http.MethodGet, "/api/v1/projects", nil, http.StatusOK).Projects {
			if p.Name == name {
				return p.ID
			}
		}
		t.Fatalf("project %q not found", name)
		return ""
	}
	check := func(step string, got map[string]string, want map[string]string) {
		t.Helper()
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("%s: codes = %v, want %v", step, got, want)
		}
	}
	want := map[string]string{"Kept": "FED-02", "Moved": "FED-03", "Inbox task": "INB-01"}

	// Same server, after losing everything. The list takes back its prefix and numbering.
	call[json.RawMessage](t, source, user, http.MethodPost, "/api/v1/account/clear-data", nil, http.StatusOK)
	restore(source, user, backup)
	check("same server", liveCodes(source, user), want)
	restore(source, user, backup)
	check("restored twice", liveCodes(source, user), want)
	if next := createCodedTask(t, source, user, projectNamed(source, user, "Renamed"), "Next"); next.Code != "FED-05" {
		t.Fatalf("next code on the same server = %q, want FED-05", next.Code)
	}

	// New server where INB-01 is already a different task: only that one gets a new code.
	fresh := newTestApp(t, appOptions{})
	freshUser, _ := setupTwoUsers(t, fresh)
	call[struct{}](t, fresh, freshUser, http.MethodPost, "/api/v1/tasks", map[string]any{"title": "Already here"}, http.StatusCreated)
	restore(fresh, freshUser, backup)
	check("new server", liveCodes(fresh, freshUser), map[string]string{
		"Already here": "INB-01", "Kept": "FED-02", "Moved": "FED-03", "Inbox task": "INB-02",
	})
	if next := createCodedTask(t, fresh, freshUser, projectNamed(fresh, freshUser, "Renamed"), "Next"); next.Code != "FED-05" {
		t.Fatalf("next code on a new server = %q, want FED-05", next.Code)
	}

	// Backups from v0.17.0 have task codes but no prefixes; a damaged code gets a new one.
	for _, p := range backup["projects"].([]any) {
		delete(p.(map[string]any), "code_prefix")
		delete(p.(map[string]any), "last_task_number")
	}
	for _, task := range backup["tasks"].([]any) {
		if task := task.(map[string]any); task["title"] == "Inbox task" {
			task["code"] = "not a code"
		}
	}
	older := newTestApp(t, appOptions{})
	olderUser, _ := setupTwoUsers(t, older)
	restore(older, olderUser, backup)
	check("v0.17.0 backup", liveCodes(older, olderUser), want)

	// No list has the prefix FED there, so a new one that gets it must skip the restored codes.
	again := createCodedProject(t, older, olderUser, "Feitin Dev")
	var codes []string
	for _, title := range []string{"a", "b"} {
		codes = append(codes, createCodedTask(t, older, olderUser, again, title).Code)
	}
	if fmt.Sprint(codes) != "[FED-01 FED-04]" {
		t.Fatalf("codes in a list with restored codes elsewhere = %v, want FED-01 and FED-04", codes)
	}
}

func TestMCP_TaskCodesAndComments(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{})
	user, _ := setupTwoUsers(t, app)
	createCodedTask(t, app, user, createCodedProject(t, app, user, "Feitin Dev"), "Task")
	tool := func(name string, args map[string]any, out any) {
		t.Helper()
		res := call[struct {
			Result struct {
				Content []struct{ Text string }
				IsError bool
			}
		}](t, app, user, http.MethodPost, "/api/v1/mcp", map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": name, "arguments": args},
		}, http.StatusOK).Result
		if res.IsError || len(res.Content) != 1 {
			t.Fatalf("%s failed: %+v", name, res)
		}
		if err := json.Unmarshal([]byte(res.Content[0].Text), out); err != nil {
			t.Fatalf("%s returned %q: %v", name, res.Content[0].Text, err)
		}
	}

	var found []codedTaskJSON
	tool("search_tasks", map[string]any{"query": "fed-01"}, &found)
	if len(found) != 1 || found[0].Code != "FED-01" {
		t.Fatalf("search by code = %+v", found)
	}
	var comment commentJSON
	tool("create_task_comment", map[string]any{"task_id": "FED-01", "body": "done in v1"}, &comment)
	tool("update_comment", map[string]any{"comment_id": comment.ID, "body": "done in v2"}, &comment)
	var comments []commentJSON
	tool("list_task_comments", map[string]any{"task_id": "FED-01"}, &comments)
	if len(comments) != 1 || comments[0].Body != "done in v2" {
		t.Fatalf("comments = %+v", comments)
	}
	var deleted map[string]any
	tool("delete_comment", map[string]any{"comment_id": comment.ID}, &deleted)
	tool("list_task_comments", map[string]any{"task_id": "FED-01"}, &comments)
	if len(comments) != 0 {
		t.Fatalf("comments after delete = %+v", comments)
	}
}
