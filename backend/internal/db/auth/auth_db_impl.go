package authdb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	domainerrors "github.com/squiter/feitin/backend/internal/errors"
)

// SQLiteStore implements Store backed by a single SQLite database handle.
type SQLiteStore struct {
	db *sql.DB
}

// NewSQLiteStore constructs an auth Store using db.
func NewSQLiteStore(db *sql.DB) *SQLiteStore {
	return &SQLiteStore{db: db}
}

func (s *SQLiteStore) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

func (s *SQLiteStore) CountUsers(ctx context.Context) (int, error) {
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		return 0, fmt.Errorf("count users: %w", err)
	}
	return count, nil
}

func (s *SQLiteStore) GetUserByID(ctx context.Context, userID string) (UserRow, error) {
	var row UserRow
	err := s.db.QueryRowContext(
		ctx,
		`SELECT id, email, display_name, password_hash, role, scope, invite_quota, created_at, updated_at
		 FROM users WHERE id = ?`,
		userID,
	).Scan(
		&row.ID,
		&row.Email,
		&row.DisplayName,
		&row.PasswordHash,
		&row.Role,
		&row.Scope,
		&row.InviteQuota,
		&row.CreatedAt,
		&row.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return UserRow{}, domainerrors.Wrap(domainerrors.ErrNotFound, "user not found")
	}
	if err != nil {
		return UserRow{}, fmt.Errorf("get user by id: %w", err)
	}
	return row, nil
}

func (s *SQLiteStore) MaybeGetUserByEmail(ctx context.Context, normalizedEmail string) (*UserRow, error) {
	var row UserRow
	err := s.db.QueryRowContext(
		ctx,
		`SELECT id, email, display_name, password_hash, role, scope, invite_quota, created_at, updated_at
		 FROM users WHERE email = ?`,
		normalizedEmail,
	).Scan(
		&row.ID,
		&row.Email,
		&row.DisplayName,
		&row.PasswordHash,
		&row.Role,
		&row.Scope,
		&row.InviteQuota,
		&row.CreatedAt,
		&row.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get user by email: %w", err)
	}
	return &row, nil
}

func (s *SQLiteStore) CreateBootstrapUserAndSession(ctx context.Context, user UserRow, session SessionRow) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin bootstrap tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		return fmt.Errorf("count users in bootstrap tx: %w", err)
	}
	if count > 0 {
		return domainerrors.Wrap(domainerrors.ErrForbidden, "an invite token is required")
	}

	if err := insertUserTx(ctx, tx, user); err != nil {
		return err
	}
	if err := insertSessionTx(ctx, tx, session); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit bootstrap tx: %w", err)
	}
	return nil
}

func (s *SQLiteStore) RedeemInviteAndCreateUserAndSession(
	ctx context.Context,
	inviteTokenHash string,
	nowRFC3339 string,
	user UserRow,
	session SessionRow,
) (*string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin redeem invite tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := insertUserTx(ctx, tx, user); err != nil {
		return nil, err
	}

	var projectID sql.NullString
	err = tx.QueryRowContext(
		ctx,
		`SELECT project_id FROM invites WHERE token_hash = ? AND used_at IS NULL AND expires_at > ?`,
		inviteTokenHash,
		nowRFC3339,
	).Scan(&projectID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domainerrors.Wrap(domainerrors.ErrForbidden, "invite is invalid, expired, or already used")
	}
	if err != nil {
		return nil, fmt.Errorf("read invite project_id: %w", err)
	}

	res, err := tx.ExecContext(
		ctx,
		`UPDATE invites
		 SET used_by_user_id = ?, used_at = ?
		 WHERE token_hash = ? AND used_at IS NULL AND expires_at > ?`,
		user.ID,
		nowRFC3339,
		inviteTokenHash,
		nowRFC3339,
	)
	if err != nil {
		return nil, fmt.Errorf("consume invite: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("invite rows affected: %w", err)
	}
	if affected != 1 {
		return nil, domainerrors.Wrap(domainerrors.ErrForbidden, "invite is invalid, expired, or already used")
	}

	var joinedProjectID *string
	if projectID.Valid && projectID.String != "" {
		v := projectID.String
		joinedProjectID = &v
		if _, err := tx.ExecContext(
			ctx,
			`INSERT OR IGNORE INTO project_members (project_id, user_id, role, created_at)
			 VALUES (?, ?, 'editor', ?)`,
			v,
			user.ID,
			nowRFC3339,
		); err != nil {
			return nil, fmt.Errorf("add invited user to project: %w", err)
		}
		if _, err := tx.ExecContext(
			ctx,
			`UPDATE projects SET visibility = 'shared', updated_at = ? WHERE id = ? AND visibility != 'shared'`,
			nowRFC3339,
			v,
		); err != nil {
			return nil, fmt.Errorf("mark invited project shared: %w", err)
		}
	}

	if err := insertSessionTx(ctx, tx, session); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit redeem invite tx: %w", err)
	}
	return joinedProjectID, nil
}

