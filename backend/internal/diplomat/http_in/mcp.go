package httpin

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/squiter/feitin/backend/internal/controllers"
	"github.com/squiter/feitin/backend/internal/diplomat/mcp"
	domainerrors "github.com/squiter/feitin/backend/internal/errors"
	"github.com/squiter/feitin/backend/internal/models"
)

func (s *Server) registerMCPRoutes() {
	s.mux.HandleFunc("POST /api/v1/mcp", s.requireAuth(s.handleMCP))
}

func (s *Server) handleMCP(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}

	var req mcp.Request
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusOK, mcp.ErrorResponse(nil, &mcp.Error{Code: mcp.CodeParseError, Message: "parse error"}))
		return
	}

	// JSON-RPC notifications return 202 Accepted with an empty body.
	if req.IsNotification() {
		w.WriteHeader(http.StatusAccepted)
		return
	}

	if rpcErr := validateMCPHeaders(r.Header, req); rpcErr != nil {
		writeJSON(w, http.StatusBadRequest, mcp.ErrorResponse(req.ID, rpcErr))
		return
	}

	server := mcp.Server{
		Version: s.opts.Version,
		Execute: func(ctx context.Context, name string, args json.RawMessage) (any, error) {
			return s.executeServerMCPTool(ctx, actor, name, args)
		},
	}
	resp := server.Handle(r.Context(), req)
	writeJSON(w, mcpHTTPStatus(req, resp), resp)
}

// mcpHTTPStatus maps protocol errors to the statuses required since 2026-07-28.
// Earlier revisions always answer 200.
func mcpHTTPStatus(req mcp.Request, resp mcp.Response) int {
	if resp.Error == nil || !req.IsStateless() {
		return http.StatusOK
	}
	if resp.Error.Code == mcp.CodeMethodNotFound {
		return http.StatusNotFound
	}
	return http.StatusBadRequest
}

// validateMCPHeaders rejects stateless requests whose mirrored headers are missing
// or disagree with the body. Handshake-era requests do not carry them.
func validateMCPHeaders(h http.Header, req mcp.Request) *mcp.Error {
	headerVersion := h.Get("MCP-Protocol-Version")
	bodyVersion := req.ProtocolVersion()
	// Versions are ISO dates, so they order lexically.
	if !req.IsStateless() && headerVersion < mcp.ProtocolVersion {
		return nil
	}
	if bodyVersion == "" {
		return &mcp.Error{Code: mcp.CodeInvalidParams, Message: "missing _meta field io.modelcontextprotocol/protocolVersion"}
	}
	if headerVersion != bodyVersion {
		return mcpHeaderMismatch("MCP-Protocol-Version")
	}
	if h.Get("Mcp-Method") != req.Method {
		return mcpHeaderMismatch("Mcp-Method")
	}
	if req.Method == "tools/call" {
		var params struct {
			Name string `json:"name"`
		}
		_ = json.Unmarshal(req.Params, &params)
		name, err := decodeMCPHeaderValue(h.Get("Mcp-Name"))
		if err != nil || name == "" || name != params.Name {
			return mcpHeaderMismatch("Mcp-Name")
		}
	}
	return nil
}

func mcpHeaderMismatch(header string) *mcp.Error {
	return &mcp.Error{
		Code:    mcp.CodeHeaderMismatch,
		Message: fmt.Sprintf("Header mismatch: %s is missing or does not match the request body", header),
	}
}

// decodeMCPHeaderValue unwraps the =?base64?...?= form used for non-ASCII values.
func decodeMCPHeaderValue(value string) (string, error) {
	encoded, ok := strings.CutPrefix(value, "=?base64?")
	if !ok {
		return value, nil
	}
	encoded, ok = strings.CutSuffix(encoded, "?=")
	if !ok {
		return "", fmt.Errorf("unterminated base64 header value")
	}
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	return string(decoded), err
}

func (s *Server) executeServerMCPTool(ctx context.Context, actor models.User, name string, rawArgs json.RawMessage) (any, error) {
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

	case "list_user_activity":
		users, err := controllers.ListUsers(ctx, actor, s.opts.AuthDeps)
		if err != nil {
			return nil, err
		}
		return userActivityToWire(users), nil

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
			if q == "" || strings.Contains(strings.ToLower(t.Code+" "+t.Title+" "+t.Description+" "+strings.Join(t.Labels, " ")), q) {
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

	case "list_task_comments":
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
		comments, err := controllers.ListTaskComments(ctx, actor, taskID, s.opts.TaskDeps)
		if err != nil {
			return nil, err
		}
		return commentModelsToWire(comments), nil

	case "create_task_comment":
		var args struct {
			TaskID string `json:"task_id"`
			commentRequestWire
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		taskID := strings.TrimSpace(args.TaskID)
		if taskID == "" {
			return nil, fmt.Errorf("task_id is required")
		}
		comment, err := controllers.CreateComment(ctx, actor, taskID, args.Body, s.opts.TaskDeps)
		if err != nil {
			return nil, err
		}
		return commentModelToWire(comment), nil

	case "update_comment":
		var args struct {
			CommentID string `json:"comment_id"`
			commentRequestWire
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		commentID := strings.TrimSpace(args.CommentID)
		if commentID == "" {
			return nil, fmt.Errorf("comment_id is required")
		}
		comment, err := controllers.UpdateComment(ctx, actor, commentID, args.Body, s.opts.TaskDeps)
		if err != nil {
			return nil, err
		}
		return commentModelToWire(comment), nil

	case "delete_comment":
		var args struct {
			CommentID string `json:"comment_id"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		commentID := strings.TrimSpace(args.CommentID)
		if commentID == "" {
			return nil, fmt.Errorf("comment_id is required")
		}
		if err := controllers.DeleteComment(ctx, actor, commentID, s.opts.TaskDeps); err != nil {
			return nil, err
		}
		return map[string]any{"deleted": true, "comment_id": commentID}, nil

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
		return nil, mcp.ErrUnknownTool
	}
}
