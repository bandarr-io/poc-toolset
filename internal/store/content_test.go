package store_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/bandarr-io/poc-toolset/internal/store"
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

func TestUseCaseRequirementLinks(t *testing.T) {
	s, ctx, admin, op, _, poc := setupPOC(t)
	sec, _ := s.CreateSection(ctx, op, poc.ID, store.Section{Name: "Search"})
	a, _ := s.CreateRequirement(ctx, op, poc.ID, sec.ID, "Fast search")
	b, _ := s.CreateRequirement(ctx, op, poc.ID, sec.ID, "Correlation")
	uc, err := s.CreateUseCase(ctx, op, poc.ID, store.UseCase{Ref: "4.5", Name: "CSIRT"})
	if err != nil {
		t.Fatal(err)
	}

	t.Run("links round-trip", func(t *testing.T) {
		got, err := s.SetUseCaseRequirements(ctx, op, poc.ID, uc.ID, []string{a.ID, b.ID})
		if err != nil {
			t.Fatal(err)
		}
		if len(got.RequirementIDs) != 2 {
			t.Fatalf("want 2 links, got %v", got.RequirementIDs)
		}
		listed, _ := s.ListUseCases(ctx, op, poc.ID)
		if len(listed[0].RequirementIDs) != 2 {
			t.Fatal("links not visible through ListUseCases")
		}
	})

	t.Run("setting replaces rather than accumulates", func(t *testing.T) {
		got, err := s.SetUseCaseRequirements(ctx, op, poc.ID, uc.ID, []string{a.ID})
		if err != nil {
			t.Fatal(err)
		}
		if len(got.RequirementIDs) != 1 || got.RequirementIDs[0] != a.ID {
			t.Fatalf("replace failed: %v", got.RequirementIDs)
		}
	})

	t.Run("another engagement's requirement is rejected", func(t *testing.T) {
		invite(t, s, ctx, admin, "other-uc@elastic.co", store.RoleOperator, "")
		other := register(t, s, ctx, "other-uc@elastic.co")
		otherPOC, _ := s.CreatePOC(ctx, other, "Other", "other-uc")
		otherSec, _ := s.CreateSection(ctx, other, otherPOC.ID, store.Section{Name: "Theirs"})
		foreign, _ := s.CreateRequirement(ctx, other, otherPOC.ID, otherSec.ID, "Foreign")

		if _, err := s.SetUseCaseRequirements(ctx, op, poc.ID, uc.ID, []string{foreign.ID}); err == nil {
			t.Fatal("a use case linked another engagement's requirement")
		}
	})

	t.Run("deleting a requirement drops the link, not the use case", func(t *testing.T) {
		if _, err := s.SetUseCaseRequirements(ctx, op, poc.ID, uc.ID, []string{a.ID, b.ID}); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteRequirement(ctx, op, poc.ID, b.ID); err != nil {
			t.Fatal(err)
		}
		listed, _ := s.ListUseCases(ctx, op, poc.ID)
		if len(listed) != 1 {
			t.Fatal("use case vanished with its requirement")
		}
		if len(listed[0].RequirementIDs) != 1 {
			t.Fatalf("dangling link survived: %v", listed[0].RequirementIDs)
		}
	})

	t.Run("links travel with a clone", func(t *testing.T) {
		clone, err := s.ClonePOC(ctx, op, poc.ID, "Linked Clone", "linked-clone")
		if err != nil {
			t.Fatal(err)
		}
		ucs, _ := s.ListUseCases(ctx, op, clone.ID)
		if len(ucs) != 1 || len(ucs[0].RequirementIDs) != 1 {
			t.Fatalf("links did not travel: %+v", ucs)
		}
		// And they point at the clone's own requirements, not the source's.
		reqs, _ := s.ListRequirements(ctx, op, clone.ID)
		valid := map[string]bool{}
		for _, r := range reqs {
			valid[r.ID] = true
		}
		for _, rid := range ucs[0].RequirementIDs {
			if !valid[rid] {
				t.Fatal("a cloned link points outside the clone")
			}
		}
	})
}

