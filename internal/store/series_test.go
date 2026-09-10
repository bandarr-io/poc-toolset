package store_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bandarr-io/poc-toolset/internal/store"
)

func officeHours(mut func(*store.MeetingSeriesInput)) store.MeetingSeriesInput {
	in := store.MeetingSeriesInput{
		Title: "Daily office hours", Kind: "office_hours",
		DurationMins: 30, Frequency: "daily", Step: 1,
		StartsOn:  time.Now().AddDate(0, 0, 1).Format("2006-01-02"),
		EndsOn:    time.Now().AddDate(0, 0, 10).Format("2006-01-02"),
		TimeOfDay: "09:00", Timezone: "UTC",
	}
	if mut != nil {
		mut(&in)
	}
	return in
}

// Creating a series writes every meeting it implies, up front and in full.
// The occurrences are ordinary meetings -- that is the whole design.
func TestSeriesGeneratesRealMeetings(t *testing.T) {
	s, ctx, _, op, _, poc := setupPOC(t)

	series, err := s.CreateMeetingSeries(ctx, op, poc.ID, officeHours(nil))
	if err != nil {
		t.Fatal(err)
	}
	if series.Occurrences != 10 {
		t.Fatalf("want 10 occurrences, got %d", series.Occurrences)
	}

	meetings, err := s.ListMeetings(ctx, op, poc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(meetings) != 10 {
		t.Fatalf("want 10 meetings, got %d", len(meetings))
	}
	for _, m := range meetings {
		if !m.SeriesID.Valid || m.SeriesID.String != series.ID {
			t.Fatalf("occurrence is not linked to its series: %+v", m)
		}
		if m.Kind != "office_hours" || m.DurationMins != 30 || m.Status != "scheduled" {
			t.Fatalf("occurrence did not inherit the series shape: %+v", m)
		}
	}

	t.Run("an occurrence carries its own attendees and notes", func(t *testing.T) {
		one := meetings[0]
		if _, err := s.SetAttendees(ctx, op, poc.ID, one.ID, []store.Attendee{
			{Name: "Priya Raman", OrgSide: "customer"},
		}); err != nil {
			t.Fatal(err)
		}
		got, err := s.GetMeeting(ctx, op, poc.ID, one.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Attendees) != 1 {
			t.Fatalf("attendees did not attach to the occurrence: %+v", got)
		}
	})
}

// Only a demo demonstrates anything, and a recurring series does not change
// that. An occurrence of a demo series stamps; an occurrence of office hours
// never does, however many times it is held.
func TestOnlyDemoSeriesOccurrencesStamp(t *testing.T) {
	s, ctx, _, op, _, poc := setupPOC(t)
	sec, _ := s.CreateSection(ctx, op, poc.ID, store.Section{Name: "Search"})

	for _, tc := range []struct {
		kind      string
		wantStamp bool
	}{
		{"demo", true},
		{"office_hours", false},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			// A requirement per case: one shared row would carry the first
			// case's stamp into the second and pass for the wrong reason.
			req, err := s.CreateRequirement(ctx, op, poc.ID, sec.ID, "Fast search via "+tc.kind)
			if err != nil {
				t.Fatal(err)
			}
			series, err := s.CreateMeetingSeries(ctx, op, poc.ID, officeHours(func(in *store.MeetingSeriesInput) {
				in.Kind = tc.kind
				in.Title = tc.kind + " series"
			}))
			if err != nil {
				t.Fatal(err)
			}
			meetings, _ := s.ListMeetings(ctx, op, poc.ID)
			var occurrence store.Meeting
			for _, m := range meetings {
				if m.SeriesID.Valid && m.SeriesID.String == series.ID {
					occurrence = m
					break
				}
			}

			delivered := "delivered"
			covers := []string{req.ID}
			if _, err := s.UpdateMeeting(ctx, op, poc.ID, occurrence.ID, store.MeetingInput{
				Status: &delivered, RequirementIDs: &covers,
			}); err != nil {
				t.Fatal(err)
			}

			got, err := s.GetRequirement(ctx, op, poc.ID, req.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.DemonstratedOn.Valid != tc.wantStamp {
				t.Fatalf("%s series: demonstrated_on valid = %v, want %v",
					tc.kind, got.DemonstratedOn.Valid, tc.wantStamp)
			}
			// Showing something is never agreement, series or not.
			if got.CustomerConfirmation == "confirmed" {
				t.Fatal("delivering a meeting confirmed a requirement")
			}
		})
	}
}

