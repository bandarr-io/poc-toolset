package store

import (
	"context"
	"fmt"
)

// Insights is the cross-engagement view: every closed engagement is data, and
// the questions no spreadsheet process could answer -- which capability areas
// keep going unconfirmed, how the fit/demonstrated/confirmed funnel narrows,
// how long engagements run -- come straight out of the schema. Everything is
// computed here, in queries, over exactly the engagements the viewer may see
// (visibilityPredicate); templates are excluded throughout.
type Insights struct {
	Engagements  int `json:"engagements"`
	Active       int `json:"active"`
	Closed       int `json:"closed"`
	Requirements int `json:"requirements"`

	// The product's three independent states, as a funnel across everything.
	FitMeets     int `json:"fit_meets"`
	Demonstrated int `json:"demonstrated"`
	Confirmed    int `json:"confirmed"`
	Rejected     int `json:"rejected"`

	// Closed-engagement outcomes by the scorecard's verdict rule.
	OutcomePass      int `json:"outcome_pass"`
	OutcomeFail      int `json:"outcome_fail"`
	OutcomeUnsettled int `json:"outcome_unsettled"`

	// Days from start (or creation) to close, over closed engagements.
	AvgDaysToClose int `json:"avg_days_to_close"`

	// Days from demonstration to customer confirmation, where both happened.
	AvgDaysToConfirm int `json:"avg_days_to_confirm"`

	// The follow-up queue: demonstrated work still awaiting confirmation on
	// active engagements, bucketed by how long it has waited.
	AgingWeek1 int `json:"aging_week1"`
	AgingWeek2 int `json:"aging_week2"`
	AgingMonth int `json:"aging_month"`
	AgingStale int `json:"aging_stale"`

	Weekly       []WeekBucket        `json:"weekly"`
	ByPriority   []PriorityInsight   `json:"by_priority"`
	Sections     []SectionInsight    `json:"sections"`
	Capabilities []CapabilityInsight `json:"capabilities"`
}

// WeekBucket is one week of portfolio motion: how much was shown, how much
// was agreed. A widening gap between the two is the stall signal.
type WeekBucket struct {
	WeekStart    string `json:"week_start"`
	Demonstrated int    `json:"demonstrated"`
	Confirmed    int    `json:"confirmed"`
}

// PriorityInsight is the portfolio by the customer's own weighting.
type PriorityInsight struct {
	Priority  string `json:"priority"`
	Total     int    `json:"total"`
	Confirmed int    `json:"confirmed"`
	Rejected  int    `json:"rejected"`
}

// SectionInsight aggregates by section name across engagements. Templates
// make section names consistent, which is what makes this comparable.
type SectionInsight struct {
	Name        string `json:"name"`
	Engagements int    `json:"engagements"`
	Total       int    `json:"total"`
	Confirmed   int    `json:"confirmed"`
	Rejected    int    `json:"rejected"`
}

// CapabilityInsight tracks a requirement that recurs across engagements --
// the product-feedback loop: what do we keep being asked to prove, and does
// it keep landing?
type CapabilityInsight struct {
	Capability  string `json:"capability"`
	Engagements int    `json:"engagements"`
	Confirmed   int    `json:"confirmed"`
	Rejected    int    `json:"rejected"`
}

