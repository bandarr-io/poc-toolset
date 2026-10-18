package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// PortfolioRow is one engagement with just enough aggregate to answer "how is
// it going" from the list page, without opening it.
type PortfolioRow struct {
	POC
	Total              int
	Confirmed          int
	Rejected           int
	UniversalTotal     int
	UniversalConfirmed int
	UniversalRejected  int
	Verdict            string
	NextDemo           sql.NullTime
	Blocked            int
	Overdue            int
	OpenQuestions      int
}

// Portfolio returns every visible engagement with its aggregates -- the
// "management visibility" view. Same visibility rule as ListPOCs.
func (s *Store) Portfolio(ctx context.Context, u User) ([]PortfolioRow, error) {
	q := `
	SELECT ` + pocColumns + `,
	       (SELECT count(*) FROM requirements r WHERE r.poc_id = p.id),
	       (SELECT count(*) FROM requirements r WHERE r.poc_id = p.id AND r.customer_confirmation = 'confirmed'),
	       (SELECT count(*) FROM requirements r WHERE r.poc_id = p.id AND r.customer_confirmation = 'rejected'),
	       (SELECT count(*) FROM requirements r WHERE r.poc_id = p.id AND r.is_universal),
	       (SELECT count(*) FROM requirements r WHERE r.poc_id = p.id AND r.is_universal AND r.customer_confirmation = 'confirmed'),
	       (SELECT count(*) FROM requirements r WHERE r.poc_id = p.id AND r.is_universal AND r.customer_confirmation = 'rejected'),
	       (SELECT min(d.scheduled_for) FROM meetings d
	         WHERE d.poc_id = p.id AND d.status = 'scheduled' AND d.scheduled_for > now()),
	       (SELECT count(*) FROM action_items a WHERE a.poc_id = p.id AND a.status = 'blocked'),
	       (SELECT count(*) FROM action_items a
	         WHERE a.poc_id = p.id AND a.status <> 'done' AND a.due_on < current_date),
	       (SELECT count(*) FROM open_questions q
	         WHERE q.poc_id = p.id AND q.status = 'open')
	  FROM pocs p
	 WHERE NOT p.is_template AND ` + visibilityPredicate + `
	 ORDER BY p.status = 'active' DESC, p.created_at DESC`

	rows, err := s.db.QueryContext(ctx, q, u.ID, string(u.Role))
	if err != nil {
		return nil, fmt.Errorf("portfolio: %w", err)
	}
	defer rows.Close()

	out := []PortfolioRow{}
	for rows.Next() {
		var r PortfolioRow
		if err := rows.Scan(&r.ID, &r.CustomerName, &r.Slug, &r.Status, &r.UniversalPassFail,
			&r.StartedOn, &r.ClosedOn, &r.TargetCloseOn, &r.CreatedAt, &r.IsTemplate,
			&r.Total, &r.Confirmed, &r.Rejected,
			&r.UniversalTotal, &r.UniversalConfirmed, &r.UniversalRejected,
			&r.NextDemo, &r.Blocked, &r.Overdue, &r.OpenQuestions); err != nil {
			return nil, err
		}
		switch {
		case r.UniversalTotal == 0:
			r.Verdict = "undefined"
		case r.UniversalRejected > 0:
			r.Verdict = "fail"
		case r.UniversalConfirmed == r.UniversalTotal:
			r.Verdict = "pass"
		default:
			r.Verdict = "pending"
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SetPOCStatus moves an engagement through its lifecycle. Closing stamps
// closed_on; reopening clears it. Elastic staff on the engagement only.
// SetPOCTarget sets or clears (empty date) the target close date. Planning
// metadata like the opportunity link: staff-only via canWrite, legal on any
// status -- retargeting after a reopen is normal.
func (s *Store) SetPOCTarget(ctx context.Context, u User, pocID, target string) (POC, error) {
	if err := s.canEdit(ctx, u, pocID); err != nil {
		return POC{}, err
	}
	var v any
	if target != "" {
		v = target
	}
	if _, err := s.db.ExecContext(ctx,
		`UPDATE pocs SET target_close_on = $2, updated_at = now() WHERE id = $1`, pocID, v); err != nil {
		return POC{}, fmt.Errorf("set target: %w", err)
	}
	return s.GetPOC(ctx, u, pocID)
}

// RenamePOC changes the engagement's display name. Administrative, like
// status: an owner or admin may do it, and it stays legal on a closed
// engagement because the name is a label, not engagement content (archived
// reports keep the name they were printed with). The slug does not change;
// it is an internal identifier and nothing user-facing shows it.
func (s *Store) RenamePOC(ctx context.Context, u User, pocID, name string) (POC, error) {
	if err := s.canAdminister(ctx, u, pocID); err != nil {
		return POC{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return POC{}, fmt.Errorf("an engagement needs a name")
	}
	if len(name) > 200 {
		return POC{}, fmt.Errorf("a name cannot be longer than 200 characters")
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE pocs SET customer_name = $2, updated_at = now() WHERE id = $1`, pocID, name)
	if err != nil {
		return POC{}, fmt.Errorf("rename poc: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return POC{}, ErrNotFound
	}
	return s.GetPOC(ctx, u, pocID)
}

func (s *Store) SetPOCStatus(ctx context.Context, u User, pocID, status string) (POC, error) {
	if err := s.canAdminister(ctx, u, pocID); err != nil {
		return POC{}, err
	}
	switch status {
	case "active", "closed", "archived":
	default:
		return POC{}, fmt.Errorf("status must be active, closed, or archived")
	}
	var closed any
	if status != "active" {
		closed = time.Now()
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE pocs SET status = $2,
		        closed_on = CASE WHEN $2 = 'active' THEN NULL
		                         ELSE coalesce(closed_on, $3::date) END
		  WHERE id = $1`, pocID, status, closed)
	if err != nil {
		return POC{}, fmt.Errorf("set poc status: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return POC{}, ErrNotFound
	}
	return s.GetPOC(ctx, u, pocID)
}
