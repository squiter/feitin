package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestMCPToolsSchemaCoversClientWireStructs(t *testing.T) {
	t.Parallel()

	tools := make(map[string]mcpTool, len(mcpTools()))
	for _, tool := range mcpTools() {
		tools[tool.Name] = tool
	}

	checks := []struct {
		toolName string
		wireType reflect.Type
	}{
		{"create_project", reflect.TypeOf(CreateProjectParams{})},
		{"update_project", reflect.TypeOf(UpdateProjectParams{})},
		{"create_section", reflect.TypeOf(CreateSectionParams{})},
		{"update_section", reflect.TypeOf(UpdateSectionParams{})},
		{"create_task", reflect.TypeOf(CreateTaskParams{})},
		{"update_task", reflect.TypeOf(UpdateTaskParams{})},
		{"create_task_reminder", reflect.TypeOf(CreateReminderParams{})},
	}

	for _, tc := range checks {
		tool, ok := tools[tc.toolName]
		if !ok {
			t.Fatalf("missing MCP tool %q", tc.toolName)
		}
		props := tool.InputSchema["properties"].(map[string]any)
		for i := range tc.wireType.NumField() {
			tag := tc.wireType.Field(i).Tag.Get("json")
			name, _, _ := strings.Cut(tag, ",")
			if name == "" || name == "-" {
				continue
			}
			if _, exists := props[name]; !exists {
				t.Errorf("tool %q inputSchema.properties missing wire field %q from %s", tc.toolName, name, tc.wireType.Name())
			}
		}
	}

	recProps := recurrenceInputSchema()["properties"].(map[string]any)
	recType := reflect.TypeOf(RecurrenceRule{})
	for i := range recType.NumField() {
		name, _, _ := strings.Cut(recType.Field(i).Tag.Get("json"), ",")
		if _, exists := recProps[name]; !exists {
			t.Errorf("recurrenceInputSchema missing wire field %q from RecurrenceRule", name)
		}
	}
}

