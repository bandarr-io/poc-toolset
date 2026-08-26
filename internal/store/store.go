package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type Store struct{ db *sql.DB }

func New(db *sql.DB) *Store { return &Store{db: db} }

// visibilityPredicate is the single definition of "may this user see this POC".
// It exists exactly once so the rule cannot drift between call sites. An admin
// sees everything; anyone else sees only POCs they are a member of.
//
// Placeholders: $1 = user id, $2 = user role.
const visibilityPredicate = `(
    $2 IN ('elastic_admin', 'elastic_viewer')
    OR EXISTS (SELECT 1 FROM poc_memberships m WHERE m.poc_id = p.id AND m.user_id = $1)
    -- Templates are shared shape, like the catalog: every Elastic staff member
    -- sees every template, membership or not. Customers never do.
    OR ($2 IN ('elastic_admin', 'elastic_operator', 'elastic_viewer') AND p.is_template)
)`

const pocColumns = `p.id, p.customer_name, p.slug, p.status, p.universal_pass_fail,
                    p.started_on, p.closed_on, p.target_close_on, p.created_at, p.is_template`

func scanPOC(s interface{ Scan(...any) error }) (POC, error) {
	var p POC
	err := s.Scan(&p.ID, &p.CustomerName, &p.Slug, &p.Status, &p.UniversalPassFail,
		&p.StartedOn, &p.ClosedOn, &p.TargetCloseOn, &p.CreatedAt, &p.IsTemplate)
	return p, err
}

// ---------------------------------------------------------------- POCs

