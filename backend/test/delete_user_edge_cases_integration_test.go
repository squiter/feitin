package test_test

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

func pullDeletion(t *testing.T, app *testApp, client *http.Client, since int64) deletionPullJSON {
	t.Helper()
	return call[deletionPullJSON](t, app, client, http.MethodGet, fmt.Sprintf("/api/v1/sync/pull?since=%d", since), nil, http.StatusOK)
}

func deleteUser(t *testing.T, app *testApp, admin *http.Client, id string) {
	t.Helper()
	call[any](t, app, admin, http.MethodDelete, "/api/v1/admin/users/"+id, nil, http.StatusNoContent)
}

func taskIDs(delta deletionPullJSON) []string {
	var ids []string
	for _, task := range delta.Tasks {
		if task.DeletedAt == nil {
			ids = append(ids, task.ID)
		}
	}
	slices.Sort(ids)
	return ids
}

func sorted(ids ...string) []string {
	slices.Sort(ids)
	return ids
}

func TestDeleteUser_EachCollaboratorKeepsOnlyTheirTasksPerList(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{})
	admin, leaver, collab := setupThreeUsers(t, app)
	home, trip := createCodedProject(t, app, leaver, "Casa"), createCodedProject(t, app, leaver, "Viagem")
	for _, list := range []string{home, trip} {
		shareAndAcceptProject(t, app, leaver, admin, list, userEmail(t, app, admin))
		shareAndAcceptProject(t, app, leaver, collab, list, userEmail(t, app, collab))
		createCodedTask(t, app, leaver, list, "Erased")
	}
	adminHome := createCodedTask(t, app, admin, home, "Admin home")
	collabHome := createCodedTask(t, app, collab, home, "Collab home")
	collabTrip := createCodedTask(t, app, collab, trip, "Collab trip")
	call[any](t, app, collab, http.MethodPost, "/api/v1/tasks/"+collabTrip.ID+"/complete", nil, http.StatusOK)
	trashed := createCodedTask(t, app, collab, home, "Trashed")
	call[any](t, app, collab, http.MethodDelete, "/api/v1/tasks/"+trashed.ID, nil, http.StatusNoContent)
	call[any](t, app, collab, http.MethodPost, "/api/v1/tasks/"+collabHome.ID+"/reminders", map[string]any{"remind_at": "2026-06-16T10:00:00Z"}, http.StatusCreated)
	call[any](t, app, leaver, http.MethodPost, "/api/v1/tasks/"+collabHome.ID+"/reminders", map[string]any{"remind_at": "2026-06-16T11:00:00Z"}, http.StatusCreated)

	deleteUser(t, app, admin, userID(t, app, leaver))

	if got := taskIDs(pullDeletion(t, app, admin, 0)); !slices.Equal(got, []string{adminHome.ID}) {
		t.Fatalf("admin tasks = %v, want only %s", got, adminHome.ID)
	}
	delta := pullDeletion(t, app, collab, 0)
	if got, want := taskIDs(delta), sorted(collabHome.ID, collabTrip.ID); !slices.Equal(got, want) {
		t.Fatalf("collaborator tasks = %v, want %v", got, want)
	}
	names := map[string]string{}
	for _, project := range delta.Projects {
		names[project.ID] = project.Name
	}
	for _, task := range delta.Tasks {
		want := map[string]string{collabHome.ID: "Casa", collabTrip.ID: "Viagem"}[task.ID]
		if names[task.ProjectID] != want {
			t.Fatalf("task %s is in %q, want %q", task.Title, names[task.ProjectID], want)
		}
	}
	done := call[struct {
		Task struct {
			CompletedAt *string `json:"completed_at"`
		}
	}](t, app, collab, http.MethodGet, "/api/v1/tasks/"+collabTrip.ID, nil, http.StatusOK).Task
	if done.CompletedAt == nil {
		t.Fatal("moved task lost its completion")
	}
	reminders := call[struct{ Reminders []struct{ ID string } }](t, app, collab, http.MethodGet, "/api/v1/tasks/"+collabHome.ID+"/reminders", nil, http.StatusOK).Reminders
	if len(reminders) != 1 {
		t.Fatalf("collaborator reminders = %+v, want 1", reminders)
	}
}

