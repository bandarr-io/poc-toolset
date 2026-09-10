package store

import (
	"context"
	"fmt"
	"strings"
)

// SearchHit is one match, with enough context to land the user on the right
// tab of the right engagement.
type SearchHit struct {
	Kind    string // requirement | use_case | demo | action | poc
	POCID   string
	POCName string
	Title   string
	Sub     string // section name, ref, status -- whatever situates the hit
}

// Search runs one query string across every engagement the user can see:
// engagement names, requirements, use cases, demos, and action items. The
// visibility predicate scopes everything, so a customer searches exactly their
// one engagement and internal notes are only matched for Elastic staff.
func (s *Store) Search(ctx context.Context, u User, q string) ([]SearchHit, error) {
	q = strings.TrimSpace(q)
	if len(q) < 2 {
		return []SearchHit{}, nil
	}
	pat := "%" + q + "%"
	const perKind = 15

	// Internal notes are a staff-only match target: a customer must not be able
	// to probe their contents by searching. Internal-only meetings are hidden
	// from a customer for the same reason, and here as well as in ListMeetings
	// -- search is a second door onto the same rows.
	//
	// The meeting branch collapses each series to its first occurrence.
	// Otherwise a daily schedule fills the whole per-kind limit with fifty
	// copies of one title and pushes every other meeting out of the results.
	notesClause := "OR r.elastic_only_notes ILIKE $3"
	meetingClause := ""
	if !u.Role.IsElastic() {
		notesClause = ""
		meetingClause = "AND d.internal_only = false"
	}

	query := fmt.Sprintf(`
	(SELECT 'poc', p.id, p.customer_name, p.customer_name, p.status
	   FROM pocs p WHERE %[1]s AND p.customer_name ILIKE $3 LIMIT %[2]d)
	UNION ALL
	(SELECT 'requirement', p.id, p.customer_name, r.capability, sec.name
	   FROM requirements r
	   JOIN pocs p ON p.id = r.poc_id
	   JOIN sections sec ON sec.id = r.section_id
	  WHERE %[1]s AND (r.capability ILIKE $3 OR r.description ILIKE $3 OR r.demo_plan ILIKE $3 %[3]s)
	  LIMIT %[2]d)
	UNION ALL
	(SELECT 'use_case', p.id, p.customer_name, uc.name, uc.ref
	   FROM use_cases uc
	   JOIN pocs p ON p.id = uc.poc_id
	  WHERE %[1]s AND (uc.name ILIKE $3 OR uc.elastic_feature_alignment ILIKE $3 OR uc.poc_example ILIKE $3)
	  LIMIT %[2]d)
	UNION ALL
	(SELECT DISTINCT ON (coalesce(d.series_id::text, d.id::text))
	        'meeting', p.id, p.customer_name, d.title, d.kind
	   FROM meetings d
	   JOIN pocs p ON p.id = d.poc_id
	  WHERE %[1]s %[4]s AND (d.title ILIKE $3 OR d.notes ILIKE $3)
	  ORDER BY coalesce(d.series_id::text, d.id::text), d.scheduled_for
	  LIMIT %[2]d)
	UNION ALL
	(SELECT 'question', p.id, p.customer_name, q.question, q.status
	   FROM open_questions q
	   JOIN pocs p ON p.id = q.poc_id
	  WHERE %[1]s AND (q.question ILIKE $3 OR q.context ILIKE $3 OR q.answer ILIKE $3)
	  LIMIT %[2]d)
	UNION ALL
	(SELECT 'action', p.id, p.customer_name, a.title, a.status
	   FROM action_items a
	   JOIN pocs p ON p.id = a.poc_id
	  WHERE %[1]s AND (a.title ILIKE $3 OR a.detail ILIKE $3)
	  LIMIT %[2]d)`,
		"NOT p.is_template AND "+visibilityPredicate, perKind, notesClause, meetingClause)

	rows, err := s.db.QueryContext(ctx, query, u.ID, string(u.Role), pat)
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}
	defer rows.Close()

	out := []SearchHit{}
	for rows.Next() {
		var h SearchHit
		if err := rows.Scan(&h.Kind, &h.POCID, &h.POCName, &h.Title, &h.Sub); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
