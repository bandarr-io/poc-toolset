package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ---------------------------------------------------------------- users

// ListUsers returns every account. Admin only: this is the user-management view.
func (s *Store) ListUsers(ctx context.Context, u User) ([]User, error) {
	if !u.IsAdmin() {
		return nil, ErrNotAllowed
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+userColumns+` FROM users u ORDER BY lower(u.email)`)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()

	out := []User{}
	for rows.Next() {
		usr, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, usr)
	}
	return out, rows.Err()
}

// SetUserStatus enables or disables an account. Disabling also ends its
// sessions -- "disabled" must mean logged out now, not at next login.
func (s *Store) SetUserStatus(ctx context.Context, actor User, userID, status string) (User, error) {
	if !actor.IsAdmin() {
		return User{}, ErrNotAllowed
	}
	if status != "active" && status != "disabled" {
		return User{}, fmt.Errorf("status must be active or disabled")
	}
	// The last admin locking themselves out is unrecoverable without SQL.
	if actor.ID == userID && status == "disabled" {
		return User{}, fmt.Errorf("you cannot disable your own account")
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE users SET status = $2 WHERE id = $1`, userID, status)
	if err != nil {
		return User{}, fmt.Errorf("set user status: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return User{}, ErrNotFound
	}
	if status == "disabled" {
		_, _ = s.db.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = $1`, userID)
	}
	return s.GetUserByID(ctx, userID)
}