func TestDeleteUser_NewListNeverReusesOldCodes(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{})
	admin, leaver, collab := setupThreeUsers(t, app)
	list := createCodedProject(t, app, leaver, "Casa")
	shareAndAcceptProject(t, app, leaver, collab, list, userEmail(t, app, collab))
	first := createCodedTask(t, app, leaver, list, "Erased")
	moved := createCodedTask(t, app, collab, list, "Moved")
	last := createCodedTask(t, app, leaver, list, "Erased too")

	deleteUser(t, app, admin, userID(t, app, leaver))

	newList := call[struct{ Task codedTaskJSON }](t, app, collab, http.MethodGet, "/api/v1/tasks/"+moved.Code, nil, http.StatusOK).Task.ProjectID
	for range 3 {
		next := createCodedTask(t, app, collab, newList, "Next")
		if slices.Contains([]string{first.Code, moved.Code, last.Code}, next.Code) {
			t.Fatalf("code %s now points to a different task", next.Code)
		}
	}
}

func TestDeleteUser_RepeatedCodeIsAmbiguousNotWrong(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{})
	admin, leaver, collab := setupThreeUsers(t, app)
	own := createCodedTask(t, app, collab, createCodedProject(t, app, collab, "Casa"), "Own")
	list := createCodedProject(t, app, leaver, "Casa")
	shareAndAcceptProject(t, app, leaver, collab, list, userEmail(t, app, collab))
	moved := createCodedTask(t, app, collab, list, "Moved")
	if own.Code != moved.Code {
		t.Fatalf("codes = %s and %s, want a repeated code", own.Code, moved.Code)
	}

	deleteUser(t, app, admin, userID(t, app, leaver))

	call[any](t, app, collab, http.MethodGet, "/api/v1/tasks/"+moved.Code, nil, http.StatusConflict)
	for _, task := range []codedTaskJSON{own, moved} {
		if got := call[struct{ Task codedTaskJSON }](t, app, collab, http.MethodGet, "/api/v1/tasks/"+task.ID, nil, http.StatusOK).Task; got.Title != task.Title {
			t.Fatalf("task %s = %+v, want %q", task.ID, got, task.Title)
		}
	}
}

func TestDeleteUser_FormerMembers(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{})
	admin, leaver, collab := setupThreeUsers(t, app)
	leaverID, collabID := userID(t, app, leaver), userID(t, app, collab)

	// The leaver left this list before the account was deleted.
	adminList := createCodedProject(t, app, admin, "Trabalho")
	shareAndAcceptProject(t, app, admin, leaver, adminList, userEmail(t, app, leaver))
	kept := createCodedTask(t, app, leaver, adminList, "Kept")
	call[any](t, app, leaver, http.MethodDelete, "/api/v1/projects/"+adminList+"/shares/"+leaverID, nil, http.StatusNoContent)

	// The collaborator left this list, but one of their devices has not synced since.
	leaverList := createCodedProject(t, app, leaver, "Casa")
	shareAndAcceptProject(t, app, leaver, collab, leaverList, userEmail(t, app, collab))
	erased := createCodedTask(t, app, collab, leaverList, "Erased")
	staleCursor := pullDeletion(t, app, collab, 0).Cursor
	call[any](t, app, collab, http.MethodDelete, "/api/v1/projects/"+leaverList+"/shares/"+collabID, nil, http.StatusNoContent)

	deleteUser(t, app, admin, leaverID)

	call[any](t, app, admin, http.MethodGet, "/api/v1/tasks/"+kept.ID, nil, http.StatusOK)
	call[any](t, app, collab, http.MethodGet, "/api/v1/tasks/"+erased.ID, nil, http.StatusNotFound)
	delta := pullDeletion(t, app, collab, staleCursor)
	if !slices.Contains(delta.RevokedProjectIDs, leaverList) {
		t.Fatalf("revoked = %v, want %s: the stale device keeps a ghost list", delta.RevokedProjectIDs, leaverList)
	}
	if len(delta.Tasks) != 0 {
		t.Fatalf("former member received tasks: %+v", delta.Tasks)
	}
}

