package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type mcpTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func recurrenceInputSchema() map[string]any {
	return map[string]any{
		"type":        "object",
		"description": "Optional recurrence rule that advances due_date automatically when the task is completed.",
		"properties": map[string]any{
			"mode": map[string]any{
				"type":        "string",
				"enum":        []string{"fixed", "after_completion"},
				"description": "'fixed' anchors the next due_date to the scheduled date; 'after_completion' computes from the completion date.",
			},
			"unit": map[string]any{
				"type": "string",
				"enum": []string{"day", "week", "month", "year"},
			},
			"interval": map[string]any{
				"type":        "integer",
				"minimum":     1,
				"maximum":     365,
				"description": "Repeat every N units (1..365).",
			},
			"day_of_month": map[string]any{
				"type":        "integer",
				"minimum":     1,
				"maximum":     31,
				"description": "Optional day of month (1..31); only valid when unit is 'month'.",
			},
			"weekdays": map[string]any{
				"type":        "array",
				"items":       map[string]any{"type": "integer", "minimum": 0, "maximum": 6},
				"description": "Optional weekdays (0=Sunday .. 6=Saturday); only valid when unit is 'week'.",
			},
		},
		"required": []string{"mode", "unit", "interval"},
	}
}

func mcpTools() []mcpTool {
	return []mcpTool{
		{
			Name:        "list_projects",
			Description: "List all accessible Feitin projects/lists (personal and shared).",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			Name:        "create_project",
			Description: "Create a new Feitin project/list.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name":       map[string]any{"type": "string", "description": "Project name (1..100 characters)"},
					"visibility": map[string]any{"type": "string", "enum": []string{"personal", "shared"}, "description": "Defaults to 'personal'"},
					"color":      map[string]any{"type": "string", "description": "Optional hex color (e.g. #b362ff)"},
					"sort_order": map[string]any{"type": "integer", "description": "Optional manual sort order"},
				},
				"required": []string{"name"},
			},
		},
		{
			Name:        "update_project",
			Description: "Update an existing project's name, visibility, color, or sort order (owner only).",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_id": map[string]any{"type": "string"},
					"name":       map[string]any{"type": "string", "description": "Project name (1..100 characters)"},
					"visibility": map[string]any{"type": "string", "enum": []string{"personal", "shared"}},
					"color":      map[string]any{"type": "string", "description": "Optional hex color (e.g. #b362ff)"},
					"sort_order": map[string]any{"type": "integer"},
				},
				"required": []string{"project_id"},
			},
		},
		{
			Name:        "delete_project",
			Description: "Soft-delete a non-inbox project and its sections/tasks (owner only).",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"project_id": map[string]any{"type": "string"}},
				"required":   []string{"project_id"},
			},
		},
		{
			Name:        "list_sections",
			Description: "List active sections inside an accessible project.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"project_id": map[string]any{"type": "string"}},
				"required":   []string{"project_id"},
			},
		},
		{
			Name:        "create_section",
			Description: "Create a section inside an accessible project.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_id": map[string]any{"type": "string"},
					"name":       map[string]any{"type": "string", "description": "Section name (1..100 characters)"},
					"sort_order": map[string]any{"type": "integer", "description": "Optional manual sort order"},
				},
				"required": []string{"project_id", "name"},
			},
		},
		{
			Name:        "update_section",
			Description: "Rename or reorder an existing section.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"section_id": map[string]any{"type": "string"},
					"name":       map[string]any{"type": "string", "description": "Section name (1..100 characters)"},
					"sort_order": map[string]any{"type": "integer"},
				},
				"required": []string{"section_id"},
			},
		},
		{
			Name:        "delete_section",
			Description: "Soft-delete a section (its tasks remain in the project without a section).",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"section_id": map[string]any{"type": "string"}},
				"required":   []string{"section_id"},
			},
		},
		{
			Name:        "list_tasks",
			Description: "List tasks filtered by view ('today', 'inbox', 'upcoming') or project_id.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"view":              map[string]any{"type": "string", "enum": []string{"today", "inbox", "upcoming"}},
					"project_id":        map[string]any{"type": "string"},
					"include_completed": map[string]any{"type": "boolean"},
				},
			},
		},
		{
			Name:        "get_task",
			Description: "Fetch a single task by ID.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"task_id": map[string]any{"type": "string"}},
				"required":   []string{"task_id"},
			},
		},
		{
			Name:        "search_tasks",
			Description: "Search tasks by title, description, or @label text.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query":             map[string]any{"type": "string"},
					"include_completed": map[string]any{"type": "boolean"},
				},
				"required": []string{"query"},
			},
		},
		{
			Name:        "create_task",
			Description: "Create a new task in Feitin (defaults to Inbox when project_id is omitted).",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"title":         map[string]any{"type": "string"},
					"description":   map[string]any{"type": "string"},
					"project_id":    map[string]any{"type": "string"},
					"section_id":    map[string]any{"type": "string", "description": "Optional section ID belonging to the target project"},
					"due_date":      map[string]any{"type": "string", "description": "YYYY-MM-DD"},
					"due_time":      map[string]any{"type": "string", "description": "HH:MM (24h); requires due_date"},
					"deadline_date": map[string]any{"type": "string", "description": "YYYY-MM-DD hard deadline"},
					"recurrence":    recurrenceInputSchema(),
					"priority":      map[string]any{"type": "integer", "minimum": 1, "maximum": 4, "description": "1 (P1 highest) to 4 (P4 default)"},
					"labels":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"sort_order":    map[string]any{"type": "integer", "description": "Optional manual sort order"},
				},
				"required": []string{"title"},
			},
		},
		{
			Name:        "update_task",
			Description: "Update an existing task's title, description, project, section, due date/time, deadline, recurrence, priority, labels, or sort order.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"task_id":          map[string]any{"type": "string"},
					"title":            map[string]any{"type": "string"},
					"description":      map[string]any{"type": "string"},
					"project_id":       map[string]any{"type": "string"},
					"section_id":       map[string]any{"type": "string", "description": "Section ID belonging to the task's project"},
					"clear_section":    map[string]any{"type": "boolean", "description": "Remove the task from its current section"},
					"due_date":         map[string]any{"type": "string", "description": "YYYY-MM-DD"},
					"due_time":         map[string]any{"type": "string", "description": "HH:MM (24h), or empty string to clear time while keeping due_date"},
					"clear_due":        map[string]any{"type": "boolean", "description": "Clear both due_date and due_time"},
					"deadline_date":    map[string]any{"type": "string", "description": "YYYY-MM-DD hard deadline"},
					"clear_deadline":   map[string]any{"type": "boolean", "description": "Remove the task's hard deadline"},
					"recurrence":       recurrenceInputSchema(),
					"clear_recurrence": map[string]any{"type": "boolean", "description": "Remove the task's recurrence rule"},
					"priority":         map[string]any{"type": "integer", "minimum": 1, "maximum": 4, "description": "1 (P1 highest) to 4 (P4 default)"},
					"labels":           map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"sort_order":       map[string]any{"type": "integer"},
				},
				"required": []string{"task_id"},
			},
		},
		{
			Name:        "complete_task",
			Description: "Mark a task as completed (advances recurring tasks automatically).",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"task_id": map[string]any{"type": "string"}},
				"required":   []string{"task_id"},
			},
		},
		{
			Name:        "reopen_task",
			Description: "Reopen a previously completed task.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"task_id": map[string]any{"type": "string"}},
				"required":   []string{"task_id"},
			},
		},
		{
			Name:        "delete_task",
			Description: "Soft-delete a task by ID.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"task_id": map[string]any{"type": "string"}},
				"required":   []string{"task_id"},
			},
		},
		{
			Name:        "list_task_reminders",
			Description: "List scheduled reminders for a task.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"task_id": map[string]any{"type": "string"}},
				"required":   []string{"task_id"},
			},
		},
		{
			Name:        "create_task_reminder",
			Description: "Schedule a reminder for a task at a specific UTC timestamp.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"task_id":   map[string]any{"type": "string"},
					"remind_at": map[string]any{"type": "string", "description": "RFC3339 timestamp (e.g. 2026-06-15T12:00:00Z)"},
				},
				"required": []string{"task_id", "remind_at"},
			},
		},
		{
			Name:        "delete_reminder",
			Description: "Delete a scheduled reminder by ID.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"reminder_id": map[string]any{"type": "string"}},
				"required":   []string{"reminder_id"},
			},
		},
	}
}

