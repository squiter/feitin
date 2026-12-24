package models

import "time"

// PushSubscription represents one browser/PWA Web Push endpoint registered by a user.
type PushSubscription struct {
	ID        string
	UserID    string
	Endpoint  string
	P256DH    string
	Auth      string
	UserAgent string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Reminder schedules a time-based Web Push notification for a task.
type Reminder struct {
	ID             string
	TaskID         string
	UserID         string
	RemindAt       time.Time
	IsAuto         bool
	MaybeSentAt    *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
	MaybeDeletedAt *time.Time
}

// PushPreferences holds per-user notification preferences (e.g. daily digest).
type PushPreferences struct {
	DailyDigestEnabled bool
	DailyDigestTime    string // HH:MM (24h local time)
}

// DueReminder pairs an unsent, due Reminder with its parent Task title for push delivery.
type DueReminder struct {
	Reminder  Reminder
	TaskTitle string
}

// PushPayload is the minimal encrypted JSON message delivered to the PWA Service Worker.
type PushPayload struct {
	Title  string
	Body   string
	TaskID string
	URL    string
}

// PushDeliveryResult summarizes the push service HTTP response for one subscription.
type PushDeliveryResult struct {
	StatusCode int
	Expired    bool
}

// CreatePushSubscriptionInput carries a browser PushSubscription registration request.
type CreatePushSubscriptionInput struct {
	Endpoint  string
	P256DH    string
	Auth      string
	UserAgent string
}

// CreateReminderInput schedules a reminder on a task.
type CreateReminderInput struct {
	TaskID   string
	RemindAt time.Time
}

// DispatchSummary reports how many due reminders were dispatched or pruned in one tick.
type DispatchSummary struct {
	Checked          int
	Sent             int
	PrunedEndpoints  int
	FailedDeliveries int
	LastError        string
}
