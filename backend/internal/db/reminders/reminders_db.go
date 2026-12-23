package remindersdb

import "context"

// Store defines SQLite persistence operations for Web Push subscriptions and task reminders.
type Store interface {
	UpsertSubscription(ctx context.Context, row PushSubscriptionRow) error
	ListSubscriptionsByUser(ctx context.Context, userID string) ([]PushSubscriptionRow, error)
	DeleteSubscriptionByEndpoint(ctx context.Context, userID string, endpoint string) error
	DeleteSubscriptionByID(ctx context.Context, subscriptionID string) error

	CreateReminder(ctx context.Context, row ReminderRow) error
	GetReminderByID(ctx context.Context, reminderID string) (ReminderRow, error)
	ListRemindersByTask(ctx context.Context, taskID string, userID string) ([]ReminderRow, error)
	SoftDeleteReminder(ctx context.Context, reminderID string, deletedAtRFC3339 string) error
	ListDueReminders(ctx context.Context, nowRFC3339 string, limit int) ([]DueReminderRow, error)
	MarkReminderSent(ctx context.Context, reminderID string, sentAtRFC3339 string) (bool, error)
}
