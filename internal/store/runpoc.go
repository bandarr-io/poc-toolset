package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/bandarr-io/poc-toolset/internal/richtext"
)

// ---------------------------------------------------------------- meetings

const meetingSelect = `
    SELECT m.id, m.poc_id, m.title, m.kind, m.internal_only, m.scheduled_for,
           m.duration_mins, m.status, m.location, m.notes, m.delivered_on, m.series_id,
           coalesce(string_agg(mr.requirement_id::text, ',' ORDER BY mr.requirement_id), '')
      FROM meetings m
      LEFT JOIN meeting_requirements mr ON mr.meeting_id = m.id`

func scanMeeting(sc interface{ Scan(...any) error }) (Meeting, error) {
	var m Meeting
	var reqs string
	err := sc.Scan(&m.ID, &m.POCID, &m.Title, &m.Kind, &m.InternalOnly, &m.ScheduledFor,
		&m.DurationMins, &m.Status, &m.Location, &m.Notes, &m.DeliveredOn, &m.SeriesID, &reqs)
	if err != nil {
		return Meeting{}, err
	}
	if reqs != "" {
		m.RequirementIDs = strings.Split(reqs, ",")
	}
	return m, nil
}

// visibleMeetings restricts a customer to the sessions they were part of.
// Internal preparation is Elastic's own record and never leaves the staff view.
func visibleMeetings(u User) string {
	if u.Role.IsElastic() {
		return ""
	}
	return " AND m.internal_only = false"
}

