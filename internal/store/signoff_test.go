package store_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/bandarr-io/poc-toolset/internal/store"
)

// TestSignoff proves formal acceptance is the customer's act alone: staff
// cannot sign, a report id from another engagement cannot be signed, signing
// works on a closed engagement (that is when it happens), and the sign-off
// travels into the report data for the final PDF.
func TestSignoff(t *testing.T) {
	s, ctx := testStore(t)
	admin := newAdmin(t, s, ctx, "admin@elastic.co")

	poc, err := s.CreatePOC(ctx, admin, "Sign Corp", "sign")
	if err != nil {
		t.Fatal(err)
	}
	rep, err := s.SaveReport(ctx, admin, poc.ID, "pass", []byte("%PDF-fake"))
	if err != nil {
		t.Fatal(err)
	}
	other, _ := s.CreatePOC(ctx, admin, "Other Corp", "other-sign")
	otherRep, err := s.SaveReport(ctx, admin, other.ID, "pass", []byte("%PDF-fake2"))
	if err != nil {
		t.Fatal(err)
	}

	invite(t, s, ctx, admin, "cust@sign.example", store.RoleCustomer, poc.ID)
	cust := register(t, s, ctx, "cust@sign.example")

	// Staff cannot sign -- acceptance is the customer's act.
	if _, err := s.SignReport(ctx, admin, poc.ID, rep.ID, "Dan Barr", ""); !errors.Is(err, store.ErrNotAllowed) {
		t.Fatalf("staff signing: want ErrNotAllowed, got %v", err)
	}
	// A report from another engagement cannot be signed into this one.
	if _, err := s.SignReport(ctx, cust, poc.ID, otherRep.ID, "cust", ""); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("cross-poc report: want ErrNotFound, got %v", err)
	}
	// An empty signature is refused.
	if _, err := s.SignReport(ctx, cust, poc.ID, rep.ID, "  ", ""); err == nil {
		t.Fatal("empty signature accepted")
	}

	// Closing first: signing must still work on a closed engagement.
	if _, err := s.SetPOCStatus(ctx, admin, poc.ID, "closed"); err != nil {
		t.Fatal(err)
	}
	so, err := s.SignReport(ctx, cust, poc.ID, rep.ID, "Priya Customer",
		`<p>Looks <strong>accurate</strong>.</p><script>alert("x")</script>`)
	if err != nil {
		t.Fatalf("customer signing closed engagement: %v", err)
	}
	if so.ReportID != rep.ID || so.TypedSignature != "Priya Customer" {
		t.Fatalf("signoff shape: %+v", so)
	}
	if strings.Contains(so.Note, "<script") || !strings.Contains(so.Note, "<strong>accurate</strong>") {
		t.Fatalf("sign-off note was not sanitized correctly: %q", so.Note)
	}

	sos, err := s.ListSignoffs(ctx, cust, poc.ID)
	if err != nil || len(sos) != 1 {
		t.Fatalf("list signoffs: %v (n=%d)", err, len(sos))
	}

	// The acceptance reaches the final report data and its chronology.
	data, err := s.ReportDataFor(ctx, admin, poc.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Signoffs) != 1 {
		t.Fatalf("report data missing signoff: %+v", data.Signoffs)
	}
	found := false
	for _, e := range data.Timeline {
		// SignerName is the account identity (the test helper registers with
		// display name = email); the typed signature is separate.
		if e.What == "Formally accepted by cust@sign.example" {
			found = true
		}
	}
	if !found {
		t.Fatal("signoff missing from chronology")
	}
}
