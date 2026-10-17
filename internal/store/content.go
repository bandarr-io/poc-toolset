package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/bandarr-io/poc-toolset/internal/richtext"
)

// canRead reports whether the user may see this POC at all. It reuses GetPOC so
// there is still exactly one definition of visibility.
func (s *Store) canRead(ctx context.Context, u User, pocID string) error {
	_, err := s.GetPOC(ctx, u, pocID)
	return err
}

// canWrite additionally requires a staff role that may author, and a
// membership on this engagement that permits editing. Customers read,
// comment, and confirm; read-only staff and observers change nothing.
//
// Admins are members of everything by role, so they pass without a
// membership row -- that is what being an admin means here.
func (s *Store) canWrite(ctx context.Context, u User, pocID string) error {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return err
	}
	if !u.Role.CanAuthor() {
		return ErrNotAllowed
	}
	if u.IsAdmin() {
		return nil
	}
	role, err := s.membershipRole(ctx, u.ID, pocID)
	if err != nil {
		return err
	}
	// A template is shared shape: any authoring staff member may edit one,
	// membership or not. Engagements require a membership that permits it.
	if role == "" {
		if tpl, terr := s.isTemplate(ctx, pocID); terr == nil && tpl {
			return nil
		}
		return ErrNotAllowed
	}
	if !role.CanEdit() {
		return ErrNotAllowed
	}
	return nil
}

// canAdminister gates the engagement itself rather than its content:
// membership, lifecycle, deletion, the customer logo, the opportunity link.
// Global admins, or owners of this engagement.
func (s *Store) canAdminister(ctx context.Context, u User, pocID string) error {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return err
	}
	if !u.Role.CanAuthor() {
		return ErrNotAllowed
	}
	if u.IsAdmin() {
		return nil
	}
	role, err := s.membershipRole(ctx, u.ID, pocID)
	if err != nil {
		return err
	}
	if role == "" {
		if tpl, terr := s.isTemplate(ctx, pocID); terr == nil && tpl {
			return nil
		}
		return ErrNotAllowed
	}
	if !role.CanAdminister() {
		return ErrNotAllowed
	}
	return nil
}

// membershipRole returns this user's role on the engagement, or "" when they
// are not a member.
func (s *Store) membershipRole(ctx context.Context, userID, pocID string) (MembershipRole, error) {
	var role string
	err := s.db.QueryRowContext(ctx,
		`SELECT role FROM poc_memberships WHERE poc_id = $1 AND user_id = $2`,
		pocID, userID).Scan(&role)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("membership role: %w", err)
	}
	return MembershipRole(role), nil
}

func (s *Store) isTemplate(ctx context.Context, pocID string) (bool, error) {
	var tpl bool
	err := s.db.QueryRowContext(ctx, `SELECT is_template FROM pocs WHERE id = $1`, pocID).Scan(&tpl)
	return tpl, err
}

// canEdit is canWrite plus the engagement must still be active. A closed or
// archived engagement is a record: the data must keep matching the report
// archived from it. Lifecycle changes, membership, deletion, report
// archiving, cloning, and promotion to the catalog deliberately remain
// available on closed engagements; everything that edits content does not.
func (s *Store) canEdit(ctx context.Context, u User, pocID string) error {
	if err := s.canWrite(ctx, u, pocID); err != nil {
		return err
	}
	return s.requireActive(ctx, pocID)
}

// requireActive assumes visibility was already checked by the caller.
func (s *Store) requireActive(ctx context.Context, pocID string) error {
	var status string
	if err := s.db.QueryRowContext(ctx,
		`SELECT status FROM pocs WHERE id = $1`, pocID).Scan(&status); err != nil {
		return fmt.Errorf("check engagement status: %w", err)
	}
	if status != "active" {
		return ErrLocked
	}
	return nil
}

// ---------------------------------------------------------------- teams