// ServeMCP runs a newline-delimited JSON-RPC 2.0 MCP server over stdio.
func ServeMCP(ctx context.Context, client *Client, in io.Reader, out io.Writer) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	enc := json.NewEncoder(out)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			_ = enc.Encode(rpcResponse{
				JSONRPC: "2.0",
				Error:   &rpcError{Code: -32700, Message: "parse error"},
			})
			continue
		}

		// Notifications carry no id and expect no response.
		if len(req.ID) == 0 || string(req.ID) == "null" {
			continue
		}

		resp := handleMCPRequest(ctx, client, req)
		if err := enc.Encode(resp); err != nil {
			return err
		}
	}
	return scanner.Err()
}

func handleMCPRequest(ctx context.Context, client *Client, req rpcRequest) rpcResponse {
	switch req.Method {
	case "initialize":
		var initParams struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &initParams)
		negotiated := "2025-06-18"
		switch strings.TrimSpace(initParams.ProtocolVersion) {
		case "2025-06-18", "2025-03-26", "2024-11-05":
			negotiated = strings.TrimSpace(initParams.ProtocolVersion)
		}
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": negotiated,
				"capabilities": map[string]any{
					"tools": map[string]any{},
				},
				"serverInfo": map[string]any{
					"name":    "feitin",
					"version": "0.12.2",
				},
			},
		}
	case "ping":
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}
	case "tools/list":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{"tools": mcpTools()},
		}
	case "tools/call":
		var call struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &call); err != nil {
			return rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32602, Message: "invalid tools/call params"},
			}
		}
		payload, err := executeMCPTool(ctx, client, call.Name, call.Arguments)
		if err != nil {
			return rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result: map[string]any{
					"isError": true,
					"content": []map[string]any{{"type": "text", "text": err.Error()}},
				},
			}
		}
		encoded, _ := json.MarshalIndent(payload, "", "  ")
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"content": []map[string]any{{"type": "text", "text": string(encoded)}},
			},
		}
	default:
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: -32601, Message: fmt.Sprintf("method not found: %s", req.Method)},
		}
	}
}

