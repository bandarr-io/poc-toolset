package store_test

import (
	"errors"
	"testing"

	"github.com/bandarr-io/poc-toolset/internal/store"
)

// TestOpportunityLink proves the Salesforce link is staff-only deal metadata:
// customers cannot read or write it even on their own engagement, and cloning
// (or templating) never carries it -- the deal belongs to one engagement.
func TestOpportunityLink(t *testing.T) {
	s, ctx := testStore(t)
	admin := newAdmin(t, s, ctx, "admin@elastic.co")
	poc, err := s.CreatePOC(ctx, admin, "Deal Corp", "deal")
	if err != nil {
		t.Fatal(err)
	}

	opp := store.Opportunity{ID: "006Vv00000ExampleI", Name: "Deal Corp - SIEM - Security"}
	if err := s.SetPOCOpportunity(ctx, admin, poc.ID, opp); err != nil {
		t.Fatal(err)
	}
	got, err := s.POCOpportunity(ctx, admin, poc.ID)
	if err != nil || got != opp {
		t.Fatalf("round trip: %v %+v", err, got)
	}

	invite(t, s, ctx, admin, "cust@deal.example", store.RoleCustomer, poc.ID)
	cust := register(t, s, ctx, "cust@deal.example")
	if _, err := s.POCOpportunity(ctx, cust, poc.ID); !errors.Is(err, store.ErrNotAllowed) {
		t.Fatalf("customer read: want ErrNotAllowed, got %v", err)
	}
	if err := s.SetPOCOpportunity(ctx, cust, poc.ID, store.Opportunity{ID: "006X"}); !errors.Is(err, store.ErrNotAllowed) {
		t.Fatalf("customer write: want ErrNotAllowed, got %v", err)
	}

	clone, err := s.ClonePOC(ctx, admin, poc.ID, "Next Corp", "next")
	if err != nil {
		t.Fatal(err)
	}
	if o, _ := s.POCOpportunity(ctx, admin, clone.ID); o.ID != "" {
		t.Fatalf("clone carried the opportunity: %+v", o)
	}

	// Linking stays legal on a closed engagement (administrative, like membership).
	if _, err := s.SetPOCStatus(ctx, admin, poc.ID, "closed"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPOCOpportunity(ctx, admin, poc.ID, store.Opportunity{}); err != nil {
		t.Fatalf("unlink on closed engagement: %v", err)
	}
}
