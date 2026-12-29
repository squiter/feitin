package httpin

import (
	"net/http"
	"strconv"
	"time"

	"github.com/squiter/feitin/backend/internal/controllers"
	domainerrors "github.com/squiter/feitin/backend/internal/errors"
	"github.com/squiter/feitin/backend/internal/models"
)

type projectWire struct {
	ID          string `json:"id"`
	OwnerUserID string `json:"owner_user_id"`
	Name        string `json:"name"`
	Visibility  string `json:"visibility"`
	IsInbox     bool   `json:"is_inbox"`
	Color       string `json:"color"`
	SortOrder   int    `json:"sort_order"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

type sectionWire struct {
	ID        string `json:"id"`
	ProjectID string `json:"project_id"`
	Name      string `json:"name"`
	SortOrder int    `json:"sort_order"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type recurrenceWire struct {
	Mode       string `json:"mode"`
	Unit       string `json:"unit"`
	Interval   int    `json:"interval"`
	DayOfMonth *int   `json:"day_of_month,omitempty"`
	Weekdays   []int  `json:"weekdays,omitempty"`
}

type taskWire struct {
	ID              string          `json:"id"`
	Code            string          `json:"code,omitempty"`
	ProjectID       string          `json:"project_id"`
	SectionID       *string         `json:"section_id,omitempty"`
	CreatedByUserID string          `json:"created_by_user_id"`
	Title           string          `json:"title"`
	Description     string          `json:"description,omitempty"`
	Priority        int             `json:"priority"`
	Labels          []string        `json:"labels"`
	DueDate         *string         `json:"due_date,omitempty"`
	DueTime         *string         `json:"due_time,omitempty"`
	DeadlineDate    *string         `json:"deadline_date,omitempty"`
	Recurrence      *recurrenceWire `json:"recurrence,omitempty"`
	CompletedAt     *string         `json:"completed_at,omitempty"`
	SortOrder       int             `json:"sort_order"`
	CreatedAt       string          `json:"created_at"`
	UpdatedAt       string          `json:"updated_at"`
}

type createProjectRequestWire struct {
	Name       string `json:"name"`
	Visibility string `json:"visibility"`
	Color      string `json:"color"`
	SortOrder  int    `json:"sort_order"`
}

type updateProjectRequestWire struct {
	Name       *string `json:"name"`
	Visibility *string `json:"visibility"`
	Color      *string `json:"color"`
	SortOrder  *int    `json:"sort_order"`
}

type createSectionRequestWire struct {
	Name      string `json:"name"`
	SortOrder int    `json:"sort_order"`
}

type updateSectionRequestWire struct {
	Name      *string `json:"name"`
	SortOrder *int    `json:"sort_order"`
}

type createTaskRequestWire struct {
	ProjectID    *string         `json:"project_id"`
	SectionID    *string         `json:"section_id"`
	Title        string          `json:"title"`
	Description  string          `json:"description"`
	Priority     int             `json:"priority"`
	Labels       []string        `json:"labels"`
	DueDate      *string         `json:"due_date"`
	DueTime      *string         `json:"due_time"`
	DeadlineDate *string         `json:"deadline_date"`
	Recurrence   *recurrenceWire `json:"recurrence"`
	SortOrder    int             `json:"sort_order"`
}

type updateTaskRequestWire struct {
	ProjectID       *string         `json:"project_id"`
	SectionID       *string         `json:"section_id"`
	ClearSection    bool            `json:"clear_section"`
	Title           *string         `json:"title"`
	Description     *string         `json:"description"`
	Priority        *int            `json:"priority"`
	Labels          *[]string       `json:"labels"`
	DueDate         *string         `json:"due_date"`
	DueTime         *string         `json:"due_time"`
	ClearDue        bool            `json:"clear_due"`
	DeadlineDate    *string         `json:"deadline_date"`
	ClearDeadline   bool            `json:"clear_deadline"`
	Recurrence      *recurrenceWire `json:"recurrence"`
	ClearRecurrence bool            `json:"clear_recurrence"`
	SortOrder       *int            `json:"sort_order"`
}

func (s *Server) registerTaskRoutes() {
	s.mux.HandleFunc("GET /api/v1/projects", s.requireAuth(s.handleListProjects))
	s.mux.HandleFunc("POST /api/v1/projects", s.requireAuth(s.handleCreateProject))
	s.mux.HandleFunc("PATCH /api/v1/projects/{id}", s.requireAuth(s.handleUpdateProject))
	s.mux.HandleFunc("DELETE /api/v1/projects/{id}", s.requireAuth(s.handleDeleteProject))
	s.mux.HandleFunc("GET /api/v1/projects/{id}/shares", s.requireAuth(s.handleListProjectShares))
	s.mux.HandleFunc("POST /api/v1/projects/{id}/shares", s.requireAuth(s.handleShareProject))
	s.mux.HandleFunc("DELETE /api/v1/projects/{id}/shares/{userId}", s.requireAuth(s.handleRemoveProjectMember))
	s.mux.HandleFunc("DELETE /api/v1/projects/{id}/share-invites/{inviteId}", s.requireAuth(s.handleRevokeProjectShareInvite))

	s.mux.HandleFunc("GET /api/v1/project-invites", s.requireAuth(s.handleListPendingProjectInvites))
	s.mux.HandleFunc("POST /api/v1/project-invites/{inviteId}/accept", s.requireAuth(s.handleAcceptProjectShareInvite))
	s.mux.HandleFunc("POST /api/v1/project-invites/{inviteId}/decline", s.requireAuth(s.handleDeclineProjectShareInvite))

	s.mux.HandleFunc("GET /api/v1/projects/{id}/sections", s.requireAuth(s.handleListSections))
	s.mux.HandleFunc("POST /api/v1/projects/{id}/sections", s.requireAuth(s.handleCreateSection))
	s.mux.HandleFunc("PATCH /api/v1/sections/{id}", s.requireAuth(s.handleUpdateSection))
	s.mux.HandleFunc("DELETE /api/v1/sections/{id}", s.requireAuth(s.handleDeleteSection))

	s.mux.HandleFunc("GET /api/v1/tasks", s.requireAuth(s.handleListTasks))
	s.mux.HandleFunc("POST /api/v1/tasks", s.requireAuth(s.handleCreateTask))
	s.mux.HandleFunc("GET /api/v1/tasks/{id}", s.requireAuth(s.handleGetTask))
	s.mux.HandleFunc("PATCH /api/v1/tasks/{id}", s.requireAuth(s.handleUpdateTask))
	s.mux.HandleFunc("POST /api/v1/tasks/{id}/complete", s.requireAuth(s.handleCompleteTask))
	s.mux.HandleFunc("POST /api/v1/tasks/{id}/reopen", s.requireAuth(s.handleReopenTask))
	s.mux.HandleFunc("DELETE /api/v1/tasks/{id}", s.requireAuth(s.handleDeleteTask))
	s.mux.HandleFunc("POST /api/v1/account/clear-data", s.requireAuth(s.handleClearAccountData))
}

func (s *Server) handleListProjects(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	projects, err := controllers.ListProjects(r.Context(), actor, s.opts.TaskDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	items := make([]projectWire, 0, len(projects))
	for _, p := range projects {
		items = append(items, projectModelToWire(p))
	}
	writeJSON(w, http.StatusOK, map[string]any{"projects": items})
}

func (s *Server) handleCreateProject(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	var req createProjectRequestWire
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	project, err := controllers.CreateProject(r.Context(), actor, models.CreateProjectInput{
		Name:       req.Name,
		Visibility: models.ProjectVisibility(req.Visibility),
		Color:      req.Color,
		SortOrder:  req.SortOrder,
	}, s.opts.TaskDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"project": projectModelToWire(project)})
}

func (s *Server) handleUpdateProject(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	var req updateProjectRequestWire
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	var maybeVis *models.ProjectVisibility
	if req.Visibility != nil {
		v := models.ProjectVisibility(*req.Visibility)
		maybeVis = &v
	}
	project, err := controllers.UpdateProject(r.Context(), actor, r.PathValue("id"), models.UpdateProjectInput{
		MaybeName:       req.Name,
		MaybeVisibility: maybeVis,
		MaybeColor:      req.Color,
		MaybeSortOrder:  req.SortOrder,
	}, s.opts.TaskDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"project": projectModelToWire(project)})
}

