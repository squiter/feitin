package httpin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/squiter/feitin/backend/internal/controllers"
	domainerrors "github.com/squiter/feitin/backend/internal/errors"
	"github.com/squiter/feitin/backend/internal/models"
)

type mcpRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type mcpRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *mcpRPCError    `json:"error,omitempty"`
}

type mcpRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type mcpToolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func (s *Server) registerMCPRoutes() {
	s.mux.HandleFunc("POST /api/v1/mcp", s.requireAuth(s.handleMCP))
}

func serverMCPTools() []mcpToolDef {
	return []mcpToolDef{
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
			Description: "Update an existing task's title, description, due date/time, deadline, priority, labels, or project.",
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

func (s *Server) handleMCP(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}

	var req mcpRPCRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusOK, mcpRPCResponse{
			JSONRPC: "2.0",
			Error:   &mcpRPCError{Code: -32700, Message: "parse error"},
		})
		return
	}

	// Streamable HTTP MCP: JSON-RPC notifications (no id) return 202 Accepted with empty body.
	if len(req.ID) == 0 || string(req.ID) == "null" {
		w.WriteHeader(http.StatusAccepted)
		return
	}

	switch req.Method {
	case "initialize":
		ver := strings.TrimSpace(s.opts.Version)
		if ver == "" {
			ver = "0.11.0"
		}
		var initParams struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &initParams)
		negotiated := negotiateMCPProtocolVersion(initParams.ProtocolVersion)
		writeJSON(w, http.StatusOK, mcpRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": negotiated,
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]any{"name": "feitin", "version": ver},
			},
		})
	case "ping":
		writeJSON(w, http.StatusOK, mcpRPCResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}})
	case "tools/list":
		writeJSON(w, http.StatusOK, mcpRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{"tools": serverMCPTools()},
		})
	case "tools/call":
		var call struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &call); err != nil {
			writeJSON(w, http.StatusOK, mcpRPCResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &mcpRPCError{Code: -32602, Message: "invalid tools/call params"},
			})
			return
		}
		payload, err := s.executeServerMCPTool(r.Context(), actor, call.Name, call.Arguments)
		if err != nil {
			writeJSON(w, http.StatusOK, mcpRPCResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result: map[string]any{
					"isError": true,
					"content": []map[string]any{{"type": "text", "text": err.Error()}},
				},
			})
			return
		}
		encoded, _ := json.MarshalIndent(payload, "", "  ")
		writeJSON(w, http.StatusOK, mcpRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"content": []map[string]any{{"type": "text", "text": string(encoded)}},
			},
		})
	default:
		writeJSON(w, http.StatusOK, mcpRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &mcpRPCError{Code: -32601, Message: fmt.Sprintf("method not found: %s", req.Method)},
		})
	}
}

func negotiateMCPProtocolVersion(requested string) string {
	switch strings.TrimSpace(requested) {
	case "2025-06-18", "2025-03-26", "2024-11-05":
		return strings.TrimSpace(requested)
	default:
		return "2025-06-18"
	}
}

