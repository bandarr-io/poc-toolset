package store

import (
	"context"
	"fmt"
	"time"

	"github.com/bandarr-io/poc-toolset/internal/blob"
)

// Member is one row of an engagement's access list.
type Member struct {
	UserID      string
	Email       string
	DisplayName string
	Role        Role
	AddedAt     time.Time
	// EngagementRole is this person's role on this engagement, which is
	// separate from their global role.
	EngagementRole MembershipRole
}

// ListMembers shows who can see an engagement. Staff only: the access list is
// an administrative surface, not part of the customer's view.
func (s *Store) ListMembers(ctx context.Context, u User, pocID string) ([]Member, error) {
	// Any staff member who can see the engagement may see who else is on it,
	// including read-only observers. Changing it is canAdminister's business.
	if err := s.canRead(ctx, u, pocID); err != nil {
		return nil, err
	}
	if !u.Role.IsElastic() {
		return nil, ErrNotAllowed
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT m.user_id, usr.email, usr.display_name, usr.role, m.created_at, m.role
		  FROM poc_memberships m
		  JOIN users usr ON usr.id = m.user_id
		 WHERE m.poc_id = $1
		 ORDER BY usr.role, lower(usr.email)`, pocID)
	if err != nil {
		return nil, fmt.Errorf("list members: %w", err)
	}
	defer rows.Close()

	out := []Member{}
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.UserID, &m.Email, &m.DisplayName, &m.Role, &m.AddedAt, &m.EngagementRole); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// RemoveMember revokes access. The last Elastic member cannot be removed --
// an engagement no operator can see is orphaned for everyone but admins.
func (s *Store) RemoveMember(ctx context.Context, actor User, pocID, userID string) error {
	if err := s.canAdminister(ctx, actor, pocID); err != nil {
		return err
	}
	var elasticMembers int
	var targetIsElastic bool
	if err := s.db.QueryRowContext(ctx, `
		SELECT count(*) FILTER (WHERE usr.role IN ('elastic_admin','elastic_operator')),
		       bool_or(usr.id = $2 AND usr.role IN ('elastic_admin','elastic_operator'))
		  FROM poc_memberships m JOIN users usr ON usr.id = m.user_id
		 WHERE m.poc_id = $1`, pocID, userID).Scan(&elasticMembers, &targetIsElastic); err != nil {
		return fmt.Errorf("check members: %w", err)
	}
	if targetIsElastic && elasticMembers <= 1 {
		return fmt.Errorf("cannot remove the last Elastic member -- add someone else first")
	}
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM poc_memberships WHERE poc_id = $1 AND user_id = $2`, pocID, userID)
	if err != nil {
		return fmt.Errorf("remove member: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// StaffDirectory lists Elastic staff, for the add-member picker. Any staff
// member may see it; customers may not -- and it never includes customers, so
// one engagement's customer roster is not browsable from another.
func (s *Store) StaffDirectory(ctx context.Context, u User) ([]User, error) {
	if !u.Role.IsElastic() {
		return nil, ErrNotAllowed
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+userColumns+` FROM users u
		  WHERE u.role IN ('elastic_admin','elastic_operator') AND u.status = 'active'
		  ORDER BY lower(u.email)`)
	if err != nil {
		return nil, fmt.Errorf("staff directory: %w", err)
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

// DeletePOC removes an engagement completely: every child row by cascade, and
// the evidence objects the cascade cannot reach. Admin only -- operators
// archive; deleting the record is a governance act. The audit trail survives
// (its poc_id is set null by the FK) so "this engagement was deleted, by whom,
// when" remains answerable.
func (s *Store) DeletePOC(ctx context.Context, u User, bs blob.Store, pocID string) error {
	if !u.IsAdmin() {
		return ErrNotAllowed
	}
	if _, err := s.GetPOC(ctx, u, pocID); err != nil {
		return err
	}

	// Object storage first: after the rows cascade away, the keys are gone.
	keys := []string{}
	rows, err := s.db.QueryContext(ctx,
		`SELECT object_key FROM evidence WHERE poc_id = $1`, pocID)
	if err != nil {
		return fmt.Errorf("list evidence keys: %w", err)
	}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			rows.Close()
			return err
		}
		keys = append(keys, k)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if bs != nil {
		for _, k := range keys {
			_ = bs.Delete(ctx, k) // best effort; an orphaned object is waste, not a leak
		}
	}

	res, err := s.db.ExecContext(ctx, `DELETE FROM pocs WHERE id = $1`, pocID)
	if err != nil {
		return fmt.Errorf("delete poc: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------------------------------------------------------------- logo

// SetPOCLogo stores the customer's logo for report rendering. Staff only.
func (s *Store) SetPOCLogo(ctx context.Context, u User, pocID, contentType string, data []byte) error {
	if err := s.canAdminister(ctx, u, pocID); err != nil {
		return err
	}
	if contentType != "image/png" && contentType != "image/jpeg" {
		return fmt.Errorf("the logo must be a PNG or JPEG")
	}
	if len(data) == 0 || len(data) > 2<<20 {
		return fmt.Errorf("the logo must be under 2 MB")
	}
	_, err := s.db.ExecContext(ctx,
		`UPDATE pocs SET logo = $2, logo_type = $3 WHERE id = $1`, pocID, data, contentType)
	if err != nil {
		return fmt.Errorf("set logo: %w", err)
	}
	return nil
}

// POCLogo returns the logo bytes, or ErrNotFound when none is set. Anyone on
// the engagement may fetch it -- it renders in reports they already receive.
func (s *Store) POCLogo(ctx context.Context, u User, pocID string) (string, []byte, error) {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return "", nil, err
	}
	var ct string
	var data []byte
	err := s.db.QueryRowContext(ctx,
		`SELECT logo_type, logo FROM pocs WHERE id = $1 AND logo IS NOT NULL`, pocID).
		Scan(&ct, &data)
	if err != nil {
		return "", nil, ErrNotFound
	}
	return ct, data, nil
}

// ClearPOCLogo removes it.
func (s *Store) ClearPOCLogo(ctx context.Context, u User, pocID string) error {
	if err := s.canAdminister(ctx, u, pocID); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx,
		`UPDATE pocs SET logo = NULL, logo_type = '' WHERE id = $1`, pocID)
	return err
}

// AllStaffForDigest lists active Elastic accounts, for the scheduled weekly
// mail. No acting user: this runs on a timer, not on someone's behalf. Each
// recipient's own visibility is applied afterwards by ListPOCs.
func (s *Store) AllStaffForDigest(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+userColumns+` FROM users u
		  WHERE u.status = 'active' AND NOT u.digest_opt_out
		    AND u.role IN ('elastic_admin', 'elastic_operator')
		  ORDER BY u.email`)
	if err != nil {
		return nil, fmt.Errorf("staff for digest: %w", err)
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// SetDigestOptOut changes the caller's own weekly-mail preference. Anyone may
// set their own; nobody sets anyone else's.
func (s *Store) SetDigestOptOut(ctx context.Context, u User, optOut bool) error {
	if _, err := s.db.ExecContext(ctx,
		`UPDATE users SET digest_opt_out = $2 WHERE id = $1`, u.ID, optOut); err != nil {
		return fmt.Errorf("set digest preference: %w", err)
	}
	return nil
}
