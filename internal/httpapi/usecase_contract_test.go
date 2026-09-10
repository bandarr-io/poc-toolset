package httpapi_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

// The use-case update replaces every writable field rather than patching one,
// so the client resends them all on every edit. decode() also rejects unknown
// fields. Those two facts together mean the writable half of the response and
// the accepted request body have to agree exactly -- and when they drifted
// (`depth` and `requirement_ids` were added to the response, and the client was
// echoing the whole object back) every edit failed with "invalid request body".
//
// This pins the contract from the client's side: read a use case, send the
// writable fields back, and require that to work.
func TestUseCaseUpdateAcceptsWhatTheClientSends(t *testing.T) {
	w := setupWorld(t)
	base := w.srv.URL + "/api/pocs/" + w.pocID + "/use-cases"

	do := func(method, url, body, cookie string) (int, []byte) {
		t.Helper()
		var rdr io.Reader
		if body != "" {
			rdr = bytes.NewReader([]byte(body))
		}
		req, err := http.NewRequest(method, url, rdr)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: "pocd_session", Value: cookie})
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		out, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, out
	}

	code, created := do("POST", base, `{"name":"CSIRT","ref":"1.0","position":0}`, w.operator)
	if code != http.StatusCreated {
		t.Fatalf("create use case: %d %s", code, created)
	}
	var uc map[string]any
	if err := json.Unmarshal(created, &uc); err != nil {
		t.Fatal(err)
	}
	id, _ := uc["id"].(string)

	// Exactly the fields UseCaseInput carries in web/src/api.ts. If a name here
	// stops matching the server, this test fails rather than the UI.
	writable := []string{
		"ref", "name", "elastic_feature_alignment", "poc_example",
		"additional_notes", "position",
	}
	payload := map[string]any{"expected_updated_at": uc["updated_at"]}
	for _, k := range writable {
		if _, ok := uc[k]; !ok {
			t.Fatalf("the response has no %q field; the client sends it", k)
		}
		payload[k] = uc[k]
	}
	payload["name"] = "CSIRT and SOC"

	body, _ := json.Marshal(payload)
	code, out := do("PATCH", base+"/"+id, string(body), w.operator)
	if code != http.StatusOK {
		t.Fatalf("the writable fields were rejected: %d %s", code, out)
	}
	var updated map[string]any
	if err := json.Unmarshal(out, &updated); err != nil {
		t.Fatal(err)
	}
	if updated["name"] != "CSIRT and SOC" {
		t.Fatalf("the edit did not stick: %v", updated["name"])
	}

	// The other half of the contract: read-only fields are refused, which is
	// why the client must not just echo the whole object back.
	t.Run("read-only fields are refused", func(t *testing.T) {
		whole, _ := json.Marshal(updated)
		if code, out := do("PATCH", base+"/"+id, string(whole), w.operator); code != http.StatusBadRequest {
			t.Fatalf("echoing the whole object should be a 400, got %d %s", code, out)
		}
	})
}
