package store_test

import (
	"errors"
	"testing"

	"github.com/bandarr-io/poc-toolset/internal/store"
)

// buildRichPOC produces an engagement with the full shape plus engagement-specific
// state, so a clone can be checked for what it keeps and what it drops.
func buildRichPOC(t *testing.T) (*store.Store, testCtx, store.User, store.User, store.POC, store.Requirement) {
	t.Helper()
	s, ctx, _, op, cust, poc := setupPOC(t)

	for _, code := range []string{"SA", "CS"} {
		if _, err := s.CreateTeam(ctx, op, poc.ID, store.Team{Code: code, Name: code + " team"}); err != nil {
			t.Fatal(err)
		}
	}
	sec, _ := s.CreateSection(ctx, op, poc.ID, store.Section{Name: "Search & Investigation", Position: 1})
	if _, err := s.CreateSection(ctx, op, poc.ID, store.Section{Name: "Alerting", Position: 2}); err != nil {
		t.Fatal(err)
	}

	r, err := s.CreateRequirement(ctx, op, poc.ID, sec.ID, "Fast enterprise search")
	if err != nil {
		t.Fatal(err)
	}
	yes := true
	codes := []string{"SA", "CS"}
	if _, err := s.UpdateRequirement(ctx, op, poc.ID, r.ID, store.RequirementInput{
		Description:      str("Elasticsearch returns in sub-second at this scale."),
		ElasticOnlyNotes: str("INTERNAL: they have not seen our latency numbers yet"),
		DemoPlan:         str("Show p95 across 2TB"),
		Fit:              str("meets"),
		Priority:         str("critical"),
		IsUniversal:      &yes,
		DemonstratedOn:   str("2026-08-12"),
		ReviewedInternal: &yes,
		TeamCodes:        &codes,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfirmRequirement(ctx, cust, poc.ID, r.ID, "confirmed"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateUseCase(ctx, op, poc.ID, store.UseCase{
		Ref: "4.5", Name: "CSIRT", ElasticFeatureAlignment: "Attack Discovery groups related alerts.",
		POCExample: "Generate four alerts and show the grouping.",
	}); err != nil {
		t.Fatal(err)
	}
	// Engagement history that must not travel.
	if _, err := s.CreateMeeting(ctx, op, poc.ID, "Kickoff", "demo"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateActionItem(ctx, op, poc.ID, "Open the firewall"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddComment(ctx, cust, poc.ID, r.ID, "", "Looks good to us."); err != nil {
		t.Fatal(err)
	}
	return s, ctx, op, cust, poc, r
}

func TestClonePOC(t *testing.T) {
	s, ctx, op, _, poc, _ := buildRichPOC(t)

	clone, err := s.ClonePOC(ctx, op, poc.ID, "Booz Allen", "booz-allen")
	if err != nil {
		t.Fatalf("clone: %v", err)
	}

	t.Run("shape carries over", func(t *testing.T) {
		teams, _ := s.ListTeams(ctx, op, clone.ID)
		secs, _ := s.ListSections(ctx, op, clone.ID)
		reqs, _ := s.ListRequirements(ctx, op, clone.ID)
		ucs, _ := s.ListUseCases(ctx, op, clone.ID)
		if len(teams) != 2 || len(secs) != 2 || len(reqs) != 1 || len(ucs) != 1 {
			t.Fatalf("teams=%d sections=%d reqs=%d usecases=%d", len(teams), len(secs), len(reqs), len(ucs))
		}
	})

	reqs, _ := s.ListRequirements(ctx, op, clone.ID)
	got := reqs[0]

	t.Run("product facts travel", func(t *testing.T) {
		// "Elastic meets this" is true regardless of customer, so it carries.
		if got.Fit != "meets" || got.Priority != "critical" || !got.IsUniversal {
			t.Fatalf("product facts lost: %+v", got)
		}
		if got.Description == "" || got.DemoPlan == "" {
			t.Fatal("description or demo plan lost")
		}
		if len(got.TeamCodes) != 2 {
			t.Fatalf("team links lost: %v", got.TeamCodes)
		}
	})

	t.Run("engagement facts are cleared", func(t *testing.T) {
		if got.DemonstratedOn.Valid {
			t.Fatal("a demonstration date travelled to the clone")
		}
		if got.CustomerConfirmation != "pending" || got.ConfirmedAt.Valid {
			t.Fatalf("a customer confirmation travelled: %s", got.CustomerConfirmation)
		}
		if got.ReviewedInternal {
			t.Fatal("reviewed_internal travelled")
		}
	})

	t.Run("internal notes never travel", func(t *testing.T) {
		// These concern one customer's situation. Carrying them to the next
		// engagement would be a leak waiting to happen.
		if got.ElasticOnlyNotes != "" {
			t.Fatalf("elastic-only notes travelled: %q", got.ElasticOnlyNotes)
		}
	})

	t.Run("engagement history does not travel", func(t *testing.T) {
		demos, _ := s.ListMeetings(ctx, op, clone.ID)
		items, _ := s.ListActionItems(ctx, op, clone.ID)
		comments, _ := s.ListComments(ctx, op, clone.ID, "", "")
		if len(demos) != 0 || len(items) != 0 || len(comments) != 0 {
			t.Fatalf("history travelled: demos=%d items=%d comments=%d", len(demos), len(items), len(comments))
		}
	})

	t.Run("the source is untouched", func(t *testing.T) {
		src, _ := s.ListRequirements(ctx, op, poc.ID)
		if src[0].CustomerConfirmation != "confirmed" || !src[0].DemonstratedOn.Valid {
			t.Fatal("cloning modified the source engagement")
		}
	})

	t.Run("customers cannot clone", func(t *testing.T) {
		_, _, _, cust, poc2, _ := buildRichPOC(t)
		if _, err := s.ClonePOC(ctx, cust, poc2.ID, "Nope", "nope"); !errors.Is(err, store.ErrNotAllowed) {
			t.Fatalf("want ErrNotAllowed, got %v", err)
		}
	})
}

func TestCloneRequiresAccessToTheSource(t *testing.T) {
	s, ctx, admin, op, _, poc := setupPOC(t)
	_ = op
	invite(t, s, ctx, admin, "stranger@elastic.co", store.RoleOperator, "")
	stranger := register(t, s, ctx, "stranger@elastic.co")

	if _, err := s.ClonePOC(ctx, stranger, poc.ID, "Stolen", "stolen"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("an operator cloned an engagement they cannot see: %v", err)
	}
}

func TestCatalog(t *testing.T) {
	s, ctx, op, cust, poc, req := buildRichPOC(t)

	entry, err := s.AddRequirementToCatalog(ctx, op, poc.ID, req.ID)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("promoting keeps the reusable parts", func(t *testing.T) {
		if entry.Title != "Fast enterprise search" || entry.Fit != "meets" || entry.DemoPlan == "" {
			t.Fatalf("catalog entry incomplete: %+v", entry)
		}
		if entry.SectionHint != "Search & Investigation" {
			t.Fatalf("section hint wrong: %q", entry.SectionHint)
		}
	})

	t.Run("internal notes are never promoted", func(t *testing.T) {
		// The catalog is shared across customers. One customer's internal notes
		// must not be reachable from another's engagement.
		if entry.Description == "" {
			t.Fatal("description should have been promoted")
		}
		for _, field := range []string{entry.Title, entry.Description, entry.DemoPlan} {
			if field == "INTERNAL: they have not seen our latency numbers yet" {
				t.Fatal("internal notes leaked into the catalog")
			}
		}
	})

	t.Run("customers cannot read the catalog", func(t *testing.T) {
		if _, err := s.ListCatalog(ctx, cust, ""); !errors.Is(err, store.ErrNotAllowed) {
			t.Fatalf("a customer read the shared library: %v", err)
		}
	})

	t.Run("customers cannot promote into it", func(t *testing.T) {
		if _, err := s.AddRequirementToCatalog(ctx, cust, poc.ID, req.ID); !errors.Is(err, store.ErrNotAllowed) {
			t.Fatalf("want ErrNotAllowed, got %v", err)
		}
	})

	t.Run("inserting into another engagement works and counts usage", func(t *testing.T) {
		target, err := s.CreatePOC(ctx, op, "Next Customer", "next-customer")
		if err != nil {
			t.Fatal(err)
		}
		sec, _ := s.CreateSection(ctx, op, target.ID, store.Section{Name: "Search"})

		if err := s.InsertFromCatalog(ctx, op, target.ID, entry.ID, sec.ID); err != nil {
			t.Fatal(err)
		}
		reqs, _ := s.ListRequirements(ctx, op, target.ID)
		if len(reqs) != 1 || reqs[0].Capability != "Fast enterprise search" {
			t.Fatalf("insert did not land: %+v", reqs)
		}
		if reqs[0].Fit != "meets" {
			t.Fatal("fit did not come across from the catalog")
		}
		// Inserted rows start with no engagement state of their own.
		if reqs[0].DemonstratedOn.Valid || reqs[0].CustomerConfirmation != "pending" {
			t.Fatal("inserted requirement arrived with engagement state")
		}

		entries, _ := s.ListCatalog(ctx, op, "")
		for _, e := range entries {
			if e.ID == entry.ID && e.TimesUsed != 1 {
				t.Fatalf("usage count not incremented: %d", e.TimesUsed)
			}
		}
	})

	t.Run("a requirement insert needs a section", func(t *testing.T) {
		target, _ := s.CreatePOC(ctx, op, "No Sections", "no-sections")
		if err := s.InsertFromCatalog(ctx, op, target.ID, entry.ID, ""); err == nil {
			t.Fatal("inserted a requirement with no section")
		}
	})

	t.Run("use cases can be promoted and inserted without a section", func(t *testing.T) {
		ucs, _ := s.ListUseCases(ctx, op, poc.ID)
		ucEntry, err := s.AddUseCaseToCatalog(ctx, op, poc.ID, ucs[0].ID)
		if err != nil {
			t.Fatal(err)
		}
		target, _ := s.CreatePOC(ctx, op, "Use Case Target", "uc-target")
		if err := s.InsertFromCatalog(ctx, op, target.ID, ucEntry.ID, ""); err != nil {
			t.Fatal(err)
		}
		got, _ := s.ListUseCases(ctx, op, target.ID)
		if len(got) != 1 || got[0].Name != "CSIRT" {
			t.Fatalf("use case insert failed: %+v", got)
		}
	})

	t.Run("filtering by kind", func(t *testing.T) {
		reqs, _ := s.ListCatalog(ctx, op, "requirement")
		for _, e := range reqs {
			if e.Kind != "requirement" {
				t.Fatalf("kind filter leaked %s", e.Kind)
			}
		}
		if _, err := s.ListCatalog(ctx, op, "nonsense"); err == nil {
			t.Fatal("invalid kind accepted")
		}
	})
}
