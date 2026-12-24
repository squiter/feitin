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
	IsAuto         bool
	MaybeSentAt    *string
	CreatedAt      string
	UpdatedAt      string
	MaybeDeletedAt *string
}

// PushPreferencesRow represents per-user daily digest settings in the users table.
type PushPreferencesRow struct {
	DailyDigestEnabled bool
	DailyDigestTime    string
}

// DueDailyDigestRow represents a user eligible for today's daily digest push.
type DueDailyDigestRow struct {
	UserID       string
	TodayCount   int
	OverdueCount int
}

// DueReminderRow pairs an unsent, due ReminderRow with its parent task's title.
type DueReminderRow struct {
	Reminder  ReminderRow
	TaskTitle string
}
