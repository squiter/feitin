package adapters

import (
	"fmt"
	"time"

	remindersdb "github.com/squiter/feitin/backend/internal/db/reminders"
	"github.com/squiter/feitin/backend/internal/models"
)

// PushSubscriptionRowToModel converts a SQLite PushSubscriptionRow to a domain PushSubscription.
func PushSubscriptionRowToModel(row remindersdb.PushSubscriptionRow) (models.PushSubscription, error) {
	createdAt, err := time.Parse(time.RFC3339, row.CreatedAt)
	if err != nil {
		return models.PushSubscription{}, fmt.Errorf("parse push subscription created_at: %w", err)
	}
	updatedAt, err := time.Parse(time.RFC3339, row.UpdatedAt)
	if err != nil {
		return models.PushSubscription{}, fmt.Errorf("parse push subscription updated_at: %w", err)
	}
	return models.PushSubscription{
		ID:        row.ID,
		UserID:    row.UserID,
		Endpoint:  row.Endpoint,
		P256DH:    row.P256DH,
		Auth:      row.Auth,
		UserAgent: row.UserAgent,
		CreatedAt: createdAt.UTC(),
		UpdatedAt: updatedAt.UTC(),
	}, nil
}

// PushSubscriptionModelToRow converts a domain PushSubscription to a SQLite PushSubscriptionRow.
func PushSubscriptionModelToRow(sub models.PushSubscription) remindersdb.PushSubscriptionRow {
	return remindersdb.PushSubscriptionRow{
		ID:        sub.ID,
		UserID:    sub.UserID,
		Endpoint:  sub.Endpoint,
		P256DH:    sub.P256DH,
		Auth:      sub.Auth,
		UserAgent: sub.UserAgent,
		CreatedAt: sub.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: sub.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

// ReminderRowToModel converts a SQLite ReminderRow to a domain Reminder.
func ReminderRowToModel(row remindersdb.ReminderRow) (models.Reminder, error) {
	remindAt, err := time.Parse(time.RFC3339, row.RemindAt)
	if err != nil {
		return models.Reminder{}, fmt.Errorf("parse reminder remind_at: %w", err)
	}
	createdAt, err := time.Parse(time.RFC3339, row.CreatedAt)
	if err != nil {
		return models.Reminder{}, fmt.Errorf("parse reminder created_at: %w", err)
	}
	updatedAt, err := time.Parse(time.RFC3339, row.UpdatedAt)
	if err != nil {
		return models.Reminder{}, fmt.Errorf("parse reminder updated_at: %w", err)
	}
	maybeSentAt, err := parseOptionalRFC3339(row.MaybeSentAt)
	if err != nil {
		return models.Reminder{}, fmt.Errorf("parse reminder sent_at: %w", err)
	}
	maybeDeletedAt, err := parseOptionalRFC3339(row.MaybeDeletedAt)
	if err != nil {
		return models.Reminder{}, fmt.Errorf("parse reminder deleted_at: %w", err)
	}
	return models.Reminder{
		ID:             row.ID,
		TaskID:         row.TaskID,
		UserID:         row.UserID,
		RemindAt:       remindAt.UTC(),
		IsAuto:         row.IsAuto,
		MaybeSentAt:    maybeSentAt,
		CreatedAt:      createdAt.UTC(),
		UpdatedAt:      updatedAt.UTC(),
		MaybeDeletedAt: maybeDeletedAt,
	}, nil
}

// ReminderModelToRow converts a domain Reminder to a SQLite ReminderRow.
func ReminderModelToRow(r models.Reminder) remindersdb.ReminderRow {
	return remindersdb.ReminderRow{
		ID:             r.ID,
		TaskID:         r.TaskID,
		UserID:         r.UserID,
		RemindAt:       r.RemindAt.UTC().Format(time.RFC3339),
		IsAuto:         r.IsAuto,
		MaybeSentAt:    formatOptionalRFC3339(r.MaybeSentAt),
		CreatedAt:      r.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:      r.UpdatedAt.UTC().Format(time.RFC3339),
		MaybeDeletedAt: formatOptionalRFC3339(r.MaybeDeletedAt),
	}
}
