package store_test

import (
	"errors"
	"testing"

	"poc-toolset/internal/store"
)

// setupPOC creates an admin, an operator with a POC, and a customer on it.
func setupPOC(t *testing.T) (s *store.Store, ctx testCtx, admin, op, cust store.User, poc store.POC) {
	t.Helper()
	st, c := testStore(t)
	admin = newAdmin(t, st, c, "admin@elastic.co")

	invite(t, st, c, admin, "op@elastic.co", store.RoleOperator, "")
	op = register(t, st, c, "op@elastic.co")

	p, err := st.CreatePOC(c, op, "Leidos", "leidos")
	if err != nil {
		t.Fatalf("create poc: %v", err)
	}

	invite(t, st, c, admin, "eng@leidos.com", store.RoleCustomer, p.ID)
	cust = register(t, st, c, "eng@leidos.com")

	return st, c, admin, op, cust, p
}

func TestContentIsPOCScoped(t *testing.T) {
	s, ctx, admin, op, _, poc := setupPOC(t)

	// A second operator with a completely separate engagement.
	invite(t, s, ctx, admin, "other@elastic.co", store.RoleOperator, "")
	other := register(t, s, ctx, "other@elastic.co")
	otherPOC, err := s.CreatePOC(ctx, other, "Other Corp", "other-corp")
	if err != nil {
		t.Fatal(err)
	}

	sec, err := s.CreateSection(ctx, op, poc.ID, store.Section{Name: "Data Ingestion & Integration"})
	if err != nil {
		t.Fatalf("create section: %v", err)
	}

	t.Run("outsider cannot read another engagement's sections", func(t *testing.T) {
		if _, err := s.ListSections(ctx, other, poc.ID); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("want ErrNotFound, got %v", err)
		}
	})

	t.Run("outsider cannot write into another engagement", func(t *testing.T) {
		if _, err := s.CreateSection(ctx, other, poc.ID, store.Section{Name: "Sneaky"}); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("want ErrNotFound, got %v", err)
		}
	})

	t.Run("a requirement cannot be attached to another engagement's section", func(t *testing.T) {
		// otherPOC's operator owns otherPOC; using our section id there must fail
		// on the composite foreign key even though both rows exist.
		if _, err := s.CreateRequirement(ctx, other, otherPOC.ID, sec.ID, "Cross-tenant"); err == nil {
			t.Fatal("expected the composite foreign key to reject a cross-engagement section")
		}
	})
}