// Editing the pattern rebuilds the future and leaves the past alone. A session
// that was held is a record; moving the schedule cannot move it.
func TestEditingASeriesLeavesHeldSessionsAlone(t *testing.T) {
	s, ctx, _, op, _, poc := setupPOC(t)
	in := officeHours(func(in *store.MeetingSeriesInput) {
		in.StartsOn = time.Now().AddDate(0, 0, -5).Format("2006-01-02")
		in.EndsOn = time.Now().AddDate(0, 0, 5).Format("2006-01-02")
	})
	series, err := s.CreateMeetingSeries(ctx, op, poc.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := s.ListMeetings(ctx, op, poc.ID)

	var past []string
	for _, m := range before {
		if m.ScheduledFor.Valid && m.ScheduledFor.Time.Before(time.Now()) {
			past = append(past, m.ID)
		}
	}
	if len(past) == 0 {
		t.Fatal("test setup produced no past occurrences")
	}
	// Record one of them as actually held.
	delivered := "delivered"
	notes := "Walked through the ingest pipeline."
	if _, err := s.UpdateMeeting(ctx, op, poc.ID, past[0], store.MeetingInput{
		Status: &delivered, Notes: &notes,
	}); err != nil {
		t.Fatal(err)
	}

	// Move the series to weekly Tuesdays.
	if _, err := s.UpdateMeetingSeries(ctx, op, poc.ID, series.ID,
		officeHours(func(x *store.MeetingSeriesInput) {
			x.StartsOn = in.StartsOn
			x.EndsOn = time.Now().AddDate(0, 0, 30).Format("2006-01-02")
			x.Frequency = "weekly"
			x.Weekdays = []int{2}
		})); err != nil {
		t.Fatal(err)
	}

	after, _ := s.ListMeetings(ctx, op, poc.ID)
	survived := map[string]store.Meeting{}
	for _, m := range after {
		survived[m.ID] = m
	}
	for _, id := range past {
		if _, ok := survived[id]; !ok {
			t.Fatalf("a past occurrence was deleted by a schedule change: %s", id)
		}
	}
	held := survived[past[0]]
	if held.Status != "delivered" || held.Notes != notes {
		t.Fatalf("the held session lost its record: %+v", held)
	}
}

// Deleting a series cancels what has not happened and keeps what has.
func TestDeletingASeriesKeepsWhatWasHeld(t *testing.T) {
	s, ctx, _, op, _, poc := setupPOC(t)
	series, err := s.CreateMeetingSeries(ctx, op, poc.ID, officeHours(func(in *store.MeetingSeriesInput) {
		in.StartsOn = time.Now().AddDate(0, 0, -3).Format("2006-01-02")
		in.EndsOn = time.Now().AddDate(0, 0, 7).Format("2006-01-02")
	}))
	if err != nil {
		t.Fatal(err)
	}
	before, _ := s.ListMeetings(ctx, op, poc.ID)
	pastCount := 0
	for _, m := range before {
		if m.ScheduledFor.Valid && m.ScheduledFor.Time.Before(time.Now()) {
			pastCount++
		}
	}

	if err := s.DeleteMeetingSeries(ctx, op, poc.ID, series.ID); err != nil {
		t.Fatal(err)
	}
	after, _ := s.ListMeetings(ctx, op, poc.ID)
	if len(after) != pastCount {
		t.Fatalf("want the %d past occurrences kept, got %d meetings", pastCount, len(after))
	}
	for _, m := range after {
		if m.SeriesID.Valid {
			t.Fatalf("a surviving occurrence still points at a deleted series: %+v", m)
		}
	}
	if _, err := s.GetMeetingSeries(ctx, op, poc.ID, series.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("want ErrNotFound for the deleted series, got %v", err)
	}
}

// An internal-only series is Elastic's own record. Hiding the occurrences but
// showing the schedule would leak the same fact by another door.
func TestInternalSeriesIsStaffOnly(t *testing.T) {
	s, ctx, _, op, cust, poc := setupPOC(t)
	if _, err := s.CreateMeetingSeries(ctx, op, poc.ID, officeHours(func(in *store.MeetingSeriesInput) {
		in.Title = "Internal prep"
		in.InternalOnly = true
	})); err != nil {
		t.Fatal(err)
	}

	staffSaw, err := s.ListMeetingSeries(ctx, op, poc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(staffSaw) != 1 {
		t.Fatalf("staff should see the series, got %d", len(staffSaw))
	}
	custSaw, err := s.ListMeetingSeries(ctx, cust, poc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(custSaw) != 0 {
		t.Fatalf("the customer saw an internal series: %+v", custSaw)
	}
	custMeetings, _ := s.ListMeetings(ctx, cust, poc.ID)
	if len(custMeetings) != 0 {
		t.Fatalf("the customer saw internal occurrences: %+v", custMeetings)
	}
}

// The closeout report records the arrangement, not every instance of it. Ten
// weeks of daily office hours would otherwise bury every event that mattered.
func TestReportCollapsesASeriesToOneLine(t *testing.T) {
	s, ctx, _, op, _, poc := setupPOC(t)
	if _, err := s.CreateMeetingSeries(ctx, op, poc.ID, officeHours(func(in *store.MeetingSeriesInput) {
		in.StartsOn = time.Now().AddDate(0, 0, -6).Format("2006-01-02")
		in.EndsOn = time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	})); err != nil {
		t.Fatal(err)
	}
	// A one-off alongside it, to prove only the series is collapsed.
	oneOff, err := s.CreateMeeting(ctx, op, poc.ID, "Kickoff workshop", "workshop")
	if err != nil {
		t.Fatal(err)
	}
	when := time.Now().AddDate(0, 0, -3).Format(time.RFC3339)
	delivered := "delivered"
	if _, err := s.UpdateMeeting(ctx, op, poc.ID, oneOff.ID, store.MeetingInput{
		ScheduledFor: &when, Status: &delivered,
	}); err != nil {
		t.Fatal(err)
	}

	held := 0
	meetings, _ := s.ListMeetings(ctx, op, poc.ID)
	for _, m := range meetings {
		if !m.SeriesID.Valid {
			continue
		}
		if _, err := s.UpdateMeeting(ctx, op, poc.ID, m.ID, store.MeetingInput{
			Status: &delivered,
		}); err != nil {
			t.Fatal(err)
		}
		held++
	}
	if held < 2 {
		t.Fatalf("test setup produced only %d sessions", held)
	}

	data, err := s.ReportDataFor(ctx, op, poc.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Series) != 1 || data.Series[0].Sessions != held {
		t.Fatalf("want one series of %d sessions, got %+v", held, data.Series)
	}
	// The occurrences must not also arrive as individual meetings.
	for _, m := range data.Meetings {
		if m.Title == "Daily office hours" {
			t.Fatal("a series occurrence was listed individually as well as collapsed")
		}
	}

	lines := 0
	for _, e := range data.Timeline {
		if strings.Contains(e.What, "Daily office hours") {
			lines++
			if !strings.Contains(e.What, fmt.Sprintf("%d sessions held", held)) {
				t.Errorf("the series line does not say how many sessions: %q", e.What)
			}
		}
	}
	if lines != 1 {
		t.Fatalf("want exactly one chronology line for the series, got %d", lines)
	}
	if !slices.ContainsFunc(data.Timeline, func(e store.ReportEvent) bool {
		return strings.Contains(e.What, "Kickoff workshop")
	}) {
		t.Fatal("the one-off meeting fell out of the chronology")
	}
}

func TestSeriesRefusesBadPatterns(t *testing.T) {
	s, ctx, _, op, cust, poc := setupPOC(t)

	if _, err := s.CreateMeetingSeries(ctx, cust, poc.ID, officeHours(nil)); !errors.Is(err, store.ErrNotAllowed) {
		t.Fatalf("a customer created a series: %v", err)
	}
	if _, err := s.CreateMeetingSeries(ctx, op, poc.ID, officeHours(func(in *store.MeetingSeriesInput) {
		in.Kind = "standup"
	})); err == nil {
		t.Fatal("an unknown kind was accepted")
	}
	if _, err := s.CreateMeetingSeries(ctx, op, poc.ID, officeHours(func(in *store.MeetingSeriesInput) {
		in.EndsOn = time.Now().AddDate(5, 0, 0).Format("2006-01-02")
	})); err == nil {
		t.Fatal("a five-year daily series was accepted")
	}
	if _, err := s.CreateMeetingSeries(ctx, op, poc.ID, officeHours(func(in *store.MeetingSeriesInput) {
		in.Title = "   "
	})); err == nil {
		t.Fatal("a series with no title was accepted")
	}
}
