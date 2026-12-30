package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client talks to a Feitin server using a Personal Access Token (Bearer ftn_...).
type Client struct {
	BaseURL    string
	Token      string
	HTTPClient *http.Client
}

type User struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
	Scope       string `json:"scope"`
}

type UserActivity struct {
	User
	CreatedAt      string  `json:"created_at"`
	LastSeenAt     *string `json:"last_seen_at"`
	LastTokenUseAt *string `json:"last_token_use_at"`
	LastEditAt     *string `json:"last_edit_at"`
	ActiveDays30   int     `json:"active_days_30d"`
}

type Project struct {
	ID          string `json:"id"`
	OwnerUserID string `json:"owner_user_id,omitempty"`
	Name        string `json:"name"`
	Visibility  string `json:"visibility"`
	IsInbox     bool   `json:"is_inbox"`
	Color       string `json:"color"`
	SortOrder   int    `json:"sort_order,omitempty"`
	CreatedAt   string `json:"created_at,omitempty"`
	UpdatedAt   string `json:"updated_at,omitempty"`
}

type CreateProjectParams struct {
	Name       string `json:"name"`
	Visibility string `json:"visibility,omitempty"`
	Color      string `json:"color,omitempty"`
	SortOrder  int    `json:"sort_order,omitempty"`
}

type UpdateProjectParams struct {
	Name       *string `json:"name,omitempty"`
	Visibility *string `json:"visibility,omitempty"`
	Color      *string `json:"color,omitempty"`
	SortOrder  *int    `json:"sort_order,omitempty"`
}