// SetUserRole changes an account's role, admin only. Two guards: you cannot
// change your own role (the demote-yourself foot-gun), and the last active
// admin cannot be demoted -- an instance with no admin is unrecoverable
// without SQL. Sessions are untouched; the new role applies on the user's
// next request, since authorization reads the user row every time.
func (s *Store) SetUserRole(ctx context.Context, actor User, userID string, role Role) (User, error) {
	if !actor.IsAdmin() {
		return User{}, ErrNotAllowed
	}
	if role != RoleAdmin && role != RoleOperator && role != RoleCustomer {
		return User{}, fmt.Errorf("role must be elastic_admin, elastic_operator, or customer_user")
	}
	if actor.ID == userID {
		return User{}, fmt.Errorf("you cannot change your own role; ask another admin")
	}
	// The demotion guard runs in the same statement as the update so two
	// concurrent demotions cannot each see "another admin remains".
	res, err := s.db.ExecContext(ctx, `
		UPDATE users SET role = $2 WHERE id = $1
		   AND ($2 = 'elastic_admin'
		        OR role <> 'elastic_admin'
		        OR EXISTS (SELECT 1 FROM users o
		                    WHERE o.role = 'elastic_admin' AND o.status = 'active' AND o.id <> $1))`,
		userID, string(role))
	if err != nil {
		return User{}, fmt.Errorf("set user role: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		// Either the user does not exist or they are the last active admin.
		if _, err := s.GetUserByID(ctx, userID); err != nil {
			return User{}, err
		}
		return User{}, fmt.Errorf("cannot demote the last active admin")
	}
	return s.GetUserByID(ctx, userID)
}

// ---------------------------------------------------------------- invites

// ListOpenInvites returns unconsumed allowlist entries. Admin only.
func (s *Store) ListOpenInvites(ctx context.Context, u User) ([]Invite, error) {
	if !u.IsAdmin() {
		return nil, ErrNotAllowed
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, email, role, poc_id, expires_at FROM allowed_emails
		  WHERE consumed_at IS NULL ORDER BY created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("list invites: %w", err)
	}
	defer rows.Close()

	out := []Invite{}
	for rows.Next() {
		var inv Invite
		if err := rows.Scan(&inv.ID, &inv.Email, &inv.Role, &inv.POCID, &inv.ExpiresAt); err != nil {
			return nil, err
		}
		out = append(out, inv)
	}
	return out, rows.Err()
}

// RevokeInvite deletes an unconsumed allowlist entry.
func (s *Store) RevokeInvite(ctx context.Context, u User, inviteID string) error {
	if !u.IsAdmin() {
		return ErrNotAllowed
	}
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM allowed_emails WHERE id = $1 AND consumed_at IS NULL`, inviteID)
	if err != nil {
		return fmt.Errorf("revoke invite: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------------------------------------------------------------- password reset

// CreatePasswordReset mints a one-time reset token for a user. The caller hands
// the resulting link to the person out of band; only the hash is stored.
// CreateSelfServiceReset mints a reset for whoever owns an address, with no
// acting admin. It reports whether an active account existed, but callers must
// answer the user identically either way -- the endpoint must not become an
// account-existence oracle.
func (s *Store) CreateSelfServiceReset(ctx context.Context, email string, tokenHash []byte, ttl time.Duration) (User, bool, error) {
	u, _, err := s.GetUserByEmail(ctx, email)
	if errors.Is(err, ErrNotFound) {
		return User{}, false, nil
	}
	if err != nil {
		return User{}, false, err
	}
	if u.Status != "active" {
		return User{}, false, nil
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM password_resets WHERE user_id = $1`, u.ID); err != nil {
		return User{}, false, fmt.Errorf("clear old resets: %w", err)
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO password_resets (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		tokenHash, u.ID, time.Now().Add(ttl)); err != nil {
		return User{}, false, fmt.Errorf("create reset: %w", err)
	}
	return u, true, nil
}

func (s *Store) CreatePasswordReset(ctx context.Context, actor User, userID string, tokenHash []byte, ttl time.Duration) error {
	if !actor.IsAdmin() {
		return ErrNotAllowed
	}
	if _, err := s.GetUserByID(ctx, userID); err != nil {
		return err
	}
	// One outstanding reset per user: a new one invalidates the old.
	if _, err := s.db.ExecContext(ctx,
		`DELETE FROM password_resets WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("clear old resets: %w", err)
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO password_resets (token_hash, user_id, created_by, expires_at)
		 VALUES ($1, $2, $3, $4)`,
		tokenHash, userID, actor.ID, time.Now().Add(ttl)); err != nil {
		return fmt.Errorf("create reset: %w", err)
	}
	return nil
}

var ErrResetInvalid = fmt.Errorf("that reset link is invalid or has expired")

// ConsumePasswordReset sets a new password from a reset token. Single use, and
// it ends every session the account had -- whoever held the old password is out.
func (s *Store) ConsumePasswordReset(ctx context.Context, tokenHash []byte, newHash string) (User, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()

	var userID string
	var expires time.Time
	var used sql.NullTime
	err = tx.QueryRowContext(ctx,
		`SELECT user_id, expires_at, used_at FROM password_resets
		  WHERE token_hash = $1 FOR UPDATE`, tokenHash).Scan(&userID, &expires, &used)
	if err == sql.ErrNoRows {
		return User{}, ErrResetInvalid
	}
	if err != nil {
		return User{}, fmt.Errorf("look up reset: %w", err)
	}
	if used.Valid || time.Now().After(expires) {
		return User{}, ErrResetInvalid
	}

	if _, err := tx.ExecContext(ctx,
		`UPDATE users SET password_hash = $2, status = 'active' WHERE id = $1`,
		userID, newHash); err != nil {
		return User{}, fmt.Errorf("set password: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE password_resets SET used_at = now() WHERE token_hash = $1`, tokenHash); err != nil {
		return User{}, fmt.Errorf("mark reset used: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM sessions WHERE user_id = $1`, userID); err != nil {
		return User{}, fmt.Errorf("end sessions: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return User{}, err
	}
	return s.GetUserByID(ctx, userID)
}

// ChangePassword is the logged-in self-service path; it requires the current
// password and keeps the current session alive while ending the others.
func (s *Store) ChangePassword(ctx context.Context, u User, newHash string, keepSession []byte) error {
	if _, err := s.db.ExecContext(ctx,
		`UPDATE users SET password_hash = $2 WHERE id = $1`, u.ID, newHash); err != nil {
		return fmt.Errorf("change password: %w", err)
	}
	_, _ = s.db.ExecContext(ctx,
		`DELETE FROM sessions WHERE user_id = $1 AND token_hash <> $2`, u.ID, keepSession)
	return nil
}

// ---------------------------------------------------------------- audit view

// AuditRow is one global audit event, for the admin screen. Unlike the
// per-engagement activity feed this includes everything: auth events, admin
// actions, and events tied to no engagement.
type AuditRow struct {
	ID         int64           `json:"id"`
	OccurredAt time.Time       `json:"occurred_at"`
	ActorEmail string          `json:"actor_email"`
	POCID      string          `json:"poc_id"`
	Action     string          `json:"action"`
	EntityType string          `json:"entity_type"`
	Detail     json.RawMessage `json:"detail"`
	IP         string          `json:"ip"`
}

// ListAudit returns the newest audit events, admin-only. q filters on action
// or actor email; beforeID pages backwards (0 means from the top). The log is
// read-only here by construction -- there is no update or delete path.
func (s *Store) ListAudit(ctx context.Context, u User, q string, beforeID int64, limit int) ([]AuditRow, error) {
	if !u.IsAdmin() {
		return nil, ErrNotAllowed
	}
	if limit < 1 || limit > 200 {
		limit = 50
	}
	where := "TRUE"
	args := []any{limit}
	if q = strings.TrimSpace(q); q != "" {
		where = "(action ILIKE $2 OR actor_email ILIKE $2)"
		args = append(args, "%"+q+"%")
	}
	if beforeID > 0 {
		where += fmt.Sprintf(" AND id < $%d", len(args)+1)
		args = append(args, beforeID)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, occurred_at, actor_email, coalesce(poc_id::text, ''), action,
		       entity_type, detail, coalesce(host(ip), '')
		  FROM audit_events
		 WHERE `+where+`
		 ORDER BY id DESC
		 LIMIT $1`, args...)
	if err != nil {
		return nil, fmt.Errorf("list audit: %w", err)
	}
	defer rows.Close()

	out := []AuditRow{}
	for rows.Next() {
		var r AuditRow
		if err := rows.Scan(&r.ID, &r.OccurredAt, &r.ActorEmail, &r.POCID, &r.Action,
			&r.EntityType, &r.Detail, &r.IP); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