func (s *Store) ListTeams(ctx context.Context, u User, pocID string) ([]Team, error) {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, poc_id, code, name, primary_focus, position
		   FROM teams WHERE poc_id = $1 ORDER BY position, lower(code)`, pocID)
	if err != nil {
		return nil, fmt.Errorf("list teams: %w", err)
	}
	defer rows.Close()

	var out []Team
	for rows.Next() {
		var t Team
		if err := rows.Scan(&t.ID, &t.POCID, &t.Code, &t.Name, &t.PrimaryFocus, &t.Position); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) CreateTeam(ctx context.Context, u User, pocID string, t Team) (Team, error) {
	if err := s.canEdit(ctx, u, pocID); err != nil {
		return Team{}, err
	}
	// Team codes are joined with commas when aggregated for a requirement, so a
	// comma in a code would corrupt that list.
	if strings.ContainsAny(t.Code, ",") || strings.TrimSpace(t.Code) == "" {
		return Team{}, fmt.Errorf("team code must be non-empty and must not contain a comma")
	}
	err := s.db.QueryRowContext(ctx,
		`INSERT INTO teams (poc_id, code, name, primary_focus, position)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING id, poc_id, code, name, primary_focus, position`,
		pocID, strings.TrimSpace(t.Code), t.Name, t.PrimaryFocus, t.Position).
		Scan(&t.ID, &t.POCID, &t.Code, &t.Name, &t.PrimaryFocus, &t.Position)
	if err != nil {
		return Team{}, fmt.Errorf("create team: %w", err)
	}
	return t, nil
}

func (s *Store) UpdateTeam(ctx context.Context, u User, pocID, teamID string, t Team) (Team, error) {
	if err := s.canEdit(ctx, u, pocID); err != nil {
		return Team{}, err
	}
	err := s.db.QueryRowContext(ctx,
		`UPDATE teams SET name = $3, primary_focus = $4, position = $5
		 WHERE poc_id = $1 AND id = $2
		 RETURNING id, poc_id, code, name, primary_focus, position`,
		pocID, teamID, t.Name, t.PrimaryFocus, t.Position).
		Scan(&t.ID, &t.POCID, &t.Code, &t.Name, &t.PrimaryFocus, &t.Position)
	if err == sql.ErrNoRows {
		return Team{}, ErrNotFound
	}
	if err != nil {
		return Team{}, fmt.Errorf("update team: %w", err)
	}
	return t, nil
}

func (s *Store) DeleteTeam(ctx context.Context, u User, pocID, teamID string) error {
	return s.deleteScoped(ctx, u, pocID, "teams", teamID)
}

// ---------------------------------------------------------------- sections

func (s *Store) ListSections(ctx context.Context, u User, pocID string) ([]Section, error) {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, poc_id, name, position FROM sections
		  WHERE poc_id = $1 ORDER BY position, lower(name)`, pocID)
	if err != nil {
		return nil, fmt.Errorf("list sections: %w", err)
	}
	defer rows.Close()

	var out []Section
	for rows.Next() {
		var sec Section
		if err := rows.Scan(&sec.ID, &sec.POCID, &sec.Name, &sec.Position); err != nil {
			return nil, err
		}
		out = append(out, sec)
	}
	return out, rows.Err()
}

func (s *Store) CreateSection(ctx context.Context, u User, pocID string, sec Section) (Section, error) {
	if err := s.canEdit(ctx, u, pocID); err != nil {
		return Section{}, err
	}
	if strings.TrimSpace(sec.Name) == "" {
		return Section{}, fmt.Errorf("section name is required")
	}
	err := s.db.QueryRowContext(ctx,
		`INSERT INTO sections (poc_id, name, position) VALUES ($1, $2, $3)
		 RETURNING id, poc_id, name, position`,
		pocID, strings.TrimSpace(sec.Name), sec.Position).
		Scan(&sec.ID, &sec.POCID, &sec.Name, &sec.Position)
	if err != nil {
		return Section{}, fmt.Errorf("create section: %w", err)
	}
	return sec, nil
}

func (s *Store) UpdateSection(ctx context.Context, u User, pocID, sectionID string, sec Section) (Section, error) {
	if err := s.canEdit(ctx, u, pocID); err != nil {
		return Section{}, err
	}
	err := s.db.QueryRowContext(ctx,
		`UPDATE sections SET name = $3, position = $4 WHERE poc_id = $1 AND id = $2
		 RETURNING id, poc_id, name, position`,
		pocID, sectionID, strings.TrimSpace(sec.Name), sec.Position).
		Scan(&sec.ID, &sec.POCID, &sec.Name, &sec.Position)
	if err == sql.ErrNoRows {
		return Section{}, ErrNotFound
	}
	if err != nil {
		return Section{}, fmt.Errorf("update section: %w", err)
	}
	return sec, nil
}

func (s *Store) DeleteSection(ctx context.Context, u User, pocID, sectionID string) error {
	return s.deleteScoped(ctx, u, pocID, "sections", sectionID)
}

