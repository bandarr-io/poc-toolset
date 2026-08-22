package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// ---------------------------------------------------------------- demos

const demoSelect = `
    SELECT d.id, d.poc_id, d.title, d.scheduled_for, d.duration_mins, d.status,
           d.location, d.notes, d.delivered_on,
           coalesce(string_agg(dr.requirement_id::text, ',' ORDER BY dr.requirement_id), '')
      FROM demo_events d
      LEFT JOIN demo_event_requirements dr ON dr.demo_event_id = d.id`

func scanDemo(sc interface{ Scan(...any) error }) (DemoEvent, error) {
	var d DemoEvent
	var reqs string
	err := sc.Scan(&d.ID, &d.POCID, &d.Title, &d.ScheduledFor, &d.DurationMins, &d.Status,
		&d.Location, &d.Notes, &d.DeliveredOn, &reqs)
	if err != nil {
		return DemoEvent{}, err
	}
	if reqs != "" {
		d.RequirementIDs = strings.Split(reqs, ",")
	}
	return d, nil
}

func (s *Store) ListDemos(ctx context.Context, u User, pocID string) ([]DemoEvent, error) {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, demoSelect+`
		 WHERE d.poc_id = $1 GROUP BY d.id
		 ORDER BY d.scheduled_for NULLS LAST, d.created_at`, pocID)
	if err != nil {
		return nil, fmt.Errorf("list demos: %w", err)
	}
	defer rows.Close()

	out := []DemoEvent{}
	for rows.Next() {
		d, err := scanDemo(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) GetDemo(ctx context.Context, u User, pocID, demoID string) (DemoEvent, error) {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return DemoEvent{}, err
	}
	d, err := scanDemo(s.db.QueryRowContext(ctx, demoSelect+
		` WHERE d.poc_id = $1 AND d.id = $2 GROUP BY d.id`, pocID, demoID))
	if err == sql.ErrNoRows {
		return DemoEvent{}, ErrNotFound
	}
	if err != nil {
		return DemoEvent{}, fmt.Errorf("get demo: %w", err)
	}
	return d, nil
}

// DemoInput carries writable fields; a nil pointer leaves the field alone.
type DemoInput struct {
	Title          *string
	ScheduledFor   *string // RFC3339, or "" to clear
	DurationMins   *int
	Status         *string
	Location       *string
	Notes          *string
	RequirementIDs *[]string
}

func (s *Store) CreateDemo(ctx context.Context, u User, pocID, title string) (DemoEvent, error) {
	if err := s.canWrite(ctx, u, pocID); err != nil {
		return DemoEvent{}, err
	}
	if strings.TrimSpace(title) == "" {
		return DemoEvent{}, fmt.Errorf("a demo needs a title")
	}
	var id string
	if err := s.db.QueryRowContext(ctx,
		`INSERT INTO demo_events (poc_id, title, created_by) VALUES ($1, $2, $3) RETURNING id`,
		pocID, strings.TrimSpace(title), u.ID).Scan(&id); err != nil {
		return DemoEvent{}, fmt.Errorf("create demo: %w", err)
	}
	return s.GetDemo(ctx, u, pocID, id)
}

