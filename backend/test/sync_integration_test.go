package test_test

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

type syncPushResp struct {
	Cursor  int64 `json:"cursor"`
	Results []struct {
		MutationID string `json:"mutation_id"`
		Status     string `json:"status"`
		SyncSeq    int64  `json:"sync_seq"`
		Error      string `json:"error,omitempty"`
	} `json:"results"`
}

type syncPullResp struct {
	Cursor   int64 `json:"cursor"`
	Projects []struct {
		projectJSON
		DeletedAt *string `json:"deleted_at,omitempty"`
	} `json:"projects"`
	Sections []struct {
		sectionJSON
		DeletedAt *string `json:"deleted_at,omitempty"`
	} `json:"sections"`
	Tasks []struct {
		taskJSON
		DeletedAt *string `json:"deleted_at,omitempty"`
	} `json:"tasks"`
	RevokedProjectIDs []string `json:"revoked_project_ids,omitempty"`
}

func TestSyncPushIdempotencyPullDeltasAndTombstones(t *testing.T) {
	t.Parallel()

	app := newTestApp(t, appOptions{publicURL: "http://localhost:8080"})
	userA, userB := setupTwoUsers(t, app)

	// 1. User A pushes offline-created shared project, personal project, and tasks in one batch.
	pushBatch := map[string]any{
		"mutations": []map[string]any{
			{
				"mutation_id": "mut-proj-shared",
				"type":        "project.upsert",
				"entity_id":   "proj-shared-1",
				"name":        "Market",
				"visibility":  "shared",
			},
			{
				"mutation_id": "mut-proj-priv",
				"type":        "project.upsert",
				"entity_id":   "proj-priv-1",
				"name":        "Private Notes",
				"visibility":  "personal",
			},
			{
				"mutation_id": "mut-task-shared",
				"type":        "task.upsert",
				"entity_id":   "task-shared-1",
				"project_id":  "proj-shared-1",
				"title":       "Buy oat milk",
				"due_date":    "2026-06-15",
			},
			{
				"mutation_id": "mut-task-priv",
				"type":        "task.upsert",
				"entity_id":   "task-priv-1",
				"project_id":  "proj-priv-1",
				"title":       "Secret gift idea",
			},
		},
	}

	res1 := app.doJSON(t, userA, http.MethodPost, "/api/v1/sync/push", pushBatch, app.publicURL)
	if res1.StatusCode != http.StatusOK {
		t.Fatalf("first sync push status = %d, want 200", res1.StatusCode)
	}
	push1 := decodeBody[syncPushResp](t, res1)
	if len(push1.Results) != 4 || push1.Cursor == 0 {
		t.Fatalf("unexpected first push response: %+v", push1)
	}
	for _, r := range push1.Results {
		if r.Status != "applied" {
			t.Fatalf("expected status=applied for %s, got %s", r.MutationID, r.Status)
		}
	}

	// 2. Replaying the exact same batch must be idempotent (already_applied, cursor unchanged, no duplicates).
	resReplay := app.doJSON(t, userA, http.MethodPost, "/api/v1/sync/push", pushBatch, app.publicURL)
	if resReplay.StatusCode != http.StatusOK {
		t.Fatalf("replay sync push status = %d, want 200", resReplay.StatusCode)
	}
	pushReplay := decodeBody[syncPushResp](t, resReplay)
	if pushReplay.Cursor != push1.Cursor {
		t.Fatalf("replay advanced cursor from %d to %d", push1.Cursor, pushReplay.Cursor)
	}

	meB := decodeBody[struct {
		User struct {
			Email string `json:"email"`
		} `json:"user"`
	}](t, app.doJSON(t, userB, http.MethodGet, "/api/v1/auth/me", nil, ""))
	shareAndAcceptProject(t, app, userA, userB, "proj-shared-1", meB.User.Email)
	for _, r := range pushReplay.Results {
		if r.Status != "already_applied" {
			t.Fatalf("expected status=already_applied on replay for %s, got %s", r.MutationID, r.Status)
		}
	}

	// 3. User B pulls from since=0: gets their own Inbox + shared project + shared task, NEVER User A's private data.
	pullB1Res := app.doJSON(t, userB, http.MethodGet, "/api/v1/sync/pull?since=0", nil, "")
	if pullB1Res.StatusCode != http.StatusOK {
		t.Fatalf("user B pull status = %d, want 200", pullB1Res.StatusCode)
	}
	pullB1 := decodeBody[syncPullResp](t, pullB1Res)
	for _, p := range pullB1.Projects {
		if p.ID == "proj-priv-1" {
			t.Fatal("user B sync pull leaked user A's personal project")
		}
	}
	if len(pullB1.Tasks) != 1 || pullB1.Tasks[0].ID != "task-shared-1" {
		t.Fatalf("user B sync pull tasks = %+v, want only task-shared-1", pullB1.Tasks)
	}

	// 4. User A deletes the shared task via sync/push; User B pulls from previous cursor and receives the tombstone.
	delRes := app.doJSON(t, userA, http.MethodPost, "/api/v1/sync/push", map[string]any{
		"mutations": []map[string]any{
			{
				"mutation_id": "mut-del-shared-task",
				"type":        "task.delete",
				"entity_id":   "task-shared-1",
			},
		},
	}, app.publicURL)
	if delRes.StatusCode != http.StatusOK {
		t.Fatalf("delete via sync push status = %d, want 200", delRes.StatusCode)
	}
	_ = delRes.Body.Close()

	pullB2Res := app.doJSON(t, userB, http.MethodGet, fmt.Sprintf("/api/v1/sync/pull?since=%d", pullB1.Cursor), nil, "")
	if pullB2Res.StatusCode != http.StatusOK {
		t.Fatalf("user B delta pull status = %d, want 200", pullB2Res.StatusCode)
	}
	pullB2 := decodeBody[syncPullResp](t, pullB2Res)
	if len(pullB2.Tasks) != 1 || pullB2.Tasks[0].ID != "task-shared-1" || pullB2.Tasks[0].DeletedAt == nil {
		t.Fatalf("expected tombstone for task-shared-1 in delta pull, got %+v", pullB2.Tasks)
	}
}

