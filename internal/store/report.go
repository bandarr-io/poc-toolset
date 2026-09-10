package store

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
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
	Attendees     []string
	EvidenceFiles []string
}

// ReportUseCase pairs the narrative with the scored requirements it exercised.
type ReportUseCase struct {
	UseCase
	Requirements []ReportRequirement
}

// ReportQuestion is one open question as the customer sees it. Like every
// other type here it has NO field for elastic_only_notes: excluding it
// structurally beats filtering it later, because there is nothing to forget
// to strip. Do not add one.
type ReportQuestion struct {
	Question   string
	Context    string
	Answer     string
	OwnerSide  string
	Status     string
	AnsweredBy string
	AnsweredAt sql.NullTime
	DueOn      sql.NullTime
}

// ReportMeeting is one session held with the customer. Internal-only sessions
// never reach this type -- they are excluded in the query.
// ReportSeries is a recurring arrangement rendered as one fact: what it was,
// how often it actually happened, and over what span.
type ReportSeries struct {
	Title    string
	Kind     string
	Sessions int
	First    sql.NullTime
	Last     sql.NullTime
}

type ReportMeeting struct {
	Title     string
	Kind      string
	Held      sql.NullTime
	Attendees []string
}

// The attendee list as the customer should read it: name, and role in
// parentheses when one is recorded. Reads the live roster while the person is
// still on it and the snapshot taken at the time if they have since been
// removed, so correcting a name or a job title fixes every session that person
// attended rather than only the next report. Expects meeting_attendees as `a`
// left-joined to stakeholders as `p`.
const attendeeAgg = `
    string_agg(
        coalesce(nullif(p.name, ''), a.name) ||
        case when coalesce(nullif(p.role, ''), a.role) <> ''
             then ' (' || coalesce(nullif(p.role, ''), a.role) || ')'
             else '' end,
        '||' ORDER BY coalesce(nullif(p.org_side, ''), a.org_side),
                     lower(coalesce(nullif(p.name, ''), a.name)))`

// ReportEvent is one dated line of the engagement chronology. Built from
// domain rows -- confirmations, deliveries, archives -- never the audit log,
// so it is customer-safe by construction.
type ReportEvent struct {
	At   time.Time
	What string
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

	// Answered questions are content and render in the body; unanswered ones
	// join the gaps. Both come from this one slice.
	Questions []ReportQuestion
	// Meetings held with the customer, for the closeout chronology. One-off
	// sessions only -- a recurring schedule arrives collapsed in Series.
	Meetings []ReportMeeting
	Series   []ReportSeries

	// CustomerLogo renders top-right of the report when set.
	CustomerLogo     []byte
	CustomerLogoType string

	// Final marks the closeout variant: the full engagement record rather than
	// the weekly share. Adds the chronology, completed actions, and uncapped
	// discussion threads.
	Final     bool
	Timeline  []ReportEvent
	DoneItems []ActionItem

	// Signoffs are the customer's formal acceptances -- shared facts, safe on
	// a customer-facing document by definition.
	Signoffs []Signoff
}

