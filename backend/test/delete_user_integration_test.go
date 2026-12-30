package test_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"
)

type deletionPullJSON struct {
	Cursor   int64 `json:"cursor"`
	Projects []projectJSON
	Tasks    []struct {
		codedTaskJSON
		CreatedByUserID string  `json:"created_by_user_id"`
		SectionID       *string `json:"section_id"`
	}
	Comments          []commentJSON
	RevokedProjectIDs []string `json:"revoked_project_ids"`
}

func userID(t *testing.T, app *testApp, client *http.Client) string {
	t.Helper()
	return call[struct {
		User struct{ ID string }
	}](t, app, client, http.MethodGet, "/api/v1/auth/me", nil, http.StatusOK).User.ID
}

func TestDeleteUser_KeepsOtherPeoplesTasks(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{})
	admin, leaver, collab := setupThreeUsers(t, app)
	adminID, leaverID, collabID := userID(t, app, admin), userID(t, app, leaver), userID(t, app, collab)
	pull := func(client *http.Client, since int64) deletionPullJSON {
		t.Helper()
		return call[deletionPullJSON](t, app, client, http.MethodGet, fmt.Sprintf("/api/v1/sync/pull?since=%d", since), nil, http.StatusOK)
	}

	adminList := createCodedProject(t, app, admin, "Trabalho")
	shareAndAcceptProject(t, app, admin, leaver, adminList, userEmail(t, app, leaver))
	inAdminList := createCodedTask(t, app, leaver, adminList, "Created by the leaver")

	// The collaborator already has a list with the same name, so the CAS prefix is taken.
	ownTask := createCodedTask(t, app, collab, createCodedProject(t, app, collab, "Casa"), "Own")
	leaverList := createCodedProject(t, app, leaver, "Casa")
	shareAndAcceptProject(t, app, leaver, admin, leaverList, userEmail(t, app, admin))
	shareAndAcceptProject(t, app, leaver, collab, leaverList, userEmail(t, app, collab))
	leaverTask := createCodedTask(t, app, leaver, leaverList, "Leaver's own")
	section := call[struct{ Section struct{ ID string } }](t, app, leaver, http.MethodPost,
		"/api/v1/projects/"+leaverList+"/sections", map[string]any{"name": "Cozinha"}, http.StatusCreated).Section.ID
	moved := call[struct{ Task codedTaskJSON }](t, app, collab, http.MethodPost, "/api/v1/tasks", map[string]any{
		"title": "Collaborator's", "project_id": leaverList, "section_id": section,
	}, http.StatusCreated).Task
	addComment(t, app, collab, moved.ID, "keep me")
	addComment(t, app, leaver, moved.ID, "context")
	addComment(t, app, leaver, inAdminList.ID, "context")
	assertAnonymized := func(comments []commentJSON) {
		t.Helper()
		if len(comments) != 1 || comments[0].Body != "context" || comments[0].AuthorName != "Usuário excluído" || comments[0].AuthorUserID != nil {
			t.Fatalf("synced comments = %+v, want the leaver's comment without their identity", comments)
		}
	}

	adminCursor, collabCursor := pull(admin, 0).Cursor, pull(collab, 0).Cursor
	call[any](t, app, admin, http.MethodDelete, "/api/v1/admin/users/"+leaverID, nil, http.StatusNoContent)

	adminDelta := pull(admin, adminCursor)
	if len(adminDelta.Tasks) != 1 || adminDelta.Tasks[0].ID != inAdminList.ID || adminDelta.Tasks[0].CreatedByUserID != adminID {
		t.Fatalf("admin delta tasks = %+v, want the leaver's task owned by the admin", adminDelta.Tasks)
	}
	if !slices.Equal(adminDelta.RevokedProjectIDs, []string{leaverList}) || len(adminDelta.Projects) != 0 {
		t.Fatalf("admin delta = %+v, want the erased list revoked and no new list", adminDelta)
	}

	assertAnonymized(adminDelta.Comments)

	delta := pull(collab, collabCursor)
	assertAnonymized(delta.Comments)
	if !slices.Equal(delta.RevokedProjectIDs, []string{leaverList}) {
		t.Fatalf("collaborator revoked = %v, want [%s]", delta.RevokedProjectIDs, leaverList)
	}
	if len(delta.Projects) != 1 || delta.Projects[0].Name != "Casa" || delta.Projects[0].OwnerUserID != collabID ||
		delta.Projects[0].Visibility != "personal" {
		t.Fatalf("collaborator projects = %+v, want one personal copy", delta.Projects)
	}
	newList := delta.Projects[0].ID
	if len(delta.Tasks) != 1 || delta.Tasks[0].ID != moved.ID || delta.Tasks[0].ProjectID != newList ||
		delta.Tasks[0].Code != moved.Code || delta.Tasks[0].SectionID != nil {
		t.Fatalf("collaborator tasks = %+v, want only the moved task with code %s", delta.Tasks, moved.Code)
	}
	comments := call[struct{ Comments []commentJSON }](t, app, collab, http.MethodGet, "/api/v1/tasks/"+moved.ID+"/comments", nil, http.StatusOK).Comments
	if len(comments) != 2 || comments[0].Body != "keep me" || comments[0].AuthorName != "User C" {
		t.Fatalf("comments = %+v, want the collaborator's own comment unchanged", comments)
	}
	assertAnonymized(comments[1:])
	next := createCodedTask(t, app, collab, newList, "Next")
	if next.Code == moved.Code || next.Code == ownTask.Code {
		t.Fatalf("new task reused code %s", next.Code)
	}
	call[any](t, app, collab, http.MethodGet, "/api/v1/tasks/"+leaverTask.ID, nil, http.StatusNotFound)
	if again := pull(collab, pull(collab, 0).Cursor); len(again.RevokedProjectIDs) != 0 {
		t.Fatalf("eviction repeated after the cursor advanced: %v", again.RevokedProjectIDs)
	}
}