func TestUseCaseRefHierarchy(t *testing.T) {
	s, ctx, _, op, _, poc := setupPOC(t)

	mk := func(ref, name string) {
		if _, err := s.CreateUseCase(ctx, op, poc.ID, store.UseCase{Ref: ref, Name: name}); err != nil {
			t.Fatal(err)
		}
	}
	// Created deliberately out of order.
	mk("2.0", "Ops")
	mk("1.1.1", "Deep point")
	mk("1.0", "Security")
	mk("4.5", "Legacy orphan")
	mk("1.1", "Sub point")
	mk("1.2", "Second sub")
	mk("10.0", "Tenth") // numeric sort, not string sort: after 4.5, not after 1.x

	ucs, err := s.ListUseCases(ctx, op, poc.ID)
	if err != nil {
		t.Fatal(err)
	}

	var got []string
	for _, uc := range ucs {
		got = append(got, uc.Ref)
	}
	want := []string{"1.0", "1.1", "1.1.1", "1.2", "2.0", "4.5", "10.0"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order wrong: got %v want %v", got, want)
		}
	}

	depths := map[string]int{}
	for _, uc := range ucs {
		depths[uc.Ref] = uc.Depth
	}
	for ref, want := range map[string]int{
		"1.0": 0, "1.1": 1, "1.1.1": 2, "1.2": 1,
		"2.0": 0,
		// No "4.0" exists: the legacy ref stays flat rather than floating
		// indented under nothing.
		"4.5": 0, "10.0": 0,
	} {
		if depths[ref] != want {
			t.Fatalf("depth of %s: got %d want %d (all: %v)", ref, depths[ref], want, depths)
		}
	}
}