func (s *Server) handleDeleteProject(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	if err := controllers.DeleteProject(r.Context(), actor, r.PathValue("id"), s.opts.TaskDeps); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListSections(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	sections, err := controllers.ListSections(r.Context(), actor, r.PathValue("id"), s.opts.TaskDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	items := make([]sectionWire, 0, len(sections))
	for _, sec := range sections {
		items = append(items, sectionModelToWire(sec))
	}
	writeJSON(w, http.StatusOK, map[string]any{"sections": items})
}

func (s *Server) handleCreateSection(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	var req createSectionRequestWire
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	section, err := controllers.CreateSection(r.Context(), actor, models.CreateSectionInput{
		ProjectID: r.PathValue("id"),
		Name:      req.Name,
		SortOrder: req.SortOrder,
	}, s.opts.TaskDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"section": sectionModelToWire(section)})
}

func (s *Server) handleUpdateSection(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	var req updateSectionRequestWire
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	section, err := controllers.UpdateSection(r.Context(), actor, r.PathValue("id"), models.UpdateSectionInput{
		MaybeName:      req.Name,
		MaybeSortOrder: req.SortOrder,
	}, s.opts.TaskDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"section": sectionModelToWire(section)})
}

func (s *Server) handleDeleteSection(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	if err := controllers.DeleteSection(r.Context(), actor, r.PathValue("id"), s.opts.TaskDeps); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListTasks(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	q := r.URL.Query()
	var maybeProjectID *string
	if pid := q.Get("project_id"); pid != "" {
		maybeProjectID = &pid
	}
	includeCompleted, _ := strconv.ParseBool(q.Get("include_completed"))

	tasks, err := controllers.ListTasks(r.Context(), actor, models.ListTasksFilter{
		MaybeProjectID:   maybeProjectID,
		View:             q.Get("view"),
		IncludeCompleted: includeCompleted,
	}, s.opts.TaskDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	items := make([]taskWire, 0, len(tasks))
	for _, t := range tasks {
		items = append(items, taskModelToWire(t))
	}
	writeJSON(w, http.StatusOK, map[string]any{"tasks": items})
}

func (s *Server) handleCreateTask(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	var req createTaskRequestWire
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	task, err := controllers.CreateTask(r.Context(), actor, models.CreateTaskInput{
		MaybeProjectID:  req.ProjectID,
		MaybeSectionID:  req.SectionID,
		Title:           req.Title,
		Description:     req.Description,
		Priority:        req.Priority,
		Labels:          req.Labels,
		MaybeDueDate:    req.DueDate,
		MaybeDueTime:    req.DueTime,
		MaybeDeadline:   req.DeadlineDate,
		MaybeRecurrence: recurrenceWireToModel(req.Recurrence),
		SortOrder:       req.SortOrder,
	}, s.opts.TaskDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"task": taskModelToWire(task)})
}

func (s *Server) handleGetTask(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	task, err := controllers.GetTask(r.Context(), actor, r.PathValue("id"), s.opts.TaskDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"task": taskModelToWire(task)})
}