// ---------------------------------------------------------------- requirements

// Team codes are aggregated with string_agg rather than array_agg because scanning
// a Postgres text[] through database/sql needs driver-specific plumbing. Commas
// are rejected in team codes so the join is unambiguous.
const requirementSelect = `
    SELECT r.id, r.poc_id, r.section_id, r.capability, r.description, r.elastic_only_notes,
           r.fit, r.demonstrable, r.demo_plan, r.demonstrated_on, r.reviewed_internal,
           r.customer_confirmation, r.confirmed_by, r.confirmed_at,
           r.priority, r.is_universal, r.position, r.updated_at,
           coalesce(string_agg(t.code, ',' ORDER BY t.position, lower(t.code)), '')
      FROM requirements r
      LEFT JOIN requirement_teams rt ON rt.requirement_id = r.id
      LEFT JOIN teams t             ON t.id = rt.team_id`

func scanRequirement(sc interface{ Scan(...any) error }) (Requirement, error) {
	var r Requirement
	var codes string
	err := sc.Scan(&r.ID, &r.POCID, &r.SectionID, &r.Capability, &r.Description, &r.ElasticOnlyNotes,
		&r.Fit, &r.Demonstrable, &r.DemoPlan, &r.DemonstratedOn, &r.ReviewedInternal,
		&r.CustomerConfirmation, &r.ConfirmedBy, &r.ConfirmedAt,
		&r.Priority, &r.IsUniversal, &r.Position, &r.UpdatedAt, &codes)
	if err != nil {
		return Requirement{}, err
	}
	if codes != "" {
		r.TeamCodes = strings.Split(codes, ",")
	}
	return r, nil
}

func (s *Store) ListRequirements(ctx context.Context, u User, pocID string) ([]Requirement, error) {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, requirementSelect+`
		 WHERE r.poc_id = $1
		 GROUP BY r.id
		 ORDER BY r.position, r.created_at`, pocID)
	if err != nil {
		return nil, fmt.Errorf("list requirements: %w", err)
	}
	defer rows.Close()

	var out []Requirement
	for rows.Next() {
		r, err := scanRequirement(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) GetRequirement(ctx context.Context, u User, pocID, reqID string) (Requirement, error) {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return Requirement{}, err
	}
	r, err := scanRequirement(s.db.QueryRowContext(ctx, requirementSelect+`
		 WHERE r.poc_id = $1 AND r.id = $2 GROUP BY r.id`, pocID, reqID))
	if err == sql.ErrNoRows {
		return Requirement{}, ErrNotFound
	}
	if err != nil {
		return Requirement{}, fmt.Errorf("get requirement: %w", err)
	}
	return r, nil
}

func (s *Store) CreateRequirement(ctx context.Context, u User, pocID, sectionID, capability string) (Requirement, error) {
	if err := s.canEdit(ctx, u, pocID); err != nil {
		return Requirement{}, err
	}
	if strings.TrimSpace(capability) == "" {
		return Requirement{}, fmt.Errorf("capability is required")
	}
	var id string
	err := s.db.QueryRowContext(ctx,
		`INSERT INTO requirements (poc_id, section_id, capability, position)
		 VALUES ($1, $2, $3, coalesce((SELECT max(position) + 1 FROM requirements
		                                WHERE poc_id = $1 AND section_id = $2), 0))
		 RETURNING id`, pocID, sectionID, strings.TrimSpace(capability)).Scan(&id)
	if err != nil {
		return Requirement{}, fmt.Errorf("create requirement: %w", err)
	}
	return s.GetRequirement(ctx, u, pocID, id)
}

