package controllers

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/squiter/feitin/backend/internal/adapters"
	remindersdb "github.com/squiter/feitin/backend/internal/db/reminders"
	domainerrors "github.com/squiter/feitin/backend/internal/errors"
	"github.com/squiter/feitin/backend/internal/logic"
	"github.com/squiter/feitin/backend/internal/models"
)

// PushSender abstracts outbound Web Push (VAPID) delivery so controllers stay decoupled from HTTP wire libraries.
type PushSender interface {
	Send(ctx context.Context, sub models.PushSubscription, payload models.PushPayload) (models.PushDeliveryResult, error)
}

// ReminderDeps bundles dependencies injected into stateless reminder & push controllers.
type ReminderDeps struct {
	Store             remindersdb.Store
	TaskDeps          TaskDeps
	PushSender        PushSender
	VAPIDPublicKey    string
	AllowLoopbackHTTP bool
	Now               func() time.Time
	NewID             func() string
}

// SubscribePush validates and upserts a Web Push subscription for the authenticated user.
func SubscribePush(
	ctx context.Context,
	actor models.User,
	input models.CreatePushSubscriptionInput,
	deps ReminderDeps,
) (models.PushSubscription, error) {
	clean, err := logic.ValidatePushSubscription(input, deps.AllowLoopbackHTTP)
	if err != nil {
		return models.PushSubscription{}, err
	}
	sub := logic.NewPushSubscription(deps.newID(), actor.ID, clean, deps.now())
	if err := deps.Store.UpsertSubscription(ctx, adapters.PushSubscriptionModelToRow(sub)); err != nil {
		return models.PushSubscription{}, err
	}
	return sub, nil
}

// UnsubscribePush removes a user's Web Push subscription by endpoint.
func UnsubscribePush(ctx context.Context, actor models.User, endpoint string, deps ReminderDeps) error {
	trimmed := strings.TrimSpace(endpoint)
	if trimmed == "" {
		return domainerrors.Wrap(domainerrors.ErrInvalidInput, "endpoint is required")
	}
	return deps.Store.DeleteSubscriptionByEndpoint(ctx, actor.ID, trimmed)
}