func TestConcurrentEditConflict(t *testing.T) {
	s, ctx, _, op, _, poc := setupPOC(t)
	sec, _ := s.CreateSection(ctx, op, poc.ID, store.Section{Name: "Search"})
	r, _ := s.CreateRequirement(ctx, op, poc.ID, sec.ID, "Fast search")

	// Two editors load the same row.
	stale := r.UpdatedAt

	// Editor A saves.
	descA := "A's description"
	updated, err := s.UpdateRequirement(ctx, op, poc.ID, r.ID, store.RequirementInput{
		ExpectedUpdatedAt: &stale, Description: &descA,
	})
	if err != nil {
		t.Fatalf("first conditional update should pass: %v", err)
	}

	t.Run("a stale expectation conflicts instead of clobbering", func(t *testing.T) {
		descB := "B's description, written blind"
		_, err := s.UpdateRequirement(ctx, op, poc.ID, r.ID, store.RequirementInput{
			ExpectedUpdatedAt: &stale, Description: &descB,
		})
		if !errors.Is(err, store.ErrConflict) {
			t.Fatalf("want ErrConflict, got %v", err)
		}
		got, _ := s.GetRequirement(ctx, op, poc.ID, r.ID)
		if got.Description != descA {
			t.Fatalf("B clobbered A: %q", got.Description)
		}
	})

	t.Run("a fresh expectation passes", func(t *testing.T) {
		descB := "B's description, after refreshing"
		fresh := updated.UpdatedAt
		if _, err := s.UpdateRequirement(ctx, op, poc.ID, r.ID, store.RequirementInput{
			ExpectedUpdatedAt: &fresh, Description: &descB,
		}); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("use cases conflict the same way", func(t *testing.T) {
		uc, _ := s.CreateUseCase(ctx, op, poc.ID, store.UseCase{Ref: "1.0", Name: "Story"})
		ucs, _ := s.ListUseCases(ctx, op, poc.ID)
		loaded := ucs[0]
		first := loaded
		first.Name = "Renamed once"
		if _, err := s.UpdateUseCase(ctx, op, poc.ID, uc.ID, first, &loaded.UpdatedAt); err != nil {
			t.Fatal(err)
		}
		second := loaded
		second.Name = "Renamed blind"
		if _, err := s.UpdateUseCase(ctx, op, poc.ID, uc.ID, second, &loaded.UpdatedAt); !errors.Is(err, store.ErrConflict) {
			t.Fatalf("want ErrConflict, got %v", err)
		}
	})
}

func TestUseCaseProseIsSanitized(t *testing.T) {
	s, ctx, _, op, _, poc := setupPOC(t)
	unsafe := `<p>Useful <strong>story</strong>.</p><script>alert("x")</script>`
	uc, err := s.CreateUseCase(ctx, op, poc.ID, store.UseCase{
		Ref: "1.0", Name: "Story",
		ElasticFeatureAlignment: unsafe, POCExample: unsafe, AdditionalNotes: unsafe,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{uc.ElasticFeatureAlignment, uc.POCExample, uc.AdditionalNotes} {
		if strings.Contains(value, "<script") || !strings.Contains(value, "<strong>story</strong>") {
			t.Fatalf("use case prose was not sanitized correctly: %q", value)
		}
	}

	uc.POCExample = `<p>Updated <em>proof</em>.</p><img src=x onerror=alert(1)>`
	updated, err := s.UpdateUseCase(ctx, op, poc.ID, uc.ID, uc, &uc.UpdatedAt)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(updated.POCExample, "<img") || !strings.Contains(updated.POCExample, "<em>proof</em>") {
		t.Fatalf("updated use case prose was not sanitized correctly: %q", updated.POCExample)
	}
}

func TestSearchScoping(t *testing.T) {
	s, ctx, admin, op, cust, poc := setupPOC(t)
	sec, _ := s.CreateSection(ctx, op, poc.ID, store.Section{Name: "Search"})
	r, _ := s.CreateRequirement(ctx, op, poc.ID, sec.ID, "CyberArk correlation")
	notes := "INTERNAL: cyberark pricing is soft"
	if _, err := s.UpdateRequirement(ctx, op, poc.ID, r.ID, store.RequirementInput{
		ElasticOnlyNotes: &notes,
	}); err != nil {
		t.Fatal(err)
	}

	// A second engagement the operator cannot see.
	invite(t, s, ctx, admin, "elsewhere@elastic.co", store.RoleOperator, "")
	other := register(t, s, ctx, "elsewhere@elastic.co")
	otherPOC, _ := s.CreatePOC(ctx, other, "Other Corp", "other-search")
	otherSec, _ := s.CreateSection(ctx, other, otherPOC.ID, store.Section{Name: "S"})
	if _, err := s.CreateRequirement(ctx, other, otherPOC.ID, otherSec.ID, "CyberArk elsewhere"); err != nil {
		t.Fatal(err)
	}

	t.Run("staff find matches in their engagements only", func(t *testing.T) {
		hits, err := s.Search(ctx, op, "cyberark")
		if err != nil {
			t.Fatal(err)
		}
		if len(hits) != 1 || hits[0].Title != "CyberArk correlation" {
			t.Fatalf("op hits: %+v", hits)
		}
	})

	t.Run("admins see across engagements", func(t *testing.T) {
		hits, err := s.Search(ctx, admin, "cyberark")
		if err != nil {
			t.Fatal(err)
		}
		if len(hits) != 2 {
			t.Fatalf("admin should see both: %+v", hits)
		}
	})

	t.Run("internal notes match for staff, never for customers", func(t *testing.T) {
		hits, _ := s.Search(ctx, op, "pricing is soft")
		if len(hits) != 1 {
			t.Fatalf("staff should match notes: %+v", hits)
		}
		hits, _ = s.Search(ctx, cust, "pricing is soft")
		if len(hits) != 0 {
			t.Fatalf("a customer probed internal notes: %+v", hits)
		}
	})

	t.Run("short queries return nothing rather than everything", func(t *testing.T) {
		hits, err := s.Search(ctx, op, "c")
		if err != nil || len(hits) != 0 {
			t.Fatalf("short query: %v %d", err, len(hits))
		}
	})
}

func TestRequirementOrderWithinSection(t *testing.T) {
	s, ctx, _, op, _, poc := setupPOC(t)
	sec, err := s.CreateSection(ctx, op, poc.ID, store.Section{Name: "Search"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.CreateSection(ctx, op, poc.ID, store.Section{Name: "Other"})
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, name := range []string{"Alpha", "Bravo", "Charlie"} {
		r, err := s.CreateRequirement(ctx, op, poc.ID, sec.ID, name)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, r.ID)
	}
	if _, err := s.CreateRequirement(ctx, op, poc.ID, other.ID, "Stay put"); err != nil {
		t.Fatal(err)
	}

	// Bravo first, then Alpha, then Charlie — the other section is untouched.
	for i, id := range []string{ids[1], ids[0], ids[2]} {
		pos := i
		if _, err := s.UpdateRequirement(ctx, op, poc.ID, id, store.RequirementInput{Position: &pos}); err != nil {
			t.Fatal(err)
		}
	}

	list, err := s.ListRequirements(ctx, op, poc.ID)
	if err != nil {
		t.Fatal(err)
	}
	var inSec, inOther []string
	for _, r := range list {
		switch r.SectionID {
		case sec.ID:
			inSec = append(inSec, r.Capability)
		case other.ID:
			inOther = append(inOther, r.Capability)
		}
	}
	if len(inSec) != 3 || inSec[0] != "Bravo" || inSec[1] != "Alpha" || inSec[2] != "Charlie" {
		t.Fatalf("section order: %v", inSec)
	}
	if len(inOther) != 1 || inOther[0] != "Stay put" {
		t.Fatalf("other section moved: %v", inOther)
	}
}
