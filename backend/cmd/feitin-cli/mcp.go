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

func mcpTools() []mcpTool {
	return []mcpTool{
		{
			Name:        "list_projects",
			Description: "List all accessible Feitin projects/lists (personal and shared).",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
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
			Name:        "search_tasks",
			Description: "Search tasks by title or @label text.",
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
					"due_date":      map[string]any{"type": "string", "description": "YYYY-MM-DD"},
					"due_time":      map[string]any{"type": "string", "description": "HH:MM (24h)"},
					"deadline_date": map[string]any{"type": "string", "description": "YYYY-MM-DD hard deadline"},
					"priority":      map[string]any{"type": "integer", "minimum": 1, "maximum": 4},
					"labels":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
				},
				"required": []string{"title"},
			},
		},
		{
			Name:        "update_task",
			Description: "Update an existing task's title, due date/time, priority, labels, or project.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"task_id":        map[string]any{"type": "string"},
					"title":          map[string]any{"type": "string"},
					"description":    map[string]any{"type": "string"},
					"project_id":     map[string]any{"type": "string"},
					"due_date":       map[string]any{"type": "string", "description": "YYYY-MM-DD"},
					"due_time":       map[string]any{"type": "string", "description": "HH:MM (24h)"},
					"clear_due":      map[string]any{"type": "boolean"},
					"deadline_date":  map[string]any{"type": "string", "description": "YYYY-MM-DD hard deadline"},
					"clear_deadline": map[string]any{"type": "boolean"},
					"priority":       map[string]any{"type": "integer", "minimum": 1, "maximum": 4},
					"labels":         map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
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
					"version": "0.11.0",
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
		if strings.TrimSpace(args.TaskID) == "" {
			return nil, fmt.Errorf("task_id is required")
		}
		return client.UpdateTask(ctx, args.TaskID, args.UpdateTaskParams)
	case "complete_task":
		var args struct {
			TaskID string `json:"task_id"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		return client.CompleteTask(ctx, args.TaskID)
	case "reopen_task":
		var args struct {
			TaskID string `json:"task_id"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		return client.ReopenTask(ctx, args.TaskID)
	case "delete_task":
		var args struct {
			TaskID string `json:"task_id"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		if err := client.DeleteTask(ctx, args.TaskID); err != nil {
			return nil, err
		}
		return map[string]any{"deleted": true, "task_id": args.TaskID}, nil
	default:
		return nil, fmt.Errorf("unknown tool: %s", name)
	}
}
