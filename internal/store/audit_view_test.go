package store_test

import (
	"errors"
	"testing"

	"github.com/bandarr-io/poc-toolset/internal/store"
)

// TestListAudit proves the global audit view is admin-only, filters on action
// and actor, and pages backwards by id without skipping or repeating.
func TestListAudit(t *testing.T) {
	s, ctx := testStore(t)
	admin := newAdmin(t, s, ctx, "admin@elastic.co")
	poc, err := s.CreatePOC(ctx, admin, "Audit Corp", "audit")
	if err != nil {
		t.Fatal(err)
	}

	for i, action := range []string{"auth.login", "auth.login.failed", "poc.create", "auth.login"} {
		if err := s.Audit(ctx, store.AuditEntry{
			ActorID: admin.ID, ActorEmail: admin.Email, POCID: poc.ID,
			Action: action, EntityType: "test", IP: "10.0.0.1",
		}); err != nil {
			t.Fatalf("seed %d: %v", i, err)
		}
	}

	all, err := s.ListAudit(ctx, admin, "", 0, 200)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) < 4 {
		t.Fatalf("expected at least the seeded events, got %d", len(all))
	}
	for i := 1; i < len(all); i++ {
		if all[i].ID >= all[i-1].ID {
			t.Fatal("not newest-first")
		}
	}

	logins, err := s.ListAudit(ctx, admin, "auth.login", 0, 200)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range logins {
		if e.Action != "auth.login" && e.Action != "auth.login.failed" {
			t.Fatalf("filter leaked %q", e.Action)
		}
	}

	// Paging: two pages of 2 cover the first four with no overlap.
	p1, err := s.ListAudit(ctx, admin, "", 0, 2)
	if err != nil || len(p1) != 2 {
		t.Fatalf("page 1: %v n=%d", err, len(p1))
	}
	p2, err := s.ListAudit(ctx, admin, "", p1[len(p1)-1].ID, 2)
	if err != nil || len(p2) != 2 {
		t.Fatalf("page 2: %v n=%d", err, len(p2))
	}
	if p2[0].ID >= p1[len(p1)-1].ID {
		t.Fatal("page 2 overlaps page 1")
	}

	// Operators and customers have no global audit view.
	invite(t, s, ctx, admin, "op@elastic.co", store.RoleOperator, "")
	op := register(t, s, ctx, "op@elastic.co")
	if _, err := s.ListAudit(ctx, op, "", 0, 50); !errors.Is(err, store.ErrNotAllowed) {
		t.Fatalf("operator: want ErrNotAllowed, got %v", err)
	}
	invite(t, s, ctx, admin, "cust@audit.example", store.RoleCustomer, poc.ID)
	cust := register(t, s, ctx, "cust@audit.example")
	if _, err := s.ListAudit(ctx, cust, "", 0, 50); !errors.Is(err, store.ErrNotAllowed) {
		t.Fatalf("customer: want ErrNotAllowed, got %v", err)
	}
}