// UpdateRequirement applies only the fields that were supplied, so a caller can
// change one thing without resending the whole record.
func (s *Store) UpdateRequirement(ctx context.Context, u User, pocID, reqID string, in RequirementInput) (Requirement, error) {
	if err := s.canEdit(ctx, u, pocID); err != nil {
		return Requirement{}, err
	}

	set := []string{}
	args := []any{pocID, reqID}
	add := func(col string, val any) {
		args = append(args, val)
		set = append(set, fmt.Sprintf("%s = $%d", col, len(args)))
	}

	if in.SectionID != nil {
		add("section_id", *in.SectionID)
	}
	if in.Capability != nil {
		if strings.TrimSpace(*in.Capability) == "" {
			return Requirement{}, fmt.Errorf("capability cannot be empty")
		}
		add("capability", strings.TrimSpace(*in.Capability))
	}
	if in.Description != nil {
		add("description", richtext.Sanitize(*in.Description))
	}
	if in.ElasticOnlyNotes != nil {
		add("elastic_only_notes", richtext.Sanitize(*in.ElasticOnlyNotes))
	}
	if in.Fit != nil {
		if !OneOf(*in.Fit, ValidFit) {
			return Requirement{}, fmt.Errorf("fit must be one of %s", strings.Join(ValidFit, ", "))
		}
		add("fit", *in.Fit)
	}
	if in.Demonstrable != nil {
		if !OneOf(*in.Demonstrable, ValidDemonstrable) {
			return Requirement{}, fmt.Errorf("demonstrable must be one of %s", strings.Join(ValidDemonstrable, ", "))
		}
		add("demonstrable", *in.Demonstrable)
	}
	if in.DemoPlan != nil {
		add("demo_plan", richtext.Sanitize(*in.DemoPlan))
	}
	if in.DemonstratedOn != nil {
		if *in.DemonstratedOn == "" {
			add("demonstrated_on", nil)
		} else {
			d, err := time.Parse("2006-01-02", *in.DemonstratedOn)
			if err != nil {
				return Requirement{}, fmt.Errorf("demonstrated_on must be YYYY-MM-DD")
			}
			add("demonstrated_on", d)
		}
	}
	if in.ReviewedInternal != nil {
		add("reviewed_internal", *in.ReviewedInternal)
	}
	if in.Priority != nil {
		if !OneOf(*in.Priority, ValidPriority) {
			return Requirement{}, fmt.Errorf("priority must be one of %s", strings.Join(ValidPriority, ", "))
		}
		add("priority", *in.Priority)
	}
	if in.IsUniversal != nil {
		add("is_universal", *in.IsUniversal)
	}
	if in.Position != nil {
		add("position", *in.Position)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Requirement{}, err
	}
	defer tx.Rollback()

	if len(set) > 0 {
		q := `UPDATE requirements SET ` + strings.Join(set, ", ") +
			` WHERE poc_id = $1 AND id = $2`
		if in.ExpectedUpdatedAt != nil {
			args = append(args, *in.ExpectedUpdatedAt)
			q += fmt.Sprintf(" AND updated_at = $%d", len(args))
		}
		res, err := tx.ExecContext(ctx, q, args...)
		if err != nil {
			return Requirement{}, fmt.Errorf("update requirement: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			// Zero rows is either a missing row or a stale expectation --
			// distinguish them so the client can refresh rather than 404.
			var exists bool
			if err := tx.QueryRowContext(ctx,
				`SELECT EXISTS (SELECT 1 FROM requirements WHERE poc_id = $1 AND id = $2)`,
				pocID, reqID).Scan(&exists); err != nil {
				return Requirement{}, err
			}
			if exists {
				return Requirement{}, ErrConflict
			}
			return Requirement{}, ErrNotFound
		}
	}

	if in.TeamCodes != nil {
		if err := replaceRequirementTeams(ctx, tx, pocID, reqID, *in.TeamCodes); err != nil {
			return Requirement{}, err
		}
	}

	if err := tx.Commit(); err != nil {
		return Requirement{}, err
	}
	return s.GetRequirement(ctx, u, pocID, reqID)
}

// replaceRequirementTeams resolves team codes within this POC and rewrites the
// links. An unknown code is an error rather than a silent omission.
func replaceRequirementTeams(ctx context.Context, tx *sql.Tx, pocID, reqID string, codes []string) error {
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM requirement_teams WHERE poc_id = $1 AND requirement_id = $2`, pocID, reqID); err != nil {
		return fmt.Errorf("clear requirement teams: %w", err)
	}
	for _, code := range codes {
		code = strings.TrimSpace(code)
		if code == "" {
			continue
		}
		var teamID string
		err := tx.QueryRowContext(ctx,
			`SELECT id FROM teams WHERE poc_id = $1 AND lower(code) = lower($2)`, pocID, code).Scan(&teamID)
		if err == sql.ErrNoRows {
			return fmt.Errorf("no team with code %q in this POC", code)
		}
		if err != nil {
			return fmt.Errorf("resolve team %q: %w", code, err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO requirement_teams (poc_id, requirement_id, team_id) VALUES ($1, $2, $3)
			 ON CONFLICT DO NOTHING`, pocID, reqID, teamID); err != nil {
			return fmt.Errorf("link team %q: %w", code, err)
		}
	}
	return nil
}