// InsightsFor computes the cross-engagement aggregates for this viewer.
func (s *Store) InsightsFor(ctx context.Context, u User) (Insights, error) {
	if !u.Role.IsElastic() {
		return Insights{}, ErrNotAllowed
	}
	var in Insights
	args := []any{u.ID, string(u.Role)}
	const visible = `visible AS (
		SELECT p.id, p.status, p.started_on, p.closed_on, p.created_at
		  FROM pocs p WHERE NOT p.is_template AND ` + visibilityPredicate + `)`

	err := s.db.QueryRowContext(ctx, `WITH `+visible+`
		SELECT count(*),
		       count(*) FILTER (WHERE status = 'active'),
		       count(*) FILTER (WHERE status <> 'active'),
		       coalesce(round(avg(closed_on - coalesce(started_on, created_at::date))
		                      FILTER (WHERE status <> 'active' AND closed_on IS NOT NULL)), 0)
		  FROM visible`, args...).
		Scan(&in.Engagements, &in.Active, &in.Closed, &in.AvgDaysToClose)
	if err != nil {
		return Insights{}, fmt.Errorf("insights engagements: %w", err)
	}

	err = s.db.QueryRowContext(ctx, `WITH `+visible+`
		SELECT count(*),
		       count(*) FILTER (WHERE r.fit IN ('meets', 'exceeds')),
		       count(*) FILTER (WHERE r.demonstrated_on IS NOT NULL),
		       count(*) FILTER (WHERE r.customer_confirmation = 'confirmed'),
		       count(*) FILTER (WHERE r.customer_confirmation = 'rejected')
		  FROM requirements r JOIN visible v ON v.id = r.poc_id`, args...).
		Scan(&in.Requirements, &in.FitMeets, &in.Demonstrated, &in.Confirmed, &in.Rejected)
	if err != nil {
		return Insights{}, fmt.Errorf("insights funnel: %w", err)
	}

	// Outcomes of closed engagements, by the same rule the scorecard uses:
	// any rejected key requirement fails, all confirmed passes, else open.
	err = s.db.QueryRowContext(ctx, `WITH `+visible+`, judged AS (
		SELECT v.id,
		       count(*) FILTER (WHERE r.is_universal)                                               AS univ,
		       count(*) FILTER (WHERE r.is_universal AND r.customer_confirmation = 'confirmed')     AS uc,
		       count(*) FILTER (WHERE r.is_universal AND r.customer_confirmation = 'rejected')      AS ur
		  FROM visible v LEFT JOIN requirements r ON r.poc_id = v.id
		 WHERE v.status <> 'active'
		 GROUP BY v.id)
		SELECT count(*) FILTER (WHERE univ > 0 AND ur = 0 AND uc = univ),
		       count(*) FILTER (WHERE univ > 0 AND ur > 0),
		       count(*) FILTER (WHERE univ = 0 OR (ur = 0 AND uc < univ))
		  FROM judged`, args...).
		Scan(&in.OutcomePass, &in.OutcomeFail, &in.OutcomeUnsettled)
	if err != nil {
		return Insights{}, fmt.Errorf("insights outcomes: %w", err)
	}

	rows, err := s.db.QueryContext(ctx, `WITH `+visible+`
		SELECT min(sec.name), count(DISTINCT r.poc_id), count(*),
		       count(*) FILTER (WHERE r.customer_confirmation = 'confirmed'),
		       count(*) FILTER (WHERE r.customer_confirmation = 'rejected')
		  FROM requirements r
		  JOIN sections sec ON sec.id = r.section_id
		  JOIN visible v ON v.id = r.poc_id
		 GROUP BY lower(sec.name)
		 ORDER BY count(*) DESC, lower(sec.name)
		 LIMIT 25`, args...)
	if err != nil {
		return Insights{}, fmt.Errorf("insights sections: %w", err)
	}
	defer rows.Close()
	in.Sections = []SectionInsight{}
	for rows.Next() {
		var x SectionInsight
		if err := rows.Scan(&x.Name, &x.Engagements, &x.Total, &x.Confirmed, &x.Rejected); err != nil {
			return Insights{}, err
		}
		in.Sections = append(in.Sections, x)
	}
	if err := rows.Err(); err != nil {
		return Insights{}, err
	}

	// Responsiveness and the follow-up queue.
	err = s.db.QueryRowContext(ctx, `WITH `+visible+`
		SELECT coalesce(round(avg(r.confirmed_at::date - r.demonstrated_on)
		                      FILTER (WHERE r.confirmed_at IS NOT NULL AND r.demonstrated_on IS NOT NULL
		                              AND r.customer_confirmation = 'confirmed')), 0),
		       count(*) FILTER (WHERE pend AND age <= 7),
		       count(*) FILTER (WHERE pend AND age BETWEEN 8 AND 14),
		       count(*) FILTER (WHERE pend AND age BETWEEN 15 AND 30),
		       count(*) FILTER (WHERE pend AND age > 30)
		  FROM (SELECT r.*, v.status,
		               (r.demonstrated_on IS NOT NULL AND r.customer_confirmation = 'pending'
		                AND v.status = 'active')          AS pend,
		               current_date - r.demonstrated_on  AS age
		          FROM requirements r JOIN visible v ON v.id = r.poc_id) r`, args...).
		Scan(&in.AvgDaysToConfirm, &in.AgingWeek1, &in.AgingWeek2, &in.AgingMonth, &in.AgingStale)
	if err != nil {
		return Insights{}, fmt.Errorf("insights aging: %w", err)
	}

	// Twelve weeks of motion; missing weeks are filled with zeroes in Go
	// (shaping, not storing -- the counts still come from the query).
	weekOf := map[string]*WeekBucket{}
	var order []string
	rows0, err := s.db.QueryContext(ctx, `WITH `+visible+`
		SELECT kind, to_char(wk, 'YYYY-MM-DD'), n FROM (
		  SELECT 'demo' AS kind, date_trunc('week', r.demonstrated_on)::date AS wk, count(*) AS n
		    FROM requirements r JOIN visible v ON v.id = r.poc_id
		   WHERE r.demonstrated_on >= current_date - 84
		   GROUP BY 2
		  UNION ALL
		  SELECT 'confirm', date_trunc('week', r.confirmed_at)::date, count(*)
		    FROM requirements r JOIN visible v ON v.id = r.poc_id
		   WHERE r.customer_confirmation = 'confirmed' AND r.confirmed_at >= now() - interval '84 days'
		   GROUP BY 2) x
		 ORDER BY 2`, args...)
	if err != nil {
		return Insights{}, fmt.Errorf("insights weekly: %w", err)
	}
	defer rows0.Close()
	for rows0.Next() {
		var kind, wk string
		var n int
		if err := rows0.Scan(&kind, &wk, &n); err != nil {
			return Insights{}, err
		}
		b, ok := weekOf[wk]
		if !ok {
			b = &WeekBucket{WeekStart: wk}
			weekOf[wk] = b
			order = append(order, wk)
		}
		if kind == "demo" {
			b.Demonstrated = n
		} else {
			b.Confirmed = n
		}
	}
	if err := rows0.Err(); err != nil {
		return Insights{}, err
	}
	in.Weekly = []WeekBucket{}
	for _, wk := range order {
		in.Weekly = append(in.Weekly, *weekOf[wk])
	}

	rows1, err := s.db.QueryContext(ctx, `WITH `+visible+`
		SELECT r.priority, count(*),
		       count(*) FILTER (WHERE r.customer_confirmation = 'confirmed'),
		       count(*) FILTER (WHERE r.customer_confirmation = 'rejected')
		  FROM requirements r JOIN visible v ON v.id = r.poc_id
		 GROUP BY r.priority
		 ORDER BY array_position(ARRAY['critical','high','medium','low','unset'], r.priority)`, args...)
	if err != nil {
		return Insights{}, fmt.Errorf("insights priority: %w", err)
	}
	defer rows1.Close()
	in.ByPriority = []PriorityInsight{}
	for rows1.Next() {
		var x PriorityInsight
		if err := rows1.Scan(&x.Priority, &x.Total, &x.Confirmed, &x.Rejected); err != nil {
			return Insights{}, err
		}
		in.ByPriority = append(in.ByPriority, x)
	}
	if err := rows1.Err(); err != nil {
		return Insights{}, err
	}

	// Capabilities only earn a row by recurring: one engagement's phrasing is
	// noise, the same ask landing in several engagements is a signal.
	rows, err = s.db.QueryContext(ctx, `WITH `+visible+`
		SELECT min(r.capability), count(DISTINCT r.poc_id),
		       count(*) FILTER (WHERE r.customer_confirmation = 'confirmed'),
		       count(*) FILTER (WHERE r.customer_confirmation = 'rejected')
		  FROM requirements r JOIN visible v ON v.id = r.poc_id
		 GROUP BY lower(r.capability)
		HAVING count(DISTINCT r.poc_id) > 1
		 ORDER BY count(DISTINCT r.poc_id) DESC, lower(min(r.capability))
		 LIMIT 25`, args...)
	if err != nil {
		return Insights{}, fmt.Errorf("insights capabilities: %w", err)
	}
	defer rows.Close()
	in.Capabilities = []CapabilityInsight{}
	for rows.Next() {
		var x CapabilityInsight
		if err := rows.Scan(&x.Capability, &x.Engagements, &x.Confirmed, &x.Rejected); err != nil {
			return Insights{}, err
		}
		in.Capabilities = append(in.Capabilities, x)
	}
	return in, rows.Err()
}