type Section struct {
	ID        string `json:"id"`
	ProjectID string `json:"project_id"`
	Name      string `json:"name"`
	SortOrder int    `json:"sort_order"`
	CreatedAt string `json:"created_at,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

type CreateSectionParams struct {
	Name      string `json:"name"`
	SortOrder int    `json:"sort_order,omitempty"`
}

type UpdateSectionParams struct {
	Name      *string `json:"name,omitempty"`
	SortOrder *int    `json:"sort_order,omitempty"`
}

type RecurrenceRule struct {
	Mode       string `json:"mode"`
	Unit       string `json:"unit"`
	Interval   int    `json:"interval"`
	DayOfMonth *int   `json:"day_of_month,omitempty"`
	Weekdays   []int  `json:"weekdays,omitempty"`
}

type Task struct {
	ID              string          `json:"id"`
	Code            string          `json:"code,omitempty"`
	ProjectID       string          `json:"project_id"`
	SectionID       *string         `json:"section_id,omitempty"`
	CreatedByUserID string          `json:"created_by_user_id,omitempty"`
	Title           string          `json:"title"`
	Description     string          `json:"description,omitempty"`
	Priority        int             `json:"priority"`
	Labels          []string        `json:"labels"`
	DueDate         *string         `json:"due_date,omitempty"`
	DueTime         *string         `json:"due_time,omitempty"`
	DeadlineDate    *string         `json:"deadline_date,omitempty"`
	Recurrence      *RecurrenceRule `json:"recurrence,omitempty"`
	CompletedAt     *string         `json:"completed_at,omitempty"`
	SortOrder       int             `json:"sort_order,omitempty"`
	CreatedAt       string          `json:"created_at,omitempty"`
	UpdatedAt       string          `json:"updated_at,omitempty"`
}

type CreateTaskParams struct {
	Title        string          `json:"title"`
	Description  string          `json:"description,omitempty"`
	ProjectID    *string         `json:"project_id,omitempty"`
	SectionID    *string         `json:"section_id,omitempty"`
	DueDate      *string         `json:"due_date,omitempty"`
	DueTime      *string         `json:"due_time,omitempty"`
	DeadlineDate *string         `json:"deadline_date,omitempty"`
	Recurrence   *RecurrenceRule `json:"recurrence,omitempty"`
	Priority     int             `json:"priority,omitempty"`
	Labels       []string        `json:"labels,omitempty"`
	SortOrder    int             `json:"sort_order,omitempty"`
}

type UpdateTaskParams struct {
	Title           *string         `json:"title,omitempty"`
	Description     *string         `json:"description,omitempty"`
	ProjectID       *string         `json:"project_id,omitempty"`
	SectionID       *string         `json:"section_id,omitempty"`
	ClearSection    bool            `json:"clear_section,omitempty"`
	DueDate         *string         `json:"due_date,omitempty"`
	DueTime         *string         `json:"due_time,omitempty"`
	ClearDue        bool            `json:"clear_due,omitempty"`
	DeadlineDate    *string         `json:"deadline_date,omitempty"`
	ClearDeadline   bool            `json:"clear_deadline,omitempty"`
	Recurrence      *RecurrenceRule `json:"recurrence,omitempty"`
	ClearRecurrence bool            `json:"clear_recurrence,omitempty"`
	Priority        *int            `json:"priority,omitempty"`
	Labels          *[]string       `json:"labels,omitempty"`
	SortOrder       *int            `json:"sort_order,omitempty"`
}

type Reminder struct {
	ID        string  `json:"id"`
	TaskID    string  `json:"task_id"`
	RemindAt  string  `json:"remind_at"`
	SentAt    *string `json:"sent_at,omitempty"`
	CreatedAt string  `json:"created_at,omitempty"`
}

type Comment struct {
	ID           string  `json:"id"`
	TaskID       string  `json:"task_id"`
	AuthorUserID *string `json:"author_user_id,omitempty"`
	AuthorName   string  `json:"author_name"`
	Body         string  `json:"body"`
	CreatedAt    string  `json:"created_at"`
	UpdatedAt    string  `json:"updated_at"`
}

type CommentParams struct {
	Body string `json:"body"`
}

type CreateReminderParams struct {
	RemindAt string `json:"remind_at"`
}

func NewClient(baseURL, token string) (*Client, error) {
	u := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if u == "" {
		return nil, fmt.Errorf("FEITIN_URL is required (e.g. https://feitin.example.com)")
	}
	t := strings.TrimSpace(token)
	if t == "" {
		return nil, fmt.Errorf("FEITIN_TOKEN is required (generate one in Settings -> Tokens de API)")
	}
	return &Client{
		BaseURL:    u,
		Token:      t,
		HTTPClient: &http.Client{Timeout: 20 * time.Second},
	}, nil
}

func (c *Client) doJSON(ctx context.Context, method, path string, reqBody any, dst any) error {
	var bodyReader io.Reader
	if reqBody != nil {
		b, err := json.Marshal(reqBody)
		if err != nil {
			return fmt.Errorf("marshal request: %w", err)
		}
		bodyReader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, bodyReader)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	httpClient := c.HTTPClient
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("request %s %s: %w", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 400 {
		var apiErr struct {
			Error string `json:"error"`
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		if json.Unmarshal(raw, &apiErr) == nil && apiErr.Error != "" {
			return fmt.Errorf("feitin API %d: %s", resp.StatusCode, apiErr.Error)
		}
		return fmt.Errorf("feitin API %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	if dst != nil && resp.StatusCode != http.StatusNoContent {
		if err := json.NewDecoder(resp.Body).Decode(dst); err != nil {
			return fmt.Errorf("decode response: %w", err)
		}
	}
	return nil
}

func (c *Client) Me(ctx context.Context) (User, error) {
	var resp struct {
		User User `json:"user"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/api/v1/auth/me", nil, &resp); err != nil {
		return User{}, err
	}
	return resp.User, nil
}

func (c *Client) ListUserActivity(ctx context.Context) ([]UserActivity, error) {
	var resp struct {
		Users []UserActivity `json:"users"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/api/v1/admin/users", nil, &resp); err != nil {
		return nil, err
	}
	return resp.Users, nil
}

func (c *Client) ListProjects(ctx context.Context) ([]Project, error) {
	var resp struct {
		Projects []Project `json:"projects"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/api/v1/projects", nil, &resp); err != nil {
		return nil, err
	}
	return resp.Projects, nil
}

