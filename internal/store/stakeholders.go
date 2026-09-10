package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// The engagement's cast list. Attendance is ticked off against this roster
// rather than retyped per meeting, which is what makes a recurring session
// bearable to record: fifteen days of office hours is fifteen ticks, not
// seventy-five names typed by hand.
//
// Read by anyone on the engagement -- who is involved is not a secret, and the
// customer's own people are on it. Written by staff only, like the rest of the
// authoring surface.

const stakeholderSelect = `
    SELECT s.id, s.poc_id, s.name, s.email, s.role, s.org_side, s.team_id,
           s.created_at, s.updated_at,
           (SELECT count(*) FROM meeting_attendees a
              JOIN meetings m ON m.id = a.meeting_id
             WHERE a.stakeholder_id = s.id AND m.status = 'delivered')
      FROM stakeholders s`

func scanStakeholder(sc interface{ Scan(...any) error }) (Stakeholder, error) {
	var p Stakeholder
	err := sc.Scan(&p.ID, &p.POCID, &p.Name, &p.Email, &p.Role, &p.OrgSide,
		&p.TeamID, &p.CreatedAt, &p.UpdatedAt, &p.Attended)
	return p, err
}

func (s *Store) ListStakeholders(ctx context.Context, u User, pocID string) ([]Stakeholder, error) {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, stakeholderSelect+`
		 WHERE s.poc_id = $1
		 ORDER BY s.org_side, lower(s.name)`, pocID)
	if err != nil {
		return nil, fmt.Errorf("list stakeholders: %w", err)
	}
	defer rows.Close()

	out := []Stakeholder{}
	for rows.Next() {
		p, err := scanStakeholder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) GetStakeholder(ctx context.Context, u User, pocID, id string) (Stakeholder, error) {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return Stakeholder{}, err
	}
	p, err := scanStakeholder(s.db.QueryRowContext(ctx, stakeholderSelect+
		` WHERE s.poc_id = $1 AND s.id = $2`, pocID, id))
	if err == sql.ErrNoRows {
		return Stakeholder{}, ErrNotFound
	}
	if err != nil {
		return Stakeholder{}, fmt.Errorf("get stakeholder: %w", err)
	}
	return p, nil
}

func (s *Store) CreateStakeholder(ctx context.Context, u User, pocID string, in StakeholderInput) (Stakeholder, error) {
	if err := s.canEdit(ctx, u, pocID); err != nil {
		return Stakeholder{}, err
	}
	name := ""
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
	}
	if name == "" {
		return Stakeholder{}, fmt.Errorf("a stakeholder needs a name")
	}
	side := "customer"
	if in.OrgSide != nil && *in.OrgSide != "" {
		side = *in.OrgSide
	}
	if !OneOf(side, ValidOrgSide) {
		return Stakeholder{}, fmt.Errorf("org_side must be one of %s", strings.Join(ValidOrgSide, ", "))
	}
	teamID, err := s.stakeholderTeamValue(ctx, pocID, in.TeamID)
	if err != nil {
		return Stakeholder{}, err
	}

	var id string
	if err := s.db.QueryRowContext(ctx,
		`INSERT INTO stakeholders (poc_id, name, email, role, org_side, team_id, created_by)
		 VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		pocID, name, deref(in.Email), deref(in.Role), side, teamID, u.ID).Scan(&id); err != nil {
		return Stakeholder{}, fmt.Errorf("create stakeholder: %w", err)
	}
	return s.GetStakeholder(ctx, u, pocID, id)
}

// UpdateStakeholder is a real patch: only the supplied fields move, so renaming
// somebody does not require the caller to resend their role and side.
func (s *Store) UpdateStakeholder(ctx context.Context, u User, pocID, id string, in StakeholderInput) (Stakeholder, error) {
	if err := s.canEdit(ctx, u, pocID); err != nil {
		return Stakeholder{}, err
	}

	set := []string{}
	args := []any{pocID, id}
	add := func(col string, val any) {
		args = append(args, val)
		set = append(set, fmt.Sprintf("%s = $%d", col, len(args)))
	}

	if in.Name != nil {
		if strings.TrimSpace(*in.Name) == "" {
			return Stakeholder{}, fmt.Errorf("a stakeholder needs a name")
		}
		add("name", strings.TrimSpace(*in.Name))
	}
	if in.Email != nil {
		add("email", strings.TrimSpace(*in.Email))
	}
	if in.Role != nil {
		add("role", strings.TrimSpace(*in.Role))
	}
	if in.OrgSide != nil {
		if !OneOf(*in.OrgSide, ValidOrgSide) {
			return Stakeholder{}, fmt.Errorf("org_side must be one of %s", strings.Join(ValidOrgSide, ", "))
		}
		add("org_side", *in.OrgSide)
	}
	if in.TeamID != nil {
		teamID, err := s.stakeholderTeamValue(ctx, pocID, in.TeamID)
		if err != nil {
			return Stakeholder{}, err
		}
		add("team_id", teamID)
	}
	if len(set) == 0 {
		return Stakeholder{}, fmt.Errorf("nothing to update")
	}

	res, err := s.db.ExecContext(ctx,
		`UPDATE stakeholders SET `+strings.Join(set, ", ")+
			` WHERE poc_id = $1 AND id = $2`, args...)
	if err != nil {
		return Stakeholder{}, fmt.Errorf("update stakeholder: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Stakeholder{}, ErrNotFound
	}
	return s.GetStakeholder(ctx, u, pocID, id)
}

// DeleteStakeholder removes somebody from the roster. Attendance rows survive
// with stakeholder_id nulled and their own name intact -- the migration's
// SET NULL is what makes that true. Somebody having left the engagement does
// not mean they were never in the room.
func (s *Store) DeleteStakeholder(ctx context.Context, u User, pocID, id string) error {
	return s.deleteScoped(ctx, u, pocID, "stakeholders", id)
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}

// stakeholderTeamValue turns the API's empty-string clear into SQL NULL and
// verifies that a non-empty team belongs to this engagement before writing it.
func (s *Store) stakeholderTeamValue(ctx context.Context, pocID string, teamID *string) (any, error) {
	if teamID == nil || strings.TrimSpace(*teamID) == "" {
		return nil, nil
	}
	id := strings.TrimSpace(*teamID)
	var exists bool
	if err := s.db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM teams WHERE poc_id = $1 AND id = $2)`,
		pocID, id).Scan(&exists); err != nil {
		return nil, fmt.Errorf("check stakeholder team: %w", err)
	}
	if !exists {
		return nil, ErrNotFound
	}
	return id, nil
}
