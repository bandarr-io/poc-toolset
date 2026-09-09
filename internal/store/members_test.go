package store_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/bandarr-io/poc-toolset/internal/blob"
	"github.com/bandarr-io/poc-toolset/internal/store"
)

func TestMembership(t *testing.T) {
	s, ctx, admin, op, cust, poc := setupPOC(t)

	invite(t, s, ctx, admin, "teammate@elastic.co", store.RoleOperator, "")
	teammate := register(t, s, ctx, "teammate@elastic.co")

	t.Run("a new operator sees nothing until added", func(t *testing.T) {
		pocs, err := s.ListPOCs(ctx, teammate)
		if err != nil || len(pocs) != 0 {
			t.Fatalf("teammate sees %d engagements before being added", len(pocs))
		}
	})

	t.Run("an on-engagement operator adds a teammate, who then sees it", func(t *testing.T) {
		if err := s.AddMember(ctx, op, poc.ID, teammate.ID); err != nil {
			t.Fatal(err)
		}
		pocs, _ := s.ListPOCs(ctx, teammate)
		if len(pocs) != 1 {
			t.Fatalf("teammate sees %d engagements after being added", len(pocs))
		}
	})

	t.Run("members list shows everyone with roles", func(t *testing.T) {
		ms, err := s.ListMembers(ctx, op, poc.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(ms) != 3 { // op, teammate, customer
			t.Fatalf("want 3 members, got %d", len(ms))
		}
	})

	t.Run("customers cannot see the access list", func(t *testing.T) {
		if _, err := s.ListMembers(ctx, cust, poc.ID); !errors.Is(err, store.ErrNotAllowed) {
			t.Fatalf("customer read the access list: %v", err)
		}
	})

	t.Run("an off-engagement operator cannot add themselves", func(t *testing.T) {
		invite(t, s, ctx, admin, "lurker@elastic.co", store.RoleOperator, "")
		lurker := register(t, s, ctx, "lurker@elastic.co")
		if err := s.AddMember(ctx, lurker, poc.ID, lurker.ID); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("lurker added themselves: %v", err)
		}
	})

	t.Run("removal revokes visibility", func(t *testing.T) {
		if err := s.RemoveMember(ctx, op, poc.ID, teammate.ID); err != nil {
			t.Fatal(err)
		}
		pocs, _ := s.ListPOCs(ctx, teammate)
		if len(pocs) != 0 {
			t.Fatal("removed member still sees the engagement")
		}
	})

	t.Run("the last Elastic member cannot be removed", func(t *testing.T) {
		err := s.RemoveMember(ctx, op, poc.ID, op.ID)
		if err == nil || !strings.Contains(err.Error(), "last Elastic member") {
			t.Fatalf("removed the last operator: %v", err)
		}
		// Customers can be removed freely.
		if err := s.RemoveMember(ctx, op, poc.ID, cust.ID); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("staff directory is staff-only and holds no customers", func(t *testing.T) {
		dir, err := s.StaffDirectory(ctx, op)
		if err != nil {
			t.Fatal(err)
		}
		for _, u := range dir {
			if u.Role == store.RoleCustomer {
				t.Fatalf("customer %s leaked into the staff directory", u.Email)
			}
		}
		if _, err := s.StaffDirectory(ctx, cust); !errors.Is(err, store.ErrNotAllowed) {
			t.Fatal("customer read the staff directory")
		}
	})
}

func TestDeletePOC(t *testing.T) {
	s, ctx, admin, op, cust, poc := setupPOC(t)
	bs := blob.NewMemory()

	// Give it children of every kind, including an evidence object.
	sec, _ := s.CreateSection(ctx, op, poc.ID, store.Section{Name: "Search"})
	req, _ := s.CreateRequirement(ctx, op, poc.ID, sec.ID, "Fast search")
	if _, err := s.CreateEvidence(ctx, op, bs, poc.ID, store.EvidenceInput{
		Filename: "proof.png", ContentType: "image/png", Size: 4, RequirementID: req.ID,
	}, strings.NewReader("data")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateMeeting(ctx, op, poc.ID, "Kickoff", "demo"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddComment(ctx, cust, poc.ID, req.ID, "", "note"); err != nil {
		t.Fatal(err)
	}

	t.Run("operators cannot delete", func(t *testing.T) {
		if err := s.DeletePOC(ctx, op, bs, poc.ID); !errors.Is(err, store.ErrNotAllowed) {
			t.Fatalf("operator deleted an engagement: %v", err)
		}
	})

	t.Run("admin delete removes rows and objects", func(t *testing.T) {
		if bs.Len() != 1 {
			t.Fatalf("precondition: %d objects", bs.Len())
		}
		if err := s.DeletePOC(ctx, admin, bs, poc.ID); err != nil {
			t.Fatal(err)
		}
		if bs.Len() != 0 {
			t.Fatal("evidence object survived the delete")
		}
		if _, err := s.GetPOC(ctx, admin, poc.ID); !errors.Is(err, store.ErrNotFound) {
			t.Fatal("engagement still exists")
		}
		// The old members see nothing and break nothing.
		pocs, err := s.ListPOCs(ctx, op)
		if err != nil || len(pocs) != 0 {
			t.Fatalf("op after delete: %v %d", err, len(pocs))
		}
	})
}
