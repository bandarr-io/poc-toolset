package store

import (
	"context"
	"fmt"
	"time"

	"github.com/bandarr-io/poc-toolset/internal/richtext"
)

// ---------------------------------------------------------------- scorecard

// Scorecard computes every number from the current rows. Nothing is stored and
// nothing is cached: the workbook this replaces kept its totals by hand and they
// were already inconsistent with the rows beneath them.
func (s *Store) Scorecard(ctx context.Context, u User, pocID string) (Scorecard, error) {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return Scorecard{}, err
	}

	var sc Scorecard
	err := s.db.QueryRowContext(ctx, `
		SELECT count(*),
		       count(*) FILTER (WHERE fit IN ('meets', 'exceeds')),
		       count(*) FILTER (WHERE demonstrated_on IS NOT NULL),
		       count(*) FILTER (WHERE customer_confirmation = 'confirmed'),
		       count(*) FILTER (WHERE customer_confirmation = 'rejected'),
		       count(*) FILTER (WHERE reviewed_internal),
		       count(*) FILTER (WHERE is_universal),
		       count(*) FILTER (WHERE is_universal AND customer_confirmation = 'confirmed'),
		       count(*) FILTER (WHERE is_universal AND demonstrated_on IS NOT NULL)
		  FROM requirements WHERE poc_id = $1`, pocID).
		Scan(&sc.Total, &sc.FitMeets, &sc.Demonstrated, &sc.Confirmed, &sc.Rejected,
			&sc.Reviewed, &sc.UniversalTotal, &sc.UniversalConfirmed, &sc.UniversalDemonstrated)
	if err != nil {
		return Scorecard{}, fmt.Errorf("scorecard totals: %w", err)
	}

	sc.Verdict, err = s.verdict(ctx, pocID, sc)
	if err != nil {
		return Scorecard{}, err
	}

	if sc.Sections, err = s.sectionScores(ctx, pocID); err != nil {
		return Scorecard{}, err
	}
	if sc.ByPriority, err = s.priorityCounts(ctx, pocID); err != nil {
		return Scorecard{}, err
	}
	if sc.ByTeam, err = s.teamScores(ctx, pocID); err != nil {
		return Scorecard{}, err
	}
	return sc, nil
}

// verdict reports the engagement outcome from the universal requirements alone.
// Anything rejected fails it; everything confirmed passes; otherwise it is still
// open. With no universal requirements marked, there is no bar to judge against.
func (s *Store) verdict(ctx context.Context, pocID string, sc Scorecard) (string, error) {
	if sc.UniversalTotal == 0 {
		return "undefined", nil
	}
	var rejected int
	if err := s.db.QueryRowContext(ctx,
		`SELECT count(*) FROM requirements
		  WHERE poc_id = $1 AND is_universal AND customer_confirmation = 'rejected'`,
		pocID).Scan(&rejected); err != nil {
		return "", fmt.Errorf("verdict: %w", err)
	}
	switch {
	case rejected > 0:
		return "fail", nil
	case sc.UniversalConfirmed == sc.UniversalTotal:
		return "pass", nil
	default:
		return "pending", nil
	}
}

func (s *Store) sectionScores(ctx context.Context, pocID string) ([]SectionScore, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT sec.id, sec.name, sec.position,
		       count(r.id),
		       count(r.id) FILTER (WHERE r.fit IN ('meets', 'exceeds')),
		       count(r.id) FILTER (WHERE r.demonstrated_on IS NOT NULL),
		       count(r.id) FILTER (WHERE r.customer_confirmation = 'confirmed'),
		       count(r.id) FILTER (WHERE r.customer_confirmation = 'rejected'),
		       count(r.id) FILTER (WHERE r.reviewed_internal)
		  FROM sections sec
		  LEFT JOIN requirements r ON r.section_id = sec.id AND r.poc_id = sec.poc_id
		 WHERE sec.poc_id = $1
		 GROUP BY sec.id
		 ORDER BY sec.position, lower(sec.name)`, pocID)
	if err != nil {
		return nil, fmt.Errorf("section scores: %w", err)
	}
	defer rows.Close()

	out := []SectionScore{}
	for rows.Next() {
		var v SectionScore
		if err := rows.Scan(&v.SectionID, &v.Name, &v.Position, &v.Total, &v.FitMeets,
			&v.Demonstrated, &v.Confirmed, &v.Rejected, &v.Reviewed); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) priorityCounts(ctx context.Context, pocID string) (map[string]int, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT priority, count(*) FROM requirements WHERE poc_id = $1 GROUP BY priority`, pocID)
	if err != nil {
		return nil, fmt.Errorf("priority counts: %w", err)
	}
	defer rows.Close()

	out := map[string]int{}
	for rows.Next() {
		var p string
		var n int
		if err := rows.Scan(&p, &n); err != nil {
			return nil, err
		}
		out[p] = n
	}
	return out, rows.Err()
}

