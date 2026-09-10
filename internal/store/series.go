package store

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const seriesSelect = `
    SELECT s.id, s.poc_id, s.title, s.kind, s.internal_only, s.location, s.duration_mins,
           s.frequency, s.step, s.weekdays, s.starts_on, s.ends_on,
           to_char(s.time_of_day, 'HH24:MI'), s.timezone, s.created_at,
           (SELECT count(*) FROM meetings m WHERE m.series_id = s.id),
           (SELECT min(m.scheduled_for) FROM meetings m
             WHERE m.series_id = s.id AND m.status = 'scheduled' AND m.scheduled_for > now())
      FROM meeting_series s`

func scanSeries(sc interface{ Scan(...any) error }) (MeetingSeries, error) {
	var s MeetingSeries
	var days string
	err := sc.Scan(&s.ID, &s.POCID, &s.Title, &s.Kind, &s.InternalOnly, &s.Location,
		&s.DurationMins, &s.Frequency, &s.Step, &days, &s.StartsOn, &s.EndsOn,
		&s.TimeOfDay, &s.Timezone, &s.CreatedAt, &s.Occurrences, &s.NextAt)
	if err != nil {
		return MeetingSeries{}, err
	}
	s.Weekdays = parseWeekdays(days)
	return s, nil
}

func parseWeekdays(joined string) []int {
	var out []int
	for _, part := range strings.Split(joined, ",") {
		if d, err := strconv.Atoi(strings.TrimSpace(part)); err == nil {
			out = append(out, d)
		}
	}
	return out
}

// joinWeekdays normalises on the way in -- deduplicated and in week order --
// so two callers describing the same pattern store the same string.
func joinWeekdays(days []int) string {
	seen := map[int]bool{}
	parts := make([]string, 0, len(days))
	for d := 1; d <= 7; d++ {
		for _, want := range days {
			if want == d && !seen[d] {
				seen[d] = true
				parts = append(parts, strconv.Itoa(d))
			}
		}
	}
	return strings.Join(parts, ",")
}

// visibleSeries mirrors visibleMeetings: an internal-only series is Elastic's
// own record, and hiding the occurrences while showing the schedule they came
// from would leak the same fact by another door.
func visibleSeries(u User) string {
	if u.Role.IsElastic() {
		return ""
	}
	return " AND s.internal_only = false"
}

func (s *Store) ListMeetingSeries(ctx context.Context, u User, pocID string) ([]MeetingSeries, error) {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, seriesSelect+
		` WHERE s.poc_id = $1`+visibleSeries(u)+` ORDER BY s.starts_on, lower(s.title)`, pocID)
	if err != nil {
		return nil, fmt.Errorf("list meeting series: %w", err)
	}
	defer rows.Close()

	out := []MeetingSeries{}
	for rows.Next() {
		one, err := scanSeries(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, one)
	}
	return out, rows.Err()
}

func (s *Store) GetMeetingSeries(ctx context.Context, u User, pocID, seriesID string) (MeetingSeries, error) {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return MeetingSeries{}, err
	}
	one, err := scanSeries(s.db.QueryRowContext(ctx, seriesSelect+
		` WHERE s.poc_id = $1 AND s.id = $2`+visibleSeries(u), pocID, seriesID))
	if err == sql.ErrNoRows {
		return MeetingSeries{}, ErrNotFound
	}
	if err != nil {
		return MeetingSeries{}, fmt.Errorf("get meeting series: %w", err)
	}
	return one, nil
}

