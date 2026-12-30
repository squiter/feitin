package mcp

// Tool is one entry of the tools/list result.
type Tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

// RecurrenceInputSchema describes the recurrence argument of create_task and update_task.
func RecurrenceInputSchema() map[string]any {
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

func taskIDSchema() map[string]any {
	return map[string]any{"type": "string", "description": "Task ID or code (e.g. FED-01)"}
}

// Tools lists every tool served by both POST /api/v1/mcp and `feitin-cli mcp`.
func Tools() []Tool {
	return []Tool{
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
			Description: "Fetch a single task by ID or code (e.g. FED-01).",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"task_id": taskIDSchema()},
				"required":   []string{"task_id"},
			},
		},
		{
			Name:        "search_tasks",
			Description: "Search tasks by code, title, description, or @label text.",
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
					"recurrence":    RecurrenceInputSchema(),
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
					"task_id":          taskIDSchema(),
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
					"recurrence":       RecurrenceInputSchema(),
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
				"properties": map[string]any{"task_id": taskIDSchema()},
				"required":   []string{"task_id"},
			},
		},
		{
			Name:        "reopen_task",
			Description: "Reopen a previously completed task.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"task_id": taskIDSchema()},
				"required":   []string{"task_id"},
			},
		},
		{
			Name:        "delete_task",
			Description: "Soft-delete a task by ID.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"task_id": taskIDSchema()},
				"required":   []string{"task_id"},
			},
		},
		{
			Name:        "list_task_comments",
			Description: "List the comments on a task, oldest first.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"task_id": taskIDSchema()},
				"required":   []string{"task_id"},
			},
		},
		{
			Name:        "create_task_comment",
			Description: "Add a comment to a task, for example to log what was done.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"task_id": taskIDSchema(),
					"body":    map[string]any{"type": "string", "description": "Plain text (1..4000 characters)"},
				},
				"required": []string{"task_id", "body"},
			},
		},
		{
			Name:        "update_comment",
			Description: "Replace the text of a comment you wrote.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"comment_id": map[string]any{"type": "string"},
					"body":       map[string]any{"type": "string", "description": "Plain text (1..4000 characters)"},
				},
				"required": []string{"comment_id", "body"},
			},
		},
		{
			Name:        "delete_comment",
			Description: "Delete a comment you wrote.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"comment_id": map[string]any{"type": "string"}},
				"required":   []string{"comment_id"},
			},
		},
		{
			Name:        "list_task_reminders",
			Description: "List scheduled reminders for a task.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"task_id": taskIDSchema()},
				"required":   []string{"task_id"},
			},
		},
		{
			Name:        "create_task_reminder",
			Description: "Schedule a reminder for a task at a specific UTC timestamp.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"task_id":   taskIDSchema(),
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
		{
			Name: "list_user_activity",
			Description: "Admin only. List every user with last_seen_at (opened an app), last_token_use_at (CLI or MCP), " +
				"last_edit_at (synced edit from an app) and active_days_30d (days with synced edits in the last 30). " +
				"Logging out clears last_seen_at, so null means no data, not inactivity.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
	}
}
