package httpin

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/squiter/feitin/backend/internal/components"
	"github.com/squiter/feitin/backend/internal/controllers"
	domainerrors "github.com/squiter/feitin/backend/internal/errors"
	"github.com/squiter/feitin/backend/internal/models"
)

// SyncBrokerAdapter adapts components.SyncBroker to controllers.SyncPublisher.
type SyncBrokerAdapter struct {
	Broker *components.SyncBroker
}

// PublishSyncCursor forwards a cursor nudge into the SSE broker.
func (a SyncBrokerAdapter) PublishSyncCursor(cursor int64, visibility models.ProjectVisibility, ownerUserID string) {
	if a.Broker == nil {
		return
	}
	a.Broker.Publish(components.SyncEvent{
		Cursor:      cursor,
		Visibility:  visibility,
		OwnerUserID: ownerUserID,
	})
}

type syncMutationWire struct {
	MutationID      string          `json:"mutation_id"`
	Type            string          `json:"type"`
	EntityID        string          `json:"entity_id"`
	Name            *string         `json:"name,omitempty"`
	Visibility      *string         `json:"visibility,omitempty"`
	Color           *string         `json:"color,omitempty"`
	ProjectID       *string         `json:"project_id,omitempty"`
	SectionID       *string         `json:"section_id,omitempty"`
	ClearSection    bool            `json:"clear_section,omitempty"`
	Title           *string         `json:"title,omitempty"`
	Description     *string         `json:"description,omitempty"`
	Priority        *int            `json:"priority,omitempty"`
	Labels          *[]string       `json:"labels,omitempty"`
	DueDate         *string         `json:"due_date,omitempty"`
	DueTime         *string         `json:"due_time,omitempty"`
	ClearDue        bool            `json:"clear_due,omitempty"`
	DeadlineDate    *string         `json:"deadline_date,omitempty"`
	ClearDeadline   bool            `json:"clear_deadline,omitempty"`
	Recurrence      *recurrenceWire `json:"recurrence,omitempty"`
	ClearRecurrence bool            `json:"clear_recurrence,omitempty"`
	SortOrder       *int            `json:"sort_order,omitempty"`
	TaskID          *string         `json:"task_id,omitempty"`
	Body            *string         `json:"body,omitempty"`
}

type syncPushRequestWire struct {
	Mutations []syncMutationWire `json:"mutations"`
}

type syncMutationResultWire struct {
	MutationID string `json:"mutation_id"`
	Status     string `json:"status"`
	SyncSeq    int64  `json:"sync_seq"`
	Error      string `json:"error,omitempty"`
}

type syncPushResponseWire struct {
	Cursor  int64                    `json:"cursor"`
	Results []syncMutationResultWire `json:"results"`
}

type syncProjectWire struct {
	projectWire
	DeletedAt *string `json:"deleted_at,omitempty"`
}

type syncSectionWire struct {
	sectionWire
	DeletedAt *string `json:"deleted_at,omitempty"`
}

type syncTaskWire struct {
	taskWire
	DeletedAt *string `json:"deleted_at,omitempty"`
}

type syncCommentWire struct {
	commentWire
	DeletedAt *string `json:"deleted_at,omitempty"`
}

type syncPullResponseWire struct {
	Cursor            int64             `json:"cursor"`
	Projects          []syncProjectWire `json:"projects"`
	Sections          []syncSectionWire `json:"sections"`
	Tasks             []syncTaskWire    `json:"tasks"`
	Comments          []syncCommentWire `json:"comments"`
	RevokedProjectIDs []string          `json:"revoked_project_ids,omitempty"`
}

func (s *Server) registerSyncRoutes() {
	s.mux.HandleFunc("GET /api/v1/sync/pull", s.requireAuth(s.handleSyncPull))
	s.mux.HandleFunc("POST /api/v1/sync/push", s.requireAuth(s.handleSyncPush))
	s.mux.HandleFunc("GET /api/v1/sync/events", s.requireAuth(s.handleSyncEvents))
}

