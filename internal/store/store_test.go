package store_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/bandarr-io/poc-toolset/internal/auth"
	"github.com/bandarr-io/poc-toolset/internal/db"
	"github.com/bandarr-io/poc-toolset/internal/store"
)

// testCtx is context.Context, aliased so helper signatures stay readable.
type testCtx = context.Context

// testStore connects to TEST_DATABASE_URL, migrates, and empties the tables.
// Without that variable the suite skips rather than failing, so `go test ./...`
// stays useful on a machine with no database.
func testStore(t *testing.T) (*store.Store, context.Context) {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database tests")
	}
	ctx := context.Background()
	pool, err := db.Open(ctx, url)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() { pool.Close() })

	if err := db.Migrate(pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	truncate(t, pool)
	return store.New(pool), ctx
}

func truncate(t *testing.T, pool *sql.DB) {
	t.Helper()
	_, err := pool.Exec(`TRUNCATE audit_events, sessions, poc_memberships, pocs, allowed_emails, users RESTART IDENTITY CASCADE`)
	if err != nil {
		t.Fatalf("truncate: %v", err)
	}
}

// newAdmin bootstraps the first admin through the real registration path.
func newAdmin(t *testing.T, s *store.Store, ctx context.Context, email string) store.User {
	t.Helper()
	if _, err := s.BootstrapAdminInvite(ctx, email); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	return register(t, s, ctx, email)
}

func register(t *testing.T, s *store.Store, ctx context.Context, email string) store.User {
	t.Helper()
	hash, err := auth.HashPassword("correct-horse-battery-staple")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	u, err := s.Register(ctx, email, email, hash)
	if err != nil {
		t.Fatalf("register %s: %v", email, err)
	}
	return u
}

func invite(t *testing.T, s *store.Store, ctx context.Context, admin store.User, email string, role store.Role, pocID string) {
	t.Helper()
	if _, err := s.Invite(ctx, admin, email, role, pocID, time.Time{}); err != nil {
		t.Fatalf("invite %s: %v", email, err)
	}
}

// TestPOCScoping is the acceptance criterion for step 2: nothing else proceeds
// until a POC-scoped query is proven to isolate correctly.
func TestPOCScoping(t *testing.T) {
	s, ctx := testStore(t)

	admin := newAdmin(t, s, ctx, "admin@elastic.co")

	invite(t, s, ctx, admin, "alice@elastic.co", store.RoleOperator, "")
	alice := register(t, s, ctx, "alice@elastic.co")

	invite(t, s, ctx, admin, "bob@elastic.co", store.RoleOperator, "")
	bob := register(t, s, ctx, "bob@elastic.co")

	// Each operator creates their own engagement.
	pocA, err := s.CreatePOC(ctx, alice, "Customer A", "customer-a")
	if err != nil {
		t.Fatalf("alice creates poc: %v", err)
	}
	pocB, err := s.CreatePOC(ctx, bob, "Customer B", "customer-b")
	if err != nil {
		t.Fatalf("bob creates poc: %v", err)
	}

	// A customer belongs to exactly one POC, granted by the invitation.
	invite(t, s, ctx, admin, "carol@customer-a.com", store.RoleCustomer, pocA.ID)
	carol := register(t, s, ctx, "carol@customer-a.com")

	t.Run("operator sees only their own POCs", func(t *testing.T) {
		got, err := s.ListPOCs(ctx, alice)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0].ID != pocA.ID {
			t.Fatalf("alice should see exactly pocA, got %d: %+v", len(got), got)
		}
	})

	t.Run("customer sees only their own POC", func(t *testing.T) {
		got, err := s.ListPOCs(ctx, carol)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0].ID != pocA.ID {
			t.Fatalf("carol should see exactly pocA, got %d: %+v", len(got), got)
		}
	})

	t.Run("admin sees every POC", func(t *testing.T) {
		got, err := s.ListPOCs(ctx, admin)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 2 {
			t.Fatalf("admin should see 2 POCs, got %d", len(got))
		}
	})

	t.Run("out-of-scope POC reads as not found, not forbidden", func(t *testing.T) {
		// Reporting ErrNotFound rather than ErrNotAllowed keeps an out-of-scope
		// caller from confirming that the record exists.
		if _, err := s.GetPOC(ctx, alice, pocB.ID); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("alice reading pocB: want ErrNotFound, got %v", err)
		}
		if _, err := s.GetPOC(ctx, carol, pocB.ID); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("carol reading pocB: want ErrNotFound, got %v", err)
		}
	})

	t.Run("in-scope POC reads fine", func(t *testing.T) {
		if _, err := s.GetPOC(ctx, alice, pocA.ID); err != nil {
			t.Fatalf("alice reading her own pocA: %v", err)
		}
		if _, err := s.GetPOC(ctx, admin, pocB.ID); err != nil {
			t.Fatalf("admin reading pocB: %v", err)
		}
	})

	t.Run("customers cannot create POCs", func(t *testing.T) {
		if _, err := s.CreatePOC(ctx, carol, "Sneaky", "sneaky"); !errors.Is(err, store.ErrNotAllowed) {
			t.Fatalf("want ErrNotAllowed, got %v", err)
		}
	})

	t.Run("membership grants access", func(t *testing.T) {
		if err := s.AddMember(ctx, admin, pocB.ID, alice.ID); err != nil {
			t.Fatalf("add member: %v", err)
		}
		got, err := s.ListPOCs(ctx, alice)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 2 {
			t.Fatalf("alice should now see 2 POCs, got %d", len(got))
		}
	})
}

