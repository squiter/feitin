package remindersdb

// PushSubscriptionRow represents a persisted record in push_subscriptions.
type PushSubscriptionRow struct {
	ID        string
	UserID    string
	Endpoint  string
	P256DH    string
	Auth      string
	UserAgent string
	CreatedAt string
	UpdatedAt string
}

// ReminderRow represents a persisted record in reminders.
type ReminderRow struct {
	ID             string
	TaskID         string
	UserID         string
	RemindAt       string
	MaybeSentAt    *string
	CreatedAt      string
	UpdatedAt      string
	MaybeDeletedAt *string
}

// DueReminderRow pairs an unsent, due ReminderRow with its parent task's title.
type DueReminderRow struct {
	Reminder  ReminderRow
	TaskTitle string
}
