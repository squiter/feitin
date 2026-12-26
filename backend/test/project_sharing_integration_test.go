package test_test

import (
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"testing"
)

func shareAndAcceptProject(t *testing.T, app *testApp, owner, collab *http.Client, projectID, collabEmail string) {
	t.Helper()
	res := app.doJSON(t, owner, http.MethodPost, "/api/v1/projects/"+projectID+"/shares", map[string]any{
		"email": collabEmail,
	}, app.publicURL)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("share project %s status = %d", projectID, res.StatusCode)
	}
	res = app.doJSON(t, collab, http.MethodGet, "/api/v1/project-invites", nil, "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("list pending invites status=%d", res.StatusCode)
	}
	pending := decodeBody[struct {
		Invites []struct {
			ID        string `json:"id"`
			ProjectID string `json:"project_id"`
		} `json:"invites"`
	}](t, res)
	var inviteID string
	for _, inv := range pending.Invites {
		if inv.ProjectID == projectID {
			inviteID = inv.ID
			break
		}
	}
	if inviteID == "" {
		t.Fatalf("pending invite for project %s not found", projectID)
	}
	res = app.doJSON(t, collab, http.MethodPost, "/api/v1/project-invites/"+inviteID+"/accept", nil, app.publicURL)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("accept invite %s status = %d", inviteID, res.StatusCode)
	}
}

func TestProjectSharing_ExistingUserInviteAcceptEditLeaveAndSync(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{})
	owner, collab := setupTwoUsers(t, app)

	// Owner creates a personal project.
	res := app.doJSON(t, owner, http.MethodPost, "/api/v1/projects", map[string]any{
		"name":       "Shared Trip",
		"visibility": "personal",
	}, app.publicURL)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create project status = %d", res.StatusCode)
	}
	proj := decodeBody[struct {
		Project projectJSON `json:"project"`
	}](t, res)

	meRes := app.doJSON(t, collab, http.MethodGet, "/api/v1/auth/me", nil, "")
	meInfo := decodeBody[struct {
		User struct {
			Email string `json:"email"`
		} `json:"user"`
	}](t, meRes)

	// Owner shares with collab and collab accepts.
	shareAndAcceptProject(t, app, owner, collab, proj.Project.ID, meInfo.User.Email)

	// Collab pulls delta sync and sees the project.
	res = app.doJSON(t, collab, http.MethodGet, "/api/v1/sync/pull?cursor=0", nil, "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("collab sync pull status=%d", res.StatusCode)
	}
	pull1 := decodeBody[syncPullResp](t, res)
	found := false
	for _, p := range pull1.Projects {
		if p.ID == proj.Project.ID {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("collab sync pull did not include shared project %s", proj.Project.ID)
	}

	// Collab cannot rename or delete project, nor invite others.
	res = app.doJSON(t, collab, http.MethodPatch, "/api/v1/projects/"+proj.Project.ID, map[string]any{"name": "Hacked"}, app.publicURL)
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("collab rename project status=%d, want 403", res.StatusCode)
	}
	res = app.doJSON(t, collab, http.MethodDelete, "/api/v1/projects/"+proj.Project.ID, nil, app.publicURL)
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("collab delete project status=%d, want 403", res.StatusCode)
	}
	res = app.doJSON(t, collab, http.MethodPost, "/api/v1/projects/"+proj.Project.ID+"/shares", map[string]any{"email": "other@example.com"}, app.publicURL)
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("collab share project status=%d, want 403", res.StatusCode)
	}

	// Collab CAN create and complete a task in the shared project.
	res = app.doJSON(t, collab, http.MethodPost, "/api/v1/tasks", map[string]any{
		"project_id": proj.Project.ID,
		"title":      "Book flights",
	}, app.publicURL)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("collab create task status=%d", res.StatusCode)
	}
	taskRes := decodeBody[struct {
		Task taskJSON `json:"task"`
	}](t, res)
	res = app.doJSON(t, collab, http.MethodPost, "/api/v1/tasks/"+taskRes.Task.ID+"/complete", nil, app.publicURL)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("collab complete task status=%d", res.StatusCode)
	}

	// Collab gets their user ID via /api/v1/auth/me and leaves the project.
	res = app.doJSON(t, collab, http.MethodGet, "/api/v1/auth/me", nil, "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("auth/me status=%d", res.StatusCode)
	}
	me := decodeBody[struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}](t, res)
	res = app.doJSON(t, collab, http.MethodDelete, "/api/v1/projects/"+proj.Project.ID+"/shares/"+me.User.ID, nil, app.publicURL)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("collab leave project status=%d, want 204", res.StatusCode)
	}

	// Collab delta sync returns revoked_project_ids.
	res = app.doJSON(t, collab, http.MethodGet, fmt.Sprintf("/api/v1/sync/pull?cursor=%d", pull1.Cursor), nil, "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("collab sync pull2 status=%d", res.StatusCode)
	}
	pull2 := decodeBody[syncPullResp](t, res)
	revoked := false
	for _, id := range pull2.RevokedProjectIDs {
		if id == proj.Project.ID {
			revoked = true
			break
		}
	}
	if !revoked {
		t.Fatalf("expected %s in revoked_project_ids, got %v", proj.Project.ID, pull2.RevokedProjectIDs)
	}
}