func (s *Server) handleUpdateTask(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	var req updateTaskRequestWire
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	task, err := controllers.UpdateTask(r.Context(), actor, r.PathValue("id"), models.UpdateTaskInput{
		MaybeProjectID:  req.ProjectID,
		MaybeSectionID:  req.SectionID,
		ClearSection:    req.ClearSection,
		MaybeTitle:       req.Title,
		MaybeDescription: req.Description,
		MaybePriority:    req.Priority,
		MaybeLabels:      req.Labels,
		MaybeDueDate:     req.DueDate,
		MaybeDueTime:     req.DueTime,
		ClearDue:         req.ClearDue,
		MaybeDeadline:    req.DeadlineDate,
		ClearDeadline:    req.ClearDeadline,
		MaybeRecurrence: recurrenceWireToModel(req.Recurrence),
		ClearRecurrence: req.ClearRecurrence,
		MaybeSortOrder:  req.SortOrder,
	}, s.opts.TaskDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"task": taskModelToWire(task)})
}

func (s *Server) handleCompleteTask(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	task, err := controllers.CompleteTask(r.Context(), actor, r.PathValue("id"), s.opts.TaskDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"task": taskModelToWire(task)})
}

func (s *Server) handleReopenTask(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	task, err := controllers.ReopenTask(r.Context(), actor, r.PathValue("id"), s.opts.TaskDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"task": taskModelToWire(task)})
}