func (s *Store) ListMeetings(ctx context.Context, u User, pocID string) ([]Meeting, error) {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, meetingSelect+`
		 WHERE m.poc_id = $1`+visibleMeetings(u)+` GROUP BY m.id
		 ORDER BY m.scheduled_for NULLS LAST, m.created_at`, pocID)
	if err != nil {
		return nil, fmt.Errorf("list meetings: %w", err)
	}
	defer rows.Close()

	out := []Meeting{}
	for rows.Next() {
		m, err := scanMeeting(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, s.attachAttendees(ctx, pocID, out)
}

// attachAttendees fills every meeting's roster in one query rather than one
// per meeting.
func (s *Store) attachAttendees(ctx context.Context, pocID string, meetings []Meeting) error {
	if len(meetings) == 0 {
		return nil
	}
	// When a row points at the roster, the roster is the answer: renaming
	// somebody or correcting their title fixes every session they attended
	// rather than only the next one. An ad-hoc row falls back to its own
	// columns, which is also what every row written before stakeholders existed
	// has.
	rows, err := s.db.QueryContext(ctx,
		`SELECT a.id, a.meeting_id,
		        coalesce(nullif(p.name, ''),     a.name),
		        coalesce(nullif(p.email, ''),    a.email),
		        coalesce(nullif(p.role, ''),     a.role),
		        coalesce(nullif(p.org_side, ''), a.org_side),
		        a.stakeholder_id, a.user_id
		   FROM meeting_attendees a
		   LEFT JOIN stakeholders p ON p.id = a.stakeholder_id
		  WHERE a.poc_id = $1
		  ORDER BY coalesce(nullif(p.org_side, ''), a.org_side),
		           lower(coalesce(nullif(p.name, ''), a.name))`, pocID)
	if err != nil {
		return fmt.Errorf("list attendees: %w", err)
	}
	defer rows.Close()

	byMeeting := map[string][]Attendee{}
	for rows.Next() {
		var a Attendee
		var meetingID string
		if err := rows.Scan(&a.ID, &meetingID, &a.Name, &a.Email, &a.Role, &a.OrgSide,
			&a.StakeholderID, &a.UserID); err != nil {
			return err
		}
		byMeeting[meetingID] = append(byMeeting[meetingID], a)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range meetings {
		meetings[i].Attendees = byMeeting[meetings[i].ID]
	}
	return nil
}

func (s *Store) GetMeeting(ctx context.Context, u User, pocID, meetingID string) (Meeting, error) {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return Meeting{}, err
	}
	m, err := scanMeeting(s.db.QueryRowContext(ctx, meetingSelect+
		` WHERE m.poc_id = $1 AND m.id = $2`+visibleMeetings(u)+` GROUP BY m.id`, pocID, meetingID))
	if err == sql.ErrNoRows {
		return Meeting{}, ErrNotFound
	}
	if err != nil {
		return Meeting{}, fmt.Errorf("get meeting: %w", err)
	}
	one := []Meeting{m}
	if err := s.attachAttendees(ctx, pocID, one); err != nil {
		return Meeting{}, err
	}
	return one[0], nil
}

// MeetingInput carries writable fields; a nil pointer leaves the field alone.
type MeetingInput struct {
	Title          *string
	Kind           *string
	InternalOnly   *bool
	ScheduledFor   *string // RFC3339, or "" to clear
	DurationMins   *int
	Status         *string
	Location       *string
	Notes          *string
	RequirementIDs *[]string
	// DeliveredOn backdates a delivery (YYYY-MM-DD): the day the meeting
	// actually happened, for meetings recorded after the fact, such as calls
	// imported from the CRM. Used only when Status is "delivered"; unset
	// means today. Not exposed through the HTTP API.
	DeliveredOn *string
}

func (s *Store) CreateMeeting(ctx context.Context, u User, pocID, title, kind string) (Meeting, error) {
	if err := s.canEdit(ctx, u, pocID); err != nil {
		return Meeting{}, err
	}
	if strings.TrimSpace(title) == "" {
		return Meeting{}, fmt.Errorf("a meeting needs a title")
	}
	if kind == "" {
		kind = "demo"
	}
	if !OneOf(kind, ValidMeetingKind) {
		return Meeting{}, fmt.Errorf("kind must be one of %s", strings.Join(ValidMeetingKind, ", "))
	}
	var id string
	if err := s.db.QueryRowContext(ctx,
		`INSERT INTO meetings (poc_id, title, kind, created_by) VALUES ($1, $2, $3, $4) RETURNING id`,
		pocID, strings.TrimSpace(title), kind, u.ID).Scan(&id); err != nil {
		return Meeting{}, fmt.Errorf("create meeting: %w", err)
	}
	return s.GetMeeting(ctx, u, pocID, id)
}

// UpdateMeeting applies the supplied fields. Delivering a meeting of kind
// "demo" stamps demonstrated_on for every requirement it covers -- the point of
// tying demos to requirements at all. Requirements already carrying a date are
// left alone, so re-running a demo does not rewrite history.
//
// No other kind stamps anything. Attending a discovery call is not a
// demonstration, and conflating the two is the exact failure this app exists
// to prevent, so the kind is read from the stored row rather than trusted from
// the caller.
func (s *Store) UpdateMeeting(ctx context.Context, u User, pocID, meetingID string, in MeetingInput) (Meeting, error) {
	if err := s.canEdit(ctx, u, pocID); err != nil {
		return Meeting{}, err
	}

	set := []string{}
	args := []any{pocID, meetingID}
	add := func(col string, val any) {
		args = append(args, val)
		set = append(set, fmt.Sprintf("%s = $%d", col, len(args)))
	}

	var delivering bool
	deliveredOn := time.Now()
	if in.Title != nil {
		if strings.TrimSpace(*in.Title) == "" {
			return Meeting{}, fmt.Errorf("a meeting needs a title")
		}
		add("title", strings.TrimSpace(*in.Title))
	}
	if in.Kind != nil {
		if !OneOf(*in.Kind, ValidMeetingKind) {
			return Meeting{}, fmt.Errorf("kind must be one of %s", strings.Join(ValidMeetingKind, ", "))
		}
		add("kind", *in.Kind)
	}
	if in.InternalOnly != nil {
		add("internal_only", *in.InternalOnly)
	}
	if in.ScheduledFor != nil {
		if *in.ScheduledFor == "" {
			add("scheduled_for", nil)
		} else {
			t, err := time.Parse(time.RFC3339, *in.ScheduledFor)
			if err != nil {
				return Meeting{}, fmt.Errorf("scheduled_for must be an RFC3339 timestamp")
			}
			add("scheduled_for", t)
		}
	}
	if in.DurationMins != nil {
		add("duration_mins", *in.DurationMins)
	}
	if in.Status != nil {
		if !OneOf(*in.Status, ValidMeetingStatus) {
			return Meeting{}, fmt.Errorf("status must be one of %s", strings.Join(ValidMeetingStatus, ", "))
		}
		add("status", *in.Status)
		delivering = *in.Status == "delivered"
		if delivering {
			if in.DeliveredOn != nil && *in.DeliveredOn != "" {
				d, err := time.Parse("2006-01-02", *in.DeliveredOn)
				if err != nil {
					return Meeting{}, fmt.Errorf("delivered_on must be YYYY-MM-DD")
				}
				deliveredOn = d
			}
			add("delivered_on", deliveredOn)
		}
	}
	if in.Location != nil {
		add("location", *in.Location)
	}
	if in.Notes != nil {
		add("notes", richtext.Sanitize(*in.Notes))
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Meeting{}, err
	}
	defer tx.Rollback()

	if len(set) > 0 {
		res, err := tx.ExecContext(ctx,
			`UPDATE meetings SET `+strings.Join(set, ", ")+` WHERE poc_id = $1 AND id = $2`, args...)
		if err != nil {
			return Meeting{}, fmt.Errorf("update meeting: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return Meeting{}, ErrNotFound
		}
	}

	if in.RequirementIDs != nil {
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM meeting_requirements WHERE poc_id = $1 AND meeting_id = $2`,
			pocID, meetingID); err != nil {
			return Meeting{}, fmt.Errorf("clear meeting requirements: %w", err)
		}
		for _, rid := range *in.RequirementIDs {
			if strings.TrimSpace(rid) == "" {
				continue
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO meeting_requirements (poc_id, meeting_id, requirement_id)
				 VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, pocID, meetingID, rid); err != nil {
				return Meeting{}, fmt.Errorf("link requirement %s: %w", rid, err)
			}
		}
	}

	if delivering {
		// Guarded on the stored kind: only a demo demonstrates anything.
		// coalesce leaves an existing date untouched.
		if _, err := tx.ExecContext(ctx, `
			UPDATE requirements r
			   SET demonstrated_on = coalesce(r.demonstrated_on, $3::date),
			       demonstrable    = CASE WHEN r.demonstrable = 'unknown' THEN 'yes' ELSE r.demonstrable END
			  FROM meeting_requirements mr
			  JOIN meetings m ON m.id = mr.meeting_id AND m.kind = 'demo'
			 WHERE mr.meeting_id = $2 AND mr.poc_id = $1 AND r.id = mr.requirement_id`,
			pocID, meetingID, deliveredOn); err != nil {
			return Meeting{}, fmt.Errorf("stamp demonstrated requirements: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return Meeting{}, err
	}
	return s.GetMeeting(ctx, u, pocID, meetingID)
}

func (s *Store) DeleteMeeting(ctx context.Context, u User, pocID, meetingID string) error {
	return s.deleteScoped(ctx, u, pocID, "meetings", meetingID)
}

// SetAttendees replaces a meeting's roster wholesale, matching how a meeting's
// requirement links are rewritten.
func (s *Store) SetAttendees(ctx context.Context, u User, pocID, meetingID string, in []Attendee) (Meeting, error) {
	if err := s.canEdit(ctx, u, pocID); err != nil {
		return Meeting{}, err
	}
	// Confirms the meeting is in this engagement before writing children.
	if _, err := s.GetMeeting(ctx, u, pocID, meetingID); err != nil {
		return Meeting{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Meeting{}, err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx,
		`DELETE FROM meeting_attendees WHERE poc_id = $1 AND meeting_id = $2`,
		pocID, meetingID); err != nil {
		return Meeting{}, fmt.Errorf("clear attendees: %w", err)
	}
	seen := map[string]bool{}
	for _, a := range in {
		// A roster entry needs no name of its own; the join supplies it. The
		// insert still checks (poc_id, stakeholder_id) against stakeholders, so
		// another engagement's person cannot be added here.
		if a.StakeholderID.Valid && a.StakeholderID.String != "" {
			if seen[a.StakeholderID.String] {
				continue // present once; the unique index would reject the second
			}
			seen[a.StakeholderID.String] = true
			// Selecting from stakeholders does two jobs: it snapshots the
			// details for after the person is removed from the roster, and it
			// matches on poc_id, so another engagement's stakeholder inserts
			// nothing rather than being quietly accepted.
			res, err := tx.ExecContext(ctx,
				`INSERT INTO meeting_attendees
				     (poc_id, meeting_id, stakeholder_id, name, email, role, org_side)
				 SELECT $1, $2, p.id, p.name, p.email, p.role, p.org_side
				   FROM stakeholders p
				  WHERE p.poc_id = $1 AND p.id = $3`,
				pocID, meetingID, a.StakeholderID.String)
			if err != nil {
				return Meeting{}, fmt.Errorf("add attendee: %w", err)
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return Meeting{}, fmt.Errorf("no such stakeholder on this engagement")
			}
			continue
		}

		name := strings.TrimSpace(a.Name)
		if name == "" {
			continue
		}
		side := a.OrgSide
		if side == "" {
			side = "elastic"
		}
		if !OneOf(side, ValidOrgSide) {
			return Meeting{}, fmt.Errorf("org_side must be one of %s", strings.Join(ValidOrgSide, ", "))
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO meeting_attendees (poc_id, meeting_id, name, email, role, org_side)
			 VALUES ($1, $2, $3, $4, $5, $6)`,
			pocID, meetingID, name, strings.TrimSpace(a.Email),
			strings.TrimSpace(a.Role), side); err != nil {
			return Meeting{}, fmt.Errorf("add attendee %s: %w", name, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return Meeting{}, err
	}
	return s.GetMeeting(ctx, u, pocID, meetingID)
}

// ---------------------------------------------------------------- action items

const actionSelect = `
    SELECT id, poc_id, title, detail, owner_side, owner_name, status, due_on,
           requirement_id, completed_at, created_at
      FROM action_items`

func scanAction(sc interface{ Scan(...any) error }) (ActionItem, error) {
	var a ActionItem
	err := sc.Scan(&a.ID, &a.POCID, &a.Title, &a.Detail, &a.OwnerSide, &a.OwnerName,
		&a.Status, &a.DueOn, &a.RequirementID, &a.CompletedAt, &a.CreatedAt)
	return a, err
}

func (s *Store) ListActionItems(ctx context.Context, u User, pocID string) ([]ActionItem, error) {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, actionSelect+`
		 WHERE poc_id = $1
		 ORDER BY status = 'done', due_on NULLS LAST, created_at`, pocID)
	if err != nil {
		return nil, fmt.Errorf("list action items: %w", err)
	}
	defer rows.Close()

	out := []ActionItem{}
	for rows.Next() {
		a, err := scanAction(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

type ActionInput struct {
	Title         *string
	Detail        *string
	OwnerSide     *string
	OwnerName     *string
	Status        *string
	DueOn         *string // YYYY-MM-DD, or "" to clear
	RequirementID *string // "" to clear
}

func (s *Store) CreateActionItem(ctx context.Context, u User, pocID, title string) (ActionItem, error) {
	if err := s.canEdit(ctx, u, pocID); err != nil {
		return ActionItem{}, err
	}
	if strings.TrimSpace(title) == "" {
		return ActionItem{}, fmt.Errorf("an action item needs a title")
	}
	a, err := scanAction(s.db.QueryRowContext(ctx,
		`INSERT INTO action_items (poc_id, title, created_by) VALUES ($1, $2, $3)
		 RETURNING id, poc_id, title, detail, owner_side, owner_name, status, due_on,
		           requirement_id, completed_at, created_at`,
		pocID, strings.TrimSpace(title), u.ID))
	if err != nil {
		return ActionItem{}, fmt.Errorf("create action item: %w", err)
	}
	return a, nil
}

func (s *Store) UpdateActionItem(ctx context.Context, u User, pocID, itemID string, in ActionInput) (ActionItem, error) {
	if err := s.canEdit(ctx, u, pocID); err != nil {
		return ActionItem{}, err
	}

	set := []string{}
	args := []any{pocID, itemID}
	add := func(col string, val any) {
		args = append(args, val)
		set = append(set, fmt.Sprintf("%s = $%d", col, len(args)))
	}

	if in.Title != nil {
		if strings.TrimSpace(*in.Title) == "" {
			return ActionItem{}, fmt.Errorf("an action item needs a title")
		}
		add("title", strings.TrimSpace(*in.Title))
	}
	if in.Detail != nil {
		add("detail", *in.Detail)
	}
	if in.OwnerSide != nil {
		if !OneOf(*in.OwnerSide, ValidOwnerSide) {
			return ActionItem{}, fmt.Errorf("owner_side must be elastic or customer")
		}
		add("owner_side", *in.OwnerSide)
	}
	if in.OwnerName != nil {
		add("owner_name", *in.OwnerName)
	}
	if in.Status != nil {
		if !OneOf(*in.Status, ValidActionStatus) {
			return ActionItem{}, fmt.Errorf("status must be one of %s", strings.Join(ValidActionStatus, ", "))
		}
		add("status", *in.Status)
		if *in.Status == "done" {
			add("completed_at", time.Now())
		} else {
			add("completed_at", nil)
		}
	}
	if in.DueOn != nil {
		if *in.DueOn == "" {
			add("due_on", nil)
		} else {
			d, err := time.Parse("2006-01-02", *in.DueOn)
			if err != nil {
				return ActionItem{}, fmt.Errorf("due_on must be YYYY-MM-DD")
			}
			add("due_on", d)
		}
	}
	if in.RequirementID != nil {
		if *in.RequirementID == "" {
			add("requirement_id", nil)
		} else {
			add("requirement_id", *in.RequirementID)
		}
	}
	if len(set) == 0 {
		return ActionItem{}, fmt.Errorf("nothing to update")
	}

	a, err := scanAction(s.db.QueryRowContext(ctx,
		`UPDATE action_items SET `+strings.Join(set, ", ")+`
		  WHERE poc_id = $1 AND id = $2
		 RETURNING id, poc_id, title, detail, owner_side, owner_name, status, due_on,
		           requirement_id, completed_at, created_at`, args...))
	if err == sql.ErrNoRows {
		return ActionItem{}, ErrNotFound
	}
	if err != nil {
		return ActionItem{}, fmt.Errorf("update action item: %w", err)
	}
	return a, nil
}

func (s *Store) DeleteActionItem(ctx context.Context, u User, pocID, itemID string) error {
	return s.deleteScoped(ctx, u, pocID, "action_items", itemID)
}

// ---------------------------------------------------------------- weekly sync

// WeeklySyncView gathers everything due, overdue, or waiting on somebody. It is
// derived on request; nothing here is stored.
func (s *Store) WeeklySyncView(ctx context.Context, u User, pocID string) (WeeklySync, error) {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return WeeklySync{}, err
	}
	var w WeeklySync

	demos, err := s.ListMeetings(ctx, u, pocID)
	if err != nil {
		return WeeklySync{}, err
	}
	now := time.Now()
	weekAhead := now.AddDate(0, 0, 14)
	weekBehind := now.AddDate(0, 0, -14)
	w.Upcoming = []Meeting{}
	w.RecentlyDelivered = []Meeting{}
	// A fortnight of daily office hours is fourteen identical lines that push
	// everything else off the page. What a reader needs from a recurring
	// schedule is when it next runs, so only the earliest occurrence of each
	// series is upcoming. ListMeetings is already ordered by time, so the
	// first one seen is that occurrence.
	seenSeries := map[string]bool{}
	for _, d := range demos {
		switch {
		case d.Status == "scheduled" && d.ScheduledFor.Valid &&
			d.ScheduledFor.Time.After(now) && d.ScheduledFor.Time.Before(weekAhead):
			if d.SeriesID.Valid {
				if seenSeries[d.SeriesID.String] {
					continue
				}
				seenSeries[d.SeriesID.String] = true
			}
			w.Upcoming = append(w.Upcoming, d)
		case d.Status == "delivered" && d.DeliveredOn.Valid && d.DeliveredOn.Time.After(weekBehind):
			w.RecentlyDelivered = append(w.RecentlyDelivered, d)
		}
	}

	items, err := s.ListActionItems(ctx, u, pocID)
	if err != nil {
		return WeeklySync{}, err
	}
	today := time.Now().Truncate(24 * time.Hour)
	w.OverdueItems = []ActionItem{}
	w.OpenItems = []ActionItem{}
	w.BlockedItems = []ActionItem{}
	for _, a := range items {
		if a.Status == "done" {
			continue
		}
		switch {
		case a.Status == "blocked":
			w.BlockedItems = append(w.BlockedItems, a)
		case a.DueOn.Valid && a.DueOn.Time.Before(today):
			w.OverdueItems = append(w.OverdueItems, a)
		default:
			w.OpenItems = append(w.OpenItems, a)
		}
	}

	questions, err := s.ListQuestions(ctx, u, pocID)
	if err != nil {
		return WeeklySync{}, err
	}
	w.UnansweredQuestions = []Question{}
	for _, q := range questions {
		if q.Status == "open" {
			w.UnansweredQuestions = append(w.UnansweredQuestions, q)
		}
	}

	// Shown to the customer but not signed off. This is the queue that decides
	// the engagement and the one most easily forgotten.
	rows, err := s.db.QueryContext(ctx, requirementSelect+`
		 WHERE r.poc_id = $1 AND r.demonstrated_on IS NOT NULL
		   AND r.customer_confirmation = 'pending'
		 GROUP BY r.id
		 ORDER BY r.is_universal DESC, r.demonstrated_on`, pocID)
	if err != nil {
		return WeeklySync{}, fmt.Errorf("awaiting confirmation: %w", err)
	}
	defer rows.Close()
	w.AwaitingConfirmation = []Requirement{}
	for rows.Next() {
		r, err := scanRequirement(rows)
		if err != nil {
			return WeeklySync{}, err
		}
		w.AwaitingConfirmation = append(w.AwaitingConfirmation, r)
	}
	return w, rows.Err()
}