func TestDeleteUser_ErasedListIDCanBeUsedAgain(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{})
	admin, leaver, collab := setupThreeUsers(t, app)
	list := createCodedProject(t, app, leaver, "Casa")
	shareAndAcceptProject(t, app, leaver, admin, list, userEmail(t, app, admin))
	shareAndAcceptProject(t, app, leaver, collab, list, userEmail(t, app, collab))
	deleteUser(t, app, admin, userID(t, app, leaver))

	call[any](t, app, collab, http.MethodPost, "/api/v1/sync/push", map[string]any{"mutations": []map[string]any{{
		"mutation_id": "again", "type": "project.upsert", "entity_id": list, "name": "Again",
	}}}, http.StatusOK)
	if delta := pullDeletion(t, app, collab, 0); slices.Contains(delta.RevokedProjectIDs, list) {
		t.Fatal("a list the user owns was reported as revoked")
	}
	if delta := pullDeletion(t, app, admin, 0); !slices.Contains(delta.RevokedProjectIDs, list) {
		t.Fatal("the list is no longer revoked for a user without access")
	}

	shareAndAcceptProject(t, app, collab, admin, list, userEmail(t, app, admin))
	cursor := pullDeletion(t, app, admin, 0).Cursor
	deleteUser(t, app, admin, userID(t, app, collab))
	if delta := pullDeletion(t, app, admin, cursor); !slices.Contains(delta.RevokedProjectIDs, list) {
		t.Fatalf("revoked = %v, want the list erased for the second time", delta.RevokedProjectIDs)
	}
}

func TestDeleteUser_OfflineEditsAfterDeletion(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{})
	admin, leaver, collab := setupThreeUsers(t, app)
	list := createCodedProject(t, app, leaver, "Casa")
	shareAndAcceptProject(t, app, leaver, collab, list, userEmail(t, app, collab))
	moved := createCodedTask(t, app, collab, list, "Before")
	deleteUser(t, app, admin, userID(t, app, leaver))

	results := call[struct{ Results []struct{ Status string } }](t, app, collab, http.MethodPost, "/api/v1/sync/push", map[string]any{"mutations": []map[string]any{
		{"mutation_id": "new", "type": "task.upsert", "entity_id": "offline-task", "title": "New", "project_id": list},
		{"mutation_id": "edit", "type": "task.upsert", "entity_id": moved.ID, "title": "After"},
	}}, http.StatusOK).Results
	if len(results) != 2 || results[0].Status != "rejected" || results[1].Status != "applied" {
		t.Fatalf("results = %+v, want the erased list rejected without blocking the next edit", results)
	}
	if got := call[struct{ Task codedTaskJSON }](t, app, collab, http.MethodGet, "/api/v1/tasks/"+moved.ID, nil, http.StatusOK).Task.Title; got != "After" {
		t.Fatalf("title = %q, want After", got)
	}
}

func TestDeleteUser_LeavesNoAccountDataAndFreesTheEmail(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{})
	admin, leaver := setupTwoUsers(t, app)
	leaverID, email := userID(t, app, leaver), userEmail(t, app, leaver)
	list := createCodedProject(t, app, admin, "Trabalho")
	shareAndAcceptProject(t, app, admin, leaver, list, email)
	task := createCodedTask(t, app, leaver, list, "Kept")
	addComment(t, app, leaver, task.ID, "context")
	createCodedTask(t, app, leaver, createCodedProject(t, app, leaver, "Own"), "Erased")
	call[any](t, app, leaver, http.MethodPost, "/api/v1/tasks/"+task.ID+"/reminders", map[string]any{"remind_at": "2026-06-16T10:00:00Z"}, http.StatusCreated)
	call[any](t, app, leaver, http.MethodPost, "/api/v1/auth/tokens", map[string]any{"name": "CLI"}, http.StatusCreated)

	deleteUser(t, app, admin, leaverID)

	call[any](t, app, leaver, http.MethodGet, "/api/v1/auth/me", nil, http.StatusUnauthorized)
	call[any](t, app, admin, http.MethodDelete, "/api/v1/admin/users/"+leaverID, nil, http.StatusNotFound)

	rows, err := app.db.Query(`SELECT m.name, f."from" FROM sqlite_master m JOIN pragma_foreign_key_list(m.name) f
		WHERE m.type = 'table' AND f."table" = 'users'`)
	if err != nil {
		t.Fatal(err)
	}
	var refs [][2]string
	for rows.Next() {
		var ref [2]string
		if err := rows.Scan(&ref[0], &ref[1]); err != nil {
			t.Fatal(err)
		}
		refs = append(refs, ref)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	_ = rows.Close()
	if len(refs) == 0 {
		t.Fatal("found no references to users")
	}
	for _, ref := range refs {
		var count int
		if err := app.db.QueryRow(fmt.Sprintf(`SELECT count(*) FROM %q WHERE %q = ?`, ref[0], ref[1]), leaverID).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Errorf("%s.%s still has %d rows of the deleted user", ref[0], ref[1], count)
		}
	}

	invite := call[inviteResp](t, app, admin, http.MethodPost, "/api/v1/auth/invites", nil, http.StatusCreated)
	returning := newBrowserClient(t)
	call[any](t, app, returning, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email": email, "display_name": "Back", "password": "fourth-horse-battery", "invite_token": invite.Token,
	}, http.StatusCreated)
	if tasks := taskIDs(pullDeletion(t, app, returning, 0)); len(tasks) != 0 {
		t.Fatalf("new account with the same email sees old tasks: %v", tasks)
	}
}