func TestSyncSSERealtimeNudgeAndVisibilityIsolation(t *testing.T) {
	t.Parallel()

	app := newTestApp(t, appOptions{publicURL: "http://localhost:8080"})
	userA, userB := setupTwoUsers(t, app)

	// User B opens an SSE stream to /api/v1/sync/events.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	sseReq, err := http.NewRequestWithContext(ctx, http.MethodGet, app.server.URL+"/api/v1/sync/events", nil)
	if err != nil {
		t.Fatalf("NewRequest SSE failed: %v", err)
	}
	sseResp, err := userB.Do(sseReq)
	if err != nil {
		t.Fatalf("connect SSE failed: %v", err)
	}
	defer func() { _ = sseResp.Body.Close() }()
	if sseResp.StatusCode != http.StatusOK {
		t.Fatalf("SSE status = %d, want 200", sseResp.StatusCode)
	}

	reader := bufio.NewReader(sseResp.Body)
	readEvent := func() (string, string) {
		var evName, evData string
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				t.Fatalf("reading SSE line failed: %v", err)
			}
			line = strings.TrimRight(line, "\r\n")
			if line == "" {
				if evName != "" || evData != "" {
					return evName, evData
				}
				continue
			}
			if v, ok := strings.CutPrefix(line, "event: "); ok {
				evName = v
			}
			if v, ok := strings.CutPrefix(line, "data: "); ok {
				evData = v
			}
		}
	}

	// First event is ready.
	name, _ := readEvent()
	if name != "ready" {
		t.Fatalf("first SSE event = %q, want ready", name)
	}

	// User A pushes a personal project (must NOT nudge User B) followed by a shared project (MUST nudge User B).
	pushRes := app.doJSON(t, userA, http.MethodPost, "/api/v1/sync/push", map[string]any{
		"mutations": []map[string]any{
			{
				"mutation_id": "mut-sse-priv",
				"type":        "project.upsert",
				"entity_id":   "sse-priv-proj",
				"name":        "Only A",
				"visibility":  "personal",
			},
			{
				"mutation_id": "mut-sse-shared",
				"type":        "project.upsert",
				"entity_id":   "sse-shared-proj",
				"name":        "Both",
				"visibility":  "shared",
			},
		},
	}, app.publicURL)
	if pushRes.StatusCode != http.StatusOK {
		t.Fatalf("push for SSE test status = %d, want 200", pushRes.StatusCode)
	}
	pushed := decodeBody[syncPushResp](t, pushRes)

	// User B should receive the sync nudge for the shared project's cursor (and NOT the private project's cursor).
	evName, evData := readEvent()
	if evName != "sync" {
		t.Fatalf("expected SSE event 'sync', got %q (%s)", evName, evData)
	}
	expectedData := fmt.Sprintf(`{"cursor":%d}`, pushed.Results[1].SyncSeq)
	if evData != expectedData {
		t.Fatalf("SSE sync data = %s, want %s (shared project cursor only)", evData, expectedData)
	}
}

func TestSyncPushIsolatesInvalidMutationWithoutLosingValidTasks(t *testing.T) {
	t.Parallel()

	app := newTestApp(t, appOptions{publicURL: "http://localhost:8080"})
	userA, _ := setupTwoUsers(t, app)

	// Send one invalid (poison-pill) mutation followed by a valid task creation in the same batch.
	res := app.doJSON(t, userA, http.MethodPost, "/api/v1/sync/push", map[string]any{
		"mutations": []map[string]any{
			{
				"mutation_id": "mut-poison-missing-task",
				"type":        "task.delete",
				"entity_id":   "non-existent-task-id",
			},
			{
				"mutation_id": "mut-valid-after-poison",
				"type":        "task.upsert",
				"entity_id":   "task-must-survive",
				"title":       "Never lose this task",
			},
		},
	}, app.publicURL)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("sync push with isolated rejection status = %d, want 200", res.StatusCode)
	}
	pushed := decodeBody[syncPushResp](t, res)
	if len(pushed.Results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(pushed.Results))
	}
	if pushed.Results[0].Status != "rejected" || pushed.Results[0].Error == "" {
		t.Fatalf("expected first mutation rejected with error, got %+v", pushed.Results[0])
	}
	if pushed.Results[1].Status != "applied" {
		t.Fatalf("expected second mutation applied, got %+v", pushed.Results[1])
	}

	// Fresh read confirms the valid task survived in SQLite.
	getRes := app.doJSON(t, userA, http.MethodGet, "/api/v1/tasks/task-must-survive", nil, "")
	if getRes.StatusCode != http.StatusOK {
		t.Fatalf("GET task-must-survive status = %d, want 200", getRes.StatusCode)
	}
	got := decodeBody[struct{ Task taskJSON }](t, getRes).Task
	if got.Title != "Never lose this task" {
		t.Fatalf("unexpected task title: %q", got.Title)
	}
}
