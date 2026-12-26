package remindersdb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	domainerrors "github.com/squiter/feitin/backend/internal/errors"
)

// SQLiteStore implements Store backed by SQLite.
type SQLiteStore struct {
	db *sql.DB
}

// NewSQLiteStore constructs a reminders Store using db.
func NewSQLiteStore(db *sql.DB) *SQLiteStore {
	return &SQLiteStore{db: db}
}

func (s *SQLiteStore) UpsertSubscription(ctx context.Context, row PushSubscriptionRow) error {
	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO push_subscriptions (id, user_id, endpoint, p256dh, auth, user_agent, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(endpoint) DO UPDATE SET
		     user_id = excluded.user_id,
		     p256dh = excluded.p256dh,
		     auth = excluded.auth,
		     user_agent = excluded.user_agent,
		     updated_at = excluded.updated_at`,
		row.ID,
		row.UserID,
		row.Endpoint,
		row.P256DH,
		row.Auth,
		row.UserAgent,
		row.CreatedAt,
		row.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("upsert push subscription: %w", err)
	}
	return nil
}

func (s *SQLiteStore) ListSubscriptionsByUser(ctx context.Context, userID string) ([]PushSubscriptionRow, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, user_id, endpoint, p256dh, auth, user_agent, created_at, updated_at
		 FROM push_subscriptions
		 WHERE user_id = ?
		 ORDER BY created_at ASC`,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("list push subscriptions: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []PushSubscriptionRow
	for rows.Next() {
		var r PushSubscriptionRow
		if err := rows.Scan(&r.ID, &r.UserID, &r.Endpoint, &r.P256DH, &r.Auth, &r.UserAgent, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan push subscription: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) DeleteSubscriptionByEndpoint(ctx context.Context, userID string, endpoint string) error {
	if _, err := s.db.ExecContext(
		ctx,
		`DELETE FROM push_subscriptions WHERE user_id = ? AND endpoint = ?`,
		userID,
		endpoint,
	); err != nil {
		return fmt.Errorf("delete push subscription by endpoint: %w", err)
	}
	return nil
}

func (s *SQLiteStore) DeleteSubscriptionByID(ctx context.Context, subscriptionID string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE id = ?`, subscriptionID); err != nil {
		return fmt.Errorf("delete push subscription by id: %w", err)
	}
	return nil
}

func (s *SQLiteStore) CreateReminder(ctx context.Context, row ReminderRow) error {
	isAutoInt := 0
	if row.IsAuto {
		isAutoInt = 1
	}
	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO reminders (id, task_id, user_id, remind_at, is_auto, sent_at, created_at, updated_at, deleted_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		row.ID,
		row.TaskID,
		row.UserID,
		row.RemindAt,
		isAutoInt,
		nullableStr(row.MaybeSentAt),
		row.CreatedAt,
		row.UpdatedAt,
		nullableStr(row.MaybeDeletedAt),
	)
	if err != nil {
		return fmt.Errorf("insert reminder: %w", err)
	}
	return nil
}

func (s *SQLiteStore) GetReminderByID(ctx context.Context, reminderID string) (ReminderRow, error) {
	var (
		r         ReminderRow
		sentAt    sql.NullString
		deletedAt sql.NullString
	)
	err := s.db.QueryRowContext(
		ctx,
		`SELECT id, task_id, user_id, remind_at, sent_at, created_at, updated_at, deleted_at
		 FROM reminders
		 WHERE id = ? AND deleted_at IS NULL`,
		reminderID,
	).Scan(&r.ID, &r.TaskID, &r.UserID, &r.RemindAt, &sentAt, &r.CreatedAt, &r.UpdatedAt, &deletedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ReminderRow{}, domainerrors.Wrap(domainerrors.ErrNotFound, "reminder not found")
	}
	if err != nil {
		return ReminderRow{}, fmt.Errorf("get reminder: %w", err)
	}
	r.MaybeSentAt = nullStrPtr(sentAt)
	r.MaybeDeletedAt = nullStrPtr(deletedAt)
	return r, nil
}

func (s *SQLiteStore) ListRemindersByTask(ctx context.Context, taskID string, userID string) ([]ReminderRow, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, task_id, user_id, remind_at, is_auto, sent_at, created_at, updated_at, deleted_at
		 FROM reminders
		 WHERE task_id = ? AND user_id = ? AND deleted_at IS NULL
		 ORDER BY remind_at ASC`,
		taskID,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("list reminders by task: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []ReminderRow
	for rows.Next() {
		var (
			r         ReminderRow
			isAutoInt int
			sentAt    sql.NullString
			deletedAt sql.NullString
		)
		if err := rows.Scan(&r.ID, &r.TaskID, &r.UserID, &r.RemindAt, &isAutoInt, &sentAt, &r.CreatedAt, &r.UpdatedAt, &deletedAt); err != nil {
			return nil, fmt.Errorf("scan reminder: %w", err)
		}
		r.IsAuto = isAutoInt != 0
		r.MaybeSentAt = nullStrPtr(sentAt)
		r.MaybeDeletedAt = nullStrPtr(deletedAt)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) SoftDeleteReminder(ctx context.Context, reminderID string, deletedAtRFC3339 string) error {
	res, err := s.db.ExecContext(
		ctx,
		`UPDATE reminders SET deleted_at = ?, updated_at = ? WHERE id = ? AND deleted_at IS NULL`,
		deletedAtRFC3339,
		deletedAtRFC3339,
		reminderID,
	)
	if err != nil {
		return fmt.Errorf("soft delete reminder: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("soft delete reminder rows affected: %w", err)
	}
	if affected == 0 {
		return domainerrors.Wrap(domainerrors.ErrNotFound, "reminder not found")
	}
	return nil
}

func (s *SQLiteStore) SoftDeletePendingAutoReminders(ctx context.Context, taskID string, userID string, deletedAtRFC3339 string) error {
	_, err := s.db.ExecContext(
		ctx,
		`UPDATE reminders
		 SET deleted_at = ?, updated_at = ?
		 WHERE task_id = ? AND user_id = ? AND is_auto = 1 AND sent_at IS NULL AND deleted_at IS NULL`,
		deletedAtRFC3339,
		deletedAtRFC3339,
		taskID,
		userID,
	)
	if err != nil {
		return fmt.Errorf("soft delete pending auto reminders: %w", err)
	}
	return nil
}

func (s *SQLiteStore) GetPushPreferences(ctx context.Context, userID string) (PushPreferencesRow, error) {
	var (
		enabledInt int
		digestTime string
	)
	err := s.db.QueryRowContext(
		ctx,
		`SELECT daily_digest_enabled, daily_digest_time FROM users WHERE id = ?`,
		userID,
	).Scan(&enabledInt, &digestTime)
	if errors.Is(err, sql.ErrNoRows) {
		return PushPreferencesRow{}, domainerrors.Wrap(domainerrors.ErrNotFound, "user not found")
	}
	if err != nil {
		return PushPreferencesRow{}, fmt.Errorf("get push preferences: %w", err)
	}
	if digestTime == "" {
		digestTime = "08:00"
	}
	return PushPreferencesRow{
		DailyDigestEnabled: enabledInt != 0,
		DailyDigestTime:    digestTime,
	}, nil
}

func (s *SQLiteStore) UpdatePushPreferences(ctx context.Context, userID string, prefs PushPreferencesRow, updatedAtRFC3339 string) error {
	enabledInt := 0
	if prefs.DailyDigestEnabled {
		enabledInt = 1
	}
	_, err := s.db.ExecContext(
		ctx,
		`UPDATE users SET daily_digest_enabled = ?, daily_digest_time = ?, updated_at = ? WHERE id = ?`,
		enabledInt,
		prefs.DailyDigestTime,
		updatedAtRFC3339,
		userID,
	)
	if err != nil {
		return fmt.Errorf("update push preferences: %w", err)
	}
	return nil
}

func (s *SQLiteStore) ListDueDailyDigests(ctx context.Context, todayDate string, currentHHMM string) ([]DueDailyDigestRow, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT
			u.id,
			COALESCE(SUM(CASE WHEN t.due_date = ? THEN 1 ELSE 0 END), 0) AS today_count,
			COALESCE(SUM(CASE WHEN t.due_date < ? THEN 1 ELSE 0 END), 0) AS overdue_count
		 FROM users u
		 LEFT JOIN projects p
		   ON p.deleted_at IS NULL
		   AND (p.owner_user_id = u.id OR EXISTS (SELECT 1 FROM project_members pm WHERE pm.project_id = p.id AND pm.user_id = u.id))
		 LEFT JOIN tasks t
		   ON t.project_id = p.id
		   AND t.deleted_at IS NULL
		   AND t.completed_at IS NULL
		   AND t.due_date IS NOT NULL
		   AND t.due_date <= ?
		 WHERE u.daily_digest_enabled = 1
		   AND u.daily_digest_time <= ?
		   AND (u.last_daily_digest_date IS NULL OR u.last_daily_digest_date < ?)
		 GROUP BY u.id`,
		todayDate,
		todayDate,
		todayDate,
		currentHHMM,
		todayDate,
	)
	if err != nil {
		return nil, fmt.Errorf("list due daily digests: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []DueDailyDigestRow
	for rows.Next() {
		var r DueDailyDigestRow
		if err := rows.Scan(&r.UserID, &r.TodayCount, &r.OverdueCount); err != nil {
			return nil, fmt.Errorf("scan due daily digest: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) MarkDailyDigestSent(ctx context.Context, userID string, todayDate string) (bool, error) {
	res, err := s.db.ExecContext(
		ctx,
		`UPDATE users
		 SET last_daily_digest_date = ?
		 WHERE id = ? AND (last_daily_digest_date IS NULL OR last_daily_digest_date < ?)`,
		todayDate,
		userID,
		todayDate,
	)
	if err != nil {
		return false, fmt.Errorf("mark daily digest sent: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("mark daily digest sent rows affected: %w", err)
	}
	return affected == 1, nil
}

func (s *SQLiteStore) ListDueReminders(ctx context.Context, nowRFC3339 string, limit int) ([]DueReminderRow, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT r.id, r.task_id, r.user_id, r.remind_at, r.sent_at, r.created_at, r.updated_at, r.deleted_at, t.title
		 FROM reminders r
		 INNER JOIN users u ON u.id = r.user_id
		 INNER JOIN tasks t ON t.id = r.task_id
		 INNER JOIN projects p ON p.id = t.project_id
		 WHERE r.deleted_at IS NULL
		   AND r.sent_at IS NULL
		   AND r.remind_at <= ?
		   AND t.deleted_at IS NULL
		   AND t.completed_at IS NULL
		   AND p.deleted_at IS NULL
		   AND (p.owner_user_id = r.user_id OR EXISTS (SELECT 1 FROM project_members pm WHERE pm.project_id = p.id AND pm.user_id = r.user_id))
		 ORDER BY r.remind_at ASC
		 LIMIT ?`,
		nowRFC3339,
		limit,
	)
	if err != nil {
		return nil, fmt.Errorf("list due reminders: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []DueReminderRow
	for rows.Next() {
		var (
			item      DueReminderRow
			sentAt    sql.NullString
			deletedAt sql.NullString
		)
		if err := rows.Scan(
			&item.Reminder.ID,
			&item.Reminder.TaskID,
			&item.Reminder.UserID,
			&item.Reminder.RemindAt,
			&sentAt,
			&item.Reminder.CreatedAt,
			&item.Reminder.UpdatedAt,
			&deletedAt,
			&item.TaskTitle,
		); err != nil {
			return nil, fmt.Errorf("scan due reminder: %w", err)
		}
		item.Reminder.MaybeSentAt = nullStrPtr(sentAt)
		item.Reminder.MaybeDeletedAt = nullStrPtr(deletedAt)
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) MarkReminderSent(ctx context.Context, reminderID string, sentAtRFC3339 string) (bool, error) {
	res, err := s.db.ExecContext(
		ctx,
		`UPDATE reminders SET sent_at = ?, updated_at = ? WHERE id = ? AND sent_at IS NULL AND deleted_at IS NULL`,
		sentAtRFC3339,
		sentAtRFC3339,
		reminderID,
	)
	if err != nil {
		return false, fmt.Errorf("mark reminder sent: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("mark reminder sent rows affected: %w", err)
	}
	return affected == 1, nil
}

func nullableStr(maybe *string) sql.NullString {
	if maybe == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *maybe, Valid: true}
}

func nullStrPtr(v sql.NullString) *string {
	if !v.Valid {
		return nil
	}
	s := v.String
	return &s
}
