package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"runtime/debug"
	"strings"

	"github.com/squiter/feitin/backend/internal/diplomat/mcp"
)

// ServeMCP runs a newline-delimited JSON-RPC 2.0 MCP server over stdio.
func ServeMCP(ctx context.Context, client *Client, in io.Reader, out io.Writer) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	enc := json.NewEncoder(out)
	server := mcp.Server{
		Version: cliVersion(),
		Execute: func(ctx context.Context, name string, args json.RawMessage) (any, error) {
			return executeMCPTool(ctx, client, name, args)
		},
	}

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var req mcp.Request
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			_ = enc.Encode(mcp.ErrorResponse(nil, &mcp.Error{Code: mcp.CodeParseError, Message: "parse error"}))
			continue
		}
		if req.IsNotification() {
			continue
		}
		if err := enc.Encode(server.Handle(ctx, req)); err != nil {
			return err
		}
	}
	return scanner.Err()
}

// cliVersion reports the module version recorded by `go install ...@version`.
func cliVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "(devel)" {
		return "dev"
	}
	return info.Main.Version
}

func executeMCPTool(ctx context.Context, client *Client, name string, rawArgs json.RawMessage) (any, error) {
	switch name {
	case "list_projects":
		return client.ListProjects(ctx)
	case "list_user_activity":
		return client.ListUserActivity(ctx)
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
		return client.ListTaskComments(ctx, taskID)
	case "create_task_comment":
		var args struct {
			TaskID string `json:"task_id"`
			CommentParams
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		taskID := strings.TrimSpace(args.TaskID)
		if taskID == "" {
			return nil, fmt.Errorf("task_id is required")
		}
		return client.CreateTaskComment(ctx, taskID, args.CommentParams)
	case "update_comment":
		var args struct {
			CommentID string `json:"comment_id"`
			CommentParams
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		commentID := strings.TrimSpace(args.CommentID)
		if commentID == "" {
			return nil, fmt.Errorf("comment_id is required")
		}
		return client.UpdateComment(ctx, commentID, args.CommentParams)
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
		if err := client.DeleteComment(ctx, commentID); err != nil {
			return nil, err
		}
		return map[string]any{"deleted": true, "comment_id": commentID}, nil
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
		return nil, mcp.ErrUnknownTool
	}
}
