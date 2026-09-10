package store_test

import (
	"database/sql"
	"errors"
	"testing"

	"github.com/bandarr-io/poc-toolset/internal/store"
)

// Ticking somebody off the roster is the only thing that sets this, so the
// tests say it the way the caller does.
func onRoster(id string) sql.NullString {
	return sql.NullString{String: id, Valid: true}
}

// The roster exists so attendance is a tick rather than five names retyped.
// Ticking somebody off it must produce a real attendance row that knows their
// name, role, and side without the caller supplying any of them.
func TestAttendanceFromTheRoster(t *testing.T) {
	s, ctx, _, op, _, poc := setupPOC(t)

	priya, err := s.CreateStakeholder(ctx, op, poc.ID, store.StakeholderInput{
		Name: str("Priya Raman"), Role: str("SOC Manager"), OrgSide: str("customer"),
	})
	if err != nil {
		t.Fatal(err)
	}
	m, err := s.CreateMeeting(ctx, op, poc.ID, "Office hours", "office_hours")
	if err != nil {
		t.Fatal(err)
	}

	got, err := s.SetAttendees(ctx, op, poc.ID, m.ID, []store.Attendee{
		{StakeholderID: onRoster(priya.ID)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Attendees) != 1 {
		t.Fatalf("want one attendee, got %d", len(got.Attendees))
	}
	a := got.Attendees[0]
	if a.Name != "Priya Raman" || a.Role != "SOC Manager" || a.OrgSide != "customer" {
		t.Fatalf("the roster did not supply the details: %+v", a)
	}
	if !a.StakeholderID.Valid || a.StakeholderID.String != priya.ID {
		t.Fatalf("attendance is not linked to the roster: %+v", a)
	}

	t.Run("correcting the roster corrects every session attended", func(t *testing.T) {
		if _, err := s.UpdateStakeholder(ctx, op, poc.ID, priya.ID, store.StakeholderInput{
			Role: str("Head of Detection"),
		}); err != nil {
			t.Fatal(err)
		}
		again, err := s.GetMeeting(ctx, op, poc.ID, m.ID)
		if err != nil {
			t.Fatal(err)
		}
		if again.Attendees[0].Role != "Head of Detection" {
			t.Errorf("the meeting kept a stale role: %q", again.Attendees[0].Role)
		}
		if again.Attendees[0].Name != "Priya Raman" {
			t.Errorf("a role change disturbed the name: %q", again.Attendees[0].Name)
		}
	})

	t.Run("attendance survives removal from the roster", func(t *testing.T) {
		if err := s.DeleteStakeholder(ctx, op, poc.ID, priya.ID); err != nil {
			t.Fatal(err)
		}
		after, err := s.GetMeeting(ctx, op, poc.ID, m.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(after.Attendees) != 1 {
			t.Fatalf("tidying the roster erased who was in the room: %+v", after.Attendees)
		}
		// The snapshot, not the live roster -- the whole reason the columns stay.
		if after.Attendees[0].Name != "Priya Raman" {
			t.Errorf("the attendance record went anonymous: %+v", after.Attendees[0])
		}
		if after.Attendees[0].StakeholderID.Valid {
			t.Errorf("the link should be cleared, not dangling: %+v", after.Attendees[0])
		}
	})
}

// Someone walks in who was never on the list. That has to keep working, and it
// is also the shape every row written before stakeholders existed has.
func TestAdHocAttendeeNeedsNoRoster(t *testing.T) {
	s, ctx, _, op, _, poc := setupPOC(t)
	m, err := s.CreateMeeting(ctx, op, poc.ID, "Workshop", "workshop")
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.SetAttendees(ctx, op, poc.ID, m.ID, []store.Attendee{
		{Name: "Unexpected Guest", Role: "VP Engineering", OrgSide: "customer"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Attendees) != 1 {
		t.Fatalf("want one attendee, got %d", len(got.Attendees))
	}
	if got.Attendees[0].Name != "Unexpected Guest" || got.Attendees[0].Role != "VP Engineering" {
		t.Fatalf("the ad-hoc details did not stick: %+v", got.Attendees[0])
	}
	if got.Attendees[0].StakeholderID.Valid {
		t.Errorf("an ad-hoc attendee must not be linked to anybody: %+v", got.Attendees[0])
	}
}

// The roster is POC-scoped, and the composite foreign key is what enforces it.
// Another engagement's person must not be recordable as present here.
func TestAttendanceCannotBorrowAnotherEngagementsPerson(t *testing.T) {
	s, ctx, adm, op, _, poc := setupPOC(t)

	other, err := s.CreatePOC(ctx, adm, "Other Customer", "other-cust")
	if err != nil {
		t.Fatal(err)
	}
	outsider, err := s.CreateStakeholder(ctx, adm, other.ID, store.StakeholderInput{
		Name: str("Someone Else"),
	})
	if err != nil {
		t.Fatal(err)
	}
	m, err := s.CreateMeeting(ctx, op, poc.ID, "Checkpoint", "checkpoint")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetAttendees(ctx, op, poc.ID, m.ID, []store.Attendee{
		{StakeholderID: onRoster(outsider.ID)},
	}); err == nil {
		t.Fatal("a stakeholder from another engagement was accepted as an attendee")
	}
}

// A customer may read the cast list -- their own people are on it -- but only
// staff may write it.
func TestRosterIsReadableByTheCustomerAndWritableByStaff(t *testing.T) {
	s, ctx, _, op, cust, poc := setupPOC(t)

	if _, err := s.CreateStakeholder(ctx, op, poc.ID, store.StakeholderInput{
		Name: str("Dan Barr"), Role: str("Solutions Architect"), OrgSide: str("elastic"),
	}); err != nil {
		t.Fatal(err)
	}
	list, err := s.ListStakeholders(ctx, cust, poc.ID)
	if err != nil {
		t.Fatalf("a customer on the engagement cannot see the roster: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("want one stakeholder, got %d", len(list))
	}
	if _, err := s.CreateStakeholder(ctx, cust, poc.ID, store.StakeholderInput{
		Name: str("Sneaky Addition"),
	}); !errors.Is(err, store.ErrNotAllowed) {
		t.Fatalf("a customer wrote to the roster: %v", err)
	}
}

// Out-of-scope reads are ErrNotFound, never ErrNotAllowed: a caller must not be
// able to confirm a record they cannot see exists.
func TestStakeholderScoping(t *testing.T) {
	s, ctx, adm, op, _, poc := setupPOC(t)

	if _, err := s.CreateStakeholder(ctx, op, poc.ID, store.StakeholderInput{
		Name: str("Priya Raman"),
	}); err != nil {
		t.Fatal(err)
	}
	other, err := s.CreatePOC(ctx, adm, "Elsewhere", "elsewhere-sh")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ListStakeholders(ctx, op, other.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("want ErrNotFound reading another engagement's roster, got %v", err)
	}
}

func TestStakeholderHasOneOptionalTeam(t *testing.T) {
	s, ctx, admin, op, _, poc := setupPOC(t)
	team, err := s.CreateTeam(ctx, op, poc.ID, store.Team{Code: "SOC", Name: "Security Operations"})
	if err != nil {
		t.Fatal(err)
	}
	person, err := s.CreateStakeholder(ctx, op, poc.ID, store.StakeholderInput{
		Name: str("Priya Raman"), TeamID: str(team.ID),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !person.TeamID.Valid || person.TeamID.String != team.ID {
		t.Fatalf("stakeholder team was not saved: %+v", person.TeamID)
	}

	t.Run("another engagement's team is rejected", func(t *testing.T) {
		other, err := s.CreatePOC(ctx, admin, "Other Customer", "other-team-map")
		if err != nil {
			t.Fatal(err)
		}
		foreign, err := s.CreateTeam(ctx, admin, other.ID, store.Team{Code: "ENG", Name: "Engineering"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.UpdateStakeholder(ctx, op, poc.ID, person.ID,
			store.StakeholderInput{TeamID: str(foreign.ID)}); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("cross-engagement team assignment: want ErrNotFound, got %v", err)
		}
	})

	t.Run("deleting the team leaves the stakeholder unassigned", func(t *testing.T) {
		if err := s.DeleteTeam(ctx, op, poc.ID, team.ID); err != nil {
			t.Fatal(err)
		}
		got, err := s.GetStakeholder(ctx, op, poc.ID, person.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.TeamID.Valid {
			t.Fatalf("deleted team stayed assigned: %+v", got.TeamID)
		}
	})
}

// The attended count is a rollup, so it is computed, and it counts sessions
// that actually happened rather than ones merely scheduled.
func TestAttendedCountsHeldSessionsOnly(t *testing.T) {
	s, ctx, _, op, _, poc := setupPOC(t)

	who, err := s.CreateStakeholder(ctx, op, poc.ID, store.StakeholderInput{
		Name: str("Priya Raman"), OrgSide: str("customer"),
	})
	if err != nil {
		t.Fatal(err)
	}

	held, err := s.CreateMeeting(ctx, op, poc.ID, "Session one", "office_hours")
	if err != nil {
		t.Fatal(err)
	}
	soon, err := s.CreateMeeting(ctx, op, poc.ID, "Session two", "office_hours")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []string{held.ID, soon.ID} {
		if _, err := s.SetAttendees(ctx, op, poc.ID, m, []store.Attendee{
			{StakeholderID: onRoster(who.ID)},
		}); err != nil {
			t.Fatal(err)
		}
	}
	delivered := "delivered"
	if _, err := s.UpdateMeeting(ctx, op, poc.ID, held.ID, store.MeetingInput{
		Status: &delivered,
	}); err != nil {
		t.Fatal(err)
	}

	list, err := s.ListStakeholders(ctx, op, poc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("want one stakeholder, got %d", len(list))
	}
	if list[0].Attended != 1 {
		t.Errorf("want 1 session attended (one held, one still scheduled), got %d", list[0].Attended)
	}
}

// A clone is a fresh engagement. Carrying one customer's named people into it
// -- or into every engagement made from a template -- would be worse than
// useless.
func TestCloneLeavesTheRosterBehind(t *testing.T) {
	s, ctx, _, op, _, poc := setupPOC(t)

	if _, err := s.CreateStakeholder(ctx, op, poc.ID, store.StakeholderInput{
		Name: str("Priya Raman"), Role: str("SOC Manager"), OrgSide: str("customer"),
	}); err != nil {
		t.Fatal(err)
	}
	clone, err := s.ClonePOC(ctx, op, poc.ID, "Fresh Customer", "fresh-cust")
	if err != nil {
		t.Fatal(err)
	}
	list, err := s.ListStakeholders(ctx, op, clone.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Errorf("the clone carried named people across: %+v", list)
	}
}