func TestRequirementLifecycle(t *testing.T) {
	s, ctx, _, op, cust, poc := setupPOC(t)

	sec, err := s.CreateSection(ctx, op, poc.ID, store.Section{Name: "Search & Investigation"})
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"SA", "CS"} {
		if _, err := s.CreateTeam(ctx, op, poc.ID, store.Team{Code: code, Name: code + " team"}); err != nil {
			t.Fatalf("create team %s: %v", code, err)
		}
	}

	req, err := s.CreateRequirement(ctx, op, poc.ID, sec.ID, "Fast enterprise search, low query latency")
	if err != nil {
		t.Fatal(err)
	}

	t.Run("a new requirement starts with all three states unresolved", func(t *testing.T) {
		if req.Fit != "unknown" || req.Demonstrable != "unknown" || req.CustomerConfirmation != "pending" {
			t.Fatalf("unexpected initial state: fit=%s demonstrable=%s confirmation=%s",
				req.Fit, req.Demonstrable, req.CustomerConfirmation)
		}
	})

	t.Run("fit does not imply demonstrated or confirmed", func(t *testing.T) {
		fit := "meets"
		got, err := s.UpdateRequirement(ctx, op, poc.ID, req.ID, store.RequirementInput{Fit: &fit})
		if err != nil {
			t.Fatal(err)
		}
		if got.Fit != "meets" {
			t.Fatalf("fit not applied: %s", got.Fit)
		}
		// This is the spreadsheet bug the schema exists to prevent.
		if got.Demonstrable != "unknown" || got.DemonstratedOn.Valid || got.CustomerConfirmation != "pending" {
			t.Fatal("marking fit changed demonstration or confirmation state")
		}
	})

	t.Run("partial update leaves other fields alone", func(t *testing.T) {
		prio := "critical"
		got, err := s.UpdateRequirement(ctx, op, poc.ID, req.ID, store.RequirementInput{Priority: &prio})
		if err != nil {
			t.Fatal(err)
		}
		if got.Fit != "meets" {
			t.Fatalf("earlier fit was clobbered: %s", got.Fit)
		}
	})

	t.Run("invalid enum values are refused", func(t *testing.T) {
		bad := "definitely-maybe"
		if _, err := s.UpdateRequirement(ctx, op, poc.ID, req.ID, store.RequirementInput{Fit: &bad}); err == nil {
			t.Fatal("invalid fit accepted")
		}
		if _, err := s.UpdateRequirement(ctx, op, poc.ID, req.ID, store.RequirementInput{Priority: &bad}); err == nil {
			t.Fatal("invalid priority accepted")
		}
	})

	t.Run("team codes resolve within the POC", func(t *testing.T) {
		codes := []string{"SA", "CS"}
		got, err := s.UpdateRequirement(ctx, op, poc.ID, req.ID, store.RequirementInput{TeamCodes: &codes})
		if err != nil {
			t.Fatal(err)
		}
		if len(got.TeamCodes) != 2 {
			t.Fatalf("want 2 team codes, got %v", got.TeamCodes)
		}
	})

	t.Run("an unknown team code is an error, not a silent drop", func(t *testing.T) {
		codes := []string{"NOPE"}
		if _, err := s.UpdateRequirement(ctx, op, poc.ID, req.ID, store.RequirementInput{TeamCodes: &codes}); err == nil {
			t.Fatal("unknown team code accepted")
		}
	})

	t.Run("customers cannot edit content", func(t *testing.T) {
		desc := "customer rewrote this"
		if _, err := s.UpdateRequirement(ctx, cust, poc.ID, req.ID, store.RequirementInput{Description: &desc}); !errors.Is(err, store.ErrNotAllowed) {
			t.Fatalf("want ErrNotAllowed, got %v", err)
		}
		if _, err := s.CreateSection(ctx, cust, poc.ID, store.Section{Name: "Nope"}); !errors.Is(err, store.ErrNotAllowed) {
			t.Fatalf("want ErrNotAllowed, got %v", err)
		}
	})

	t.Run("customers can confirm, and it is attributed", func(t *testing.T) {
		got, err := s.ConfirmRequirement(ctx, cust, poc.ID, req.ID, "confirmed")
		if err != nil {
			t.Fatal(err)
		}
		if got.CustomerConfirmation != "confirmed" {
			t.Fatalf("confirmation not recorded: %s", got.CustomerConfirmation)
		}
		if !got.ConfirmedBy.Valid || got.ConfirmedBy.String != cust.ID || !got.ConfirmedAt.Valid {
			t.Fatal("confirmation was not attributed to the customer with a timestamp")
		}
	})

	t.Run("customers can read", func(t *testing.T) {
		reqs, err := s.ListRequirements(ctx, cust, poc.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(reqs) != 1 {
			t.Fatalf("want 1 requirement, got %d", len(reqs))
		}
	})
}

func TestDeletingASectionRemovesItsRequirements(t *testing.T) {
	s, ctx, _, op, _, poc := setupPOC(t)

	sec, _ := s.CreateSection(ctx, op, poc.ID, store.Section{Name: "Alerting"})
	if _, err := s.CreateRequirement(ctx, op, poc.ID, sec.ID, "Threshold alerting"); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteSection(ctx, op, poc.ID, sec.ID); err != nil {
		t.Fatal(err)
	}
	reqs, err := s.ListRequirements(ctx, op, poc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(reqs) != 0 {
		t.Fatalf("requirements outlived their section: %d left", len(reqs))
	}
}
