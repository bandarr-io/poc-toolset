package store

import (
	"context"
	"fmt"
	"strings"
)

// TwentyLink is the Twenty technicalEvaluation an engagement is tied to.
// Elastic-internal, like Opportunity: the customer never sees it.
type TwentyLink struct {
	EvaluationID   string
	EvaluationName string
}

// TwentyImport records that a Twenty record became a local row.
type TwentyImport struct {
	TwentyKind string // person | call | claim | signal
	TwentyID   string
	LocalKind  string // stakeholder | meeting | requirement | question
	LocalID    string
}

// POCTwentyLink returns the linked evaluation, if any. Any staff member who
// can see the engagement may read it, as with the member list.
func (s *Store) POCTwentyLink(ctx context.Context, u User, pocID string) (TwentyLink, error) {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return TwentyLink{}, err
	}
	if !u.Role.IsElastic() {
		return TwentyLink{}, ErrNotAllowed
	}
	var l TwentyLink
	err := s.db.QueryRowContext(ctx,
		`SELECT twenty_evaluation_id, twenty_evaluation_name FROM pocs WHERE id = $1`,
		pocID).Scan(&l.EvaluationID, &l.EvaluationName)
	if err != nil {
		return TwentyLink{}, fmt.Errorf("get twenty link: %w", err)
	}
	return l, nil
}

// SetPOCTwentyLink links (or, with an empty id, unlinks) the evaluation.
// Administrative, like the Salesforce link, so it is legal on a closed
// engagement. The caller has already confirmed the evaluation exists.
func (s *Store) SetPOCTwentyLink(ctx context.Context, u User, pocID string, l TwentyLink) error {
	if err := s.canAdminister(ctx, u, pocID); err != nil {
		return err
	}
	l.EvaluationID, l.EvaluationName = strings.TrimSpace(l.EvaluationID), strings.TrimSpace(l.EvaluationName)
	if l.EvaluationID == "" {
		l.EvaluationName = ""
	}
	_, err := s.db.ExecContext(ctx,
		`UPDATE pocs SET twenty_evaluation_id = $2, twenty_evaluation_name = $3, updated_at = now()
		  WHERE id = $1`, pocID, l.EvaluationID, l.EvaluationName)
	if err != nil {
		return fmt.Errorf("set twenty link: %w", err)
	}
	return nil
}

// TwentyImports lists what has been brought over and still exists locally.
// An import whose local row was deleted is left out, so it reads as not
// imported and can be added again.
func (s *Store) TwentyImports(ctx context.Context, u User, pocID string) ([]TwentyImport, error) {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return nil, err
	}
	if !u.Role.IsElastic() {
		return nil, ErrNotAllowed
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT i.twenty_kind, i.twenty_id, i.local_kind, i.local_id
		  FROM twenty_imports i
		 WHERE i.poc_id = $1
		   AND CASE i.local_kind
		         WHEN 'stakeholder' THEN EXISTS (SELECT 1 FROM stakeholders x WHERE x.poc_id = i.poc_id AND x.id = i.local_id)
		         WHEN 'meeting'     THEN EXISTS (SELECT 1 FROM meetings x     WHERE x.poc_id = i.poc_id AND x.id = i.local_id)
		         WHEN 'requirement' THEN EXISTS (SELECT 1 FROM requirements x WHERE x.poc_id = i.poc_id AND x.id = i.local_id)
		         WHEN 'question'    THEN EXISTS (SELECT 1 FROM open_questions x WHERE x.poc_id = i.poc_id AND x.id = i.local_id)
		       END`, pocID)
	if err != nil {
		return nil, fmt.Errorf("list twenty imports: %w", err)
	}
	defer rows.Close()
	out := []TwentyImport{}
	for rows.Next() {
		var i TwentyImport
		if err := rows.Scan(&i.TwentyKind, &i.TwentyID, &i.LocalKind, &i.LocalID); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

// RecordTwentyImport remembers where a local row came from. Called right
// after the row is created through its normal store function, so the same
// edit permission applies.
func (s *Store) RecordTwentyImport(ctx context.Context, u User, pocID string, i TwentyImport) error {
	if err := s.canEdit(ctx, u, pocID); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO twenty_imports (poc_id, twenty_kind, twenty_id, local_kind, local_id, imported_by)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (poc_id, twenty_kind, twenty_id) DO UPDATE
		   SET local_kind = EXCLUDED.local_kind, local_id = EXCLUDED.local_id,
		       imported_by = EXCLUDED.imported_by, imported_at = now()`,
		pocID, i.TwentyKind, i.TwentyID, i.LocalKind, i.LocalID, u.ID)
	if err != nil {
		return fmt.Errorf("record twenty import: %w", err)
	}
	return nil
}
