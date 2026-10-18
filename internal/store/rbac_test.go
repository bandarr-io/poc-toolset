package store_test

import (
	"errors"
	"testing"

	"github.com/bandarr-io/poc-toolset/internal/store"
)

// TestEngagementRoles is the acceptance test for granular access. Each role
// gets exactly the powers it is named for and none of the next one's.
func TestEngagementRoles(t *testing.T) {
	s, ctx := testStore(t)
	admin := newAdmin(t, s, ctx, "admin@elastic.co")

	poc, err := s.CreatePOC(ctx, admin, "Globex", "globex-rbac")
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

	mk := func(email string, role store.Role) store.User {
		invite(t, s, ctx, admin, email, role, "")
		return register(t, s, ctx, email)
	}
	owner := mk("owner@elastic.co", store.RoleOperator)
	contrib := mk("contrib@elastic.co", store.RoleOperator)
	observer := mk("observer@elastic.co", store.RoleOperator)
	leadership := mk("leader@elastic.co", store.RoleViewer)

	for u, role := range map[store.User]store.MembershipRole{
		owner:    store.MemOwner,
		contrib:  store.MemContributor,
		observer: store.MemObserver,
	} {
		if err := s.AddMemberAs(ctx, admin, poc.ID, u.ID, role); err != nil {
			t.Fatalf("add %s as %s: %v", u.Email, role, err)
		}
	}

	fit := "meets"
	edit := func(u store.User) error {
		_, err := s.UpdateRequirement(ctx, u, poc.ID, req.ID, store.RequirementInput{Fit: &fit})
		return err
	}
	administer := func(u store.User) error {
		_, err := s.SetPOCStatus(ctx, u, poc.ID, "active")
		return err
	}

	// Owner: everything.
	if err := edit(owner); err != nil {
		t.Fatalf("owner cannot edit: %v", err)
	}
	if err := administer(owner); err != nil {
		t.Fatalf("owner cannot administer: %v", err)
	}

	// Contributor: edits content, does not administer the engagement.
	if err := edit(contrib); err != nil {
		t.Fatalf("contributor cannot edit: %v", err)
	}
	if err := administer(contrib); !errors.Is(err, store.ErrNotAllowed) {
		t.Fatalf("contributor administered the engagement: %v", err)
	}
	if err := s.AddMemberAs(ctx, contrib, poc.ID, observer.ID, store.MemOwner); !errors.Is(err, store.ErrNotAllowed) {
		t.Fatalf("contributor changed membership: %v", err)
	}

	// Observer: reads everything including internal notes, writes nothing.
	if _, err := s.ListRequirements(ctx, observer, poc.ID); err != nil {
		t.Fatalf("observer cannot read: %v", err)
	}
	if err := edit(observer); !errors.Is(err, store.ErrNotAllowed) {
		t.Fatalf("observer edited content: %v", err)
	}
	if err := administer(observer); !errors.Is(err, store.ErrNotAllowed) {
		t.Fatalf("observer administered: %v", err)
	}

	// Read-only staff (leadership): sees every engagement without membership,
	// and cannot change or create anything anywhere.
	if _, err := s.GetPOC(ctx, leadership, poc.ID); err != nil {
		t.Fatalf("read-only staff cannot see the engagement: %v", err)
	}
	if _, err := s.InsightsFor(ctx, leadership); err != nil {
		t.Fatalf("read-only staff cannot see insights: %v", err)
	}
	if err := edit(leadership); !errors.Is(err, store.ErrNotAllowed) {
		t.Fatalf("read-only staff edited content: %v", err)
	}
	if _, err := s.CreatePOC(ctx, leadership, "Nope", "nope-rbac"); !errors.Is(err, store.ErrNotAllowed) {
		t.Fatalf("read-only staff created an engagement: %v", err)
	}
	// The library is a staff surface, so read-only staff browse it, but they
	// add nothing to it and remove nothing from it.
	entry, err := s.AddRequirementToCatalog(ctx, admin, poc.ID, req.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ListCatalog(ctx, leadership, ""); err != nil {
		t.Fatalf("read-only staff cannot browse the library: %v", err)
	}
	if _, err := s.AddRequirementToCatalog(ctx, leadership, poc.ID, req.ID); !errors.Is(err, store.ErrNotAllowed) {
		t.Fatalf("read-only staff promoted to the library: %v", err)
	}
	if err := s.DeleteCatalogEntry(ctx, leadership, entry.ID); !errors.Is(err, store.ErrNotAllowed) {
		t.Fatalf("read-only staff deleted a library entry: %v", err)
	}
	if err := s.AddMemberAs(ctx, admin, poc.ID, leadership.ID, store.MemContributor); err == nil {
		t.Fatal("read-only staff was given an editing membership")
	}
	if err := s.AddMemberAs(ctx, admin, poc.ID, leadership.ID, store.MemObserver); err != nil {
		t.Fatalf("read-only staff could not be added as observer: %v", err)
	}

	// Customers: only a signatory may confirm or sign.
	invite(t, s, ctx, admin, "signer@globex.example", store.RoleCustomer, poc.ID)
	signer := register(t, s, ctx, "signer@globex.example")
	invite(t, s, ctx, admin, "reader@globex.example", store.RoleCustomer, poc.ID)
	reader := register(t, s, ctx, "reader@globex.example")
	if err := s.SetMemberRole(ctx, admin, poc.ID, reader.ID, store.MemViewer); err != nil {
		t.Fatalf("demote customer to viewer: %v", err)
	}

	if _, err := s.ConfirmRequirement(ctx, signer, poc.ID, req.ID, "confirmed"); err != nil {
		t.Fatalf("signatory cannot confirm: %v", err)
	}
	if _, err := s.ConfirmRequirement(ctx, reader, poc.ID, req.ID, "rejected"); !errors.Is(err, store.ErrNotAllowed) {
		t.Fatalf("customer viewer confirmed a requirement: %v", err)
	}
	if _, err := s.AddComment(ctx, reader, poc.ID, req.ID, "", "a question"); err != nil {
		t.Fatalf("customer viewer cannot comment: %v", err)
	}
	// Staff still cannot confirm, whatever their engagement role.
	if _, err := s.ConfirmRequirement(ctx, owner, poc.ID, req.ID, "confirmed"); !errors.Is(err, store.ErrNotAllowed) {
		t.Fatalf("staff owner confirmed on the customer's behalf: %v", err)
	}

	// Sign-off follows the same rule.
	rep, err := s.SaveReport(ctx, admin, poc.ID, "pass", []byte("%PDF-fake"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SignReport(ctx, reader, poc.ID, rep.ID, "Reader", ""); !errors.Is(err, store.ErrNotAllowed) {
		t.Fatalf("customer viewer signed the report: %v", err)
	}
	if _, err := s.SignReport(ctx, signer, poc.ID, rep.ID, "Signer", ""); err != nil {
		t.Fatalf("signatory cannot sign: %v", err)
	}

	// Side mismatches are refused in both directions.
	if err := s.SetMemberRole(ctx, admin, poc.ID, signer.ID, store.MemContributor); err == nil {
		t.Fatal("a customer was made a contributor")
	}
	if err := s.SetMemberRole(ctx, admin, poc.ID, contrib.ID, store.MemSignatory); err == nil {
		t.Fatal("a staff member was given signing authority")
	}

	// The last owner cannot be demoted. Creating an engagement makes you one,
	// so admin holds an owner membership too: demote that first (legal, since
	// owner@ still owns), then prove the survivor is protected.
	if err := s.SetMemberRole(ctx, admin, poc.ID, admin.ID, store.MemContributor); err != nil {
		t.Fatalf("demoting one of two owners should work: %v", err)
	}
	if err := s.SetMemberRole(ctx, admin, poc.ID, owner.ID, store.MemContributor); err == nil {
		t.Fatal("the last owner was demoted, leaving an engagement nobody can administer")
	}
	// Promoting somebody else first makes the demotion legal again.
	if err := s.SetMemberRole(ctx, admin, poc.ID, contrib.ID, store.MemOwner); err != nil {
		t.Fatal(err)
	}
	if err := s.SetMemberRole(ctx, admin, poc.ID, owner.ID, store.MemContributor); err != nil {
		t.Fatalf("demotion should be legal once another owner exists: %v", err)
	}
}

// TestRenameEngagement: renaming is administrative, like status. Owners and
// admins may; contributors and customers may not; it stays legal after close.
func TestRenameEngagement(t *testing.T) {
	s, ctx := testStore(t)
	admin := newAdmin(t, s, ctx, "admin@elastic.co")
	poc, err := s.CreatePOC(ctx, admin, "Initech", "initech-rename")
	if err != nil {
		t.Fatal(err)
	}
	invite(t, s, ctx, admin, "owner@elastic.co", store.RoleOperator, "")
	owner := register(t, s, ctx, "owner@elastic.co")
	invite(t, s, ctx, admin, "contrib@elastic.co", store.RoleOperator, "")
	contrib := register(t, s, ctx, "contrib@elastic.co")
	if err := s.AddMemberAs(ctx, admin, poc.ID, owner.ID, store.MemOwner); err != nil {
		t.Fatal(err)
	}
	if err := s.AddMemberAs(ctx, admin, poc.ID, contrib.ID, store.MemContributor); err != nil {
		t.Fatal(err)
	}
	invite(t, s, ctx, admin, "cust@initech.example", store.RoleCustomer, poc.ID)
	cust := register(t, s, ctx, "cust@initech.example")

	p, err := s.RenamePOC(ctx, owner, poc.ID, "  Initech Federal  ")
	if err != nil || p.CustomerName != "Initech Federal" {
		t.Fatalf("owner rename: %v %q", err, p.CustomerName)
	}
	if p.Slug != "initech-rename" {
		t.Fatalf("rename changed the slug: %q", p.Slug)
	}
	if _, err := s.RenamePOC(ctx, contrib, poc.ID, "Nope"); !errors.Is(err, store.ErrNotAllowed) {
		t.Fatalf("contributor renamed the engagement: %v", err)
	}
	if _, err := s.RenamePOC(ctx, cust, poc.ID, "Nope"); !errors.Is(err, store.ErrNotAllowed) {
		t.Fatalf("customer renamed the engagement: %v", err)
	}
	if _, err := s.RenamePOC(ctx, owner, poc.ID, "   "); err == nil {
		t.Fatal("an empty name was accepted")
	}
	if _, err := s.SetPOCStatus(ctx, admin, poc.ID, "closed"); err != nil {
		t.Fatal(err)
	}
	if p, err := s.RenamePOC(ctx, owner, poc.ID, "Initech (closed)"); err != nil || p.CustomerName != "Initech (closed)" {
		t.Fatalf("rename after close: %v", err)
	}
}
