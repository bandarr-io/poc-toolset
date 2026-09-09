package store_test

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/bandarr-io/poc-toolset/internal/blob"
	"github.com/bandarr-io/poc-toolset/internal/store"
)

func TestEvidence(t *testing.T) {
	s, ctx, admin, op, cust, poc := setupPOC(t)
	bs := blob.NewMemory()
	sec, _ := s.CreateSection(ctx, op, poc.ID, store.Section{Name: "Search"})
	req, _ := s.CreateRequirement(ctx, op, poc.ID, sec.ID, "Fast search")

	up := func(u store.User, in store.EvidenceInput, body string) (store.Evidence, error) {
		in.Size = int64(len(body))
		return s.CreateEvidence(ctx, u, bs, poc.ID, in, strings.NewReader(body))
	}

	t.Run("staff upload lands bytes and metadata", func(t *testing.T) {
		e, err := up(op, store.EvidenceInput{
			Filename: "latency.png", ContentType: "image/png", RequirementID: req.ID,
		}, "fake-png-bytes")
		if err != nil {
			t.Fatal(err)
		}
		if e.SHA256 == "" || e.Bytes != int64(len("fake-png-bytes")) {
			t.Fatalf("metadata incomplete: %+v", e)
		}
		if bs.Len() != 1 {
			t.Fatalf("object store holds %d objects", bs.Len())
		}
	})

	t.Run("customers can list and open", func(t *testing.T) {
		list, err := s.ListEvidence(ctx, cust, poc.ID, req.ID, "", "")
		if err != nil || len(list) != 1 {
			t.Fatalf("customer list: %v n=%d", err, len(list))
		}
		_, rc, err := s.OpenEvidence(ctx, cust, bs, poc.ID, list[0].ID)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		if string(b) != "fake-png-bytes" {
			t.Fatalf("bytes wrong: %q", b)
		}
	})

	t.Run("customers cannot upload or delete", func(t *testing.T) {
		if _, err := up(cust, store.EvidenceInput{Filename: "x.png", ContentType: "image/png"}, "x"); !errors.Is(err, store.ErrNotAllowed) {
			t.Fatalf("customer uploaded: %v", err)
		}
		list, _ := s.ListEvidence(ctx, op, poc.ID, "", "", "")
		if err := s.DeleteEvidence(ctx, cust, bs, poc.ID, list[0].ID); !errors.Is(err, store.ErrNotAllowed) {
			t.Fatalf("customer deleted: %v", err)
		}
	})

	t.Run("cannot attach to both a requirement and a demo", func(t *testing.T) {
		d, _ := s.CreateMeeting(ctx, op, poc.ID, "Kickoff", "demo")
		if _, err := up(op, store.EvidenceInput{
			Filename: "both.png", ContentType: "image/png",
			RequirementID: req.ID, MeetingID: d.ID,
		}, "x"); err == nil {
			t.Fatal("attached to two parents")
		}
	})

	t.Run("cannot attach to another engagement's requirement", func(t *testing.T) {
		other, _ := s.CreatePOC(ctx, op, "Other", "other-ev")
		otherSec, _ := s.CreateSection(ctx, op, other.ID, store.Section{Name: "S"})
		foreign, _ := s.CreateRequirement(ctx, op, other.ID, otherSec.ID, "Theirs")
		if _, err := up(op, store.EvidenceInput{
			Filename: "cross.png", ContentType: "image/png", RequirementID: foreign.ID,
		}, "x"); err == nil {
			t.Fatal("evidence crossed engagements")
		}
	})

	t.Run("outsiders see nothing", func(t *testing.T) {
		invite(t, s, ctx, admin, "noev@elastic.co", store.RoleOperator, "")
		outsider := register(t, s, ctx, "noev@elastic.co")
		if _, err := s.ListEvidence(ctx, outsider, poc.ID, "", "", ""); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("outsider listed evidence: %v", err)
		}
	})

	t.Run("delete removes row and object", func(t *testing.T) {
		before := bs.Len()
		list, _ := s.ListEvidence(ctx, op, poc.ID, "", "", "")
		if err := s.DeleteEvidence(ctx, op, bs, poc.ID, list[0].ID); err != nil {
			t.Fatal(err)
		}
		if bs.Len() != before-1 {
			t.Fatal("object survived deletion")
		}
	})

	t.Run("deleting the requirement cascades its evidence rows", func(t *testing.T) {
		e, err := up(op, store.EvidenceInput{
			Filename: "doomed.png", ContentType: "image/png", RequirementID: req.ID,
		}, "bytes")
		if err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteRequirement(ctx, op, poc.ID, req.ID); err != nil {
			t.Fatal(err)
		}
		if _, _, err := s.OpenEvidence(ctx, op, bs, poc.ID, e.ID); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("evidence row outlived its requirement: %v", err)
		}
	})
}