func TestServeMCPInitializeListAndCallTools(t *testing.T) {
	t.Parallel()

	var (
		gotCreate        CreateTaskParams
		gotUpdate        UpdateTaskParams
		gotCreateProject CreateProjectParams
		gotCreateSection CreateSectionParams
		gotReminder      CreateReminderParams
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer ftn_testtoken" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects":
			_, _ = w.Write([]byte(`{"projects":[{"id":"p1","name":"Inbox","visibility":"personal","is_inbox":true}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/projects":
			if err := json.NewDecoder(r.Body).Decode(&gotCreateProject); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"project":{"id":"p2","name":"Work","visibility":"personal","color":"#b362ff"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/projects/p2/sections":
			if err := json.NewDecoder(r.Body).Decode(&gotCreateSection); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"section":{"id":"s1","project_id":"p2","name":"Backlog","sort_order":1}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/tasks":
			if err := json.NewDecoder(r.Body).Decode(&gotCreate); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"task":{"id":"t1","project_id":"p2","section_id":"s1","title":"Buy coffee","description":"Single origin beans","priority":1,"labels":["home"],"recurrence":{"mode":"fixed","unit":"month","interval":6}}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/tasks":
			_, _ = w.Write([]byte(`{"tasks":[{"id":"t1","project_id":"p2","section_id":"s1","title":"Buy coffee","description":"Single origin beans","priority":1,"labels":["home"]}]}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/api/v1/tasks/t1":
			if err := json.NewDecoder(r.Body).Decode(&gotUpdate); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{"task":{"id":"t1","project_id":"p2","title":"Buy coffee","priority":1,"labels":["home"]}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/tasks/t1/reminders":
			if err := json.NewDecoder(r.Body).Decode(&gotReminder); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"reminder":{"id":"r1","task_id":"t1","remind_at":"2026-06-15T12:00:00Z"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client, err := NewClient(srv.URL, "ftn_testtoken")
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"create_project","arguments":{"name":"Work","color":"#b362ff"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"create_section","arguments":{"project_id":"p2","name":"Backlog","sort_order":1}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"create_task","arguments":{"title":"Buy coffee","description":"Single origin beans","project_id":"p2","section_id":"s1","priority":1,"labels":["home"],"recurrence":{"mode":"fixed","unit":"month","interval":6}}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"search_tasks","arguments":{"query":"origin"}}}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"update_task","arguments":{"task_id":"t1","clear_section":true,"clear_recurrence":true}}}`,
		`{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"create_task_reminder","arguments":{"task_id":"t1","remind_at":"2026-06-15T12:00:00Z"}}}`,
		`{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"delete_task","arguments":{"task_id":""}}}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	if err := ServeMCP(context.Background(), client, strings.NewReader(input), &out); err != nil {
		t.Fatalf("ServeMCP: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 9 {
		t.Fatalf("expected 9 JSON-RPC responses (notification skipped), got %d:\n%s", len(lines), out.String())
	}

	var listResp struct {
		Result struct {
			Tools []mcpTool `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[1]), &listResp); err != nil {
		t.Fatalf("unmarshal tools/list: %v", err)
	}
	if len(listResp.Result.Tools) != 19 {
		t.Fatalf("expected 19 MCP tools, got %d", len(listResp.Result.Tools))
	}

	if gotCreateProject.Name != "Work" || gotCreateProject.Color != "#b362ff" {
		t.Fatalf("create_project mismatch: %+v", gotCreateProject)
	}
	if gotCreateSection.Name != "Backlog" || gotCreateSection.SortOrder != 1 {
		t.Fatalf("create_section mismatch: %+v", gotCreateSection)
	}

	var createResp struct {
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[4]), &createResp); err != nil {
		t.Fatalf("unmarshal create_task response: %v", err)
	}
	if createResp.Result.IsError || len(createResp.Result.Content) == 0 {
		t.Fatalf("create_task returned error: %+v", createResp.Result)
	}
	var returnedTask Task
	if err := json.Unmarshal([]byte(createResp.Result.Content[0].Text), &returnedTask); err != nil {
		t.Fatalf("unmarshal create_task task payload: %v", err)
	}
	if returnedTask.Title != "Buy coffee" || returnedTask.SectionID == nil || *returnedTask.SectionID != "s1" || returnedTask.Recurrence == nil || returnedTask.Recurrence.Interval != 6 {
		t.Fatalf("unexpected create_task payload: %+v", returnedTask)
	}
	if gotCreate.SectionID == nil || *gotCreate.SectionID != "s1" || gotCreate.Recurrence == nil || gotCreate.Recurrence.Mode != "fixed" || gotCreate.Recurrence.Unit != "month" || gotCreate.Recurrence.Interval != 6 {
		t.Fatalf("create_task did not forward section_id/recurrence: %+v", gotCreate)
	}

	// search_tasks must match description too (parity with remote HTTP MCP).
	if !strings.Contains(lines[5], "Buy coffee") {
		t.Fatalf("search_tasks did not match description text: %s", lines[5])
	}

	if !gotUpdate.ClearSection || !gotUpdate.ClearRecurrence {
		t.Fatalf("update_task did not forward clear_section/clear_recurrence: %+v", gotUpdate)
	}
	if gotReminder.RemindAt != "2026-06-15T12:00:00Z" {
		t.Fatalf("create_task_reminder mismatch: %+v", gotReminder)
	}

	// Empty task_id guard returns isError=true instead of malformed API request.
	var emptyIDResp struct {
		Result struct {
			IsError bool `json:"isError"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[8]), &emptyIDResp); err != nil {
		t.Fatalf("unmarshal empty task_id response: %v", err)
	}
	if !emptyIDResp.Result.IsError {
		t.Fatalf("expected isError=true for empty task_id, got %s", lines[8])
	}
}
