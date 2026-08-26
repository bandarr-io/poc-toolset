package store_test

import (
	"errors"
	"testing"

	"github.com/bandarr-io/poc-toolset/internal/store"
)

// TestInsights proves the cross-engagement aggregates respect visibility (an
// operator's numbers cover only their engagements), exclude templates, count
// the funnel's three states independently, and judge closed engagements by
// the scorecard's verdict rule. Customers are refused outright.
func TestInsights(t *testing.T) {
	s, ctx := testStore(t)
	admin := newAdmin(t, s, ctx, "admin@elastic.co")

	// Engagement A: one key requirement, confirmed -> closed pass.
	a, err := s.CreatePOC(ctx, admin, "Alpha", "alpha")
	if err != nil {
		t.Fatal(err)
	}
	secA, _ := s.CreateSection(ctx, admin, a.ID, store.Section{Name: "Ingest"})
	reqA, _ := s.CreateRequirement(ctx, admin, a.ID, secA.ID, "Collect syslog")
	tru := true
	fit := "meets"
	if _, err := s.UpdateRequirement(ctx, admin, a.ID, reqA.ID, store.RequirementInput{Fit: &fit, IsUniversal: &tru}); err != nil {
		t.Fatal(err)
	}
	// Confirmation is the customer's act: invite one and let them give it.
	invite(t, s, ctx, admin, "cust@alpha.example", store.RoleCustomer, a.ID)
	custA := register(t, s, ctx, "cust@alpha.example")
	if _, err := s.ConfirmRequirement(ctx, custA, a.ID, reqA.ID, "confirmed"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetPOCStatus(ctx, admin, a.ID, "closed"); err != nil {
		t.Fatal(err)
	}

	// Engagement B: same section name and capability, still open, unconfirmed.
	b, _ := s.CreatePOC(ctx, admin, "Beta", "beta")
	secB, _ := s.CreateSection(ctx, admin, b.ID, store.Section{Name: "ingest"})
	if _, err := s.CreateRequirement(ctx, admin, b.ID, secB.ID, "Collect syslog"); err != nil {
		t.Fatal(err)
	}

	// A template that must not count anywhere.
	if _, err := s.SaveAsTemplate(ctx, admin, b.ID, "Tpl", "tpl-x"); err != nil {
		t.Fatal(err)
	}

	in, err := s.InsightsFor(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	if in.Engagements != 2 || in.Closed != 1 || in.Requirements != 2 {
		t.Fatalf("headline: %+v", in)
	}
	if in.FitMeets != 1 || in.Confirmed != 1 || in.Demonstrated != 0 {
		t.Fatalf("funnel must keep the three states independent: %+v", in)
	}
	if in.OutcomePass != 1 || in.OutcomeFail != 0 {
		t.Fatalf("outcomes: %+v", in)
	}
	if len(in.Sections) != 1 || in.Sections[0].Engagements != 2 || in.Sections[0].Total != 2 {
		t.Fatalf("sections should merge by name across engagements: %+v", in.Sections)
	}
	if len(in.Capabilities) != 1 || in.Capabilities[0].Engagements != 2 {
		t.Fatalf("recurring capability missed: %+v", in.Capabilities)
	}

	// The new aggregates: A's requirement was demonstrated (via confirm it
	// wasn't -- set demonstrated on B's requirement and leave it pending).
	if in.AvgDaysToConfirm < 0 {
		t.Fatalf("avg days negative: %d", in.AvgDaysToConfirm)
	}
	if len(in.ByPriority) == 0 {
		t.Fatal("priority breakdown empty")
	}

	// An operator who is a member of only B sees only B.
	invite(t, s, ctx, admin, "op@elastic.co", store.RoleOperator, "")
	op := register(t, s, ctx, "op@elastic.co")
	if err := s.AddMember(ctx, admin, b.ID, op.ID); err != nil {
		t.Fatal(err)
	}
	inOp, err := s.InsightsFor(ctx, op)
	if err != nil {
		t.Fatal(err)
	}
	if inOp.Engagements != 1 || inOp.Confirmed != 0 || len(inOp.Capabilities) != 0 {
		t.Fatalf("operator scope leak: %+v", inOp)
	}

	if _, err := s.InsightsFor(ctx, custA); !errors.Is(err, store.ErrNotAllowed) {
		t.Fatalf("customer insights: want ErrNotAllowed, got %v", err)
	}
}
