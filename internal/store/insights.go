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

	Sections     []SectionInsight    `json:"sections"`
	Capabilities []CapabilityInsight `json:"capabilities"`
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
		       count(*) FILTER (WHERE r.fit = 'meets'),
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