func TestRegistrationIsClosed(t *testing.T) {
	s, ctx := testStore(t)
	admin := newAdmin(t, s, ctx, "admin@elastic.co")

	hash, _ := auth.HashPassword("correct-horse-battery-staple")

	t.Run("uninvited email cannot register", func(t *testing.T) {
		if _, err := s.Register(ctx, "stranger@example.com", "Stranger", hash); !errors.Is(err, store.ErrNotInvited) {
			t.Fatalf("want ErrNotInvited, got %v", err)
		}
	})

	t.Run("an invitation is single use", func(t *testing.T) {
		invite(t, s, ctx, admin, "dana@elastic.co", store.RoleOperator, "")
		if _, err := s.Register(ctx, "dana@elastic.co", "Dana", hash); err != nil {
			t.Fatalf("first registration: %v", err)
		}
		if _, err := s.Register(ctx, "dana@elastic.co", "Dana Again", hash); !errors.Is(err, store.ErrNotInvited) {
			t.Fatalf("second registration: want ErrNotInvited, got %v", err)
		}
	})

	t.Run("expired invitations are refused", func(t *testing.T) {
		if _, err := s.Invite(ctx, admin, "late@elastic.co", store.RoleOperator, "", time.Now().Add(-time.Hour)); err != nil {
			t.Fatalf("invite: %v", err)
		}
		if _, err := s.Register(ctx, "late@elastic.co", "Late", hash); !errors.Is(err, store.ErrInviteExpired) {
			t.Fatalf("want ErrInviteExpired, got %v", err)
		}
	})

	t.Run("email matching ignores case", func(t *testing.T) {
		invite(t, s, ctx, admin, "Erin@Elastic.co", store.RoleOperator, "")
		if _, err := s.Register(ctx, "erin@elastic.co", "Erin", hash); err != nil {
			t.Fatalf("case-insensitive registration: %v", err)
		}
	})

	t.Run("non-admins cannot invite", func(t *testing.T) {
		invite(t, s, ctx, admin, "frank@elastic.co", store.RoleOperator, "")
		frank := register(t, s, ctx, "frank@elastic.co")
		if _, err := s.Invite(ctx, frank, "gate@crash.com", store.RoleOperator, "", time.Time{}); !errors.Is(err, store.ErrNotAllowed) {
			t.Fatalf("want ErrNotAllowed, got %v", err)
		}
	})
}

func TestBootstrapOnlyOnEmptyDatabase(t *testing.T) {
	s, ctx := testStore(t)

	seeded, err := s.BootstrapAdminInvite(ctx, "first@elastic.co")
	if err != nil || !seeded {
		t.Fatalf("first bootstrap should seed: seeded=%v err=%v", seeded, err)
	}
	register(t, s, ctx, "first@elastic.co")

	// Once a user exists the bootstrap must never reopen the door.
	seeded, err = s.BootstrapAdminInvite(ctx, "attacker@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if seeded {
		t.Fatal("bootstrap seeded an invite on a non-empty database")
	}
}

// TestOperatorInviteWithEngagement: an operator invited for a specific
// engagement lands in it at registration, exactly like a customer does --
// no second trip to the Access tab. Admin invites still refuse a poc_id.
func TestOperatorInviteWithEngagement(t *testing.T) {
	s, ctx := testStore(t)
	admin := newAdmin(t, s, ctx, "admin@elastic.co")
	poc, err := s.CreatePOC(ctx, admin, "Invited Corp", "invited")
	if err != nil {
		t.Fatal(err)
	}

	invite(t, s, ctx, admin, "op2@elastic.co", store.RoleOperator, poc.ID)
	op := register(t, s, ctx, "op2@elastic.co")
	if _, err := s.GetPOC(ctx, op, poc.ID); err != nil {
		t.Fatalf("invited operator cannot see the engagement: %v", err)
	}

	if _, err := s.Invite(ctx, admin, "boss@elastic.co", store.RoleAdmin, poc.ID, time.Time{}); err == nil {
		t.Fatal("admin invite accepted a poc_id")
	}
}

// TestDigestOptOut: opting out silences the scheduled mail for that person
// and nobody else, and changes nothing about their access.
func TestDigestOptOut(t *testing.T) {
	s, ctx := testStore(t)
	admin := newAdmin(t, s, ctx, "admin@elastic.co")
	invite(t, s, ctx, admin, "op@elastic.co", store.RoleOperator, "")
	op := register(t, s, ctx, "op@elastic.co")

	before, err := s.AllStaffForDigest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(before) != 2 {
		t.Fatalf("expected both staff on the list, got %d", len(before))
	}

	if err := s.SetDigestOptOut(ctx, op, true); err != nil {
		t.Fatal(err)
	}
	after, err := s.AllStaffForDigest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != 1 || after[0].Email != "admin@elastic.co" {
		t.Fatalf("opt-out not honoured: %+v", after)
	}

	// Access is untouched: the opted-out operator still works normally.
	if _, err := s.CreatePOC(ctx, op, "Still Works", "still-works"); err != nil {
		t.Fatalf("opt-out affected access: %v", err)
	}

	// And it reverses.
	if err := s.SetDigestOptOut(ctx, op, false); err != nil {
		t.Fatal(err)
	}
	if back, _ := s.AllStaffForDigest(ctx); len(back) != 2 {
		t.Fatalf("opt-in did not restore: %+v", back)
	}
}