func (s *Store) DeleteRequirement(ctx context.Context, u User, pocID, reqID string) error {
	return s.deleteScoped(ctx, u, pocID, "requirements", reqID)
}

// ConfirmRequirement is the one content write a customer may perform, and
// only a customer signatory may perform it. Staff cannot confirm on the
// customer's behalf.
func (s *Store) ConfirmRequirement(ctx context.Context, u User, pocID, reqID, state string) (Requirement, error) {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return Requirement{}, err
	}
	// Confirmation is the customer's word, and it is the only thing the
	// record is finally worth. Only a customer holding the signatory role on
	// this engagement may give it -- not staff, not a customer who was added
	// to read along.
	if u.Role != RoleCustomer {
		return Requirement{}, ErrNotAllowed
	}
	if role, err := s.membershipRole(ctx, u.ID, pocID); err != nil {
		return Requirement{}, err
	} else if !role.CanSign() {
		return Requirement{}, ErrNotAllowed
	}
	if err := s.requireActive(ctx, pocID); err != nil {
		return Requirement{}, err
	}
	if !OneOf(state, ValidConfirmation) {
		return Requirement{}, fmt.Errorf("confirmation must be one of %s", strings.Join(ValidConfirmation, ", "))
	}

	var by, at any
	if state != "pending" {
		by, at = u.ID, time.Now()
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE requirements SET customer_confirmation = $3, confirmed_by = $4, confirmed_at = $5
		  WHERE poc_id = $1 AND id = $2`, pocID, reqID, state, by, at)
	if err != nil {
		return Requirement{}, fmt.Errorf("confirm requirement: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Requirement{}, ErrNotFound
	}
	return s.GetRequirement(ctx, u, pocID, reqID)
}

// ---------------------------------------------------------------- use cases

func (s *Store) ListUseCases(ctx context.Context, u User, pocID string) ([]UseCase, error) {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT u.id, u.poc_id, u.ref, u.name, u.elastic_feature_alignment, u.poc_example,
		        u.additional_notes, u.position, u.updated_at,
		        coalesce(string_agg(ur.requirement_id::text, ',' ORDER BY ur.requirement_id), '')
		   FROM use_cases u
		   LEFT JOIN use_case_requirements ur ON ur.use_case_id = u.id
		  WHERE u.poc_id = $1
		  GROUP BY u.id
		  ORDER BY u.position, u.ref`, pocID)
	if err != nil {
		return nil, fmt.Errorf("list use cases: %w", err)
	}
	defer rows.Close()

	var out []UseCase
	for rows.Next() {
		var uc UseCase
		var reqs string
		if err := rows.Scan(&uc.ID, &uc.POCID, &uc.Ref, &uc.Name, &uc.ElasticFeatureAlignment,
			&uc.POCExample, &uc.AdditionalNotes, &uc.Position, &uc.UpdatedAt, &reqs); err != nil {
			return nil, err
		}
		if reqs != "" {
			uc.RequirementIDs = strings.Split(reqs, ",")
		}
		out = append(out, uc)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sortAndDepthUseCases(out)
	return out, nil
}

func (s *Store) CreateUseCase(ctx context.Context, u User, pocID string, uc UseCase) (UseCase, error) {
	if err := s.canEdit(ctx, u, pocID); err != nil {
		return UseCase{}, err
	}
	if strings.TrimSpace(uc.Name) == "" {
		return UseCase{}, fmt.Errorf("use case name is required")
	}
	err := s.db.QueryRowContext(ctx,
		`INSERT INTO use_cases (poc_id, ref, name, elastic_feature_alignment, poc_example, additional_notes, position)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 RETURNING id, poc_id, ref, name, elastic_feature_alignment, poc_example, additional_notes, position, updated_at`,
		pocID, uc.Ref, strings.TrimSpace(uc.Name), richtext.Sanitize(uc.ElasticFeatureAlignment),
		richtext.Sanitize(uc.POCExample), richtext.Sanitize(uc.AdditionalNotes), uc.Position).
		Scan(&uc.ID, &uc.POCID, &uc.Ref, &uc.Name, &uc.ElasticFeatureAlignment, &uc.POCExample, &uc.AdditionalNotes, &uc.Position, &uc.UpdatedAt)
	if err != nil {
		return UseCase{}, fmt.Errorf("create use case: %w", err)
	}
	return uc, nil
}