// CreateMeetingSeries writes the pattern and every meeting it implies in one
// transaction. Generating up front rather than on read means there is no
// background job to forget to run and no rows that appear later -- which is
// what requiring an end date buys.
func (s *Store) CreateMeetingSeries(ctx context.Context, u User, pocID string, in MeetingSeriesInput) (MeetingSeries, error) {
	if err := s.canEdit(ctx, u, pocID); err != nil {
		return MeetingSeries{}, err
	}
	rule, err := in.rule()
	if err != nil {
		return MeetingSeries{}, err
	}
	when, err := rule.Occurrences()
	if err != nil {
		return MeetingSeries{}, err
	}
	if strings.TrimSpace(in.Title) == "" {
		return MeetingSeries{}, fmt.Errorf("a series needs a title")
	}
	if !OneOf(in.Kind, ValidMeetingKind) {
		return MeetingSeries{}, fmt.Errorf("kind must be one of %s", strings.Join(ValidMeetingKind, ", "))
	}
	if in.DurationMins < 5 || in.DurationMins > 1440 {
		return MeetingSeries{}, fmt.Errorf("a meeting runs between 5 and 1440 minutes")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return MeetingSeries{}, err
	}
	defer tx.Rollback()

	var id string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO meeting_series
		    (poc_id, title, kind, internal_only, location, duration_mins,
		     frequency, step, weekdays, starts_on, ends_on, time_of_day, timezone, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		RETURNING id`,
		pocID, strings.TrimSpace(in.Title), in.Kind, in.InternalOnly,
		strings.TrimSpace(in.Location), in.DurationMins,
		rule.Frequency, rule.Step, joinWeekdays(rule.Weekdays),
		rule.StartsOn, rule.EndsOn, rule.TimeOfDay, rule.Timezone, u.ID,
	).Scan(&id); err != nil {
		return MeetingSeries{}, fmt.Errorf("create meeting series: %w", err)
	}

	if err := insertOccurrences(ctx, tx, pocID, id, in, when, u.ID); err != nil {
		return MeetingSeries{}, err
	}
	if err := tx.Commit(); err != nil {
		return MeetingSeries{}, err
	}
	return s.GetMeetingSeries(ctx, u, pocID, id)
}

// UpdateMeetingSeries changes the pattern and rebuilds the future from it.
// Occurrences that already happened are left exactly as they are: a session
// that was held, with its notes and its attendees, is a record, and moving the
// schedule cannot retroactively move a meeting that took place.
func (s *Store) UpdateMeetingSeries(ctx context.Context, u User, pocID, seriesID string, in MeetingSeriesInput) (MeetingSeries, error) {
	if err := s.canEdit(ctx, u, pocID); err != nil {
		return MeetingSeries{}, err
	}
	if _, err := s.GetMeetingSeries(ctx, u, pocID, seriesID); err != nil {
		return MeetingSeries{}, err
	}
	rule, err := in.rule()
	if err != nil {
		return MeetingSeries{}, err
	}
	when, err := rule.Occurrences()
	if err != nil {
		return MeetingSeries{}, err
	}
	if strings.TrimSpace(in.Title) == "" {
		return MeetingSeries{}, fmt.Errorf("a series needs a title")
	}
	if !OneOf(in.Kind, ValidMeetingKind) {
		return MeetingSeries{}, fmt.Errorf("kind must be one of %s", strings.Join(ValidMeetingKind, ", "))
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return MeetingSeries{}, err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
		UPDATE meeting_series
		   SET title = $3, kind = $4, internal_only = $5, location = $6, duration_mins = $7,
		       frequency = $8, step = $9, weekdays = $10,
		       starts_on = $11, ends_on = $12, time_of_day = $13, timezone = $14
		 WHERE poc_id = $1 AND id = $2`,
		pocID, seriesID, strings.TrimSpace(in.Title), in.Kind, in.InternalOnly,
		strings.TrimSpace(in.Location), in.DurationMins,
		rule.Frequency, rule.Step, joinWeekdays(rule.Weekdays),
		rule.StartsOn, rule.EndsOn, rule.TimeOfDay, rule.Timezone,
	); err != nil {
		return MeetingSeries{}, fmt.Errorf("update meeting series: %w", err)
	}

	kept, err := clearFutureOccurrences(ctx, tx, pocID, seriesID)
	if err != nil {
		return MeetingSeries{}, err
	}
	var future []time.Time
	for _, t := range when {
		if t.After(time.Now()) && !kept[t.Unix()] {
			future = append(future, t)
		}
	}
	if err := insertOccurrences(ctx, tx, pocID, seriesID, in, future, u.ID); err != nil {
		return MeetingSeries{}, err
	}
	if err := tx.Commit(); err != nil {
		return MeetingSeries{}, err
	}
	return s.GetMeetingSeries(ctx, u, pocID, seriesID)
}

