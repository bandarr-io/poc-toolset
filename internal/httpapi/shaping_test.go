package httpapi_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/bandarr-io/poc-toolset/internal/httpapi"
	"github.com/bandarr-io/poc-toolset/internal/store"
)

// The Elastic-only notes rule is the kind of thing that breaks silently and is
// only noticed by the customer who should never have seen it. Test it directly.
func TestElasticOnlyNotesNeverReachCustomers(t *testing.T) {
	const secret = "pricing is soft here, they will not walk"
	req := store.Requirement{
		ID: "r1", Capability: "Fast enterprise search", ElasticOnlyNotes: secret,
	}

	t.Run("customer response omits the field entirely", func(t *testing.T) {
		out := httpapi.PublicRequirement(store.User{Role: store.RoleCustomer}, req)
		if _, present := out["elastic_only_notes"]; present {
			t.Fatal("elastic_only_notes key present in a customer response")
		}
		blob, _ := json.Marshal(out)
		if strings.Contains(string(blob), secret) {
			t.Fatalf("internal note leaked into customer JSON: %s", blob)
		}
	})

	for _, role := range []store.Role{store.RoleAdmin, store.RoleOperator} {
		t.Run("elastic staff ("+string(role)+") do see it", func(t *testing.T) {
			out := httpapi.PublicRequirement(store.User{Role: role}, req)
			if out["elastic_only_notes"] != secret {
				t.Fatalf("%s should see internal notes, got %v", role, out["elastic_only_notes"])
			}
		})
	}
}

// An empty team list must serialise as [] rather than null, so the frontend can
// iterate without a nil check on every requirement.
func TestEmptyTeamCodesSerialiseAsArray(t *testing.T) {
	out := httpapi.PublicRequirement(store.User{Role: store.RoleOperator}, store.Requirement{})
	blob, _ := json.Marshal(out)
	if !strings.Contains(string(blob), `"team_codes":[]`) {
		t.Fatalf("team_codes did not serialise as an empty array: %s", blob)
	}
}