func (s *SQLiteStore) CreateSession(ctx context.Context, session SessionRow) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin create session tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := insertSessionTx(ctx, tx, session); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit create session tx: %w", err)
	}
	return nil
}

func (s *SQLiteStore) MaybeGetSessionByTokenHash(ctx context.Context, tokenHash string) (*SessionRow, error) {
	var row SessionRow
	err := s.db.QueryRowContext(
		ctx,
		`SELECT id, user_id, token_hash, expires_at, created_at, last_seen_at
		 FROM sessions WHERE token_hash = ?`,
		tokenHash,
	).Scan(
		&row.ID,
		&row.UserID,
		&row.TokenHash,
		&row.ExpiresAt,
		&row.CreatedAt,
		&row.LastSeenAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get session by token hash: %w", err)
	}
	return &row, nil
}

func (s *SQLiteStore) TouchSession(ctx context.Context, sessionID string, lastSeenAtRFC3339 string) error {
	if _, err := s.db.ExecContext(
		ctx,
		`UPDATE sessions SET last_seen_at = ? WHERE id = ?`,
		lastSeenAtRFC3339,
		sessionID,
	); err != nil {
		return fmt.Errorf("touch session: %w", err)
	}
	return nil
}

func (s *SQLiteStore) DeleteSessionByTokenHash(ctx context.Context, tokenHash string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

func (s *SQLiteStore) CreateInvite(ctx context.Context, invite InviteRow) error {
	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO invites (id, token_hash, created_by_user_id, scope, project_id, expires_at, used_by_user_id, used_at, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		invite.ID,
		invite.TokenHash,
		invite.CreatedByUserID,
		invite.Scope,
		nullableString(invite.MaybeProjectID),
		invite.ExpiresAt,
		nullableString(invite.MaybeUsedByUserID),
		nullableString(invite.MaybeUsedAt),
		invite.CreatedAt,
	)
	if err != nil {
		if isUniqueConstraintError(err) {
			return domainerrors.Wrap(domainerrors.ErrConflict, "invite already exists")
		}
		return fmt.Errorf("insert invite: %w", err)
	}
	return nil
}

func (s *SQLiteStore) CountInvitesByUser(ctx context.Context, userID string) (int, error) {
	var count int
	if err := s.db.QueryRowContext(
		ctx,
		`SELECT COUNT(*) FROM invites WHERE created_by_user_id = ?`,
		userID,
	).Scan(&count); err != nil {
		return 0, fmt.Errorf("count invites by user: %w", err)
	}
	return count, nil
}

func (s *SQLiteStore) MaybeGetInviteByTokenHash(ctx context.Context, tokenHash string) (*InviteRow, error) {
	var (
		row        InviteRow
		projectID  sql.NullString
		usedByUser sql.NullString
		usedAt     sql.NullString
	)
	err := s.db.QueryRowContext(
		ctx,
		`SELECT id, token_hash, created_by_user_id, scope, project_id, expires_at, used_by_user_id, used_at, created_at
		 FROM invites WHERE token_hash = ?`,
		tokenHash,
	).Scan(
		&row.ID,
		&row.TokenHash,
		&row.CreatedByUserID,
		&row.Scope,
		&projectID,
		&row.ExpiresAt,
		&usedByUser,
		&usedAt,
		&row.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get invite by token hash: %w", err)
	}
	if projectID.Valid {
		v := projectID.String
		row.MaybeProjectID = &v
	}
	if usedByUser.Valid {
		v := usedByUser.String
		row.MaybeUsedByUserID = &v
	}
	if usedAt.Valid {
		v := usedAt.String
		row.MaybeUsedAt = &v
	}
	return &row, nil
}

// ListUserActivity returns every user. ActiveDays counts days with synced edits since activeSinceDate (YYYY-MM-DD).
func (s *SQLiteStore) ListUserActivity(ctx context.Context, activeSinceDate string) ([]UserActivityRow, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT u.id, u.email, u.display_name, u.password_hash, u.role, u.scope, u.invite_quota, u.created_at, u.updated_at,
		        (SELECT max(last_seen_at) FROM sessions WHERE user_id = u.id),
		        (SELECT max(last_used_at) FROM api_tokens WHERE user_id = u.id),
		        (SELECT max(applied_at) FROM applied_mutations WHERE user_id = u.id),
		        (SELECT count(DISTINCT date(applied_at)) FROM applied_mutations WHERE user_id = u.id AND applied_at >= ?)
		 FROM users u
		 ORDER BY u.created_at ASC`,
		activeSinceDate,
	)
	if err != nil {
		return nil, fmt.Errorf("list user activity: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []UserActivityRow
	for rows.Next() {
		var row UserActivityRow
		if err := rows.Scan(
			&row.User.ID,
			&row.User.Email,
			&row.User.DisplayName,
			&row.User.PasswordHash,
			&row.User.Role,
			&row.User.Scope,
			&row.User.InviteQuota,
			&row.User.CreatedAt,
			&row.User.UpdatedAt,
			&row.MaybeLastSeenAt,
			&row.MaybeLastTokenUseAt,
			&row.MaybeLastEditAt,
			&row.ActiveDays,
		); err != nil {
			return nil, fmt.Errorf("scan user activity: %w", err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) CreatePasswordReset(ctx context.Context, reset PasswordResetRow) error {
	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO password_resets (id, user_id, token_hash, created_by_user_id, expires_at, used_at, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		reset.ID,
		reset.UserID,
		reset.TokenHash,
		reset.CreatedByUserID,
		reset.ExpiresAt,
		nullableString(reset.MaybeUsedAt),
		reset.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert password reset: %w", err)
	}
	return nil
}

func (s *SQLiteStore) RedeemPasswordResetAndCreateSession(
	ctx context.Context,
	tokenHash string,
	newPasswordHash string,
	nowRFC3339 string,
	session SessionRow,
) (UserRow, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return UserRow{}, fmt.Errorf("begin password reset tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var resetID, userID string
	err = tx.QueryRowContext(
		ctx,
		`SELECT id, user_id
		 FROM password_resets
		 WHERE token_hash = ? AND used_at IS NULL AND expires_at > ?`,
		tokenHash,
		nowRFC3339,
	).Scan(&resetID, &userID)
	if errors.Is(err, sql.ErrNoRows) {
		return UserRow{}, domainerrors.Wrap(domainerrors.ErrForbidden, "reset link is invalid, expired, or already used")
	}
	if err != nil {
		return UserRow{}, fmt.Errorf("query password reset: %w", err)
	}

	res, err := tx.ExecContext(
		ctx,
		`UPDATE password_resets SET used_at = ? WHERE id = ? AND used_at IS NULL`,
		nowRFC3339,
		resetID,
	)
	if err != nil {
		return UserRow{}, fmt.Errorf("consume password reset: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil || affected != 1 {
		return UserRow{}, domainerrors.Wrap(domainerrors.ErrForbidden, "reset link is invalid, expired, or already used")
	}

	if _, err := tx.ExecContext(
		ctx,
		`UPDATE users SET password_hash = ?, updated_at = ? WHERE id = ?`,
		newPasswordHash,
		nowRFC3339,
		userID,
	); err != nil {
		return UserRow{}, fmt.Errorf("update user password: %w", err)
	}

	// Revoke all previous sessions for security, then insert the fresh session.
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID); err != nil {
		return UserRow{}, fmt.Errorf("revoke old sessions: %w", err)
	}
	session.UserID = userID
	if err := insertSessionTx(ctx, tx, session); err != nil {
		return UserRow{}, err
	}

	var row UserRow
	if err := tx.QueryRowContext(
		ctx,
		`SELECT id, email, display_name, password_hash, role, scope, created_at, updated_at
		 FROM users WHERE id = ?`,
		userID,
	).Scan(
		&row.ID,
		&row.Email,
		&row.DisplayName,
		&row.PasswordHash,
		&row.Role,
		&row.Scope,
		&row.CreatedAt,
		&row.UpdatedAt,
	); err != nil {
		return UserRow{}, fmt.Errorf("reload user after password reset: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return UserRow{}, fmt.Errorf("commit password reset tx: %w", err)
	}
	return row, nil
}

func (s *SQLiteStore) CreateAPIToken(ctx context.Context, row APITokenRow) error {
	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO api_tokens (id, user_id, name, token_hash, last_used_at, created_at, revoked_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		row.ID,
		row.UserID,
		row.Name,
		row.TokenHash,
		nullableString(row.MaybeLastUsedAt),
		row.CreatedAt,
		nullableString(row.MaybeRevokedAt),
	)
	if err != nil {
		return fmt.Errorf("insert api token: %w", err)
	}
	return nil
}

func (s *SQLiteStore) ListActiveAPITokensByUser(ctx context.Context, userID string) ([]APITokenRow, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, user_id, name, token_hash, last_used_at, created_at, revoked_at
		 FROM api_tokens
		 WHERE user_id = ? AND revoked_at IS NULL
		 ORDER BY created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("list api tokens: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []APITokenRow
	for rows.Next() {
		var (
			row        APITokenRow
			lastUsedAt sql.NullString
			revokedAt  sql.NullString
		)
		if err := rows.Scan(
			&row.ID,
			&row.UserID,
			&row.Name,
			&row.TokenHash,
			&lastUsedAt,
			&row.CreatedAt,
			&revokedAt,
		); err != nil {
			return nil, fmt.Errorf("scan api token: %w", err)
		}
		if lastUsedAt.Valid {
			v := lastUsedAt.String
			row.MaybeLastUsedAt = &v
		}
		if revokedAt.Valid {
			v := revokedAt.String
			row.MaybeRevokedAt = &v
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) MaybeGetActiveAPITokenByHash(ctx context.Context, tokenHash string) (*APITokenRow, error) {
	var (
		row        APITokenRow
		lastUsedAt sql.NullString
		revokedAt  sql.NullString
	)
	err := s.db.QueryRowContext(
		ctx,
		`SELECT id, user_id, name, token_hash, last_used_at, created_at, revoked_at
		 FROM api_tokens
		 WHERE token_hash = ? AND revoked_at IS NULL`,
		tokenHash,
	).Scan(
		&row.ID,
		&row.UserID,
		&row.Name,
		&row.TokenHash,
		&lastUsedAt,
		&row.CreatedAt,
		&revokedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get api token by hash: %w", err)
	}
	if lastUsedAt.Valid {
		v := lastUsedAt.String
		row.MaybeLastUsedAt = &v
	}
	if revokedAt.Valid {
		v := revokedAt.String
		row.MaybeRevokedAt = &v
	}
	return &row, nil
}

func (s *SQLiteStore) TouchAPIToken(ctx context.Context, tokenID string, lastUsedAtRFC3339 string) error {
	if _, err := s.db.ExecContext(
		ctx,
		`UPDATE api_tokens SET last_used_at = ? WHERE id = ?`,
		lastUsedAtRFC3339,
		tokenID,
	); err != nil {
		return fmt.Errorf("touch api token: %w", err)
	}
	return nil
}

func (s *SQLiteStore) RevokeAPIToken(ctx context.Context, userID string, tokenID string, revokedAt string) error {
	res, err := s.db.ExecContext(
		ctx,
		`UPDATE api_tokens SET revoked_at = ? WHERE id = ? AND user_id = ? AND revoked_at IS NULL`,
		revokedAt,
		tokenID,
		userID,
	)
	if err != nil {
		return fmt.Errorf("revoke api token: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("revoke api token rows affected: %w", err)
	}
	if affected == 0 {
		return domainerrors.Wrap(domainerrors.ErrNotFound, "token not found")
	}
	return nil
}

func (s *SQLiteStore) CreatePasskey(ctx context.Context, row PasskeyRow) error {
	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO passkeys (id, user_id, name, credential_id, credential_json, created_at, last_used_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		row.ID,
		row.UserID,
		row.Name,
		row.CredentialID,
		row.CredentialJSON,
		row.CreatedAt,
		nullableString(row.MaybeLastUsedAt),
	)
	if err != nil {
		return fmt.Errorf("insert passkey: %w", err)
	}
	return nil
}

func (s *SQLiteStore) ListPasskeysByUser(ctx context.Context, userID string) ([]PasskeyRow, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, user_id, name, credential_id, credential_json, created_at, last_used_at
		 FROM passkeys
		 WHERE user_id = ?
		 ORDER BY created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("list passkeys: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []PasskeyRow
	for rows.Next() {
		var (
			r          PasskeyRow
			lastUsedAt sql.NullString
		)
		if err := rows.Scan(&r.ID, &r.UserID, &r.Name, &r.CredentialID, &r.CredentialJSON, &r.CreatedAt, &lastUsedAt); err != nil {
			return nil, fmt.Errorf("scan passkey: %w", err)
		}
		if lastUsedAt.Valid {
			v := lastUsedAt.String
			r.MaybeLastUsedAt = &v
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) MaybeGetPasskeyByCredentialID(ctx context.Context, credentialID string) (*PasskeyRow, error) {
	var (
		r          PasskeyRow
		lastUsedAt sql.NullString
	)
	err := s.db.QueryRowContext(
		ctx,
		`SELECT id, user_id, name, credential_id, credential_json, created_at, last_used_at
		 FROM passkeys WHERE credential_id = ?`,
		credentialID,
	).Scan(&r.ID, &r.UserID, &r.Name, &r.CredentialID, &r.CredentialJSON, &r.CreatedAt, &lastUsedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get passkey by credential_id: %w", err)
	}
	if lastUsedAt.Valid {
		v := lastUsedAt.String
		r.MaybeLastUsedAt = &v
	}
	return &r, nil
}

func (s *SQLiteStore) UpdatePasskeyCredential(ctx context.Context, id string, credentialJSON string, lastUsedAt string) error {
	_, err := s.db.ExecContext(
		ctx,
		`UPDATE passkeys SET credential_json = ?, last_used_at = ? WHERE id = ?`,
		credentialJSON,
		lastUsedAt,
		id,
	)
	if err != nil {
		return fmt.Errorf("update passkey credential: %w", err)
	}
	return nil
}

func (s *SQLiteStore) DeletePasskey(ctx context.Context, userID string, passkeyID string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM passkeys WHERE id = ? AND user_id = ?`, passkeyID, userID)
	if err != nil {
		return fmt.Errorf("delete passkey: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete passkey rows affected: %w", err)
	}
	if affected == 0 {
		return domainerrors.Wrap(domainerrors.ErrNotFound, "passkey not found")
	}
	return nil
}