func (s *Server) handleSyncPull(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}

	var since int64
	if raw := r.URL.Query().Get("since"); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			writeError(w, domainerrors.Wrap(domainerrors.ErrInvalidInput, "since must be an integer"), s.opts.Logger)
			return
		}
		since = parsed
	}

	pulled, err := controllers.PullSync(r.Context(), actor, since, s.opts.SyncDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}

	projects := make([]syncProjectWire, 0, len(pulled.Projects))
	for _, p := range pulled.Projects {
		projects = append(projects, syncProjectWire{
			projectWire: projectModelToWire(p),
			DeletedAt:   formatOptionalTime(p.MaybeDeletedAt),
		})
	}
	sections := make([]syncSectionWire, 0, len(pulled.Sections))
	for _, sec := range pulled.Sections {
		sections = append(sections, syncSectionWire{
			sectionWire: sectionModelToWire(sec),
			DeletedAt:   formatOptionalTime(sec.MaybeDeletedAt),
		})
	}
	tasks := make([]syncTaskWire, 0, len(pulled.Tasks))
	for _, t := range pulled.Tasks {
		tasks = append(tasks, syncTaskWire{
			taskWire:  taskModelToWire(t),
			DeletedAt: formatOptionalTime(t.MaybeDeletedAt),
		})
	}

	comments := make([]syncCommentWire, 0, len(pulled.Comments))
	for _, c := range pulled.Comments {
		comments = append(comments, syncCommentWire{
			commentWire: commentModelToWire(c),
			DeletedAt:   formatOptionalTime(c.MaybeDeletedAt),
		})
	}

	writeJSON(w, http.StatusOK, syncPullResponseWire{
		Cursor:            pulled.Cursor,
		Projects:          projects,
		Sections:          sections,
		Tasks:             tasks,
		Comments:          comments,
		RevokedProjectIDs: pulled.RevokedProjectIDs,
	})
}

func (s *Server) handleSyncPush(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}

	var req syncPushRequestWire
	if err := decodeJSONBodyUpTo(r, &req, maxSyncPushBodyBytes); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}

	mutations := make([]models.SyncMutation, 0, len(req.Mutations))
	for _, mw := range req.Mutations {
		var maybeVis *models.ProjectVisibility
		if mw.Visibility != nil {
			v := models.ProjectVisibility(*mw.Visibility)
			maybeVis = &v
		}
		mutations = append(mutations, models.SyncMutation{
			MutationID:             mw.MutationID,
			Type:                   models.SyncMutationType(mw.Type),
			EntityID:               mw.EntityID,
			MaybeProjectName:       mw.Name,
			MaybeProjectVisibility: maybeVis,
			MaybeProjectColor:      mw.Color,
			MaybeProjectSortOrder:  mw.SortOrder,
			MaybeSectionProjectID:  mw.ProjectID,
			MaybeSectionName:       mw.Name,
			MaybeSectionSortOrder:  mw.SortOrder,
			MaybeTaskProjectID:     mw.ProjectID,
			MaybeTaskSectionID:     mw.SectionID,
			ClearTaskSection:       mw.ClearSection,
			MaybeTaskTitle:         mw.Title,
			MaybeTaskDescription:   mw.Description,
			MaybeTaskPriority:      mw.Priority,
			MaybeTaskLabels:        mw.Labels,
			MaybeTaskDueDate:       mw.DueDate,
			MaybeTaskDueTime:       mw.DueTime,
			ClearTaskDue:           mw.ClearDue,
			MaybeTaskDeadline:      mw.DeadlineDate,
			ClearTaskDeadline:      mw.ClearDeadline,
			MaybeTaskRecurrence:    recurrenceWireToModel(mw.Recurrence),
			ClearTaskRecurrence:    mw.ClearRecurrence,
			MaybeTaskSortOrder:     mw.SortOrder,
			MaybeCommentTaskID:     mw.TaskID,
			MaybeCommentBody:       mw.Body,
		})
	}

	pushed, err := controllers.PushSync(r.Context(), actor, mutations, s.opts.SyncDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}

	results := make([]syncMutationResultWire, 0, len(pushed.Results))
	for _, res := range pushed.Results {
		results = append(results, syncMutationResultWire{
			MutationID: res.MutationID,
			Status:     string(res.Status),
			SyncSeq:    res.SyncSeq,
			Error:      res.Error,
		})
	}

	writeJSON(w, http.StatusOK, syncPushResponseWire{
		Cursor:  pushed.Cursor,
		Results: results,
	})
}

func (s *Server) handleSyncEvents(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok || s.opts.SyncBroker == nil {
		writeError(w, domainerrors.Wrap(domainerrors.ErrInvalidInput, "streaming not supported"), s.opts.Logger)
		return
	}

	// Disable the HTTP server's WriteTimeout for long-lived SSE streams.
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)

	_, _ = fmt.Fprintf(w, "event: ready\ndata: {\"status\":\"connected\"}\n\n")
	flusher.Flush()

	events, unsubscribe := s.opts.SyncBroker.Subscribe(actor.ID, actor.Scope)
	defer unsubscribe()

	keepalive := time.NewTicker(25 * time.Second)
	defer keepalive.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case ev, open := <-events:
			if !open {
				return
			}
			_, _ = fmt.Fprintf(w, "event: sync\ndata: {\"cursor\":%d}\n\n", ev.Cursor)
			flusher.Flush()
		case <-keepalive.C:
			_, _ = fmt.Fprintf(w, ": keepalive\n\n")
			flusher.Flush()
		}
	}
}

func formatOptionalTime(maybe *time.Time) *string {
	if maybe == nil {
		return nil
	}
	formatted := maybe.UTC().Format(time.RFC3339)
	return &formatted
}