func TestDeleteUser_OnlyAdmins(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{})
	_, member, target := setupThreeUsers(t, app)
	targetID := userID(t, app, target)
	call[any](t, app, member, http.MethodDelete, "/api/v1/admin/users/"+targetID, nil, http.StatusForbidden)
	call[any](t, app, target, http.MethodDelete, "/api/v1/admin/users/"+targetID, nil, http.StatusForbidden)
	call[any](t, app, newBrowserClient(t), http.MethodDelete, "/api/v1/admin/users/"+targetID, nil, http.StatusUnauthorized)
	call[any](t, app, target, http.MethodGet, "/api/v1/auth/me", nil, http.StatusOK)
}

func TestDeleteUser_FailureChangesNothing(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{})
	admin, leaver, collab := setupThreeUsers(t, app)
	list := createCodedProject(t, app, leaver, "Casa")
	shareAndAcceptProject(t, app, leaver, collab, list, userEmail(t, app, collab))
	task := createCodedTask(t, app, collab, list, "Stays put")
	addComment(t, app, leaver, task.ID, "signed")
	before := pullDeletion(t, app, collab, 0)

	// Fails on the last statement, after every move.
	if _, err := app.db.Exec(`CREATE TRIGGER fail_delete BEFORE DELETE ON users BEGIN SELECT RAISE(ABORT, 'boom'); END`); err != nil {
		t.Fatal(err)
	}
	call[any](t, app, admin, http.MethodDelete, "/api/v1/admin/users/"+userID(t, app, leaver), nil, http.StatusInternalServerError)

	after := pullDeletion(t, app, collab, 0)
	if after.Cursor != before.Cursor || len(after.RevokedProjectIDs) != 0 || len(after.Projects) != len(before.Projects) ||
		len(after.Tasks) != 1 || after.Tasks[0].ProjectID != list {
		t.Fatalf("state after a failed deletion = %+v, want %+v", after, before)
	}
	if len(after.Comments) != 1 || after.Comments[0].AuthorUserID == nil {
		t.Fatalf("comments = %+v, want the author kept", after.Comments)
	}
}

func TestDeleteUser_NudgesOwnersOfListsWithTheUsersTasks(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{})
	admin, leaver, owner := setupThreeUsers(t, app)
	list := createCodedProject(t, app, owner, "Trabalho")
	shareAndAcceptProject(t, app, owner, leaver, list, userEmail(t, app, leaver))
	createCodedTask(t, app, leaver, list, "Kept")
	leaverID := userID(t, app, leaver)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, app.server.URL+"/api/v1/sync/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := owner.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	lines := bufio.NewScanner(res.Body)
	nextEvent := func() string {
		for lines.Scan() {
			if name, ok := strings.CutPrefix(lines.Text(), "event: "); ok {
				return name
			}
		}
		return ""
	}
	if name := nextEvent(); name != "ready" {
		t.Fatalf("first event = %q, want ready", name)
	}
	deleteUser(t, app, admin, leaverID)
	if name := nextEvent(); name == "" {
		t.Fatal("the list owner was not told to sync")
	}
}
