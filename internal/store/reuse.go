package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/bandarr-io/poc-toolset/internal/richtext"
)

// ---------------------------------------------------------------- clone

// ClonePOC copies the shape of an engagement into a new one: teams, sections,
// requirements with their team links, and use cases.
//
// What carries over and what does not is the whole design of this function.
//
//	Carried:  capability, description, demo_plan, fit, priority, is_universal,
//	          team assignments, ordering. "Elastic meets this requirement" is a
//	          fact about the product, not about the customer, so it travels.
//
//	Cleared:  demonstrated_on, demonstrable, customer_confirmation, confirmed_by,
//	          confirmed_at, reviewed_internal. These are facts about one
//	          engagement and would be lies in the next one.
//
//	Dropped:  elastic_only_notes, demos, action items, comments, audit history.
//	          Internal notes concern one customer's situation and must not travel;
//	          the rest is that engagement's history, not a template.
func (s *Store) ClonePOC(ctx context.Context, u User, sourceID, customerName, slug string) (POC, error) {
	return s.clonePOC(ctx, u, sourceID, customerName, slug, false)
}

// SaveAsTemplate clones an engagement into a template. Clone semantics are
// exactly template semantics: product facts carried, engagement facts and
// elastic_only_notes left behind. The name stands where a customer would.
func (s *Store) SaveAsTemplate(ctx context.Context, u User, sourceID, name, slug string) (POC, error) {
	return s.clonePOC(ctx, u, sourceID, name, slug, true)
}