func executeMCPTool(ctx context.Context, client *Client, name string, rawArgs json.RawMessage) (any, error) {
	if len(rawArgs) == 0 {
		rawArgs = json.RawMessage("{}")
	}
	switch name {
	case "list_projects":
		return client.ListProjects(ctx)
	case "create_project":
		var args CreateProjectParams
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		return client.CreateProject(ctx, args)
	case "update_project":
		var args struct {
			ProjectID string `json:"project_id"`
			UpdateProjectParams
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		projectID := strings.TrimSpace(args.ProjectID)
		if projectID == "" {
			return nil, fmt.Errorf("project_id is required")
		}
		return client.UpdateProject(ctx, projectID, args.UpdateProjectParams)
	case "delete_project":
		var args struct {
			ProjectID string `json:"project_id"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		projectID := strings.TrimSpace(args.ProjectID)
		if projectID == "" {
			return nil, fmt.Errorf("project_id is required")
		}
		if err := client.DeleteProject(ctx, projectID); err != nil {
			return nil, err
		}
		return map[string]any{"deleted": true, "project_id": projectID}, nil
	case "list_sections":
		var args struct {
			ProjectID string `json:"project_id"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		projectID := strings.TrimSpace(args.ProjectID)
		if projectID == "" {
			return nil, fmt.Errorf("project_id is required")
		}
		return client.ListSections(ctx, projectID)
	case "create_section":
		var args struct {
			ProjectID string `json:"project_id"`
			CreateSectionParams
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		projectID := strings.TrimSpace(args.ProjectID)
		if projectID == "" {
			return nil, fmt.Errorf("project_id is required")
		}
		return client.CreateSection(ctx, projectID, args.CreateSectionParams)
	case "update_section":
		var args struct {
			SectionID string `json:"section_id"`
			UpdateSectionParams
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		sectionID := strings.TrimSpace(args.SectionID)
		if sectionID == "" {
			return nil, fmt.Errorf("section_id is required")
		}
		return client.UpdateSection(ctx, sectionID, args.UpdateSectionParams)
	case "delete_section":
		var args struct {
			SectionID string `json:"section_id"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		sectionID := strings.TrimSpace(args.SectionID)
		if sectionID == "" {
			return nil, fmt.Errorf("section_id is required")
		}
		if err := client.DeleteSection(ctx, sectionID); err != nil {
			return nil, err
		}
		return map[string]any{"deleted": true, "section_id": sectionID}, nil
	case "list_tasks":
		var args struct {
			View             string `json:"view"`
			ProjectID        string `json:"project_id"`
			IncludeCompleted bool   `json:"include_completed"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		return client.ListTasks(ctx, args.View, args.ProjectID, args.IncludeCompleted)
	case "get_task":
		var args struct {
			TaskID string `json:"task_id"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		taskID := strings.TrimSpace(args.TaskID)
		if taskID == "" {
			return nil, fmt.Errorf("task_id is required")
		}
		return client.GetTask(ctx, taskID)
	case "search_tasks":
		var args struct {
			Query            string `json:"query"`
			IncludeCompleted bool   `json:"include_completed"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		return client.SearchTasks(ctx, args.Query, args.IncludeCompleted)
	case "create_task":
		var args CreateTaskParams
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		return client.CreateTask(ctx, args)
	case "update_task":
		var args struct {
			TaskID string `json:"task_id"`
			UpdateTaskParams
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		taskID := strings.TrimSpace(args.TaskID)
		if taskID == "" {
			return nil, fmt.Errorf("task_id is required")
		}
		return client.UpdateTask(ctx, taskID, args.UpdateTaskParams)
	case "complete_task":
		var args struct {
			TaskID string `json:"task_id"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		taskID := strings.TrimSpace(args.TaskID)
		if taskID == "" {
			return nil, fmt.Errorf("task_id is required")
		}
		return client.CompleteTask(ctx, taskID)
	case "reopen_task":
		var args struct {
			TaskID string `json:"task_id"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		taskID := strings.TrimSpace(args.TaskID)
		if taskID == "" {
			return nil, fmt.Errorf("task_id is required")
		}
		return client.ReopenTask(ctx, taskID)
	case "delete_task":
		var args struct {
			TaskID string `json:"task_id"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		taskID := strings.TrimSpace(args.TaskID)
		if taskID == "" {
			return nil, fmt.Errorf("task_id is required")
		}
		if err := client.DeleteTask(ctx, taskID); err != nil {
			return nil, err
		}
		return map[string]any{"deleted": true, "task_id": taskID}, nil
	case "list_task_reminders":
		var args struct {
			TaskID string `json:"task_id"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		taskID := strings.TrimSpace(args.TaskID)
		if taskID == "" {
			return nil, fmt.Errorf("task_id is required")
		}
		return client.ListTaskReminders(ctx, taskID)
	case "create_task_reminder":
		var args struct {
			TaskID string `json:"task_id"`
			CreateReminderParams
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		taskID := strings.TrimSpace(args.TaskID)
		if taskID == "" {
			return nil, fmt.Errorf("task_id is required")
		}
		return client.CreateTaskReminder(ctx, taskID, args.CreateReminderParams)
	case "delete_reminder":
		var args struct {
			ReminderID string `json:"reminder_id"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		reminderID := strings.TrimSpace(args.ReminderID)
		if reminderID == "" {
			return nil, fmt.Errorf("reminder_id is required")
		}
		if err := client.DeleteReminder(ctx, reminderID); err != nil {
			return nil, err
		}
		return map[string]any{"deleted": true, "reminder_id": reminderID}, nil
	default:
		return nil, fmt.Errorf("unknown tool: %s", name)
	}
}