func TestProjectSharing_UnknownEmailAccountInviteAndQuota(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{})
	admin, member := setupTwoUsers(t, app)

	// Member creates two projects: one to share, one private.
	res1 := app.doJSON(t, member, http.MethodPost, "/api/v1/projects", map[string]any{"name": "Shared Only"}, app.publicURL)
	sharedProj := decodeBody[struct {
		Project projectJSON `json:"project"`
	}](t, res1)
	res2 := app.doJSON(t, member, http.MethodPost, "/api/v1/projects", map[string]any{"name": "Private Only"}, app.publicURL)
	privateProj := decodeBody[struct {
		Project projectJSON `json:"project"`
	}](t, res2)

	// Member shares Shared Only with unknown email -> generates account_invite (remaining_quota = 2).
	res := app.doJSON(t, member, http.MethodPost, "/api/v1/projects/"+sharedProj.Project.ID+"/shares", map[string]any{
		"email": "newfriend1@example.com",
	}, app.publicURL)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("share unknown email status=%d", res.StatusCode)
	}
	shareRes := decodeBody[struct {
		Kind           string `json:"kind"`
		Token          string `json:"token"`
		RemainingQuota int    `json:"remaining_quota"`
	}](t, res)
	if shareRes.Kind != "account_invite" || shareRes.RemainingQuota != 2 {
		t.Fatalf("share unknown email kind=%q rem=%d", shareRes.Kind, shareRes.RemainingQuota)
	}

	// New user registers with that token -> automatically has access to Shared Only and NOT Private Only.
	jar, _ := cookiejar.New(nil)
	newClient := &http.Client{Jar: jar}
	res = app.doJSON(t, newClient, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email":        "newfriend1@example.com",
		"display_name": "New Friend",
		"password":     "super-secret-pw",
		"invite_token": shareRes.Token,
	}, app.publicURL)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("register with project invite status=%d", res.StatusCode)
	}

	res = app.doJSON(t, newClient, http.MethodGet, "/api/v1/projects", nil, "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("list projects status=%d", res.StatusCode)
	}
	listRes := decodeBody[struct {
		Projects []projectJSON `json:"projects"`
	}](t, res)
	var sawShared, sawPrivate bool
	for _, p := range listRes.Projects {
		if p.ID == sharedProj.Project.ID {
			sawShared = true
		}
		if p.ID == privateProj.Project.ID {
			sawPrivate = true
		}
	}
	if !sawShared || sawPrivate {
		t.Fatalf("new user project visibility sawShared=%v sawPrivate=%v, want true/false", sawShared, sawPrivate)
	}

	// Member uses remaining 2 quota slots, then 4th fails with 403.
	for i := 2; i <= 3; i++ {
		res = app.doJSON(t, member, http.MethodPost, "/api/v1/projects/"+sharedProj.Project.ID+"/shares", map[string]any{
			"email": fmt.Sprintf("newfriend%d@example.com", i),
		}, app.publicURL)
		if res.StatusCode != http.StatusCreated {
			t.Fatalf("quota %d status=%d", i, res.StatusCode)
		}
	}
	res = app.doJSON(t, member, http.MethodPost, "/api/v1/projects/"+sharedProj.Project.ID+"/shares", map[string]any{
		"email": "newfriend4@example.com",
	}, app.publicURL)
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("4th invite status=%d, want 403", res.StatusCode)
	}

	// Admin has unlimited quota.
	resA := app.doJSON(t, admin, http.MethodPost, "/api/v1/projects", map[string]any{"name": "Admin Shared"}, app.publicURL)
	adminProj := decodeBody[struct {
		Project projectJSON `json:"project"`
	}](t, resA)
	for i := 1; i <= 4; i++ {
		res = app.doJSON(t, admin, http.MethodPost, "/api/v1/projects/"+adminProj.Project.ID+"/shares", map[string]any{
			"email": fmt.Sprintf("adminfriend%d@example.com", i),
		}, app.publicURL)
		if res.StatusCode != http.StatusCreated {
			t.Fatalf("admin invite %d status=%d", i, res.StatusCode)
		}
		adminShare := decodeBody[struct {
			RemainingQuota int `json:"remaining_quota"`
		}](t, res)
		if adminShare.RemainingQuota != -1 {
			t.Fatalf("admin invite %d rem=%d, want -1", i, adminShare.RemainingQuota)
		}
	}
}