// DeleteMeetingSeries cancels what has not happened and leaves what has. The
// sessions already held survive as ordinary meetings -- the foreign key is ON
// DELETE SET NULL for exactly this reason.
func (s *Store) DeleteMeetingSeries(ctx context.Context, u User, pocID, seriesID string) error {
	if err := s.canEdit(ctx, u, pocID); err != nil {
		return err
	}
	if _, err := s.GetMeetingSeries(ctx, u, pocID, seriesID); err != nil {
		return err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := clearFutureOccurrences(ctx, tx, pocID, seriesID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM meeting_series WHERE poc_id = $1 AND id = $2`, pocID, seriesID); err != nil {
		return fmt.Errorf("delete meeting series: %w", err)
	}
	return tx.Commit()
}

// clearFutureOccurrences removes the untouched future of a series and reports
// which future timestamps it deliberately kept. An occurrence that was
// cancelled, delivered, or annotated is somebody's decision, so regeneration
// must not quietly undo it.
func clearFutureOccurrences(ctx context.Context, tx *sql.Tx, pocID, seriesID string) (map[int64]bool, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT scheduled_for FROM meetings
		 WHERE poc_id = $1 AND series_id = $2 AND scheduled_for > now()
		   AND (status <> 'scheduled' OR notes <> ''
		        OR EXISTS (SELECT 1 FROM meeting_attendees a WHERE a.meeting_id = meetings.id)
		        OR EXISTS (SELECT 1 FROM meeting_requirements r WHERE r.meeting_id = meetings.id))`,
		pocID, seriesID)
	if err != nil {
		return nil, fmt.Errorf("find kept occurrences: %w", err)
	}
	defer rows.Close()

	kept := map[int64]bool{}
	for rows.Next() {
		var at sql.NullTime
		if err := rows.Scan(&at); err != nil {
			return nil, err
		}
		if at.Valid {
			kept[at.Time.Unix()] = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if _, err := tx.ExecContext(ctx, `
		DELETE FROM meetings
		 WHERE poc_id = $1 AND series_id = $2 AND scheduled_for > now()
		   AND status = 'scheduled' AND notes = ''
		   AND NOT EXISTS (SELECT 1 FROM meeting_attendees a WHERE a.meeting_id = meetings.id)
		   AND NOT EXISTS (SELECT 1 FROM meeting_requirements r WHERE r.meeting_id = meetings.id)`,
		pocID, seriesID); err != nil {
		return nil, fmt.Errorf("clear future occurrences: %w", err)
	}
	return kept, nil
}

func insertOccurrences(ctx context.Context, tx *sql.Tx, pocID, seriesID string,
	in MeetingSeriesInput, when []time.Time, actorID string) error {
	for _, at := range when {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO meetings
			    (poc_id, series_id, title, kind, internal_only, location,
			     scheduled_for, duration_mins, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			pocID, seriesID, strings.TrimSpace(in.Title), in.Kind, in.InternalOnly,
			strings.TrimSpace(in.Location), at, in.DurationMins, actorID); err != nil {
			return fmt.Errorf("create occurrence for %s: %w", at.Format(time.RFC3339), err)
		}
	}
	return nil
}

func (in MeetingSeriesInput) rule() (Recurrence, error) {
	starts, err := time.Parse("2006-01-02", in.StartsOn)
	if err != nil {
		return Recurrence{}, fmt.Errorf("starts_on must be a date, YYYY-MM-DD")
	}
	ends, err := time.Parse("2006-01-02", in.EndsOn)
	if err != nil {
		return Recurrence{}, fmt.Errorf("ends_on must be a date, YYYY-MM-DD")
	}
	step := in.Step
	if step == 0 {
		step = 1
	}
	zone := in.Timezone
	if zone == "" {
		zone = "UTC"
	}
	return Recurrence{
		Frequency: in.Frequency, Step: step, Weekdays: in.Weekdays,
		StartsOn: starts, EndsOn: ends,
		TimeOfDay: in.TimeOfDay, Timezone: zone,
	}, nil
}