func (c *Client) CreateProject(ctx context.Context, params CreateProjectParams) (Project, error) {
	var resp struct {
		Project Project `json:"project"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "/api/v1/projects", params, &resp); err != nil {
		return Project{}, err
	}
	return resp.Project, nil
}

func (c *Client) UpdateProject(ctx context.Context, projectID string, params UpdateProjectParams) (Project, error) {
	var resp struct {
		Project Project `json:"project"`
	}
	if err := c.doJSON(ctx, http.MethodPatch, "/api/v1/projects/"+url.PathEscape(projectID), params, &resp); err != nil {
		return Project{}, err
	}
	return resp.Project, nil
}

func (c *Client) DeleteProject(ctx context.Context, projectID string) error {
	return c.doJSON(ctx, http.MethodDelete, "/api/v1/projects/"+url.PathEscape(projectID), nil, nil)
}

func (c *Client) ListSections(ctx context.Context, projectID string) ([]Section, error) {
	var resp struct {
		Sections []Section `json:"sections"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/api/v1/projects/"+url.PathEscape(projectID)+"/sections", nil, &resp); err != nil {
		return nil, err
	}
	return resp.Sections, nil
}

func (c *Client) CreateSection(ctx context.Context, projectID string, params CreateSectionParams) (Section, error) {
	var resp struct {
		Section Section `json:"section"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "/api/v1/projects/"+url.PathEscape(projectID)+"/sections", params, &resp); err != nil {
		return Section{}, err
	}
	return resp.Section, nil
}

func (c *Client) UpdateSection(ctx context.Context, sectionID string, params UpdateSectionParams) (Section, error) {
	var resp struct {
		Section Section `json:"section"`
	}
	if err := c.doJSON(ctx, http.MethodPatch, "/api/v1/sections/"+url.PathEscape(sectionID), params, &resp); err != nil {
		return Section{}, err
	}
	return resp.Section, nil
}

func (c *Client) DeleteSection(ctx context.Context, sectionID string) error {
	return c.doJSON(ctx, http.MethodDelete, "/api/v1/sections/"+url.PathEscape(sectionID), nil, nil)
}

func (c *Client) ResolveProjectID(ctx context.Context, idOrName string) (string, error) {
	q := strings.TrimSpace(idOrName)
	if q == "" {
		return "", nil
	}
	projects, err := c.ListProjects(ctx)
	if err != nil {
		return "", err
	}
	for _, p := range projects {
		if p.ID == q {
			return p.ID, nil
		}
	}
	lower := strings.ToLower(q)
	for _, p := range projects {
		if strings.ToLower(p.Name) == lower {
			return p.ID, nil
		}
	}
	return "", fmt.Errorf("project %q not found", idOrName)
}

func (c *Client) ListTasks(ctx context.Context, view, projectID string, includeCompleted bool) ([]Task, error) {
	params := url.Values{}
	if strings.TrimSpace(view) != "" {
		params.Set("view", strings.TrimSpace(view))
	}
	if strings.TrimSpace(projectID) != "" {
		params.Set("project_id", strings.TrimSpace(projectID))
	}
	if includeCompleted {
		params.Set("include_completed", "true")
	}
	path := "/api/v1/tasks"
	if encoded := params.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var resp struct {
		Tasks []Task `json:"tasks"`
	}
	if err := c.doJSON(ctx, http.MethodGet, path, nil, &resp); err != nil {
		return nil, err
	}
	return resp.Tasks, nil
}

func (c *Client) GetTask(ctx context.Context, taskID string) (Task, error) {
	var resp struct {
		Task Task `json:"task"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/api/v1/tasks/"+url.PathEscape(taskID), nil, &resp); err != nil {
		return Task{}, err
	}
	return resp.Task, nil
}

