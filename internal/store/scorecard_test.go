package store_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/bandarr-io/poc-toolset/internal/store"
)

func TestScorecardIsComputedFromRows(t *testing.T) {
	s, ctx, _, op, cust, poc := setupPOC(t)

	sec, _ := s.CreateSection(ctx, op, poc.ID, store.Section{Name: "Search", Position: 0})
	sec2, _ := s.CreateSection(ctx, op, poc.ID, store.Section{Name: "Alerting", Position: 1})

	mk := func(section, cap string) store.Requirement {
		r, err := s.CreateRequirement(ctx, op, poc.ID, section, cap)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	set := func(id string, in store.RequirementInput) {
		if _, err := s.UpdateRequirement(ctx, op, poc.ID, id, in); err != nil {
			t.Fatal(err)
		}
	}
	str := func(v string) *string { return &v }
	yes := true

	a := mk(sec.ID, "Fast search")
	b := mk(sec.ID, "Correlation")
	c := mk(sec2.ID, "Threshold alerting")

	set(a.ID, store.RequirementInput{Fit: str("meets"), IsUniversal: &yes,
		DemonstratedOn: str("2026-08-01"), Priority: str("critical")})
	set(b.ID, store.RequirementInput{Fit: str("meets"), IsUniversal: &yes, Priority: str("critical")})
	set(c.ID, store.RequirementInput{Fit: str("partial"), Priority: str("high")})

	if _, err := s.ConfirmRequirement(ctx, cust, poc.ID, a.ID, "confirmed"); err != nil {
		t.Fatal(err)
	}

	sc, err := s.Scorecard(ctx, op, poc.ID)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("totals", func(t *testing.T) {
		if sc.Total != 3 || sc.FitMeets != 2 || sc.Demonstrated != 1 || sc.Confirmed != 1 {
			t.Fatalf("got total=%d meets=%d shown=%d confirmed=%d", sc.Total, sc.FitMeets, sc.Demonstrated, sc.Confirmed)
		}
	})

	t.Run("fit is counted separately from demonstrated and confirmed", func(t *testing.T) {
		// Two requirements say Elastic meets them; only one was shown; only one
		// was confirmed. Conflating these is the spreadsheet bug.
		if sc.FitMeets == sc.Demonstrated || sc.FitMeets == sc.Confirmed {
			t.Fatal("fit, demonstrated, and confirmed collapsed into the same count")
		}
	})

	t.Run("sections carry their own counts and stay ordered", func(t *testing.T) {
		if len(sc.Sections) != 2 {
			t.Fatalf("want 2 sections, got %d", len(sc.Sections))
		}
		if sc.Sections[0].Name != "Search" || sc.Sections[0].Total != 2 {
			t.Fatalf("first section wrong: %+v", sc.Sections[0])
		}
		if sc.Sections[1].Total != 1 {
			t.Fatalf("second section wrong: %+v", sc.Sections[1])
		}
	})

	t.Run("an empty section still appears, with zeroes", func(t *testing.T) {
		empty, _ := s.CreateSection(ctx, op, poc.ID, store.Section{Name: "Governance", Position: 9})
		sc2, err := s.Scorecard(ctx, op, poc.ID)
		if err != nil {
			t.Fatal(err)
		}
		var found bool
		for _, sec := range sc2.Sections {
			if sec.SectionID == empty.ID {
				found = true
				if sec.Total != 0 {
					t.Fatalf("empty section reported %d requirements", sec.Total)
				}
			}
		}
		if !found {
			t.Fatal("a section with no requirements vanished from the scorecard")
		}
	})

	t.Run("priority counts", func(t *testing.T) {
		if sc.ByPriority["critical"] != 2 || sc.ByPriority["high"] != 1 {
			t.Fatalf("priority counts wrong: %v", sc.ByPriority)
		}
	})
}

func TestVerdictFollowsTheUniversalRequirements(t *testing.T) {
	s, ctx, _, op, cust, poc := setupPOC(t)
	sec, _ := s.CreateSection(ctx, op, poc.ID, store.Section{Name: "Search"})
	str := func(v string) *string { return &v }
	yes := true

	scored := func() store.Scorecard {
		sc, err := s.Scorecard(ctx, op, poc.ID)
		if err != nil {
			t.Fatal(err)
		}
		return sc
	}

	t.Run("no universal requirements means no bar to judge against", func(t *testing.T) {
		if v := scored().Verdict; v != "undefined" {
			t.Fatalf("want undefined, got %q", v)
		}
	})

	a, _ := s.CreateRequirement(ctx, op, poc.ID, sec.ID, "Multi-source ingestion")
	b, _ := s.CreateRequirement(ctx, op, poc.ID, sec.ID, "Fast search")
	for _, r := range []string{a.ID, b.ID} {
		if _, err := s.UpdateRequirement(ctx, op, poc.ID, r, store.RequirementInput{IsUniversal: &yes}); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("unconfirmed universals leave it open", func(t *testing.T) {
		if v := scored().Verdict; v != "pending" {
			t.Fatalf("want pending, got %q", v)
		}
	})

	t.Run("all confirmed passes", func(t *testing.T) {
		for _, r := range []string{a.ID, b.ID} {
			if _, err := s.ConfirmRequirement(ctx, cust, poc.ID, r, "confirmed"); err != nil {
				t.Fatal(err)
			}
		}
		if v := scored().Verdict; v != "pass" {
			t.Fatalf("want pass, got %q", v)
		}
	})

	t.Run("one rejection fails it, even with the rest confirmed", func(t *testing.T) {
		if _, err := s.ConfirmRequirement(ctx, cust, poc.ID, b.ID, "rejected"); err != nil {
			t.Fatal(err)
		}
		if v := scored().Verdict; v != "fail" {
			t.Fatalf("want fail, got %q", v)
		}
	})

	t.Run("a non-universal rejection does not fail the engagement", func(t *testing.T) {
		// Reset the universal rows, then reject an ordinary one.
		for _, r := range []string{a.ID, b.ID} {
			if _, err := s.ConfirmRequirement(ctx, cust, poc.ID, r, "confirmed"); err != nil {
				t.Fatal(err)
			}
		}
		c, _ := s.CreateRequirement(ctx, op, poc.ID, sec.ID, "Nice to have")
		if _, err := s.ConfirmRequirement(ctx, cust, poc.ID, c.ID, "rejected"); err != nil {
			t.Fatal(err)
		}
		if v := scored().Verdict; v != "pass" {
			t.Fatalf("a non-universal rejection changed the verdict to %q", v)
		}
	})
	_ = str
}

func TestComments(t *testing.T) {
	s, ctx, admin, op, cust, poc := setupPOC(t)
	sec, _ := s.CreateSection(ctx, op, poc.ID, store.Section{Name: "Search"})
	req, _ := s.CreateRequirement(ctx, op, poc.ID, sec.ID, "Fast search")

	t.Run("customers can comment", func(t *testing.T) {
		c, err := s.AddComment(ctx, cust, poc.ID, req.ID, "", "We would need this under 200ms.")
		if err != nil {
			t.Fatal(err)
		}
		if c.AuthorEmail != cust.Email {
			t.Fatalf("author not recorded: %+v", c)
		}
	})

	t.Run("rich comments are sanitized", func(t *testing.T) {
		c, err := s.AddComment(ctx, cust, poc.ID, req.ID, "",
			`<p>See the <strong>result</strong>.</p><script>alert("x")</script>`)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(c.Body, "<script") || !strings.Contains(c.Body, "<strong>result</strong>") {
			t.Fatalf("comment was not sanitized correctly: %q", c.Body)
		}
	})

	t.Run("both sides see the whole thread", func(t *testing.T) {
		if _, err := s.AddComment(ctx, op, poc.ID, req.ID, "", "Agreed, we will show p95."); err != nil {
			t.Fatal(err)
		}
		for _, viewer := range []store.User{op, cust, admin} {
			cs, err := s.ListComments(ctx, viewer, poc.ID, req.ID, "")
			if err != nil {
				t.Fatal(err)
			}
			if len(cs) != 3 {
				t.Fatalf("%s saw %d comments, want 3", viewer.Role, len(cs))
			}
		}
	})

	t.Run("empty comments are refused", func(t *testing.T) {
		if _, err := s.AddComment(ctx, op, poc.ID, req.ID, "", "   "); err == nil {
			t.Fatal("empty comment accepted")
		}
		if _, err := s.AddComment(ctx, op, poc.ID, req.ID, "", "<p><br></p>"); err == nil {
			t.Fatal("empty rich-text comment accepted")
		}
	})

	t.Run("an operator cannot delete the customer's comment", func(t *testing.T) {
		c, _ := s.AddComment(ctx, cust, poc.ID, req.ID, "", "Please keep this.")
		if err := s.DeleteComment(ctx, op, poc.ID, c.ID); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("operator deleted a customer comment: %v", err)
		}
		// The author can.
		if err := s.DeleteComment(ctx, cust, poc.ID, c.ID); err != nil {
			t.Fatalf("author could not delete their own comment: %v", err)
		}
	})

	t.Run("an admin can delete any comment", func(t *testing.T) {
		c, _ := s.AddComment(ctx, cust, poc.ID, req.ID, "", "Admin will remove this.")
		if err := s.DeleteComment(ctx, admin, poc.ID, c.ID); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("comments are scoped to the engagement", func(t *testing.T) {
		invite(t, s, ctx, admin, "outsider@elastic.co", store.RoleOperator, "")
		outsider := register(t, s, ctx, "outsider@elastic.co")
		if _, err := s.ListComments(ctx, outsider, poc.ID, req.ID, ""); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("outsider read the thread: %v", err)
		}
	})
}

// TestExceedsCountsAsMeets: "exceeds" is a valid fit, and every "Elastic
// meets" count includes it, overall and per section.
func TestExceedsCountsAsMeets(t *testing.T) {
	s, ctx := testStore(t)
	admin := newAdmin(t, s, ctx, "admin@elastic.co")
	poc, err := s.CreatePOC(ctx, admin, "Hooli", "hooli-exceeds")
	if err != nil {
		t.Fatal(err)
	}
	sec, _ := s.CreateSection(ctx, admin, poc.ID, store.Section{Name: "Search"})
	for _, fit := range []string{"exceeds", "meets", "partial"} {
		r, err := s.CreateRequirement(ctx, admin, poc.ID, sec.ID, "capability "+fit)
		if err != nil {
			t.Fatal(err)
		}
		f := fit
		if _, err := s.UpdateRequirement(ctx, admin, poc.ID, r.ID, store.RequirementInput{Fit: &f}); err != nil {
			t.Fatalf("set fit %s: %v", fit, err)
		}
	}
	sc, err := s.Scorecard(ctx, admin, poc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if sc.FitMeets != 2 || sc.Sections[0].FitMeets != 2 {
		t.Fatalf("meets or exceeds: want 2 overall and in the section, got %d and %d", sc.FitMeets, sc.Sections[0].FitMeets)
	}
	bogus := "spectacular"
	r, _ := s.CreateRequirement(ctx, admin, poc.ID, sec.ID, "capability bogus")
	if _, err := s.UpdateRequirement(ctx, admin, poc.ID, r.ID, store.RequirementInput{Fit: &bogus}); err == nil {
		t.Fatal("an unknown fit was accepted")
	}
}
