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

func serverMCPTools() []mcpToolDef {
	return []mcpToolDef{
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
			ver = "0.12.2"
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

	case "create_project":
		var args createProjectRequestWire
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		project, err := controllers.CreateProject(ctx, actor, models.CreateProjectInput{
			Name:       args.Name,
			Visibility: models.ProjectVisibility(args.Visibility),
			Color:      args.Color,
			SortOrder:  args.SortOrder,
		}, s.opts.TaskDeps)
		if err != nil {
			return nil, err
		}
		return projectModelToWire(project), nil

	case "update_project":
		var args struct {
			ProjectID string `json:"project_id"`
			updateProjectRequestWire
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		projectID := strings.TrimSpace(args.ProjectID)
		if projectID == "" {
			return nil, fmt.Errorf("project_id is required")
		}
		var maybeVis *models.ProjectVisibility
		if args.Visibility != nil {
			v := models.ProjectVisibility(*args.Visibility)
			maybeVis = &v
		}
		project, err := controllers.UpdateProject(ctx, actor, projectID, models.UpdateProjectInput{
			MaybeName:       args.Name,
			MaybeVisibility: maybeVis,
			MaybeColor:      args.Color,
			MaybeSortOrder:  args.SortOrder,
		}, s.opts.TaskDeps)
		if err != nil {
			return nil, err
		}
		return projectModelToWire(project), nil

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
		if err := controllers.DeleteProject(ctx, actor, projectID, s.opts.TaskDeps); err != nil {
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
		sections, err := controllers.ListSections(ctx, actor, projectID, s.opts.TaskDeps)
		if err != nil {
			return nil, err
		}
		out := make([]sectionWire, 0, len(sections))
		for _, sec := range sections {
			out = append(out, sectionModelToWire(sec))
		}
		return out, nil

	case "create_section":
		var args struct {
			ProjectID string `json:"project_id"`
			createSectionRequestWire
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		projectID := strings.TrimSpace(args.ProjectID)
		if projectID == "" {
			return nil, fmt.Errorf("project_id is required")
		}
		section, err := controllers.CreateSection(ctx, actor, models.CreateSectionInput{
			ProjectID: projectID,
			Name:      args.Name,
			SortOrder: args.SortOrder,
		}, s.opts.TaskDeps)
		if err != nil {
			return nil, err
		}
		return sectionModelToWire(section), nil

	case "update_section":
		var args struct {
			SectionID string `json:"section_id"`
			updateSectionRequestWire
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		sectionID := strings.TrimSpace(args.SectionID)
		if sectionID == "" {
			return nil, fmt.Errorf("section_id is required")
		}
		section, err := controllers.UpdateSection(ctx, actor, sectionID, models.UpdateSectionInput{
			MaybeName:      args.Name,
			MaybeSortOrder: args.SortOrder,
		}, s.opts.TaskDeps)
		if err != nil {
			return nil, err
		}
		return sectionModelToWire(section), nil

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
		if err := controllers.DeleteSection(ctx, actor, sectionID, s.opts.TaskDeps); err != nil {
			return nil, err
		}
		return map[string]any{"deleted": true, "section_id": sectionID}, nil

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
		task, err := controllers.GetTask(ctx, actor, taskID, s.opts.TaskDeps)
		if err != nil {
			return nil, err
		}
		return taskModelToWire(task), nil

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
		taskID := strings.TrimSpace(args.TaskID)
		if taskID == "" {
			return nil, fmt.Errorf("task_id is required")
		}
		task, err := controllers.UpdateTask(ctx, actor, taskID, models.UpdateTaskInput{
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
		taskID := strings.TrimSpace(args.TaskID)
		if taskID == "" {
			return nil, fmt.Errorf("task_id is required")
		}
		task, err := controllers.CompleteTask(ctx, actor, taskID, s.opts.TaskDeps)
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
		taskID := strings.TrimSpace(args.TaskID)
		if taskID == "" {
			return nil, fmt.Errorf("task_id is required")
		}
		task, err := controllers.ReopenTask(ctx, actor, taskID, s.opts.TaskDeps)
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
		taskID := strings.TrimSpace(args.TaskID)
		if taskID == "" {
			return nil, fmt.Errorf("task_id is required")
		}
		if err := controllers.DeleteTask(ctx, actor, taskID, s.opts.TaskDeps); err != nil {
			return nil, err
		}
		return map[string]any{"deleted": true, "task_id": taskID}, nil

	case "list_task_reminders":
		if s.opts.ReminderDeps.Store == nil {
			return nil, fmt.Errorf("reminders are not enabled")
		}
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
		reminders, err := controllers.ListTaskReminders(ctx, actor, taskID, s.opts.ReminderDeps)
		if err != nil {
			return nil, err
		}
		out := make([]reminderWire, 0, len(reminders))
		for _, rem := range reminders {
			out = append(out, reminderModelToWire(rem))
		}
		return out, nil

	case "create_task_reminder":
		if s.opts.ReminderDeps.Store == nil {
			return nil, fmt.Errorf("reminders are not enabled")
		}
		var args struct {
			TaskID string `json:"task_id"`
			createReminderRequestWire
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		taskID := strings.TrimSpace(args.TaskID)
		if taskID == "" {
			return nil, fmt.Errorf("task_id is required")
		}
		rem, err := controllers.CreateReminder(ctx, actor, taskID, args.RemindAt, s.opts.ReminderDeps)
		if err != nil {
			return nil, err
		}
		return reminderModelToWire(rem), nil

	case "delete_reminder":
		if s.opts.ReminderDeps.Store == nil {
			return nil, fmt.Errorf("reminders are not enabled")
		}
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
		if err := controllers.DeleteReminder(ctx, actor, reminderID, s.opts.ReminderDeps); err != nil {
			return nil, err
		}
		return map[string]any{"deleted": true, "reminder_id": reminderID}, nil

	default:
		return nil, fmt.Errorf("unknown tool: %s", name)
	}
}