func (s *SQLiteStore) CreateInviteRequest(ctx context.Context, row InviteRequestRow) error {
	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO invite_requests (id, email, display_name, note, created_at)
		 VALUES (?, ?, ?, ?, ?)`,
		row.ID,
		row.Email,
		row.DisplayName,
		row.Note,
		row.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert invite request: %w", err)
	}
	return nil
}

func (s *SQLiteStore) ListInviteRequests(ctx context.Context) ([]InviteRequestRow, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, email, display_name, note, created_at
		 FROM invite_requests
		 ORDER BY created_at DESC
		 LIMIT 100`,
	)
	if err != nil {
		return nil, fmt.Errorf("list invite requests: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []InviteRequestRow
	for rows.Next() {
		var r InviteRequestRow
		if err := rows.Scan(&r.ID, &r.Email, &r.DisplayName, &r.Note, &r.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan invite request: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) DeleteInviteRequest(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM invite_requests WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete invite request: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete invite request rows affected: %w", err)
	}
	if affected == 0 {
		return domainerrors.Wrap(domainerrors.ErrNotFound, "invite request not found")
	}
	return nil
}

func nullableString(maybe *string) sql.NullString {
	if maybe == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *maybe, Valid: true}
}

func insertUserTx(ctx context.Context, tx *sql.Tx, user UserRow) error {
	_, err := tx.ExecContext(
		ctx,
		`INSERT INTO users (id, email, display_name, password_hash, role, scope, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		user.ID,
		user.Email,
		user.DisplayName,
		user.PasswordHash,
		user.Role,
		user.Scope,
		user.CreatedAt,
		user.UpdatedAt,
	)
	if err != nil {
		if isUniqueConstraintError(err) {
			return domainerrors.Wrap(domainerrors.ErrConflict, "an account with this email already exists")
		}
		return fmt.Errorf("insert user: %w", err)
	}
	return nil
}

func insertSessionTx(ctx context.Context, tx *sql.Tx, session SessionRow) error {
	_, err := tx.ExecContext(
		ctx,
		`INSERT INTO sessions (id, user_id, token_hash, expires_at, created_at, last_seen_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		session.ID,
		session.UserID,
		session.TokenHash,
		session.ExpiresAt,
		session.CreatedAt,
		session.LastSeenAt,
	)
	if err != nil {
		return fmt.Errorf("insert session: %w", err)
	}
	return nil
}

func isUniqueConstraintError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "UNIQUE constraint failed") || strings.Contains(msg, "constraint failed: UNIQUE")
}
