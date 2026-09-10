package store_test

import (
	"strings"
	"testing"

	"github.com/bandarr-io/poc-toolset/internal/store"
)

// The load-bearing rule of the meetings generalisation: only a demo
// demonstrates anything. Attending a discovery call is not a demonstration,
// and collapsing the two is the exact conflation this app exists to prevent.
func TestOnlyDemosStampDemonstrated(t *testing.T) {
	s, ctx, _, op, _, poc := setupPOC(t)
	sec, _ := s.CreateSection(ctx, op, poc.ID, store.Section{Name: "Search"})
	req, _ := s.CreateRequirement(ctx, op, poc.ID, sec.ID, "Fast search")

	for _, kind := range []string{"discovery", "workshop", "checkpoint", "qbr"} {
		t.Run(kind+" stamps nothing", func(t *testing.T) {
			m, err := s.CreateMeeting(ctx, op, poc.ID, "Session about search", kind)
			if err != nil {
				t.Fatal(err)
			}
			ids := []string{req.ID}
			if _, err := s.UpdateMeeting(ctx, op, poc.ID, m.ID, store.MeetingInput{
				RequirementIDs: &ids,
			}); err != nil {
				t.Fatal(err)
			}
			if _, err := s.UpdateMeeting(ctx, op, poc.ID, m.ID, store.MeetingInput{
				Status: str("delivered"),
			}); err != nil {
				t.Fatal(err)
			}
			got, _ := s.GetRequirement(ctx, op, poc.ID, req.ID)
			if got.DemonstratedOn.Valid {
				t.Fatalf("a %s meeting stamped demonstrated_on", kind)
			}
			if got.Demonstrable != "unknown" {
				t.Fatalf("a %s meeting moved demonstrable to %q", kind, got.Demonstrable)
			}
		})
	}
}

func TestMeetingRejectsUnknownKind(t *testing.T) {
	s, ctx, _, op, _, poc := setupPOC(t)
	if _, err := s.CreateMeeting(ctx, op, poc.ID, "Mystery", "seance"); err == nil {
		t.Fatal("an unknown meeting kind was accepted")
	}
}

func TestMeetingNotesAreSanitized(t *testing.T) {
	s, ctx, _, op, _, poc := setupPOC(t)
	meeting, err := s.CreateMeeting(ctx, op, poc.ID, "Rich notes", "demo")
	if err != nil {
		t.Fatal(err)
	}
	notes := `<p>Customer saw <strong>four alerts</strong>.</p><script>alert("x")</script>`
	updated, err := s.UpdateMeeting(ctx, op, poc.ID, meeting.ID, store.MeetingInput{Notes: &notes})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(updated.Notes, "<script") ||
		!strings.Contains(updated.Notes, "<strong>four alerts</strong>") {
		t.Fatalf("meeting notes were not sanitized correctly: %q", updated.Notes)
	}
}

// Internal preparation is Elastic's own record. A customer must not see it,
// enforced in the store rather than by whichever screen happens to ask.
func TestInternalMeetingsAreStaffOnly(t *testing.T) {
	s, ctx, _, op, cust, poc := setupPOC(t)
	prep, err := s.CreateMeeting(ctx, op, poc.ID, "Internal dry run", "workshop")
	if err != nil {
		t.Fatal(err)
	}
	yes := true
	if _, err := s.UpdateMeeting(ctx, op, poc.ID, prep.ID, store.MeetingInput{
		InternalOnly: &yes,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateMeeting(ctx, op, poc.ID, "Joint checkpoint", "checkpoint"); err != nil {
		t.Fatal(err)
	}

	staffSaw, err := s.ListMeetings(ctx, op, poc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(staffSaw) != 2 {
		t.Fatalf("staff should see both meetings, got %d", len(staffSaw))
	}

	customerSaw, err := s.ListMeetings(ctx, cust, poc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(customerSaw) != 1 || customerSaw[0].Title != "Joint checkpoint" {
		t.Fatalf("customer saw the internal session: %+v", customerSaw)
	}
	// Reading it directly must not leak it either.
	if _, err := s.GetMeeting(ctx, cust, poc.ID, prep.ID); err == nil {
		t.Fatal("a customer fetched an internal-only meeting by id")
	}
}

func TestAttendeesTravelWithTheMeeting(t *testing.T) {
	s, ctx, _, op, _, poc := setupPOC(t)
	m, _ := s.CreateMeeting(ctx, op, poc.ID, "Discovery call", "discovery")

	got, err := s.SetAttendees(ctx, op, poc.ID, m.ID, []store.Attendee{
		{Name: "Priya", OrgSide: "customer"},
		{Name: "Dan", Email: "dan@elastic.co", OrgSide: "elastic"},
		{Name: "   ", OrgSide: "elastic"}, // blank rows are dropped, not stored
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Attendees) != 2 {
		t.Fatalf("want 2 attendees, got %d: %+v", len(got.Attendees), got.Attendees)
	}

	// Replacing the roster is wholesale, matching how requirement links work.
	got, err = s.SetAttendees(ctx, op, poc.ID, m.ID, []store.Attendee{{Name: "Priya", OrgSide: "customer"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Attendees) != 1 {
		t.Fatalf("roster should have been replaced, got %+v", got.Attendees)
	}
}
