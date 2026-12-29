package httpin

import (
	"net/http"
	"time"

	"github.com/squiter/feitin/backend/internal/controllers"
	domainerrors "github.com/squiter/feitin/backend/internal/errors"
	"github.com/squiter/feitin/backend/internal/models"
)

type commentWire struct {
	ID           string  `json:"id"`
	TaskID       string  `json:"task_id"`
	AuthorUserID *string `json:"author_user_id,omitempty"`
	AuthorName   string  `json:"author_name"`
	Body         string  `json:"body"`
	CreatedAt    string  `json:"created_at"`
	UpdatedAt    string  `json:"updated_at"`
}

type commentRequestWire struct {
	Body string `json:"body"`
}

func (s *Server) registerCommentRoutes() {
	s.mux.HandleFunc("GET /api/v1/tasks/{id}/comments", s.requireAuth(s.handleListTaskComments))
	s.mux.HandleFunc("POST /api/v1/tasks/{id}/comments", s.requireAuth(s.handleCreateComment))
	s.mux.HandleFunc("PATCH /api/v1/comments/{id}", s.requireAuth(s.handleUpdateComment))
	s.mux.HandleFunc("DELETE /api/v1/comments/{id}", s.requireAuth(s.handleDeleteComment))
}

func (s *Server) handleListTaskComments(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	comments, err := controllers.ListTaskComments(r.Context(), actor, r.PathValue("id"), s.opts.TaskDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"comments": commentModelsToWire(comments)})
}

func (s *Server) handleCreateComment(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	var req commentRequestWire
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	comment, err := controllers.CreateComment(r.Context(), actor, r.PathValue("id"), req.Body, s.opts.TaskDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"comment": commentModelToWire(comment)})
}

func (s *Server) handleUpdateComment(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	var req commentRequestWire
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	comment, err := controllers.UpdateComment(r.Context(), actor, r.PathValue("id"), req.Body, s.opts.TaskDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"comment": commentModelToWire(comment)})
}

func (s *Server) handleDeleteComment(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	if err := controllers.DeleteComment(r.Context(), actor, r.PathValue("id"), s.opts.TaskDeps); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func commentModelToWire(c models.Comment) commentWire {
	return commentWire{
		ID:           c.ID,
		TaskID:       c.TaskID,
		AuthorUserID: c.MaybeAuthorUserID,
		AuthorName:   c.AuthorName,
		Body:         c.Body,
		CreatedAt:    c.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:    c.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func commentModelsToWire(comments []models.Comment) []commentWire {
	out := make([]commentWire, 0, len(comments))
	for _, c := range comments {
		out = append(out, commentModelToWire(c))
	}
	return out
}
