package store_test

import (
	"errors"
	"testing"

	"github.com/bandarr-io/poc-toolset/internal/store"
)

// TestClosedEngagementLock proves a closed engagement is a record, not a
// workspace: content writes, comments, and confirmations all fail with
// ErrLocked, while the lifecycle acts that legitimately follow a close --
// reopening, archiving the report, harvesting into the catalog, managing
// membership -- still work. If this fails, an archived report can silently
// stop matching the data it was built from.
func TestClosedEngagementLock(t *testing.T) {
	s, ctx := testStore(t)
	admin := newAdmin(t, s, ctx, "admin@elastic.co")

	poc, err := s.CreatePOC(ctx, admin, "Locked Corp", "locked")
	if err != nil {
		t.Fatal(err)
	}
	sec, err := s.CreateSection(ctx, admin, poc.ID, store.Section{Name: "Ingest"})
	if err != nil {
		t.Fatal(err)
	}
	req, err := s.CreateRequirement(ctx, admin, poc.ID, sec.ID, "Collect syslog")
	if err != nil {
		t.Fatal(err)
	}

	invite(t, s, ctx, admin, "cust@locked.example", store.RoleCustomer, poc.ID)
	cust := register(t, s, ctx, "cust@locked.example")

	if _, err := s.SetPOCStatus(ctx, admin, poc.ID, "closed"); err != nil {
		t.Fatal(err)
	}

	fit := "meets"
	locked := []struct {
		name string
		call func() error
	}{
		{"update requirement", func() error {
			_, err := s.UpdateRequirement(ctx, admin, poc.ID, req.ID, store.RequirementInput{Fit: &fit})
			return err
		}},
		{"create requirement", func() error {
			_, err := s.CreateRequirement(ctx, admin, poc.ID, sec.ID, "Late addition")
			return err
		}},
		{"delete requirement", func() error {
			return s.DeleteRequirement(ctx, admin, poc.ID, req.ID)
		}},
		{"create section", func() error {
			_, err := s.CreateSection(ctx, admin, poc.ID, store.Section{Name: "Late"})
			return err
		}},
		{"create demo", func() error {
			_, err := s.CreateMeeting(ctx, admin, poc.ID, "Late demo", "demo")
			return err
		}},
		{"create action item", func() error {
			_, err := s.CreateActionItem(ctx, admin, poc.ID, "Late task")
			return err
		}},
		{"customer confirmation", func() error {
			_, err := s.ConfirmRequirement(ctx, cust, poc.ID, req.ID, "confirmed")
			return err
		}},
		{"staff comment", func() error {
			_, err := s.AddComment(ctx, admin, poc.ID, req.ID, "", "late note")
			return err
		}},
		{"customer comment", func() error {
			_, err := s.AddComment(ctx, cust, poc.ID, req.ID, "", "late note")
			return err
		}},
	}
	for _, tc := range locked {
		if err := tc.call(); !errors.Is(err, store.ErrLocked) {
			t.Errorf("%s on closed engagement: want ErrLocked, got %v", tc.name, err)
		}
	}

	// The acts that legitimately follow a close must keep working.
	if _, err := s.SaveReport(ctx, admin, poc.ID, "pass", []byte("%PDF-fake")); err != nil {
		t.Fatalf("archive report on closed engagement: %v", err)
	}
	if _, err := s.AddRequirementToCatalog(ctx, admin, poc.ID, req.ID); err != nil {
		t.Fatalf("promote to catalog from closed engagement: %v", err)
	}
	if _, err := s.ClonePOC(ctx, admin, poc.ID, "Locked Corp II", "locked-2"); err != nil {
		t.Fatalf("clone closed engagement: %v", err)
	}

	// Reopening lifts the lock.
	if _, err := s.SetPOCStatus(ctx, admin, poc.ID, "active"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateRequirement(ctx, admin, poc.ID, req.ID, store.RequirementInput{Fit: &fit}); err != nil {
		t.Fatalf("update after reopen: %v", err)
	}
	if _, err := s.ConfirmRequirement(ctx, cust, poc.ID, req.ID, "confirmed"); err != nil {
		t.Fatalf("confirm after reopen: %v", err)
	}
}
