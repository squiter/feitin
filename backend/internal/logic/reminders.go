package logic

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	domainerrors "github.com/squiter/feitin/backend/internal/errors"
	"github.com/squiter/feitin/backend/internal/models"
)

const MaxUserAgentLength = 300

// ValidatePushSubscription enforces HTTPS endpoints (with optional loopback HTTP for local test servers)
// and required Web Push encryption keys.
func ValidatePushSubscription(
	input models.CreatePushSubscriptionInput,
	allowLoopbackHTTP bool,
) (models.CreatePushSubscriptionInput, error) {
	endpoint := strings.TrimSpace(input.Endpoint)
	if endpoint == "" {
		return models.CreatePushSubscriptionInput{}, domainerrors.Wrap(domainerrors.ErrInvalidInput, "push endpoint is required")
	}
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Host == "" {
		return models.CreatePushSubscriptionInput{}, domainerrors.Wrap(domainerrors.ErrInvalidInput, "push endpoint must be a valid URL")
	}

	scheme := strings.ToLower(parsed.Scheme)
	host := strings.ToLower(parsed.Hostname())
	isLoopback := host == "127.0.0.1" || host == "localhost" || host == "::1"

	if scheme != "https" && !(allowLoopbackHTTP && scheme == "http" && isLoopback) {
		return models.CreatePushSubscriptionInput{}, domainerrors.Wrap(domainerrors.ErrInvalidInput, "push endpoint must use https")
	}

	p256dh := strings.TrimSpace(input.P256DH)
	if p256dh == "" {
		return models.CreatePushSubscriptionInput{}, domainerrors.Wrap(domainerrors.ErrInvalidInput, "p256dh key is required")
	}
	auth := strings.TrimSpace(input.Auth)
	if auth == "" {
		return models.CreatePushSubscriptionInput{}, domainerrors.Wrap(domainerrors.ErrInvalidInput, "auth key is required")
	}

	ua := strings.TrimSpace(input.UserAgent)
	if len(ua) > MaxUserAgentLength {
		ua = ua[:MaxUserAgentLength]
	}

	return models.CreatePushSubscriptionInput{
		Endpoint:  endpoint,
		P256DH:    p256dh,
		Auth:      auth,
		UserAgent: ua,
	}, nil
}

// ValidateRemindAt parses and validates an RFC3339 reminder timestamp.
func ValidateRemindAt(raw string) (time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return time.Time{}, domainerrors.Wrap(domainerrors.ErrInvalidInput, "remind_at is required")
	}
	parsed, err := time.Parse(time.RFC3339, trimmed)
	if err != nil {
		return time.Time{}, domainerrors.Wrap(domainerrors.ErrInvalidInput, "remind_at must be a valid RFC3339 timestamp")
	}
	return parsed.UTC(), nil
}

// ComputeAutoRemindAt derives an automatic UTC reminder timestamp from a task's local due_date + due_time.
// Returns false if either field is absent, malformed, or already in the past (>1 minute before now).
func ComputeAutoRemindAt(maybeDueDate *string, maybeDueTime *string, loc *time.Location, now time.Time) (time.Time, bool) {
	if maybeDueDate == nil || maybeDueTime == nil {
		return time.Time{}, false
	}
	d := strings.TrimSpace(*maybeDueDate)
	t := strings.TrimSpace(*maybeDueTime)
	if d == "" || t == "" {
		return time.Time{}, false
	}
	if loc == nil {
		loc = time.Local
	}
	parsed, err := time.ParseInLocation("2006-01-02 15:04", d+" "+t, loc)
	if err != nil {
		return time.Time{}, false
	}
	utc := parsed.UTC()
	if utc.Before(now.UTC().Add(-1 * time.Minute)) {
		return time.Time{}, false
	}
	return utc, true
}

// ValidateDailyDigestTime validates an HH:MM 24h local time string for the daily digest.
func ValidateDailyDigestTime(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "08:00", nil
	}
	if _, err := time.Parse("15:04", trimmed); err != nil {
		return "", domainerrors.Wrap(domainerrors.ErrInvalidInput, "daily_digest_time must be HH:MM (24h)")
	}
	return trimmed, nil
}

// FormatDailyDigestBody formats a concise Portuguese summary of today's and overdue tasks.
func FormatDailyDigestBody(todayCount int, overdueCount int) string {
	total := todayCount + overdueCount
	if total == 1 {
		if overdueCount == 1 {
			return "Você tem 1 tarefa atrasada para resolver hoje."
		}
		return "Você tem 1 tarefa para hoje."
	}
	if overdueCount > 0 {
		return fmt.Sprintf("Você tem %d tarefas para hoje (%d atrasadas).", total, overdueCount)
	}
	return fmt.Sprintf("Você tem %d tarefas para hoje.", total)
}

// IsSubscriptionExpiredStatus reports whether a Web Push HTTP response indicates a permanently dead subscription.
func IsSubscriptionExpiredStatus(statusCode int) bool {
	return statusCode == 404 || statusCode == 410
}

// NewPushSubscription constructs a domain PushSubscription with UTC timestamps.
func NewPushSubscription(id, userID string, input models.CreatePushSubscriptionInput, now time.Time) models.PushSubscription {
	utcNow := now.UTC()
	return models.PushSubscription{
		ID:        id,
		UserID:    userID,
		Endpoint:  input.Endpoint,
		P256DH:    input.P256DH,
		Auth:      input.Auth,
		UserAgent: input.UserAgent,
		CreatedAt: utcNow,
		UpdatedAt: utcNow,
	}
}

// NewReminder constructs a domain Reminder with UTC timestamps.
func NewReminder(id, taskID, userID string, remindAt time.Time, now time.Time) models.Reminder {
	utcNow := now.UTC()
	return models.Reminder{
		ID:        id,
		TaskID:    taskID,
		UserID:    userID,
		RemindAt:  remindAt.UTC(),
		CreatedAt: utcNow,
		UpdatedAt: utcNow,
	}
}