// ListPOCs returns only the POCs this user may see.
func (s *Store) ListPOCs(ctx context.Context, u User) ([]POC, error) {
	q := `SELECT ` + pocColumns + ` FROM pocs p WHERE NOT p.is_template AND ` + visibilityPredicate +
		` ORDER BY p.created_at DESC`
	rows, err := s.db.QueryContext(ctx, q, u.ID, string(u.Role))
	if err != nil {
		return nil, fmt.Errorf("list pocs: %w", err)
	}
	defer rows.Close()

	var out []POC
	for rows.Next() {
		p, err := scanPOC(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetPOC returns a POC only if this user may see it. A POC that exists but is out
// of scope is reported as ErrNotFound, not ErrNotAllowed -- an out-of-scope caller
// should not learn that the record exists.
func (s *Store) GetPOC(ctx context.Context, u User, pocID string) (POC, error) {
	q := `SELECT ` + pocColumns + ` FROM pocs p WHERE p.id = $3 AND ` + visibilityPredicate
	p, err := scanPOC(s.db.QueryRowContext(ctx, q, u.ID, string(u.Role), pocID))
	if err == sql.ErrNoRows {
		return POC{}, ErrNotFound
	}
	if err != nil {
		return POC{}, fmt.Errorf("get poc: %w", err)
	}
	return p, nil
}

// CreatePOC creates an engagement and makes the creator a member. Customers may
// not create POCs.
func (s *Store) CreatePOC(ctx context.Context, u User, customerName, slug string) (POC, error) {
	return s.createPOC(ctx, u, customerName, slug, false)
}

// CreateTemplate makes an empty template: a POC in every respect except the
// flag, so the whole authoring UI applies unchanged.
func (s *Store) CreateTemplate(ctx context.Context, u User, name, slug string) (POC, error) {
	return s.createPOC(ctx, u, name, slug, true)
}

func (s *Store) createPOC(ctx context.Context, u User, customerName, slug string, isTemplate bool) (POC, error) {
	if !u.Role.CanAuthor() {
		return POC{}, ErrNotAllowed
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return POC{}, err
	}
	defer tx.Rollback()

	var id string
	if err := tx.QueryRowContext(ctx,
		`INSERT INTO pocs (customer_name, slug, created_by, is_template) VALUES ($1, $2, $3, $4) RETURNING id`,
		customerName, slug, u.ID, isTemplate).Scan(&id); err != nil {
		return POC{}, fmt.Errorf("insert poc: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO poc_memberships (poc_id, user_id, added_by, role) VALUES ($1, $2, $2, 'owner')`,
		id, u.ID); err != nil {
		return POC{}, fmt.Errorf("add creator membership: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return POC{}, err
	}
	return s.GetPOC(ctx, u, id)
}

// AddMember grants a user access to a POC. Only Elastic staff who can already see
// the POC may do this.
func (s *Store) AddMember(ctx context.Context, actor User, pocID, userID string) error {
	return s.AddMemberAs(ctx, actor, pocID, userID, "")
}

// AddMemberAs grants access with an explicit engagement role. An empty role
// defaults by side: staff join as contributors, customers as viewers -- the
// least privilege that is still useful, so promoting is a deliberate act.
func (s *Store) AddMemberAs(ctx context.Context, actor User, pocID, userID string, role MembershipRole) error {
	if !actor.Role.CanAuthor() {
		return ErrNotAllowed
	}
	// Membership is an administrative act on the engagement.
	if err := s.canAdminister(ctx, actor, pocID); err != nil {
		return err
	}
	target, err := s.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	if role == "" {
		role = MemContributor
		if !target.Role.CanAuthor() {
			role = MemViewer
		}
	}
	if err := checkMembershipRole(target, role); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO poc_memberships (poc_id, user_id, added_by, role) VALUES ($1, $2, $3, $4)
		 ON CONFLICT (poc_id, user_id) DO UPDATE SET role = EXCLUDED.role`,
		pocID, userID, actor.ID, string(role)); err != nil {
		return fmt.Errorf("add member: %w", err)
	}
	return nil
}

// SetMemberRole changes an existing member's engagement role.
func (s *Store) SetMemberRole(ctx context.Context, actor User, pocID, userID string, role MembershipRole) error {
	if err := s.canAdminister(ctx, actor, pocID); err != nil {
		return err
	}
	target, err := s.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	if err := checkMembershipRole(target, role); err != nil {
		return err
	}
	// The last owner cannot be demoted, for the same reason the last admin
	// cannot: an engagement nobody can administer needs SQL to rescue.
	res, err := s.db.ExecContext(ctx, `
		UPDATE poc_memberships m SET role = $3
		 WHERE m.poc_id = $1 AND m.user_id = $2
		   AND ($3 = 'owner' OR m.role <> 'owner'
		        OR EXISTS (SELECT 1 FROM poc_memberships o
		                    WHERE o.poc_id = $1 AND o.role = 'owner' AND o.user_id <> $2))`,
		pocID, userID, string(role))
	if err != nil {
		return fmt.Errorf("set member role: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if r, err := s.membershipRole(ctx, userID, pocID); err == nil && r == "" {
			return ErrNotFound
		}
		return fmt.Errorf("this engagement would be left without an owner")
	}
	return nil
}

// checkMembershipRole keeps staff roles on staff and customer roles on
// customers: a customer must never hold an editing role, and a staff member
// must never hold the signing authority the record depends on.
func checkMembershipRole(target User, role MembershipRole) error {
	if target.Role.CanAuthor() || target.Role == RoleViewer {
		if !role.ValidForStaff() {
			return fmt.Errorf("%q is a customer role; staff take owner, contributor, or observer", role)
		}
		// Read-only staff cannot hold an editing membership.
		if !target.Role.CanAuthor() && role.CanEdit() {
			return fmt.Errorf("read-only staff can only be observers")
		}
		return nil
	}
	if !role.ValidForCustomer() {
		return fmt.Errorf("%q is a staff role; customers take signatory or viewer", role)
	}
	return nil
}

// ---------------------------------------------------------------- users

const userColumns = `u.id, u.email, u.display_name, u.role, u.status, u.last_login_at, u.created_at, u.digest_opt_out`

func scanUser(s interface{ Scan(...any) error }) (User, error) {
	var u User
	err := s.Scan(&u.ID, &u.Email, &u.DisplayName, &u.Role, &u.Status, &u.LastLoginAt, &u.CreatedAt, &u.DigestOptOut)
	return u, err
}

func (s *Store) GetUserByEmail(ctx context.Context, email string) (User, string, error) {
	var u User
	var hash sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT `+userColumns+`, u.password_hash FROM users u WHERE lower(u.email) = lower($1)`, email).
		Scan(&u.ID, &u.Email, &u.DisplayName, &u.Role, &u.Status, &u.LastLoginAt, &u.CreatedAt, &u.DigestOptOut, &hash)
	if err == sql.ErrNoRows {
		return User{}, "", ErrNotFound
	}
	if err != nil {
		return User{}, "", fmt.Errorf("get user by email: %w", err)
	}
	return u, hash.String, nil
}

func (s *Store) GetUserByID(ctx context.Context, id string) (User, error) {
	u, err := scanUser(s.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users u WHERE u.id = $1`, id))
	if err == sql.ErrNoRows {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("get user: %w", err)
	}
	return u, nil
}

// ---------------------------------------------------------------- allowlist

// Invite puts an email on the allowlist. Only an admin may do this.
func (s *Store) Invite(ctx context.Context, actor User, email string, role Role, pocID string, expires time.Time) (Invite, error) {
	if !actor.IsAdmin() {
		return Invite{}, ErrNotAllowed
	}
	if !role.Valid() {
		return Invite{}, fmt.Errorf("invalid role %q", role)
	}
	// A customer belongs to exactly one POC, so their invite must name it. An
	// operator invite may name one too -- the engagement they are being brought
	// in for -- so they land in it instead of an empty list; more come later
	// via the Access tab. Admin invites never carry one: admins see everything.
	if role == RoleCustomer && pocID == "" {
		return Invite{}, fmt.Errorf("customer_user invitations require a poc_id")
	}
	if role == RoleAdmin && pocID != "" {
		return Invite{}, fmt.Errorf("admin invitations do not carry a poc_id; admins see every engagement")
	}

	var poc any
	if pocID != "" {
		poc = pocID
	}
	var expiry any
	if !expires.IsZero() {
		expiry = expires
	}

	var inv Invite
	err := s.db.QueryRowContext(ctx,
		`INSERT INTO allowed_emails (email, role, poc_id, invited_by, expires_at)
		 VALUES ($1, $2, $3, $4, $5) RETURNING id, email, role, poc_id, expires_at`,
		strings.TrimSpace(email), string(role), poc, actor.ID, expiry).
		Scan(&inv.ID, &inv.Email, &inv.Role, &inv.POCID, &inv.ExpiresAt)
	if err != nil {
		return Invite{}, fmt.Errorf("create invite: %w", err)
	}
	return inv, nil
}

// Register consumes an allowlist entry and creates the account. This is the only
// way a user comes into existence -- there is no open registration.
func (s *Store) Register(ctx context.Context, email, displayName, passwordHash string) (User, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()

	// Lock the invite row so two simultaneous registrations cannot both consume it.
	var inviteID, roleStr string
	var pocID sql.NullString
	var expiresAt sql.NullTime
	err = tx.QueryRowContext(ctx,
		`SELECT id, role, poc_id, expires_at FROM allowed_emails
		 WHERE lower(email) = lower($1) AND consumed_at IS NULL FOR UPDATE`, email).
		Scan(&inviteID, &roleStr, &pocID, &expiresAt)
	if err == sql.ErrNoRows {
		return User{}, ErrNotInvited
	}
	if err != nil {
		return User{}, fmt.Errorf("look up invite: %w", err)
	}
	if expiresAt.Valid && expiresAt.Time.Before(time.Now()) {
		return User{}, ErrInviteExpired
	}

	var exists bool
	if err := tx.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM users WHERE lower(email) = lower($1))`, email).Scan(&exists); err != nil {
		return User{}, err
	}
	if exists {
		return User{}, ErrEmailTaken
	}

	var userID string
	if err := tx.QueryRowContext(ctx,
		`INSERT INTO users (email, password_hash, display_name, role)
		 VALUES ($1, $2, $3, $4) RETURNING id`,
		strings.TrimSpace(email), passwordHash, displayName, roleStr).Scan(&userID); err != nil {
		return User{}, fmt.Errorf("insert user: %w", err)
	}

	if _, err := tx.ExecContext(ctx,
		`UPDATE allowed_emails SET consumed_at = now(), consumed_by = $2 WHERE id = $1`,
		inviteID, userID); err != nil {
		return User{}, fmt.Errorf("consume invite: %w", err)
	}

	// An invitation may carry the engagement the person is joining; grant it
	// now with the role their side implies. Customers arrive as signatories --
	// confirming is why they were invited -- and are demoted to viewer
	// deliberately. Staff arrive as contributors: able to author, not to
	// administer the engagement.
	if pocID.Valid {
		memRole := string(MemContributor)
		if Role(roleStr) == RoleCustomer {
			memRole = string(MemSignatory)
		} else if !Role(roleStr).CanAuthor() {
			memRole = string(MemObserver)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO poc_memberships (poc_id, user_id, role) VALUES ($1, $2, $3)
			 ON CONFLICT DO NOTHING`, pocID.String, userID, memRole); err != nil {
			return User{}, fmt.Errorf("grant poc membership: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return User{}, err
	}
	return s.GetUserByID(ctx, userID)
}

// ---------------------------------------------------------------- sessions

func (s *Store) CreateSession(ctx context.Context, userID string, hash []byte, expires time.Time, ua, ip string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions (token_hash, user_id, expires_at, user_agent, ip)
		 VALUES ($1, $2, $3, $4, nullif($5,'')::inet)`, hash, userID, expires, ua, ip)
	if err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	_, _ = s.db.ExecContext(ctx, `UPDATE users SET last_login_at = now() WHERE id = $1`, userID)
	return nil
}

func (s *Store) UserBySession(ctx context.Context, hash []byte) (User, error) {
	u, err := scanUser(s.db.QueryRowContext(ctx,
		`SELECT `+userColumns+` FROM sessions s JOIN users u ON u.id = s.user_id
		 WHERE s.token_hash = $1 AND s.expires_at > now() AND u.status = 'active'`, hash))
	if err == sql.ErrNoRows {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("load session: %w", err)
	}
	_, _ = s.db.ExecContext(ctx, `UPDATE sessions SET last_seen_at = now() WHERE token_hash = $1`, hash)
	return u, nil
}

func (s *Store) DeleteSession(ctx context.Context, hash []byte) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = $1`, hash)
	return err
}

// PurgeExpiredSessions is safe to call periodically.
func (s *Store) PurgeExpiredSessions(ctx context.Context) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= now()`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// ---------------------------------------------------------------- audit

// Audit writes to the permanent record. It never fails the caller's operation --
// a lost audit line is logged, not surfaced as a request error.
func (s *Store) Audit(ctx context.Context, e AuditEntry) error {
	detail := e.Detail
	if detail == nil {
		detail = map[string]any{}
	}
	blob, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	var actor, poc any
	if e.ActorID != "" {
		actor = e.ActorID
	}
	if e.POCID != "" {
		poc = e.POCID
	}
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO audit_events (actor_id, actor_email, poc_id, action, entity_type, entity_id, detail, ip)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, nullif($8,'')::inet)`,
		actor, e.ActorEmail, poc, e.Action, e.EntityType, e.EntityID, blob, e.IP)
	if err != nil {
		return fmt.Errorf("write audit event: %w", err)
	}
	return nil
}

// BootstrapAdminInvite seeds the first admin invitation on an empty database so
// there is a way in. It is a no-op once any user exists.
func (s *Store) BootstrapAdminInvite(ctx context.Context, email string) (bool, error) {
	if strings.TrimSpace(email) == "" {
		return false, nil
	}
	var users int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM users`).Scan(&users); err != nil {
		return false, err
	}
	if users > 0 {
		return false, nil
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO allowed_emails (email, role) VALUES ($1, 'elastic_admin')
		 ON CONFLICT DO NOTHING`, strings.TrimSpace(email))
	if err != nil {
		return false, fmt.Errorf("seed bootstrap invite: %w", err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// Ping verifies the database is reachable.
func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }
