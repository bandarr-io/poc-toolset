package store_test

import (
	"errors"
	"testing"
	"time"

	"github.com/bandarr-io/poc-toolset/internal/store"
)

func str(v string) *string { return &v }

// Delivering a demo is what moves the scorecard. If this breaks, "Demonstrated"
// silently stops tracking reality.
func TestDeliveringADemoStampsItsRequirements(t *testing.T) {
	s, ctx, _, op, _, poc := setupPOC(t)
	sec, _ := s.CreateSection(ctx, op, poc.ID, store.Section{Name: "Search"})
	a, _ := s.CreateRequirement(ctx, op, poc.ID, sec.ID, "Fast search")
	b, _ := s.CreateRequirement(ctx, op, poc.ID, sec.ID, "Correlation")
	c, _ := s.CreateRequirement(ctx, op, poc.ID, sec.ID, "Not in this demo")

	d, err := s.CreateMeeting(ctx, op, poc.ID, "Search walkthrough for CSIRT", "demo")
	if err != nil {
		t.Fatal(err)
	}

	ids := []string{a.ID, b.ID}
	if _, err := s.UpdateMeeting(ctx, op, poc.ID, d.ID, store.MeetingInput{RequirementIDs: &ids}); err != nil {
		t.Fatal(err)
	}

	t.Run("scheduling alone demonstrates nothing", func(t *testing.T) {
		got, _ := s.GetRequirement(ctx, op, poc.ID, a.ID)
		if got.DemonstratedOn.Valid {
			t.Fatal("a merely scheduled demo stamped a demonstration date")
		}
	})

	if _, err := s.UpdateMeeting(ctx, op, poc.ID, d.ID, store.MeetingInput{Status: str("delivered")}); err != nil {
		t.Fatal(err)
	}

	t.Run("delivering stamps the covered requirements", func(t *testing.T) {
		for _, id := range ids {
			got, _ := s.GetRequirement(ctx, op, poc.ID, id)
			if !got.DemonstratedOn.Valid {
				t.Fatalf("requirement %s was not stamped", got.Capability)
			}
			if got.Demonstrable != "yes" {
				t.Fatalf("demonstrable should have moved off unknown, got %q", got.Demonstrable)
			}
		}
	})

	t.Run("requirements outside the demo are untouched", func(t *testing.T) {
		got, _ := s.GetRequirement(ctx, op, poc.ID, c.ID)
		if got.DemonstratedOn.Valid {
			t.Fatal("a requirement not covered by the demo was stamped")
		}
	})

	t.Run("delivering does not confirm anything", func(t *testing.T) {
		// Showing it is not the customer agreeing to it.
		got, _ := s.GetRequirement(ctx, op, poc.ID, a.ID)
		if got.CustomerConfirmation != "pending" {
			t.Fatalf("delivery changed confirmation to %q", got.CustomerConfirmation)
		}
	})

	t.Run("an existing date is not overwritten", func(t *testing.T) {
		first, _ := s.GetRequirement(ctx, op, poc.ID, a.ID)
		if _, err := s.UpdateMeeting(ctx, op, poc.ID, d.ID, store.MeetingInput{Status: str("delivered")}); err != nil {
			t.Fatal(err)
		}
		again, _ := s.GetRequirement(ctx, op, poc.ID, a.ID)
		if !again.DemonstratedOn.Time.Equal(first.DemonstratedOn.Time) {
			t.Fatal("re-delivering rewrote the original demonstration date")
		}
	})
}

func TestDemoScopingAndPermissions(t *testing.T) {
	s, ctx, admin, op, cust, poc := setupPOC(t)

	t.Run("customers cannot create demos", func(t *testing.T) {
		if _, err := s.CreateMeeting(ctx, cust, poc.ID, "Sneaky", "demo"); !errors.Is(err, store.ErrNotAllowed) {
			t.Fatalf("want ErrNotAllowed, got %v", err)
		}
	})

	t.Run("customers can read the schedule", func(t *testing.T) {
		if _, err := s.CreateMeeting(ctx, op, poc.ID, "Kickoff", "demo"); err != nil {
			t.Fatal(err)
		}
		ds, err := s.ListMeetings(ctx, cust, poc.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(ds) != 1 {
			t.Fatalf("customer saw %d demos, want 1", len(ds))
		}
	})

	t.Run("another engagement cannot see them", func(t *testing.T) {
		invite(t, s, ctx, admin, "outsider@elastic.co", store.RoleOperator, "")
		outsider := register(t, s, ctx, "outsider@elastic.co")
		if _, err := s.ListMeetings(ctx, outsider, poc.ID); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("want ErrNotFound, got %v", err)
		}
	})

	t.Run("a demo cannot cover another engagement's requirement", func(t *testing.T) {
		invite(t, s, ctx, admin, "other@elastic.co", store.RoleOperator, "")
		other := register(t, s, ctx, "other@elastic.co")
		otherPOC, _ := s.CreatePOC(ctx, other, "Other Corp", "other-corp-demo")
		otherSec, _ := s.CreateSection(ctx, other, otherPOC.ID, store.Section{Name: "Theirs"})
		foreign, _ := s.CreateRequirement(ctx, other, otherPOC.ID, otherSec.ID, "Their requirement")

		d, _ := s.CreateMeeting(ctx, op, poc.ID, "Cross-tenant attempt", "demo")
		ids := []string{foreign.ID}
		if _, err := s.UpdateMeeting(ctx, op, poc.ID, d.ID, store.MeetingInput{RequirementIDs: &ids}); err == nil {
			t.Fatal("a demo linked a requirement from another engagement")
		}
	})
}

func TestActionItems(t *testing.T) {
	s, ctx, _, op, cust, poc := setupPOC(t)

	it, err := s.CreateActionItem(ctx, op, poc.ID, "Open firewall for the agent")
	if err != nil {
		t.Fatal(err)
	}

	t.Run("defaults to Elastic owning it and open", func(t *testing.T) {
		if it.OwnerSide != "elastic" || it.Status != "open" {
			t.Fatalf("unexpected defaults: %+v", it)
		}
	})

	t.Run("ownership can move to the customer", func(t *testing.T) {
		got, err := s.UpdateActionItem(ctx, op, poc.ID, it.ID, store.ActionInput{
			OwnerSide: str("customer"), OwnerName: str("Priya (NOC)"), DueOn: str("2026-09-01"),
		})
		if err != nil {
			t.Fatal(err)
		}
		if got.OwnerSide != "customer" || got.OwnerName != "Priya (NOC)" || !got.DueOn.Valid {
			t.Fatalf("ownership not recorded: %+v", got)
		}
	})

	t.Run("invalid values are refused", func(t *testing.T) {
		if _, err := s.UpdateActionItem(ctx, op, poc.ID, it.ID, store.ActionInput{OwnerSide: str("legal")}); err == nil {
			t.Fatal("invalid owner_side accepted")
		}
		if _, err := s.UpdateActionItem(ctx, op, poc.ID, it.ID, store.ActionInput{Status: str("maybe")}); err == nil {
			t.Fatal("invalid status accepted")
		}
	})

	t.Run("completing stamps a time, reopening clears it", func(t *testing.T) {
		done, err := s.UpdateActionItem(ctx, op, poc.ID, it.ID, store.ActionInput{Status: str("done")})
		if err != nil || !done.CompletedAt.Valid {
			t.Fatalf("completion not stamped: %+v %v", done, err)
		}
		reopened, err := s.UpdateActionItem(ctx, op, poc.ID, it.ID, store.ActionInput{Status: str("open")})
		if err != nil {
			t.Fatal(err)
		}
		if reopened.CompletedAt.Valid {
			t.Fatal("reopening left a completion time behind")
		}
	})

	t.Run("customers cannot create or edit items", func(t *testing.T) {
		if _, err := s.CreateActionItem(ctx, cust, poc.ID, "Nope"); !errors.Is(err, store.ErrNotAllowed) {
			t.Fatalf("want ErrNotAllowed, got %v", err)
		}
	})
}

func TestWeeklySync(t *testing.T) {
	s, ctx, _, op, cust, poc := setupPOC(t)
	sec, _ := s.CreateSection(ctx, op, poc.ID, store.Section{Name: "Search"})

	shown, _ := s.CreateRequirement(ctx, op, poc.ID, sec.ID, "Demonstrated, unconfirmed")
	confirmed, _ := s.CreateRequirement(ctx, op, poc.ID, sec.ID, "Demonstrated and signed off")
	unshown, _ := s.CreateRequirement(ctx, op, poc.ID, sec.ID, "Never shown")

	for _, id := range []string{shown.ID, confirmed.ID} {
		if _, err := s.UpdateRequirement(ctx, op, poc.ID, id,
			store.RequirementInput{DemonstratedOn: str("2026-08-10")}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.ConfirmRequirement(ctx, cust, poc.ID, confirmed.ID, "confirmed"); err != nil {
		t.Fatal(err)
	}

	overdue, _ := s.CreateActionItem(ctx, op, poc.ID, "Overdue thing")
	if _, err := s.UpdateActionItem(ctx, op, poc.ID, overdue.ID,
		store.ActionInput{DueOn: str(time.Now().AddDate(0, 0, -3).Format("2006-01-02"))}); err != nil {
		t.Fatal(err)
	}
	blocked, _ := s.CreateActionItem(ctx, op, poc.ID, "Waiting on their firewall team")
	if _, err := s.UpdateActionItem(ctx, op, poc.ID, blocked.ID, store.ActionInput{Status: str("blocked")}); err != nil {
		t.Fatal(err)
	}
	done, _ := s.CreateActionItem(ctx, op, poc.ID, "Already handled")
	if _, err := s.UpdateActionItem(ctx, op, poc.ID, done.ID, store.ActionInput{Status: str("done")}); err != nil {
		t.Fatal(err)
	}

	soon, _ := s.CreateMeeting(ctx, op, poc.ID, "Next week's SIEM demo", "demo")
	if _, err := s.UpdateMeeting(ctx, op, poc.ID, soon.ID, store.MeetingInput{
		ScheduledFor: str(time.Now().AddDate(0, 0, 3).Format(time.RFC3339)),
	}); err != nil {
		t.Fatal(err)
	}
	far, _ := s.CreateMeeting(ctx, op, poc.ID, "Months away", "demo")
	if _, err := s.UpdateMeeting(ctx, op, poc.ID, far.ID, store.MeetingInput{
		ScheduledFor: str(time.Now().AddDate(0, 3, 0).Format(time.RFC3339)),
	}); err != nil {
		t.Fatal(err)
	}

	sync, err := s.WeeklySyncView(ctx, op, poc.ID)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("awaiting confirmation is exactly the shown-but-unsigned queue", func(t *testing.T) {
		if len(sync.AwaitingConfirmation) != 1 {
			t.Fatalf("want 1 awaiting, got %d", len(sync.AwaitingConfirmation))
		}
		if sync.AwaitingConfirmation[0].ID != shown.ID {
			t.Fatalf("wrong requirement queued: %s", sync.AwaitingConfirmation[0].Capability)
		}
		_ = unshown
	})

	t.Run("overdue and blocked are separated from ordinary open items", func(t *testing.T) {
		if len(sync.OverdueItems) != 1 || sync.OverdueItems[0].ID != overdue.ID {
			t.Fatalf("overdue wrong: %+v", sync.OverdueItems)
		}
		if len(sync.BlockedItems) != 1 || sync.BlockedItems[0].ID != blocked.ID {
			t.Fatalf("blocked wrong: %+v", sync.BlockedItems)
		}
	})

	t.Run("completed items drop out entirely", func(t *testing.T) {
		for _, group := range [][]store.ActionItem{sync.OpenItems, sync.OverdueItems, sync.BlockedItems} {
			for _, a := range group {
				if a.ID == done.ID {
					t.Fatal("a completed item is still in the sync view")
				}
			}
		}
	})

	t.Run("only demos in the next fortnight are upcoming", func(t *testing.T) {
		if len(sync.Upcoming) != 1 || sync.Upcoming[0].ID != soon.ID {
			t.Fatalf("upcoming wrong: %+v", sync.Upcoming)
		}
	})

	t.Run("customers see the same sync view", func(t *testing.T) {
		cs, err := s.WeeklySyncView(ctx, cust, poc.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(cs.AwaitingConfirmation) != 1 {
			t.Fatalf("customer awaiting count %d", len(cs.AwaitingConfirmation))
		}
	})
}