func (s *Store) clonePOC(ctx context.Context, u User, sourceID, customerName, slug string, asTemplate bool) (POC, error) {
	if !u.Role.CanAuthor() {
		return POC{}, ErrNotAllowed
	}
	// The caller must be able to see what they are copying.
	if _, err := s.GetPOC(ctx, u, sourceID); err != nil {
		return POC{}, err
	}
	if strings.TrimSpace(customerName) == "" || strings.TrimSpace(slug) == "" {
		return POC{}, fmt.Errorf("customer name and slug are required")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return POC{}, err
	}
	defer tx.Rollback()

	var newID string
	if err := tx.QueryRowContext(ctx,
		`INSERT INTO pocs (customer_name, slug, universal_pass_fail, created_by, is_template)
		 SELECT $2, $3, p.universal_pass_fail, $4, $5 FROM pocs p WHERE p.id = $1
		 RETURNING id`,
		sourceID, strings.TrimSpace(customerName), strings.TrimSpace(slug), u.ID, asTemplate).Scan(&newID); err != nil {
		return POC{}, fmt.Errorf("create cloned poc: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO poc_memberships (poc_id, user_id, added_by) VALUES ($1, $2, $2)`,
		newID, u.ID); err != nil {
		return POC{}, fmt.Errorf("add creator membership: %w", err)
	}

	// Teams and sections keep their old ids in a mapping table expression so the
	// requirement copy can translate foreign keys in one statement each.
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO teams (poc_id, code, name, primary_focus, position)
		SELECT $2, code, name, primary_focus, position FROM teams WHERE poc_id = $1`,
		sourceID, newID); err != nil {
		return POC{}, fmt.Errorf("copy teams: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sections (poc_id, name, position)
		SELECT $2, name, position FROM sections WHERE poc_id = $1`,
		sourceID, newID); err != nil {
		return POC{}, fmt.Errorf("copy sections: %w", err)
	}

	// Sections are matched by name because the copy above did not preserve ids.
	// Section names are unique per POC, so this is exact.
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO requirements
		    (poc_id, section_id, capability, description, demo_plan, fit, priority,
		     is_universal, position)
		SELECT $2, ns.id, r.capability, r.description, r.demo_plan, r.fit, r.priority,
		       r.is_universal, r.position
		  FROM requirements r
		  JOIN sections os ON os.id = r.section_id AND os.poc_id = $1
		  JOIN sections ns ON ns.poc_id = $2 AND lower(ns.name) = lower(os.name)
		 WHERE r.poc_id = $1`,
		sourceID, newID); err != nil {
		return POC{}, fmt.Errorf("copy requirements: %w", err)
	}

	// Team links, translated through capability and team code.
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO requirement_teams (poc_id, requirement_id, team_id)
		SELECT $2, nr.id, nt.id
		  FROM requirement_teams rt
		  JOIN requirements orq ON orq.id = rt.requirement_id AND orq.poc_id = $1
		  JOIN teams ot         ON ot.id = rt.team_id
		  JOIN requirements nr  ON nr.poc_id = $2 AND nr.capability = orq.capability
		  JOIN teams nt         ON nt.poc_id = $2 AND lower(nt.code) = lower(ot.code)
		 WHERE rt.poc_id = $1
		ON CONFLICT DO NOTHING`,
		sourceID, newID); err != nil {
		return POC{}, fmt.Errorf("copy requirement teams: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO use_cases (poc_id, ref, name, elastic_feature_alignment, poc_example, position)
		SELECT $2, ref, name, elastic_feature_alignment, poc_example, position
		  FROM use_cases WHERE poc_id = $1`,
		sourceID, newID); err != nil {
		return POC{}, fmt.Errorf("copy use cases: %w", err)
	}

	// Which requirements a use case exercises is shape, not engagement state, so
	// the links travel. Translated by use-case name and requirement capability,
	// both preserved verbatim by the copies above.
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO use_case_requirements (poc_id, use_case_id, requirement_id)
		SELECT $2, nu.id, nr.id
		  FROM use_case_requirements ur
		  JOIN use_cases ou   ON ou.id = ur.use_case_id AND ou.poc_id = $1
		  JOIN requirements orq ON orq.id = ur.requirement_id
		  JOIN use_cases nu   ON nu.poc_id = $2 AND nu.name = ou.name AND nu.ref = ou.ref
		  JOIN requirements nr ON nr.poc_id = $2 AND nr.capability = orq.capability
		 WHERE ur.poc_id = $1
		ON CONFLICT DO NOTHING`,
		sourceID, newID); err != nil {
		return POC{}, fmt.Errorf("copy use case links: %w", err)
	}

	// The question is shape -- "the things we always need to find out" -- so it
	// travels. The answer is one customer's situation, so it does not, and the
	// copy starts open with no attribution. Internal notes never travel, the
	// same rule requirements follow. Meetings are engagement facts and are not
	// copied at all, like demos -- nor are recurring schedules, which are dates
	// by definition and so are exactly what a clone must clear.
	//
	// Stakeholders are not copied either. A roster is named people at one
	// customer, which is the definition of an engagement fact, and a template
	// carrying real names into every future engagement would be worse than
	// useless. Attendance goes with them, being a fact about a meeting that
	// was not copied.
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO open_questions (poc_id, question, context, owner_side, position, created_by)
		SELECT $2, question, context, owner_side, position, $3
		  FROM open_questions WHERE poc_id = $1`,
		sourceID, newID, u.ID); err != nil {
		return POC{}, fmt.Errorf("copy questions: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return POC{}, err
	}
	return s.GetPOC(ctx, u, newID)
}

// ---------------------------------------------------------------- catalog

// catalogGuard restricts the library to Elastic staff. It holds content derived
// from other customers' engagements.
func catalogGuard(u User) error {
	if !u.Role.IsElastic() {
		return ErrNotAllowed
	}
	return nil
}

// catalogWriteGuard is catalogGuard for anything that changes the library.
// IsElastic includes read-only staff, who browse the library but never add to
// it or prune it.
func catalogWriteGuard(u User) error {
	if !u.Role.CanAuthor() {
		return ErrNotAllowed
	}
	return nil
}

const catalogSelect = `
    SELECT id, kind, title, description, demo_plan, fit, section_hint,
           source_poc_id, added_by_name, times_used, created_at
      FROM catalog_entries`

func scanCatalog(sc interface{ Scan(...any) error }) (CatalogEntry, error) {
	var c CatalogEntry
	err := sc.Scan(&c.ID, &c.Kind, &c.Title, &c.Description, &c.DemoPlan, &c.Fit,
		&c.SectionHint, &c.SourcePOCID, &c.AddedByName, &c.TimesUsed, &c.CreatedAt)
	return c, err
}

func (s *Store) ListCatalog(ctx context.Context, u User, kind string) ([]CatalogEntry, error) {
	if err := catalogGuard(u); err != nil {
		return nil, err
	}
	q := catalogSelect
	args := []any{}
	if kind != "" {
		if !OneOf(kind, ValidCatalogKind) {
			return nil, fmt.Errorf("kind must be one of %s", strings.Join(ValidCatalogKind, ", "))
		}
		q += ` WHERE kind = $1`
		args = append(args, kind)
	}
	q += ` ORDER BY times_used DESC, lower(title)`

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list catalog: %w", err)
	}
	defer rows.Close()

	out := []CatalogEntry{}
	for rows.Next() {
		c, err := scanCatalog(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// AddRequirementToCatalog promotes a requirement into the shared library.
// elastic_only_notes are deliberately not copied: they are about one customer.
func (s *Store) AddRequirementToCatalog(ctx context.Context, u User, pocID, reqID string) (CatalogEntry, error) {
	if err := catalogWriteGuard(u); err != nil {
		return CatalogEntry{}, err
	}
	r, err := s.GetRequirement(ctx, u, pocID, reqID)
	if err != nil {
		return CatalogEntry{}, err
	}

	var sectionName string
	_ = s.db.QueryRowContext(ctx,
		`SELECT name FROM sections WHERE poc_id = $1 AND id = $2`, pocID, r.SectionID).Scan(&sectionName)

	name := u.DisplayName
	if name == "" {
		name = u.Email
	}

	c, err := scanCatalog(s.db.QueryRowContext(ctx, `
		INSERT INTO catalog_entries
		    (kind, title, description, demo_plan, fit, section_hint, source_poc_id, added_by, added_by_name)
		VALUES ('requirement', $1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, kind, title, description, demo_plan, fit, section_hint,
		          source_poc_id, added_by_name, times_used, created_at`,
		r.Capability, r.Description, r.DemoPlan, r.Fit, sectionName, pocID, u.ID, name))
	if err != nil {
		return CatalogEntry{}, fmt.Errorf("add requirement to catalog: %w", err)
	}
	return c, nil
}

func (s *Store) AddUseCaseToCatalog(ctx context.Context, u User, pocID, ucID string) (CatalogEntry, error) {
	if err := catalogWriteGuard(u); err != nil {
		return CatalogEntry{}, err
	}
	ucs, err := s.ListUseCases(ctx, u, pocID)
	if err != nil {
		return CatalogEntry{}, err
	}
	var found *UseCase
	for i := range ucs {
		if ucs[i].ID == ucID {
			found = &ucs[i]
			break
		}
	}
	if found == nil {
		return CatalogEntry{}, ErrNotFound
	}

	name := u.DisplayName
	if name == "" {
		name = u.Email
	}
	c, err := scanCatalog(s.db.QueryRowContext(ctx, `
		INSERT INTO catalog_entries
		    (kind, title, description, demo_plan, source_poc_id, added_by, added_by_name)
		VALUES ('use_case', $1, $2, $3, $4, $5, $6)
		RETURNING id, kind, title, description, demo_plan, fit, section_hint,
		          source_poc_id, added_by_name, times_used, created_at`,
		found.Name, found.ElasticFeatureAlignment, found.POCExample, pocID, u.ID, name))
	if err != nil {
		return CatalogEntry{}, fmt.Errorf("add use case to catalog: %w", err)
	}
	return c, nil
}

// AddQuestionToCatalog promotes a question into the shared library. The
// question and its context travel; the answer does not, and neither do the
// internal notes. Both describe one customer's situation, and a recycled
// answer is worse than no answer -- it looks researched and is not.
func (s *Store) AddQuestionToCatalog(ctx context.Context, u User, pocID, questionID string) (CatalogEntry, error) {
	if err := catalogWriteGuard(u); err != nil {
		return CatalogEntry{}, err
	}
	q, err := s.GetQuestion(ctx, u, pocID, questionID)
	if err != nil {
		return CatalogEntry{}, err
	}

	name := u.DisplayName
	if name == "" {
		name = u.Email
	}
	// section_hint carries the owing side, the one piece of shape a question
	// has that a requirement does not.
	c, err := scanCatalog(s.db.QueryRowContext(ctx, `
		INSERT INTO catalog_entries
		    (kind, title, description, section_hint, source_poc_id, added_by, added_by_name)
		VALUES ('question', $1, $2, $3, $4, $5, $6)
		RETURNING id, kind, title, description, demo_plan, fit, section_hint,
		          source_poc_id, added_by_name, times_used, created_at`,
		q.Question, q.Context, q.OwnerSide, pocID, u.ID, name))
	if err != nil {
		return CatalogEntry{}, fmt.Errorf("add question to catalog: %w", err)
	}
	return c, nil
}

// InsertFromCatalog copies a catalog entry into an engagement. Requirements need
// a target section; use cases and questions do not.
func (s *Store) InsertFromCatalog(ctx context.Context, u User, pocID, entryID, sectionID string) error {
	if err := catalogWriteGuard(u); err != nil {
		return err
	}
	if err := s.canEdit(ctx, u, pocID); err != nil {
		return err
	}

	c, err := scanCatalog(s.db.QueryRowContext(ctx, catalogSelect+` WHERE id = $1`, entryID))
	if err == sql.ErrNoRows {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("load catalog entry: %w", err)
	}

	switch c.Kind {
	case "requirement":
		if sectionID == "" {
			return fmt.Errorf("a section is required when inserting a requirement")
		}
		if _, err := s.db.ExecContext(ctx, `
			INSERT INTO requirements (poc_id, section_id, capability, description, demo_plan, fit, position)
			VALUES ($1, $2, $3, $4, $5, $6,
			        coalesce((SELECT max(position) + 1 FROM requirements
			                   WHERE poc_id = $1 AND section_id = $2), 0))`,
			pocID, sectionID, c.Title, richtext.Sanitize(c.Description), richtext.Sanitize(c.DemoPlan), c.Fit); err != nil {
			return fmt.Errorf("insert requirement from catalog: %w", err)
		}
	case "use_case":
		if _, err := s.db.ExecContext(ctx, `
			INSERT INTO use_cases (poc_id, name, elastic_feature_alignment, poc_example, position)
			VALUES ($1, $2, $3, $4,
			        coalesce((SELECT max(position) + 1 FROM use_cases WHERE poc_id = $1), 0))`,
			pocID, c.Title, richtext.Sanitize(c.Description), richtext.Sanitize(c.DemoPlan)); err != nil {
			return fmt.Errorf("insert use case from catalog: %w", err)
		}
	case "question":
		side := c.SectionHint
		if !OneOf(side, ValidOwnerSide) {
			side = "customer"
		}
		if _, err := s.db.ExecContext(ctx, `
			INSERT INTO open_questions (poc_id, question, context, owner_side, position, created_by)
			VALUES ($1, $2, $3, $4,
			        coalesce((SELECT max(position) + 1 FROM open_questions WHERE poc_id = $1), 0), $5)`,
			pocID, c.Title, richtext.Sanitize(c.Description), side, u.ID); err != nil {
			return fmt.Errorf("insert question from catalog: %w", err)
		}
	default:
		return fmt.Errorf("unknown catalog kind %q", c.Kind)
	}

	// Usage count is how the list ranks itself: what people actually reuse rises.
	_, _ = s.db.ExecContext(ctx,
		`UPDATE catalog_entries SET times_used = times_used + 1 WHERE id = $1`, entryID)
	return nil
}

func (s *Store) DeleteCatalogEntry(ctx context.Context, u User, entryID string) error {
	if err := catalogWriteGuard(u); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM catalog_entries WHERE id = $1`, entryID)
	if err != nil {
		return fmt.Errorf("delete catalog entry: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// TemplateRow is a template plus enough counts to choose one by.
type TemplateRow struct {
	POC
	Sections     int
	Requirements int
	UseCases     int
}

// ListTemplates returns every template. Staff only; templates are shared
// shape across all of Elastic, like the catalog.
func (s *Store) ListTemplates(ctx context.Context, u User) ([]TemplateRow, error) {
	if !u.Role.IsElastic() {
		return nil, ErrNotAllowed
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+pocColumns+`,
		       (SELECT count(*) FROM sections x WHERE x.poc_id = p.id),
		       (SELECT count(*) FROM requirements x WHERE x.poc_id = p.id),
		       (SELECT count(*) FROM use_cases x WHERE x.poc_id = p.id)
		  FROM pocs p WHERE p.is_template
		 ORDER BY lower(p.customer_name)`)
	if err != nil {
		return nil, fmt.Errorf("list templates: %w", err)
	}
	defer rows.Close()

	out := []TemplateRow{}
	for rows.Next() {
		var t TemplateRow
		if err := rows.Scan(&t.ID, &t.CustomerName, &t.Slug, &t.Status, &t.UniversalPassFail,
			&t.StartedOn, &t.ClosedOn, &t.TargetCloseOn, &t.CreatedAt, &t.IsTemplate,
			&t.Sections, &t.Requirements, &t.UseCases); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