func (s *Store) teamScores(ctx context.Context, pocID string) ([]TeamScore, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT t.code, t.name,
		       count(r.id),
		       count(r.id) FILTER (WHERE r.customer_confirmation = 'confirmed')
		  FROM teams t
		  LEFT JOIN requirement_teams rt ON rt.team_id = t.id
		  LEFT JOIN requirements r       ON r.id = rt.requirement_id
		 WHERE t.poc_id = $1
		 GROUP BY t.id
		 ORDER BY t.position, lower(t.code)`, pocID)
	if err != nil {
		return nil, fmt.Errorf("team scores: %w", err)
	}
	defer rows.Close()

	out := []TeamScore{}
	for rows.Next() {
		var v TeamScore
		if err := rows.Scan(&v.Code, &v.Name, &v.Total, &v.Confirmed); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------- comments

// ListComments returns the thread for one requirement or one question, or the
// whole engagement when both are empty. Everyone who can see the POC sees
// every comment.
func (s *Store) ListComments(ctx context.Context, u User, pocID, requirementID, questionID string) ([]Comment, error) {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return nil, err
	}
	q := `SELECT id, poc_id, requirement_id, question_id, author_id, author_email, author_name, body, created_at
	        FROM comments WHERE poc_id = $1`
	args := []any{pocID}
	if requirementID != "" {
		args = append(args, requirementID)
		q += fmt.Sprintf(" AND requirement_id = $%d", len(args))
	}
	if questionID != "" {
		args = append(args, questionID)
		q += fmt.Sprintf(" AND question_id = $%d", len(args))
	}
	q += ` ORDER BY created_at`

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list comments: %w", err)
	}
	defer rows.Close()

	out := []Comment{}
	for rows.Next() {
		var c Comment
		if err := rows.Scan(&c.ID, &c.POCID, &c.RequirementID, &c.QuestionID, &c.AuthorID,
			&c.AuthorEmail, &c.AuthorName, &c.Body, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// AddComment posts to the thread. Customers may comment -- it is one of the two
// things they can do besides read.
func (s *Store) AddComment(ctx context.Context, u User, pocID, requirementID, questionID, body string) (Comment, error) {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return Comment{}, err
	}
	if err := s.requireActive(ctx, pocID); err != nil {
		return Comment{}, err
	}
	body = richtext.Sanitize(body)
	if body == "" {
		return Comment{}, fmt.Errorf("a comment cannot be empty")
	}
	if len(body) > 10000 {
		return Comment{}, fmt.Errorf("a comment cannot be longer than 10000 characters")
	}

	if requirementID != "" && questionID != "" {
		return Comment{}, fmt.Errorf("comment on a requirement or a question, not both")
	}
	var req, question any
	if requirementID != "" {
		req = requirementID
	}
	if questionID != "" {
		question = questionID
	}
	name := u.DisplayName
	if name == "" {
		name = u.Email
	}

	var c Comment
	err := s.db.QueryRowContext(ctx,
		`INSERT INTO comments (poc_id, requirement_id, question_id, author_id, author_email, author_name, body)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 RETURNING id, poc_id, requirement_id, question_id, author_id, author_email, author_name, body, created_at`,
		pocID, req, question, u.ID, u.Email, name, body).
		Scan(&c.ID, &c.POCID, &c.RequirementID, &c.QuestionID, &c.AuthorID, &c.AuthorEmail, &c.AuthorName, &c.Body, &c.CreatedAt)
	if err != nil {
		return Comment{}, fmt.Errorf("add comment: %w", err)
	}
	return c, nil
}

// DeleteComment removes a comment. Authors may remove their own; admins may
// remove any. An operator cannot delete a customer's comment -- the thread is a
// record, not something one side edits.
func (s *Store) DeleteComment(ctx context.Context, u User, pocID, commentID string) error {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return err
	}
	if err := s.requireActive(ctx, pocID); err != nil {
		return err
	}
	q := `DELETE FROM comments WHERE poc_id = $1 AND id = $2`
	args := []any{pocID, commentID}
	if !u.IsAdmin() {
		q += ` AND author_id = $3`
		args = append(args, u.ID)
	}
	res, err := s.db.ExecContext(ctx, q, args...)
	if err != nil {
		return fmt.Errorf("delete comment: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------------------------------------------------------------- activity

// ActivityEvent is one line of "what happened", straight from the audit log.
type ActivityEvent struct {
	OccurredAt time.Time
	ActorEmail string
	Action     string
	EntityType string
	Detail     []byte
}

// ListActivity returns recent audit events for an engagement. Elastic staff
// only: the audit log names internal actions (notes edits, library moves) that
// have no business in a customer view.
func (s *Store) ListActivity(ctx context.Context, u User, pocID string, since time.Time) ([]ActivityEvent, error) {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return nil, err
	}
	if !u.Role.IsElastic() {
		return nil, ErrNotAllowed
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT occurred_at, actor_email, action, entity_type, detail
		   FROM audit_events
		  WHERE poc_id = $1 AND occurred_at >= $2
		    AND action NOT IN ('auth.login', 'auth.logout', 'auth.login.failed')
		  ORDER BY occurred_at DESC
		  LIMIT 200`, pocID, since)
	if err != nil {
		return nil, fmt.Errorf("list activity: %w", err)
	}
	defer rows.Close()

	out := []ActivityEvent{}
	for rows.Next() {
		var e ActivityEvent
		if err := rows.Scan(&e.OccurredAt, &e.ActorEmail, &e.Action, &e.EntityType, &e.Detail); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// RequirementHistory returns one requirement's audit trail, newest first:
// field changes with old and new values, confirmations, and demonstration
// stamps from demo delivery. Staff only, like the activity feed -- the trail
// names internal-note edits that have no business in a customer view.
func (s *Store) RequirementHistory(ctx context.Context, u User, pocID, reqID string) ([]AuditRow, error) {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return nil, err
	}
	if !u.Role.IsElastic() {
		return nil, ErrNotAllowed
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, occurred_at, actor_email, action, detail
		  FROM audit_events
		 WHERE poc_id = $1 AND entity_type = 'requirement' AND entity_id = $2
		 ORDER BY id DESC
		 LIMIT 100`, pocID, reqID)
	if err != nil {
		return nil, fmt.Errorf("requirement history: %w", err)
	}
	defer rows.Close()

	out := []AuditRow{}
	for rows.Next() {
		var e AuditRow
		if err := rows.Scan(&e.ID, &e.OccurredAt, &e.ActorEmail, &e.Action, &e.Detail); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