func (s *Server) executeServerMCPTool(ctx context.Context, actor models.User, name string, rawArgs json.RawMessage) (any, error) {
	if len(rawArgs) == 0 {
		rawArgs = json.RawMessage("{}")
	}
	switch name {
	case "list_projects":
		projects, err := controllers.ListProjects(ctx, actor, s.opts.TaskDeps)
		if err != nil {
			return nil, err
		}
		out := make([]projectWire, 0, len(projects))
		for _, p := range projects {
			out = append(out, projectModelToWire(p))
		}
		return out, nil

	case "list_tasks":
		var args struct {
			View             string  `json:"view"`
			ProjectID        *string `json:"project_id"`
			IncludeCompleted bool    `json:"include_completed"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		tasks, err := controllers.ListTasks(ctx, actor, models.ListTasksFilter{
			View:             args.View,
			MaybeProjectID:   args.ProjectID,
			IncludeCompleted: args.IncludeCompleted,
		}, s.opts.TaskDeps)
		if err != nil {
			return nil, err
		}
		out := make([]taskWire, 0, len(tasks))
		for _, t := range tasks {
			out = append(out, taskModelToWire(t))
		}
		return out, nil

	case "search_tasks":
		var args struct {
			Query            string `json:"query"`
			IncludeCompleted bool   `json:"include_completed"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		tasks, err := controllers.ListTasks(ctx, actor, models.ListTasksFilter{
			IncludeCompleted: args.IncludeCompleted,
		}, s.opts.TaskDeps)
		if err != nil {
			return nil, err
		}
		q := strings.ToLower(strings.TrimSpace(args.Query))
		out := make([]taskWire, 0)
		for _, t := range tasks {
			if q == "" || strings.Contains(strings.ToLower(t.Title+" "+t.Description+" "+strings.Join(t.Labels, " ")), q) {
				out = append(out, taskModelToWire(t))
			}
		}
		return out, nil

	case "create_task":
		var args createTaskRequestWire
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		task, err := controllers.CreateTask(ctx, actor, models.CreateTaskInput{
			MaybeProjectID:  args.ProjectID,
			MaybeSectionID:  args.SectionID,
			Title:           args.Title,
			Description:     args.Description,
			Priority:        args.Priority,
			Labels:          args.Labels,
			MaybeDueDate:    args.DueDate,
			MaybeDueTime:    args.DueTime,
			MaybeDeadline:   args.DeadlineDate,
			MaybeRecurrence: recurrenceWireToModel(args.Recurrence),
			SortOrder:       args.SortOrder,
		}, s.opts.TaskDeps)
		if err != nil {
			return nil, err
		}
		return taskModelToWire(task), nil

	case "update_task":
		var args struct {
			TaskID string `json:"task_id"`
			updateTaskRequestWire
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		task, err := controllers.UpdateTask(ctx, actor, strings.TrimSpace(args.TaskID), models.UpdateTaskInput{
			MaybeProjectID:   args.ProjectID,
			MaybeSectionID:   args.SectionID,
			ClearSection:     args.ClearSection,
			MaybeTitle:       args.Title,
			MaybeDescription: args.Description,
			MaybePriority:    args.Priority,
			MaybeLabels:      args.Labels,
			MaybeDueDate:     args.DueDate,
			MaybeDueTime:     args.DueTime,
			ClearDue:         args.ClearDue,
			MaybeDeadline:    args.DeadlineDate,
			ClearDeadline:    args.ClearDeadline,
			MaybeRecurrence:  recurrenceWireToModel(args.Recurrence),
			ClearRecurrence:  args.ClearRecurrence,
			MaybeSortOrder:   args.SortOrder,
		}, s.opts.TaskDeps)
		if err != nil {
			return nil, err
		}
		return taskModelToWire(task), nil

	case "complete_task":
		var args struct {
			TaskID string `json:"task_id"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		task, err := controllers.CompleteTask(ctx, actor, strings.TrimSpace(args.TaskID), s.opts.TaskDeps)
		if err != nil {
			return nil, err
		}
		return taskModelToWire(task), nil

	case "reopen_task":
		var args struct {
			TaskID string `json:"task_id"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		task, err := controllers.ReopenTask(ctx, actor, strings.TrimSpace(args.TaskID), s.opts.TaskDeps)
		if err != nil {
			return nil, err
		}
		return taskModelToWire(task), nil

	case "delete_task":
		var args struct {
			TaskID string `json:"task_id"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		if err := controllers.DeleteTask(ctx, actor, strings.TrimSpace(args.TaskID), s.opts.TaskDeps); err != nil {
			return nil, err
		}
		return map[string]any{"deleted": true, "task_id": args.TaskID}, nil

	default:
		return nil, fmt.Errorf("unknown tool: %s", name)
	}
}