func (s *Server) handleDeleteTask(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	if err := controllers.DeleteTask(r.Context(), actor, r.PathValue("id"), s.opts.TaskDeps); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleClearAccountData(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	result, err := controllers.ClearAccountData(r.Context(), actor, s.opts.TaskDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{
		"deleted_projects": result.DeletedProjects,
		"deleted_sections": result.DeletedSections,
		"deleted_tasks":    result.DeletedTasks,
	})
}

func projectModelToWire(p models.Project) projectWire {
	return projectWire{
		ID:          p.ID,
		OwnerUserID: p.OwnerUserID,
		Name:        p.Name,
		Visibility:  string(p.Visibility),
		IsInbox:     p.IsInbox,
		Color:       p.Color,
		SortOrder:   p.SortOrder,
		CreatedAt:   p.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:   p.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func sectionModelToWire(sec models.Section) sectionWire {
	return sectionWire{
		ID:        sec.ID,
		ProjectID: sec.ProjectID,
		Name:      sec.Name,
		SortOrder: sec.SortOrder,
		CreatedAt: sec.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: sec.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func recurrenceWireToModel(w *recurrenceWire) *models.RecurrenceRule {
	if w == nil {
		return nil
	}
	weekdays := make([]time.Weekday, 0, len(w.Weekdays))
	for _, wd := range w.Weekdays {
		weekdays = append(weekdays, time.Weekday(wd))
	}
	return &models.RecurrenceRule{
		Mode:            models.RecurrenceMode(w.Mode),
		Unit:            models.RecurrenceUnit(w.Unit),
		Interval:        w.Interval,
		MaybeDayOfMonth: w.DayOfMonth,
		Weekdays:        weekdays,
	}
}

func recurrenceModelToWire(r *models.RecurrenceRule) *recurrenceWire {
	if r == nil {
		return nil
	}
	weekdays := make([]int, 0, len(r.Weekdays))
	for _, wd := range r.Weekdays {
		weekdays = append(weekdays, int(wd))
	}
	return &recurrenceWire{
		Mode:       string(r.Mode),
		Unit:       string(r.Unit),
		Interval:   r.Interval,
		DayOfMonth: r.MaybeDayOfMonth,
		Weekdays:   weekdays,
	}
}

func taskModelToWire(t models.Task) taskWire {
	var completedAt *string
	if t.MaybeCompletedAt != nil {
		s := t.MaybeCompletedAt.UTC().Format(time.RFC3339)
		completedAt = &s
	}
	labels := t.Labels
	if labels == nil {
		labels = []string{}
	}
	priority := t.Priority
	if priority < 1 || priority > 4 {
		priority = 4
	}
	return taskWire{
		ID:              t.ID,
		Code:            t.Code,
		ProjectID:       t.ProjectID,
		SectionID:       t.MaybeSectionID,
		CreatedByUserID: t.CreatedByUserID,
		Title:           t.Title,
		Description:     t.Description,
		Priority:        priority,
		Labels:          labels,
		DueDate:         t.MaybeDueDate,
		DueTime:         t.MaybeDueTime,
		DeadlineDate:    t.MaybeDeadline,
		Recurrence:      recurrenceModelToWire(t.MaybeRecurrence),
		CompletedAt:     completedAt,
		SortOrder:       t.SortOrder,
		CreatedAt:       t.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:       t.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

type projectOwnerWire struct {
	UserID      string `json:"user_id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
}

type projectMemberWire struct {
	UserID      string `json:"user_id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
	CreatedAt   string `json:"created_at"`
}

type projectShareInviteSummaryWire struct {
	ID           string `json:"id"`
	InviteeEmail string `json:"invitee_email"`
	Status       string `json:"status"`
	CreatedAt    string `json:"created_at"`
}

type projectShareInviteDetailWire struct {
	ID             string `json:"id"`
	ProjectID      string `json:"project_id"`
	ProjectName    string `json:"project_name"`
	ProjectColor   string `json:"project_color"`
	InvitedByName  string `json:"invited_by_name"`
	InvitedByEmail string `json:"invited_by_email"`
	CreatedAt      string `json:"created_at"`
}

type shareProjectRequest struct {
	Email string `json:"email"`
}

func (s *Server) handleListProjectShares(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	summary, err := controllers.ListProjectShares(r.Context(), actor, r.PathValue("id"), s.opts.TaskDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	members := make([]projectMemberWire, 0, len(summary.Members))
	for _, m := range summary.Members {
		members = append(members, projectMemberWire{
			UserID:      m.UserID,
			Email:       m.Email,
			DisplayName: m.DisplayName,
			Role:        string(m.Role),
			CreatedAt:   m.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	invites := make([]projectShareInviteSummaryWire, 0, len(summary.PendingInvites))
	for _, inv := range summary.PendingInvites {
		invites = append(invites, projectShareInviteSummaryWire{
			ID:           inv.ID,
			InviteeEmail: inv.InviteeEmail,
			Status:       string(inv.Status),
			CreatedAt:    inv.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"owner": projectOwnerWire{
			UserID:      summary.Owner.UserID,
			Email:       summary.Owner.Email,
			DisplayName: summary.Owner.DisplayName,
		},
		"members":         members,
		"pending_invites": invites,
	})
}

func (s *Server) handleShareProject(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	var req shareProjectRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	res, err := controllers.ShareProject(r.Context(), actor, r.PathValue("id"), req.Email, s.opts.PublicURL, s.opts.TaskDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	if res.Kind == "project_invite" && res.MaybeInvite != nil {
		inv := res.MaybeInvite
		writeJSON(w, http.StatusCreated, map[string]any{
			"kind": "project_invite",
			"invite": projectShareInviteSummaryWire{
				ID:           inv.ID,
				InviteeEmail: inv.InviteeEmail,
				Status:       string(inv.Status),
				CreatedAt:    inv.CreatedAt.UTC().Format(time.RFC3339),
			},
		})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"kind":            "account_invite",
		"invite_url":      derefString(res.MaybeAccountInviteURL),
		"token":           derefString(res.MaybeAccountToken),
		"expires_at":      res.MaybeAccountExpiresAt.UTC().Format(time.RFC3339),
		"remaining_quota": *res.MaybeRemainingQuota,
	})
}

func (s *Server) handleRemoveProjectMember(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	if err := controllers.RemoveProjectMember(r.Context(), actor, r.PathValue("id"), r.PathValue("userId"), s.opts.TaskDeps); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleRevokeProjectShareInvite(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	if err := controllers.RevokeProjectShareInvite(r.Context(), actor, r.PathValue("id"), r.PathValue("inviteId"), s.opts.TaskDeps); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListPendingProjectInvites(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	invites, err := controllers.ListPendingProjectInvites(r.Context(), actor, s.opts.TaskDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	out := make([]projectShareInviteDetailWire, 0, len(invites))
	for _, inv := range invites {
		out = append(out, projectShareInviteDetailWire{
			ID:             inv.ID,
			ProjectID:      inv.ProjectID,
			ProjectName:    inv.ProjectName,
			ProjectColor:   inv.ProjectColor,
			InvitedByName:  inv.InvitedByName,
			InvitedByEmail: inv.InvitedByEmail,
			CreatedAt:      inv.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"invites": out})
}

func (s *Server) handleAcceptProjectShareInvite(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	projectID, err := controllers.AcceptProjectShareInvite(r.Context(), actor, r.PathValue("inviteId"), s.opts.TaskDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"project_id": projectID})
}

func (s *Server) handleDeclineProjectShareInvite(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	if err := controllers.DeclineProjectShareInvite(r.Context(), actor, r.PathValue("inviteId"), s.opts.TaskDeps); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