func TestProjectSharing_InboxForbiddenDeclineAndRevoke(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{})
	owner, collab := setupTwoUsers(t, app)

	meRes := app.doJSON(t, collab, http.MethodGet, "/api/v1/auth/me", nil, "")
	meInfo := decodeBody[struct {
		User struct {
			Email string `json:"email"`
		} `json:"user"`
	}](t, meRes)

	// Inbox cannot be shared.
	res := app.doJSON(t, owner, http.MethodGet, "/api/v1/projects", nil, "")
	listRes := decodeBody[struct {
		Projects []projectJSON `json:"projects"`
	}](t, res)
	var inboxID string
	for _, p := range listRes.Projects {
		if p.IsInbox {
			inboxID = p.ID
			break
		}
	}
	res = app.doJSON(t, owner, http.MethodPost, "/api/v1/projects/"+inboxID+"/shares", map[string]any{
		"email": meInfo.User.Email,
	}, app.publicURL)
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("share inbox status=%d, want 403", res.StatusCode)
	}

	// Create project, invite collab, then decline.
	resP := app.doJSON(t, owner, http.MethodPost, "/api/v1/projects", map[string]any{"name": "Decline Test"}, app.publicURL)
	proj := decodeBody[struct {
		Project projectJSON `json:"project"`
	}](t, resP)
	resS := app.doJSON(t, owner, http.MethodPost, "/api/v1/projects/"+proj.Project.ID+"/shares", map[string]any{
		"email": meInfo.User.Email,
	}, app.publicURL)
	shareRes := decodeBody[struct {
		Invite struct {
			ID string `json:"id"`
		} `json:"invite"`
	}](t, resS)

	res = app.doJSON(t, collab, http.MethodPost, "/api/v1/project-invites/"+shareRes.Invite.ID+"/decline", nil, app.publicURL)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("decline invite status=%d, want 204", res.StatusCode)
	}

	// Invite again, then owner revokes.
	resS2 := app.doJSON(t, owner, http.MethodPost, "/api/v1/projects/"+proj.Project.ID+"/shares", map[string]any{
		"email": meInfo.User.Email,
	}, app.publicURL)
	shareRes2 := decodeBody[struct {
		Invite struct {
			ID string `json:"id"`
		} `json:"invite"`
	}](t, resS2)
	res = app.doJSON(t, owner, http.MethodDelete, "/api/v1/projects/"+proj.Project.ID+"/share-invites/"+shareRes2.Invite.ID, nil, app.publicURL)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("revoke invite status=%d, want 204", res.StatusCode)
	}
}