// ReportDataFor assembles everything the customer-facing report needs. Anyone who
// can see the engagement may generate it: the report contains strictly less than
// the interface already shows them.
func (s *Store) ReportDataFor(ctx context.Context, u User, pocID string, final bool) (ReportData, error) {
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
		Score: score, Teams: teams, Final: final,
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

	// The demo log: what was actually shown, and when. Only kind 'demo' --
	// a discovery call demonstrated nothing. Internal sessions are excluded
	// here rather than filtered downstream, so they cannot reach a customer
	// document by omission.
	// Attendees come from a subquery rather than a third join, which would
	// multiply the rows the requirement aggregate is counting.
	demoRows, err := s.db.QueryContext(ctx, `
		SELECT d.id, d.title, d.delivered_on, d.notes,
		       coalesce(string_agg(r.capability, '||' ORDER BY r.position), ''),
		       coalesce((SELECT `+attendeeAgg+`
		                   FROM meeting_attendees a
		                   LEFT JOIN stakeholders p ON p.id = a.stakeholder_id
		                  WHERE a.meeting_id = d.id), '')
		  FROM meetings d
		  LEFT JOIN meeting_requirements dr ON dr.meeting_id = d.id
		  LEFT JOIN requirements r ON r.id = dr.requirement_id
		 WHERE d.poc_id = $1 AND d.status = 'delivered'
		   AND d.kind = 'demo' AND d.internal_only = false
		   AND d.series_id IS NULL
		 GROUP BY d.id
		 ORDER BY d.delivered_on NULLS LAST, d.created_at`, pocID)
	if err != nil {
		return ReportData{}, fmt.Errorf("report demos: %w", err)
	}
	defer demoRows.Close()
	for demoRows.Next() {
		var d ReportDemo
		var caps, names string
		if err := demoRows.Scan(&d.ID, &d.Title, &d.DeliveredOn, &d.Notes, &caps, &names); err != nil {
			return ReportData{}, err
		}
		if caps != "" {
			d.Requirements = strings.Split(caps, "||")
		}
		if names != "" {
			d.Attendees = strings.Split(names, "||")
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
		`SELECT coalesce(requirement_id::text, ''), coalesce(meeting_id::text, ''), filename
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

	if ct, logo, err := s.POCLogo(ctx, u, pocID); err == nil {
		data.CustomerLogo, data.CustomerLogoType = logo, ct
	}

	items, err := s.ListActionItems(ctx, u, pocID)
	if err != nil {
		return ReportData{}, err
	}
	for _, it := range items {
		if it.Status != "done" {
			data.OpenItems = append(data.OpenItems, it)
		} else if final {
			data.DoneItems = append(data.DoneItems, it)
		}
	}

	if err := s.attachReportQuestions(ctx, &data, pocID); err != nil {
		return ReportData{}, err
	}
	if err := s.attachReportMeetings(ctx, &data, pocID); err != nil {
		return ReportData{}, err
	}
	if err := s.attachReportSeries(ctx, &data, pocID); err != nil {
		return ReportData{}, err
	}

	if data.Signoffs, err = s.ListSignoffs(ctx, u, pocID); err != nil {
		return ReportData{}, err
	}
	if final {
		if err := s.buildTimeline(ctx, &data); err != nil {
			return ReportData{}, err
		}
	}
	return data, nil
}

// attachReportQuestions loads the open questions. The select names every
// column it wants, so elastic_only_notes cannot arrive by accident.
func (s *Store) attachReportQuestions(ctx context.Context, data *ReportData, pocID string) error {
	rows, err := s.db.QueryContext(ctx, `
		SELECT q.question, q.context, q.answer, q.owner_side, q.status, q.due_on,
		       coalesce(nullif(u.display_name, ''), u.email, ''), q.answered_at
		  FROM open_questions q
		  LEFT JOIN users u ON u.id = q.answered_by
		 WHERE q.poc_id = $1
		 ORDER BY q.status <> 'answered', q.position, q.created_at`, pocID)
	if err != nil {
		return fmt.Errorf("report questions: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var q ReportQuestion
		if err := rows.Scan(&q.Question, &q.Context, &q.Answer, &q.OwnerSide, &q.Status,
			&q.DueOn, &q.AnsweredBy, &q.AnsweredAt); err != nil {
			return err
		}
		data.Questions = append(data.Questions, q)
	}
	return rows.Err()
}

// attachReportSeries summarises each recurring schedule as one row. Daily
// office hours over a ten-week engagement is fifty sessions; listing them
// individually would bury every event that actually mattered, so the report
// records the arrangement and its extent instead.
func (s *Store) attachReportSeries(ctx context.Context, data *ReportData, pocID string) error {
	rows, err := s.db.QueryContext(ctx, `
		SELECT sr.title, sr.kind, count(m.id),
		       min(coalesce(m.delivered_on, m.scheduled_for::date)),
		       max(coalesce(m.delivered_on, m.scheduled_for::date))
		  FROM meeting_series sr
		  JOIN meetings m ON m.series_id = sr.id
		 WHERE sr.poc_id = $1 AND sr.internal_only = false AND m.status = 'delivered'
		 GROUP BY sr.id
		 ORDER BY min(coalesce(m.delivered_on, m.scheduled_for::date)) NULLS LAST`, pocID)
	if err != nil {
		return fmt.Errorf("report series: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var r ReportSeries
		if err := rows.Scan(&r.Title, &r.Kind, &r.Sessions, &r.First, &r.Last); err != nil {
			return err
		}
		data.Series = append(data.Series, r)
	}
	return rows.Err()
}

// attachReportMeetings loads the sessions held with the customer. Internal
// preparation is excluded in the WHERE clause, not downstream. Occurrences of
// a series are excluded too: attachReportSeries summarises those.
func (s *Store) attachReportMeetings(ctx context.Context, data *ReportData, pocID string) error {
	rows, err := s.db.QueryContext(ctx, `
		SELECT m.title, m.kind, coalesce(m.delivered_on, m.scheduled_for::date),
		       coalesce(`+attendeeAgg+`, '')
		  FROM meetings m
		  LEFT JOIN meeting_attendees a ON a.meeting_id = m.id
		  LEFT JOIN stakeholders p ON p.id = a.stakeholder_id
		 WHERE m.poc_id = $1 AND m.internal_only = false AND m.status <> 'cancelled'
		   AND m.series_id IS NULL
		 GROUP BY m.id
		 ORDER BY coalesce(m.delivered_on, m.scheduled_for::date) NULLS LAST, m.created_at`, pocID)
	if err != nil {
		return fmt.Errorf("report meetings: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var m ReportMeeting
		var names string
		if err := rows.Scan(&m.Title, &m.Kind, &m.Held, &names); err != nil {
			return err
		}
		if names != "" {
			m.Attendees = strings.Split(names, "||")
		}
		data.Meetings = append(data.Meetings, m)
	}
	return rows.Err()
}

// buildTimeline assembles the engagement chronology from the rows already
// loaded plus the report archive. Every entry is something the customer
// witnessed: no internal actions, no audit noise.
func (s *Store) buildTimeline(ctx context.Context, data *ReportData) error {
	ev := []ReportEvent{{At: data.POC.CreatedAt, What: "Engagement created"}}
	for _, so := range data.Signoffs {
		ev = append(ev, ReportEvent{At: so.CreatedAt, What: "Formally accepted by " + so.SignerName})
	}
	if data.POC.StartedOn.Valid {
		ev = append(ev, ReportEvent{At: data.POC.StartedOn.Time, What: "Engagement started"})
	}
	for _, d := range data.Demos {
		if d.DeliveredOn.Valid {
			what := fmt.Sprintf("Demo delivered: %s", d.Title)
			if n := len(d.Requirements); n > 0 {
				what += fmt.Sprintf(" (covering %d requirement%s)", n, plural(n))
			}
			ev = append(ev, ReportEvent{At: d.DeliveredOn.Time, What: what})
		}
	}
	// Non-demo sessions round out the chronology; demos are already listed
	// above with the requirements they covered.
	for _, m := range data.Meetings {
		if !m.Held.Valid || m.Kind == "demo" {
			continue
		}
		what := meetingKindLabel(m.Kind) + ": " + m.Title
		if len(m.Attendees) > 0 {
			// Names, not a count: the point of recording who was in the room is
			// that the customer can see who was in the room.
			what += " — with " + clipStr(strings.Join(m.Attendees, ", "), 90)
		}
		ev = append(ev, ReportEvent{At: m.Held.Time, What: what})
	}
	for _, sr := range data.Series {
		if !sr.First.Valid {
			continue
		}
		what := fmt.Sprintf("%s: %s — %d session%s held",
			meetingKindLabel(sr.Kind), sr.Title, sr.Sessions, plural(sr.Sessions))
		if sr.Last.Valid && !sr.Last.Time.Equal(sr.First.Time) {
			what += fmt.Sprintf(", %s to %s",
				sr.First.Time.Format("2 Jan"), sr.Last.Time.Format("2 Jan"))
		}
		ev = append(ev, ReportEvent{At: sr.First.Time, What: what})
	}
	for _, sec := range data.Sections {
		for _, r := range sec.Requirements {
			if r.ConfirmedAt.Valid {
				verb := "confirmed"
				if r.Confirmation == "rejected" {
					verb = "not accepted"
				}
				what := fmt.Sprintf("%q %s", clipStr(r.Capability, 60), verb)
				if r.ConfirmedByName != "" {
					what += " by " + r.ConfirmedByName
				}
				ev = append(ev, ReportEvent{At: r.ConfirmedAt.Time, What: what})
			}
		}
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT created_at, generated_by_name FROM reports WHERE poc_id = $1 ORDER BY created_at`,
		data.POC.ID)
	if err != nil {
		return fmt.Errorf("timeline reports: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var at time.Time
		var by string
		if err := rows.Scan(&at, &by); err != nil {
			return err
		}
		ev = append(ev, ReportEvent{At: at, What: "Report archived by " + by})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if data.POC.ClosedOn.Valid {
		ev = append(ev, ReportEvent{At: data.POC.ClosedOn.Time, What: "Engagement " + data.POC.Status})
	}
	sort.Slice(ev, func(i, j int) bool { return ev[i].At.Before(ev[j].At) })
	data.Timeline = ev
	return nil
}

// meetingKindLabel renders a kind for a customer-facing document.
func meetingKindLabel(kind string) string {
	switch kind {
	case "discovery":
		return "Discovery session"
	case "workshop":
		return "Workshop"
	case "checkpoint":
		return "Checkpoint"
	case "qbr":
		return "Business review"
	case "office_hours":
		return "Office hours"
	default:
		return "Demo"
	}
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func clipStr(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "…"
}
