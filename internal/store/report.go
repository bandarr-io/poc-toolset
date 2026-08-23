package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// The report is handed to the customer, so its types deliberately have no field
// for elastic_only_notes. Excluding it structurally beats filtering it later:
// there is nothing here to forget to strip.

type ReportComment struct {
	Author string
	At     time.Time
	Body   string
}

type ReportRequirement struct {
	ID              string
	Capability      string
	Description     string
	DemoPlan        string
	Fit             string
	Priority        string
	Confirmation    string
	IsUniversal     bool
	DemonstratedOn  sql.NullTime
	ConfirmedAt     sql.NullTime
	ConfirmedByName string
	TeamCodes       []string
	// EvidenceFiles are referenced by name: the files live in the app, but the
	// report should say they exist -- evidence the reader cannot see listed is
	// evidence that may as well not exist.
	EvidenceFiles []string
	// Comments are the discussion thread. Customers already see every comment
	// in the app, so the record prints them too.
	Comments []ReportComment
}

type ReportSection struct {
	Name         string
	Requirements []ReportRequirement
	Score        SectionScore
}

type ReportDemo struct {
	ID            string
	Title         string
	DeliveredOn   sql.NullTime
	Notes         string
	Requirements  []string
	EvidenceFiles []string
}

// ReportUseCase pairs the narrative with the scored requirements it exercised.
type ReportUseCase struct {
	UseCase
	Requirements []ReportRequirement
}

type ReportData struct {
	POC         POC
	GeneratedAt time.Time
	GeneratedBy string
	Score       Scorecard
	Teams       []Team
	Sections    []ReportSection
	Demos       []ReportDemo
	OpenItems   []ActionItem
	UseCases    []ReportUseCase
}