// ListMyPushSubscriptions returns all registered push endpoints for actor.
func ListMyPushSubscriptions(ctx context.Context, actor models.User, deps ReminderDeps) ([]models.PushSubscription, error) {
	rows, err := deps.Store.ListSubscriptionsByUser(ctx, actor.ID)
	if err != nil {
		return nil, err
	}
	out := make([]models.PushSubscription, 0, len(rows))
	for _, r := range rows {
		m, err := adapters.PushSubscriptionRowToModel(r)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

// CreateReminder schedules a reminder on an accessible task for actor.
func CreateReminder(
	ctx context.Context,
	actor models.User,
	taskID string,
	rawRemindAt string,
	deps ReminderDeps,
) (models.Reminder, error) {
	// Authorize access to the task's project before creating a reminder (authz-before-persist).
	task, err := getAccessibleTask(ctx, actor, taskID, deps.TaskDeps)
	if err != nil {
		return models.Reminder{}, err
	}
	remindAt, err := logic.ValidateRemindAt(rawRemindAt)
	if err != nil {
		return models.Reminder{}, err
	}
	reminder := logic.NewReminder(deps.newID(), task.ID, actor.ID, remindAt, deps.now())
	if err := deps.Store.CreateReminder(ctx, adapters.ReminderModelToRow(reminder)); err != nil {
		return models.Reminder{}, err
	}
	return reminder, nil
}

// ListTaskReminders returns actor's active reminders for an accessible task.
func ListTaskReminders(ctx context.Context, actor models.User, taskID string, deps ReminderDeps) ([]models.Reminder, error) {
	task, err := getAccessibleTask(ctx, actor, taskID, deps.TaskDeps)
	if err != nil {
		return nil, err
	}
	rows, err := deps.Store.ListRemindersByTask(ctx, task.ID, actor.ID)
	if err != nil {
		return nil, err
	}
	out := make([]models.Reminder, 0, len(rows))
	for _, r := range rows {
		m, err := adapters.ReminderRowToModel(r)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

// DeleteReminder soft-deletes a reminder owned by actor.
func DeleteReminder(ctx context.Context, actor models.User, reminderID string, deps ReminderDeps) error {
	row, err := deps.Store.GetReminderByID(ctx, reminderID)
	if err != nil {
		return err
	}
	reminder, err := adapters.ReminderRowToModel(row)
	if err != nil {
		return err
	}
	if reminder.UserID != actor.ID {
		return domainerrors.Wrap(domainerrors.ErrNotFound, "reminder not found")
	}
	return deps.Store.SoftDeleteReminder(ctx, reminder.ID, deps.now().Format(time.RFC3339))
}

// SendTestPush sends an immediate test Web Push notification to all of actor's registered devices.
func SendTestPush(ctx context.Context, actor models.User, deps ReminderDeps) (models.DispatchSummary, error) {
	if deps.PushSender == nil {
		return models.DispatchSummary{}, domainerrors.Wrap(domainerrors.ErrInvalidInput, "web push is not configured on this server")
	}
	subs, err := ListMyPushSubscriptions(ctx, actor, deps)
	if err != nil {
		return models.DispatchSummary{}, err
	}
	if len(subs) == 0 {
		return models.DispatchSummary{}, domainerrors.Wrap(domainerrors.ErrNotFound, "no push subscriptions registered for this account")
	}

	var summary models.DispatchSummary
	summary.Checked = len(subs)
	payload := models.PushPayload{
		Title: "Feitin",
		Body:  "Notificações Web Push ativadas com sucesso!",
		URL:   "/",
	}

	for _, sub := range subs {
			res, sendErr := deps.PushSender.Send(ctx, sub, payload)
			if sendErr != nil && !res.Expired {
				// Retry once on transient push-service error (e.g. APNs/Mozilla 502/503 or brief timeout).
				select {
				case <-ctx.Done():
				case <-time.After(1500 * time.Millisecond):
					res, sendErr = deps.PushSender.Send(ctx, sub, payload)
				}
			}
			if res.Expired {
				_ = deps.Store.DeleteSubscriptionByID(ctx, sub.ID)
				summary.PrunedEndpoints++
				continue
			}
			if sendErr != nil {
				summary.FailedDeliveries++
				summary.LastError = sendErr.Error()
				continue
			}
		summary.Sent++
	}
	return summary, nil
}

// DispatchDueReminders checks for due unsent reminders, sends Web Push notifications,
// prunes expired (404/410) subscriptions, and stamps sent_at idempotently.
func DispatchDueReminders(ctx context.Context, deps ReminderDeps) (models.DispatchSummary, error) {
	if deps.PushSender == nil {
		return models.DispatchSummary{}, nil
	}

	now := deps.now()
	nowStr := now.Format(time.RFC3339)

	dueRows, err := deps.Store.ListDueReminders(ctx, nowStr, 100)
	if err != nil {
		return models.DispatchSummary{}, err
	}

	var summary models.DispatchSummary
	summary.Checked = len(dueRows)

	for _, due := range dueRows {
		rem, err := adapters.ReminderRowToModel(due.Reminder)
		if err != nil {
			continue
		}

		subRows, err := deps.Store.ListSubscriptionsByUser(ctx, rem.UserID)
		if err != nil {
			continue
		}

		// Claim sent_at before sending so restarts never double-fire a reminder.
		claimed, err := deps.Store.MarkReminderSent(ctx, rem.ID, nowStr)
		if err != nil || !claimed {
			continue
		}

		if len(subRows) == 0 {
			continue
		}

		payload := models.PushPayload{
			Title:  "Lembrete · Feitin",
			Body:   due.TaskTitle,
			TaskID: rem.TaskID,
			URL:    "/",
		}

		deliveredAny := false
		for _, sr := range subRows {
			sub, err := adapters.PushSubscriptionRowToModel(sr)
			if err != nil {
				continue
			}
			res, sendErr := deps.PushSender.Send(ctx, sub, payload)
			if res.Expired {
				_ = deps.Store.DeleteSubscriptionByID(ctx, sub.ID)
				summary.PrunedEndpoints++
				continue
			}
			if sendErr != nil {
				summary.FailedDeliveries++
				continue
			}
			deliveredAny = true
		}
		if deliveredAny {
			summary.Sent++
		}
	}

	// Also dispatch opt-in daily digest notifications once per local day per user.
	localNow := now.In(time.Local)
	todayDate := localNow.Format("2006-01-02")
	currentHHMM := localNow.Format("15:04")
	if digests, err := deps.Store.ListDueDailyDigests(ctx, todayDate, currentHHMM); err == nil {
		for _, dg := range digests {
			claimed, claimErr := deps.Store.MarkDailyDigestSent(ctx, dg.UserID, todayDate)
			if claimErr != nil || !claimed {
				continue
			}
			if dg.TodayCount+dg.OverdueCount == 0 {
				continue
			}
			subRows, subErr := deps.Store.ListSubscriptionsByUser(ctx, dg.UserID)
			if subErr != nil || len(subRows) == 0 {
				continue
			}
			payload := models.PushPayload{
				Title: "Resumo do dia · Feitin",
				Body:  logic.FormatDailyDigestBody(dg.TodayCount, dg.OverdueCount),
				URL:   "/",
			}
			deliveredAny := false
			for _, sr := range subRows {
				sub, err := adapters.PushSubscriptionRowToModel(sr)
				if err != nil {
					continue
				}
				res, sendErr := deps.PushSender.Send(ctx, sub, payload)
				if res.Expired {
					_ = deps.Store.DeleteSubscriptionByID(ctx, sub.ID)
					summary.PrunedEndpoints++
					continue
				}
				if sendErr != nil {
					summary.FailedDeliveries++
					continue
				}
				deliveredAny = true
			}
			if deliveredAny {
				summary.Sent++
			}
		}
	}

	return summary, nil
}

// GetPushPreferences returns the authenticated user's notification preferences.
func GetPushPreferences(ctx context.Context, actor models.User, deps ReminderDeps) (models.PushPreferences, error) {
	row, err := deps.Store.GetPushPreferences(ctx, actor.ID)
	if err != nil {
		return models.PushPreferences{}, err
	}
	return models.PushPreferences{
		DailyDigestEnabled: row.DailyDigestEnabled,
		DailyDigestTime:    row.DailyDigestTime,
	}, nil
}

// UpdatePushPreferences validates and saves the authenticated user's notification preferences.
func UpdatePushPreferences(ctx context.Context, actor models.User, input models.PushPreferences, deps ReminderDeps) (models.PushPreferences, error) {
	validTime, err := logic.ValidateDailyDigestTime(input.DailyDigestTime)
	if err != nil {
		return models.PushPreferences{}, err
	}
	prefs := models.PushPreferences{
		DailyDigestEnabled: input.DailyDigestEnabled,
		DailyDigestTime:    validTime,
	}
	if err := deps.Store.UpdatePushPreferences(ctx, actor.ID, remindersdb.PushPreferencesRow{
		DailyDigestEnabled: prefs.DailyDigestEnabled,
		DailyDigestTime:    prefs.DailyDigestTime,
	}, deps.now().Format(time.RFC3339)); err != nil {
		return models.PushPreferences{}, err
	}
	return prefs, nil
}

func (d ReminderDeps) now() time.Time {
	if d.Now != nil {
		return d.Now().UTC()
	}
	return time.Now().UTC()
}

func (d ReminderDeps) newID() string {
	if d.NewID != nil {
		return d.NewID()
	}
	return uuid.NewString()
}