// UpdateUseCase writes the whole record. A non-zero expected timestamp makes
// it conditional: a stale expectation returns ErrConflict instead of clobbering.
func (s *Store) UpdateUseCase(ctx context.Context, u User, pocID, ucID string, uc UseCase, expected *time.Time) (UseCase, error) {
	if err := s.canEdit(ctx, u, pocID); err != nil {
		return UseCase{}, err
	}
	q := `UPDATE use_cases SET ref = $3, name = $4, elastic_feature_alignment = $5,
	             poc_example = $6, additional_notes = $7, position = $8
	       WHERE poc_id = $1 AND id = $2`
	args := []any{pocID, ucID, uc.Ref, strings.TrimSpace(uc.Name),
		richtext.Sanitize(uc.ElasticFeatureAlignment), richtext.Sanitize(uc.POCExample),
		richtext.Sanitize(uc.AdditionalNotes), uc.Position}
	if expected != nil {
		args = append(args, *expected)
		q += fmt.Sprintf(" AND updated_at = $%d", len(args))
	}
	q += ` RETURNING id, poc_id, ref, name, elastic_feature_alignment, poc_example, additional_notes, position, updated_at`
	err := s.db.QueryRowContext(ctx, q, args...).
		Scan(&uc.ID, &uc.POCID, &uc.Ref, &uc.Name, &uc.ElasticFeatureAlignment, &uc.POCExample,
			&uc.AdditionalNotes, &uc.Position, &uc.UpdatedAt)
	if err == sql.ErrNoRows {
		var exists bool
		if e := s.db.QueryRowContext(ctx,
			`SELECT EXISTS (SELECT 1 FROM use_cases WHERE poc_id = $1 AND id = $2)`,
			pocID, ucID).Scan(&exists); e == nil && exists {
			return UseCase{}, ErrConflict
		}
		return UseCase{}, ErrNotFound
	}
	if err != nil {
		return UseCase{}, fmt.Errorf("update use case: %w", err)
	}
	return uc, nil
}

func (s *Store) DeleteUseCase(ctx context.Context, u User, pocID, ucID string) error {
	return s.deleteScoped(ctx, u, pocID, "use_cases", ucID)
}

// SetUseCaseRequirements rewrites which requirements a use case exercises. The
// composite foreign key rejects requirements from other engagements.
func (s *Store) SetUseCaseRequirements(ctx context.Context, u User, pocID, ucID string, reqIDs []string) (UseCase, error) {
	if err := s.canEdit(ctx, u, pocID); err != nil {
		return UseCase{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return UseCase{}, err
	}
	defer tx.Rollback()

	// Confirm the use case belongs to this engagement before touching links.
	var exists bool
	if err := tx.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM use_cases WHERE poc_id = $1 AND id = $2)`, pocID, ucID).Scan(&exists); err != nil {
		return UseCase{}, err
	}
	if !exists {
		return UseCase{}, ErrNotFound
	}

	if _, err := tx.ExecContext(ctx,
		`DELETE FROM use_case_requirements WHERE poc_id = $1 AND use_case_id = $2`, pocID, ucID); err != nil {
		return UseCase{}, fmt.Errorf("clear use case requirements: %w", err)
	}
	for _, rid := range reqIDs {
		if strings.TrimSpace(rid) == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO use_case_requirements (poc_id, use_case_id, requirement_id)
			 VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, pocID, ucID, rid); err != nil {
			return UseCase{}, fmt.Errorf("link requirement %s: %w", rid, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return UseCase{}, err
	}

	ucs, err := s.ListUseCases(ctx, u, pocID)
	if err != nil {
		return UseCase{}, err
	}
	for _, uc := range ucs {
		if uc.ID == ucID {
			return uc, nil
		}
	}
	return UseCase{}, ErrNotFound
}

// ---------------------------------------------------------------- shared

// deleteScoped removes a row from a POC-scoped table. The table name comes only
// from the call sites in this file, never from request input.
func (s *Store) deleteScoped(ctx context.Context, u User, pocID, table, id string) error {
	if err := s.canEdit(ctx, u, pocID); err != nil {
		return err
	}
	switch table {
	case "teams", "sections", "requirements", "use_cases", "meetings", "action_items",
		"open_questions", "stakeholders":
	default:
		return fmt.Errorf("deleteScoped: unsupported table %q", table)
	}
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM `+table+` WHERE poc_id = $1 AND id = $2`, pocID, id)
	if err != nil {
		return fmt.Errorf("delete from %s: %w", table, err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
