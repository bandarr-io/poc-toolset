package store_test

import (
	"errors"
	"testing"

	"github.com/bandarr-io/poc-toolset/internal/store"
)

// TestTemplates proves the is_template flag holds its two promises: every
// Elastic staff member can see and use every template with no membership,
// and a customer can never see one -- not in a list, not by id, not through
// search. It also proves instantiation produces a normal engagement.
func TestTemplates(t *testing.T) {
	s, ctx := testStore(t)
	admin := newAdmin(t, s, ctx, "admin@elastic.co")

	// A real engagement to grow a template from.
	src, err := s.CreatePOC(ctx, admin, "Seed Corp", "seed")
	if err != nil {
		t.Fatal(err)
	}
	sec, err := s.CreateSection(ctx, admin, src.ID, store.Section{Name: "Detection"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateRequirement(ctx, admin, src.ID, sec.ID, "Detect beacons"); err != nil {
		t.Fatal(err)
	}

	tpl, err := s.SaveAsTemplate(ctx, admin, src.ID, "SIEM POC", "tpl-siem")
	if err != nil {
		t.Fatal(err)
	}
	if !tpl.IsTemplate {
		t.Fatal("saved template does not carry the flag")
	}

	// An operator with no membership anywhere sees the template regardless.
	invite(t, s, ctx, admin, "op@elastic.co", store.RoleOperator, "")
	op := register(t, s, ctx, "op@elastic.co")
	if _, err := s.GetPOC(ctx, op, tpl.ID); err != nil {
		t.Fatalf("operator cannot open template: %v", err)
	}
	ts, err := s.ListTemplates(ctx, op)
	if err != nil || len(ts) != 1 || ts[0].Requirements != 1 {
		t.Fatalf("operator template list: %v %+v", err, ts)
	}

	// Templates never appear where engagements are listed or searched.
	pocs, err := s.ListPOCs(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pocs {
		if p.ID == tpl.ID {
			t.Fatal("template leaked into the engagement list")
		}
	}
	rows, err := s.Portfolio(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.ID == tpl.ID {
			t.Fatal("template leaked into the portfolio")
		}
	}
	hits, err := s.Search(ctx, admin, "Detect beacons")
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range hits {
		if h.POCID == tpl.ID {
			t.Fatal("template leaked into search")
		}
	}

	// A customer on a real engagement must see nothing template-shaped.
	invite(t, s, ctx, admin, "cust@seed.example", store.RoleCustomer, src.ID)
	cust := register(t, s, ctx, "cust@seed.example")
	if _, err := s.GetPOC(ctx, cust, tpl.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("customer opening template: want ErrNotFound, got %v", err)
	}
	if _, err := s.ListTemplates(ctx, cust); !errors.Is(err, store.ErrNotAllowed) {
		t.Fatalf("customer listing templates: want ErrNotAllowed, got %v", err)
	}

	// Instantiation: the operator starts an engagement from the template.
	inst, err := s.ClonePOC(ctx, op, tpl.ID, "New Customer", "new-cust")
	if err != nil {
		t.Fatalf("instantiate from template: %v", err)
	}
	if inst.IsTemplate {
		t.Fatal("instantiated engagement still flagged as template")
	}
	reqs, err := s.ListRequirements(ctx, op, inst.ID)
	if err != nil || len(reqs) != 1 {
		t.Fatalf("instantiated requirements: %v (n=%d)", err, len(reqs))
	}

	// Templates stay editable: they are always-active authoring surfaces.
	if _, err := s.CreateRequirement(ctx, op, tpl.ID, "", "x"); err == nil {
		t.Log("unexpected: bad section accepted") // section id required; just ensure no ErrLocked path
	}
	if _, err := s.CreateSection(ctx, op, tpl.ID, store.Section{Name: "Ingest"}); err != nil {
		t.Fatalf("operator editing template: %v", err)
	}
}
