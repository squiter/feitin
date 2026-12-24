package httpin

import (
	"net/http"
	"time"

	"github.com/squiter/feitin/backend/internal/controllers"
	domainerrors "github.com/squiter/feitin/backend/internal/errors"
	"github.com/squiter/feitin/backend/internal/models"
)

type vapidPublicKeyWire struct {
	Enabled   bool   `json:"enabled"`
	PublicKey string `json:"public_key,omitempty"`
}

type pushSubscriptionKeysWire struct {
	P256DH string `json:"p256dh"`
	Auth   string `json:"auth"`
}

type createPushSubscriptionRequestWire struct {
	Endpoint string                   `json:"endpoint"`
	Keys     pushSubscriptionKeysWire `json:"keys"`
}

type deletePushSubscriptionRequestWire struct {
	Endpoint string `json:"endpoint"`
}

type pushSubscriptionWire struct {
	ID        string `json:"id"`
	Endpoint  string `json:"endpoint"`
	UserAgent string `json:"user_agent"`
	CreatedAt string `json:"created_at"`
}

type createReminderRequestWire struct {
	RemindAt string `json:"remind_at"`
}

type reminderWire struct {
	ID        string  `json:"id"`
	TaskID    string  `json:"task_id"`
	RemindAt  string  `json:"remind_at"`
	SentAt    *string `json:"sent_at,omitempty"`
	CreatedAt string  `json:"created_at"`
}

func (s *Server) registerReminderRoutes() {
	s.mux.HandleFunc("GET /api/v1/push/vapid-public-key", s.requireAuth(s.handleGetVAPIDPublicKey))
	s.mux.HandleFunc("GET /api/v1/push/subscriptions", s.requireAuth(s.handleListPushSubscriptions))
	s.mux.HandleFunc("POST /api/v1/push/subscriptions", s.requireAuth(s.handleSubscribePush))
	s.mux.HandleFunc("DELETE /api/v1/push/subscriptions", s.requireAuth(s.handleUnsubscribePush))
	s.mux.HandleFunc("POST /api/v1/push/test", s.requireAuth(s.handleSendTestPush))
	s.mux.HandleFunc("GET /api/v1/push/preferences", s.requireAuth(s.handleGetPushPreferences))
	s.mux.HandleFunc("PATCH /api/v1/push/preferences", s.requireAuth(s.handleUpdatePushPreferences))

	s.mux.HandleFunc("GET /api/v1/tasks/{id}/reminders", s.requireAuth(s.handleListTaskReminders))
	s.mux.HandleFunc("POST /api/v1/tasks/{id}/reminders", s.requireAuth(s.handleCreateReminder))
	s.mux.HandleFunc("DELETE /api/v1/reminders/{id}", s.requireAuth(s.handleDeleteReminder))
}

type pushPreferencesWire struct {
	DailyDigestEnabled bool   `json:"daily_digest_enabled"`
	DailyDigestTime    string `json:"daily_digest_time"`
}

func (s *Server) handleGetPushPreferences(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	prefs, err := controllers.GetPushPreferences(r.Context(), actor, s.opts.ReminderDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	writeJSON(w, http.StatusOK, pushPreferencesWire{
		DailyDigestEnabled: prefs.DailyDigestEnabled,
		DailyDigestTime:    prefs.DailyDigestTime,
	})
}

func (s *Server) handleUpdatePushPreferences(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	var req pushPreferencesWire
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	prefs, err := controllers.UpdatePushPreferences(r.Context(), actor, models.PushPreferences{
		DailyDigestEnabled: req.DailyDigestEnabled,
		DailyDigestTime:    req.DailyDigestTime,
	}, s.opts.ReminderDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	writeJSON(w, http.StatusOK, pushPreferencesWire{
		DailyDigestEnabled: prefs.DailyDigestEnabled,
		DailyDigestTime:    prefs.DailyDigestTime,
	})
}

func (s *Server) handleGetVAPIDPublicKey(w http.ResponseWriter, _ *http.Request) {
	pub := s.opts.ReminderDeps.VAPIDPublicKey
	writeJSON(w, http.StatusOK, vapidPublicKeyWire{
		Enabled:   pub != "" && s.opts.ReminderDeps.PushSender != nil,
		PublicKey: pub,
	})
}

func (s *Server) handleListPushSubscriptions(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	subs, err := controllers.ListMyPushSubscriptions(r.Context(), actor, s.opts.ReminderDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	items := make([]pushSubscriptionWire, 0, len(subs))
	for _, sub := range subs {
		items = append(items, pushSubscriptionModelToWire(sub))
	}
	writeJSON(w, http.StatusOK, map[string]any{"subscriptions": items})
}

func (s *Server) handleSubscribePush(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	var req createPushSubscriptionRequestWire
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	sub, err := controllers.SubscribePush(r.Context(), actor, models.CreatePushSubscriptionInput{
		Endpoint:  req.Endpoint,
		P256DH:    req.Keys.P256DH,
		Auth:      req.Keys.Auth,
		UserAgent: r.Header.Get("User-Agent"),
	}, s.opts.ReminderDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"subscription": pushSubscriptionModelToWire(sub)})
}

func (s *Server) handleUnsubscribePush(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	var req deletePushSubscriptionRequestWire
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	if err := controllers.UnsubscribePush(r.Context(), actor, req.Endpoint, s.opts.ReminderDeps); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleSendTestPush(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	summary, err := controllers.SendTestPush(r.Context(), actor, s.opts.ReminderDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	if summary.FailedDeliveries > 0 && s.opts.Logger != nil {
		s.opts.Logger.Warn("test web push delivery failed", "failed", summary.FailedDeliveries, "error", summary.LastError)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"sent":             summary.Sent,
		"pruned_endpoints": summary.PrunedEndpoints,
		"failed":           summary.FailedDeliveries,
		"last_error":       summary.LastError,
	})
}

func (s *Server) handleListTaskReminders(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	reminders, err := controllers.ListTaskReminders(r.Context(), actor, r.PathValue("id"), s.opts.ReminderDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	items := make([]reminderWire, 0, len(reminders))
	for _, rem := range reminders {
		items = append(items, reminderModelToWire(rem))
	}
	writeJSON(w, http.StatusOK, map[string]any{"reminders": items})
}

func (s *Server) handleCreateReminder(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	var req createReminderRequestWire
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	rem, err := controllers.CreateReminder(r.Context(), actor, r.PathValue("id"), req.RemindAt, s.opts.ReminderDeps)
	if err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"reminder": reminderModelToWire(rem)})
}

func (s *Server) handleDeleteReminder(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domainerrors.Wrap(domainerrors.ErrUnauthorized, "authentication required"), s.opts.Logger)
		return
	}
	if err := controllers.DeleteReminder(r.Context(), actor, r.PathValue("id"), s.opts.ReminderDeps); err != nil {
		writeError(w, err, s.opts.Logger)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func pushSubscriptionModelToWire(sub models.PushSubscription) pushSubscriptionWire {
	return pushSubscriptionWire{
		ID:        sub.ID,
		Endpoint:  sub.Endpoint,
		UserAgent: sub.UserAgent,
		CreatedAt: sub.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func reminderModelToWire(r models.Reminder) reminderWire {
	return reminderWire{
		ID:        r.ID,
		TaskID:    r.TaskID,
		RemindAt:  r.RemindAt.UTC().Format(time.RFC3339),
		SentAt:    formatOptionalTime(r.MaybeSentAt),
		CreatedAt: r.CreatedAt.UTC().Format(time.RFC3339),
	}
}