func TestDeleteUser_UnknownUserIsNotFound(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{})
	admin, _ := setupTwoUsers(t, app)
	call[any](t, app, admin, http.MethodDelete, "/api/v1/admin/users/missing", nil, http.StatusNotFound)
}

func TestMCP_ListUserActivity(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{sessionTTL: 90 * 24 * time.Hour})
	admin, member := setupTwoUsers(t, app)
	push := func(id string) {
		t.Helper()
		call[any](t, app, member, http.MethodPost, "/api/v1/sync/push", map[string]any{"mutations": []map[string]any{{
			"mutation_id": id, "type": "project.upsert", "entity_id": "list-1", "name": "List " + id,
		}}}, http.StatusOK)
	}
	push("old")
	app.clock.Advance(40 * 24 * time.Hour)
	push("m1")
	push("m2")
	app.clock.Advance(24 * time.Hour)
	push("m3")
	lastEdit := app.clock.Now().Format(time.RFC3339)

	type toolResult struct {
		Result struct {
			Content []struct{ Text string }
			IsError bool
		}
	}
	request := map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": "list_user_activity", "arguments": map[string]any{}},
	}
	if res := call[toolResult](t, app, member, http.MethodPost, "/api/v1/mcp", request, http.StatusOK).Result; !res.IsError {
		t.Fatalf("member listed user activity: %+v", res)
	}
	res := call[toolResult](t, app, admin, http.MethodPost, "/api/v1/mcp", request, http.StatusOK).Result
	if res.IsError || len(res.Content) != 1 {
		t.Fatalf("list_user_activity failed: %+v", res)
	}
	var users []struct {
		Email          string
		LastSeenAt     *string `json:"last_seen_at"`
		LastTokenUseAt *string `json:"last_token_use_at"`
		LastEditAt     *string `json:"last_edit_at"`
		ActiveDays     int     `json:"active_days_30d"`
	}
	if err := json.Unmarshal([]byte(res.Content[0].Text), &users); err != nil {
		t.Fatalf("decode activity: %v", err)
	}
	if len(users) != 2 {
		t.Fatalf("users = %+v, want 2", users)
	}
	got := users[1]
	if got.Email != "user-b@example.com" || got.ActiveDays != 2 || got.LastEditAt == nil || *got.LastEditAt != lastEdit ||
		got.LastSeenAt == nil || *got.LastSeenAt != lastEdit || got.LastTokenUseAt != nil {
		t.Fatalf("member activity = %+v, want 2 active days and last edit %s", got, lastEdit)
	}
	if users[0].ActiveDays != 0 || users[0].LastEditAt != nil {
		t.Fatalf("admin activity = %+v, want no edits", users[0])
	}
}