// UpdateDemo applies the supplied fields. Moving a demo to "delivered" stamps
// demonstrated_on for every requirement it covers -- this is the point of tying
// demos to requirements at all. Requirements already carrying a date are left
// alone, so re-running a demo does not rewrite history.
func (s *Store) UpdateDemo(ctx context.Context, u User, pocID, demoID string, in DemoInput) (DemoEvent, error) {
	if err := s.canWrite(ctx, u, pocID); err != nil {
		return DemoEvent{}, err
	}

	set := []string{}
	args := []any{pocID, demoID}
	add := func(col string, val any) {
		args = append(args, val)
		set = append(set, fmt.Sprintf("%s = $%d", col, len(args)))
	}

	var delivering bool
	if in.Title != nil {
		if strings.TrimSpace(*in.Title) == "" {
			return DemoEvent{}, fmt.Errorf("a demo needs a title")
		}
		add("title", strings.TrimSpace(*in.Title))
	}
	if in.ScheduledFor != nil {
		if *in.ScheduledFor == "" {
			add("scheduled_for", nil)
		} else {
			t, err := time.Parse(time.RFC3339, *in.ScheduledFor)
			if err != nil {
				return DemoEvent{}, fmt.Errorf("scheduled_for must be an RFC3339 timestamp")
			}
			add("scheduled_for", t)
		}
	}
	if in.DurationMins != nil {
		add("duration_mins", *in.DurationMins)
	}
	if in.Status != nil {
		if !OneOf(*in.Status, ValidDemoStatus) {
			return DemoEvent{}, fmt.Errorf("status must be one of %s", strings.Join(ValidDemoStatus, ", "))
		}
		add("status", *in.Status)
		delivering = *in.Status == "delivered"
		if delivering {
			add("delivered_on", time.Now())
		}
	}
	if in.Location != nil {
		add("location", *in.Location)
	}
	if in.Notes != nil {
		add("notes", *in.Notes)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return DemoEvent{}, err
	}
	defer tx.Rollback()

	if len(set) > 0 {
		res, err := tx.ExecContext(ctx,
			`UPDATE demo_events SET `+strings.Join(set, ", ")+` WHERE poc_id = $1 AND id = $2`, args...)
		if err != nil {
			return DemoEvent{}, fmt.Errorf("update demo: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return DemoEvent{}, ErrNotFound
		}
	}

	if in.RequirementIDs != nil {
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM demo_event_requirements WHERE poc_id = $1 AND demo_event_id = $2`,
			pocID, demoID); err != nil {
			return DemoEvent{}, fmt.Errorf("clear demo requirements: %w", err)
		}
		for _, rid := range *in.RequirementIDs {
			if strings.TrimSpace(rid) == "" {
				continue
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO demo_event_requirements (poc_id, demo_event_id, requirement_id)
				 VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, pocID, demoID, rid); err != nil {
				return DemoEvent{}, fmt.Errorf("link requirement %s: %w", rid, err)
			}
		}
	}

	if delivering {
		// The demo happened, so the requirements it covered were demonstrated.
		// coalesce leaves an existing date untouched.
		if _, err := tx.ExecContext(ctx, `
			UPDATE requirements r
			   SET demonstrated_on = coalesce(r.demonstrated_on, current_date),
			       demonstrable    = CASE WHEN r.demonstrable = 'unknown' THEN 'yes' ELSE r.demonstrable END
			  FROM demo_event_requirements dr
			 WHERE dr.demo_event_id = $2 AND dr.poc_id = $1 AND r.id = dr.requirement_id`,
			pocID, demoID); err != nil {
			return DemoEvent{}, fmt.Errorf("stamp demonstrated requirements: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return DemoEvent{}, err
	}
	return s.GetDemo(ctx, u, pocID, demoID)
}

func (s *Store) DeleteDemo(ctx context.Context, u User, pocID, demoID string) error {
	return s.deleteScoped(ctx, u, pocID, "demo_events", demoID)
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
	if err := s.canWrite(ctx, u, pocID); err != nil {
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
	if err := s.canWrite(ctx, u, pocID); err != nil {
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

	demos, err := s.ListDemos(ctx, u, pocID)
	if err != nil {
		return WeeklySync{}, err
	}
	now := time.Now()
	weekAhead := now.AddDate(0, 0, 14)
	weekBehind := now.AddDate(0, 0, -14)
	w.Upcoming = []DemoEvent{}
	w.RecentlyDelivered = []DemoEvent{}
	for _, d := range demos {
		switch {
		case d.Status == "scheduled" && d.ScheduledFor.Valid &&
			d.ScheduledFor.Time.After(now) && d.ScheduledFor.Time.Before(weekAhead):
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