func (c *Client) CreateTask(ctx context.Context, params CreateTaskParams) (Task, error) {
	var resp struct {
		Task Task `json:"task"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "/api/v1/tasks", params, &resp); err != nil {
		return Task{}, err
	}
	return resp.Task, nil
}

func (c *Client) UpdateTask(ctx context.Context, taskID string, params UpdateTaskParams) (Task, error) {
	var resp struct {
		Task Task `json:"task"`
	}
	if err := c.doJSON(ctx, http.MethodPatch, "/api/v1/tasks/"+url.PathEscape(taskID), params, &resp); err != nil {
		return Task{}, err
	}
	return resp.Task, nil
}

func (c *Client) CompleteTask(ctx context.Context, taskID string) (Task, error) {
	var resp struct {
		Task Task `json:"task"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "/api/v1/tasks/"+url.PathEscape(taskID)+"/complete", nil, &resp); err != nil {
		return Task{}, err
	}
	return resp.Task, nil
}

func (c *Client) ReopenTask(ctx context.Context, taskID string) (Task, error) {
	var resp struct {
		Task Task `json:"task"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "/api/v1/tasks/"+url.PathEscape(taskID)+"/reopen", nil, &resp); err != nil {
		return Task{}, err
	}
	return resp.Task, nil
}

func (c *Client) DeleteTask(ctx context.Context, taskID string) error {
	return c.doJSON(ctx, http.MethodDelete, "/api/v1/tasks/"+url.PathEscape(taskID), nil, nil)
}

func (c *Client) ListTaskReminders(ctx context.Context, taskID string) ([]Reminder, error) {
	var resp struct {
		Reminders []Reminder `json:"reminders"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/api/v1/tasks/"+url.PathEscape(taskID)+"/reminders", nil, &resp); err != nil {
		return nil, err
	}
	return resp.Reminders, nil
}

func (c *Client) CreateTaskReminder(ctx context.Context, taskID string, params CreateReminderParams) (Reminder, error) {
	var resp struct {
		Reminder Reminder `json:"reminder"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "/api/v1/tasks/"+url.PathEscape(taskID)+"/reminders", params, &resp); err != nil {
		return Reminder{}, err
	}
	return resp.Reminder, nil
}

func (c *Client) DeleteReminder(ctx context.Context, reminderID string) error {
	return c.doJSON(ctx, http.MethodDelete, "/api/v1/reminders/"+url.PathEscape(reminderID), nil, nil)
}

func (c *Client) ListTaskComments(ctx context.Context, taskID string) ([]Comment, error) {
	var resp struct {
		Comments []Comment `json:"comments"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/api/v1/tasks/"+url.PathEscape(taskID)+"/comments", nil, &resp); err != nil {
		return nil, err
	}
	return resp.Comments, nil
}

func (c *Client) CreateTaskComment(ctx context.Context, taskID string, params CommentParams) (Comment, error) {
	var resp struct {
		Comment Comment `json:"comment"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "/api/v1/tasks/"+url.PathEscape(taskID)+"/comments", params, &resp); err != nil {
		return Comment{}, err
	}
	return resp.Comment, nil
}

func (c *Client) UpdateComment(ctx context.Context, commentID string, params CommentParams) (Comment, error) {
	var resp struct {
		Comment Comment `json:"comment"`
	}
	if err := c.doJSON(ctx, http.MethodPatch, "/api/v1/comments/"+url.PathEscape(commentID), params, &resp); err != nil {
		return Comment{}, err
	}
	return resp.Comment, nil
}

func (c *Client) DeleteComment(ctx context.Context, commentID string) error {
	return c.doJSON(ctx, http.MethodDelete, "/api/v1/comments/"+url.PathEscape(commentID), nil, nil)
}

func (c *Client) SearchTasks(ctx context.Context, query string, includeCompleted bool) ([]Task, error) {
	all, err := c.ListTasks(ctx, "", "", includeCompleted)
	if err != nil {
		return nil, err
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return all, nil
	}
	out := []Task{}
	for _, t := range all {
		haystack := strings.ToLower(t.Code + " " + t.Title + " " + t.Description + " " + strings.Join(t.Labels, " "))
		if strings.Contains(haystack, q) {
			out = append(out, t)
		}
	}
	return out, nil
}