// ReportDataFor assembles everything the customer-facing report needs. Anyone who
// can see the engagement may generate it: the report contains strictly less than
// the interface already shows them.
func (s *Store) ReportDataFor(ctx context.Context, u User, pocID string) (ReportData, error) {
	poc, err := s.GetPOC(ctx, u, pocID)
	if err != nil {
		return ReportData{}, err
	}

	score, err := s.Scorecard(ctx, u, pocID)
	if err != nil {
		return ReportData{}, err
	}
	teams, err := s.ListTeams(ctx, u, pocID)
	if err != nil {
		return ReportData{}, err
	}
	useCases, err := s.ListUseCases(ctx, u, pocID)
	if err != nil {
		return ReportData{}, err
	}

	name := u.DisplayName
	if name == "" {
		name = u.Email
	}
	data := ReportData{
		POC: poc, GeneratedAt: time.Now(), GeneratedBy: name,
		Score: score, Teams: teams,
	}

	// Requirements, joined to the confirming user so the report can say who
	// signed off rather than only that somebody did.
	rows, err := s.db.QueryContext(ctx, `
		SELECT sec.name, r.id, r.capability, r.description, r.demo_plan, r.fit, r.priority,
		       r.customer_confirmation, r.is_universal, r.demonstrated_on, r.confirmed_at,
		       coalesce(nullif(cu.display_name, ''), cu.email, ''),
		       coalesce(string_agg(t.code, ',' ORDER BY t.position, lower(t.code)), '')
		  FROM requirements r
		  JOIN sections sec ON sec.id = r.section_id AND sec.poc_id = r.poc_id
		  LEFT JOIN users cu ON cu.id = r.confirmed_by
		  LEFT JOIN requirement_teams rt ON rt.requirement_id = r.id
		  LEFT JOIN teams t ON t.id = rt.team_id
		 WHERE r.poc_id = $1
		 GROUP BY sec.id, r.id, cu.display_name, cu.email
		 ORDER BY sec.position, lower(sec.name), r.position, r.created_at`, pocID)
	if err != nil {
		return ReportData{}, fmt.Errorf("report requirements: %w", err)
	}
	defer rows.Close()

	byName := map[string]int{}
	for rows.Next() {
		var secName, codes string
		var r ReportRequirement
		if err := rows.Scan(&secName, &r.ID, &r.Capability, &r.Description, &r.DemoPlan, &r.Fit,
			&r.Priority, &r.Confirmation, &r.IsUniversal, &r.DemonstratedOn, &r.ConfirmedAt,
			&r.ConfirmedByName, &codes); err != nil {
			return ReportData{}, err
		}
		if codes != "" {
			r.TeamCodes = strings.Split(codes, ",")
		}
		idx, seen := byName[secName]
		if !seen {
			data.Sections = append(data.Sections, ReportSection{Name: secName})
			idx = len(data.Sections) - 1
			byName[secName] = idx
		}
		data.Sections[idx].Requirements = append(data.Sections[idx].Requirements, r)
	}
	if err := rows.Err(); err != nil {
		return ReportData{}, err
	}

	// Attach each section's computed counts from the scorecard.
	for i := range data.Sections {
		for _, sc := range score.Sections {
			if sc.Name == data.Sections[i].Name {
				data.Sections[i].Score = sc
				break
			}
		}
	}

	// The demo log: what was actually shown, and when.
	demoRows, err := s.db.QueryContext(ctx, `
		SELECT d.id, d.title, d.delivered_on, d.notes,
		       coalesce(string_agg(r.capability, '||' ORDER BY r.position), '')
		  FROM demo_events d
		  LEFT JOIN demo_event_requirements dr ON dr.demo_event_id = d.id
		  LEFT JOIN requirements r ON r.id = dr.requirement_id
		 WHERE d.poc_id = $1 AND d.status = 'delivered'
		 GROUP BY d.id
		 ORDER BY d.delivered_on NULLS LAST, d.created_at`, pocID)
	if err != nil {
		return ReportData{}, fmt.Errorf("report demos: %w", err)
	}
	defer demoRows.Close()
	for demoRows.Next() {
		var d ReportDemo
		var caps string
		if err := demoRows.Scan(&d.ID, &d.Title, &d.DeliveredOn, &d.Notes, &caps); err != nil {
			return ReportData{}, err
		}
		if caps != "" {
			d.Requirements = strings.Split(caps, "||")
		}
		data.Demos = append(data.Demos, d)
	}
	if err := demoRows.Err(); err != nil {
		return ReportData{}, err
	}

	// Use cases, each carrying the scored requirements it exercises. The rows
	// are already loaded into data.Sections; index them by id via a second pass
	// over the same query's source table to avoid re-scanning prose.
	reqByID := map[string]ReportRequirement{}
	idRows, err := s.db.QueryContext(ctx,
		`SELECT id, capability FROM requirements WHERE poc_id = $1`, pocID)
	if err != nil {
		return ReportData{}, fmt.Errorf("report requirement ids: %w", err)
	}
	idToCap := map[string]string{}
	for idRows.Next() {
		var id, cap string
		if err := idRows.Scan(&id, &cap); err != nil {
			idRows.Close()
			return ReportData{}, err
		}
		idToCap[id] = cap
	}
	idRows.Close()
	if err := idRows.Err(); err != nil {
		return ReportData{}, err
	}
	for _, sec := range data.Sections {
		for _, r := range sec.Requirements {
			reqByID[r.Capability] = r
		}
	}
	for _, uc := range useCases {
		ruc := ReportUseCase{UseCase: uc}
		for _, rid := range uc.RequirementIDs {
			if cap, ok := idToCap[rid]; ok {
				if r, ok := reqByID[cap]; ok {
					ruc.Requirements = append(ruc.Requirements, r)
				}
			}
		}
		data.UseCases = append(data.UseCases, ruc)
	}

	// Evidence filenames, keyed to their requirement or demo.
	evRows, err := s.db.QueryContext(ctx,
		`SELECT coalesce(requirement_id::text, ''), coalesce(demo_event_id::text, ''), filename
		   FROM evidence WHERE poc_id = $1 ORDER BY created_at`, pocID)
	if err != nil {
		return ReportData{}, fmt.Errorf("report evidence: %w", err)
	}
	evByReq := map[string][]string{}
	evByDemo := map[string][]string{}
	for evRows.Next() {
		var reqID, demoID, name string
		if err := evRows.Scan(&reqID, &demoID, &name); err != nil {
			evRows.Close()
			return ReportData{}, err
		}
		if reqID != "" {
			evByReq[reqID] = append(evByReq[reqID], name)
		}
		if demoID != "" {
			evByDemo[demoID] = append(evByDemo[demoID], name)
		}
	}
	evRows.Close()
	if err := evRows.Err(); err != nil {
		return ReportData{}, err
	}

	// Discussion threads per requirement.
	cRows, err := s.db.QueryContext(ctx,
		`SELECT coalesce(requirement_id::text, ''), author_name, created_at, body
		   FROM comments WHERE poc_id = $1 ORDER BY created_at`, pocID)
	if err != nil {
		return ReportData{}, fmt.Errorf("report comments: %w", err)
	}
	commentsByReq := map[string][]ReportComment{}
	for cRows.Next() {
		var reqID string
		var c ReportComment
		if err := cRows.Scan(&reqID, &c.Author, &c.At, &c.Body); err != nil {
			cRows.Close()
			return ReportData{}, err
		}
		if reqID != "" {
			commentsByReq[reqID] = append(commentsByReq[reqID], c)
		}
	}
	cRows.Close()
	if err := cRows.Err(); err != nil {
		return ReportData{}, err
	}

	for si := range data.Sections {
		for ri := range data.Sections[si].Requirements {
			r := &data.Sections[si].Requirements[ri]
			r.EvidenceFiles = evByReq[r.ID]
			r.Comments = commentsByReq[r.ID]
		}
	}
	for di := range data.Demos {
		data.Demos[di].EvidenceFiles = evByDemo[data.Demos[di].ID]
	}

	items, err := s.ListActionItems(ctx, u, pocID)
	if err != nil {
		return ReportData{}, err
	}
	for _, it := range items {
		if it.Status != "done" {
			data.OpenItems = append(data.OpenItems, it)
		}
	}
	return data, nil
}
