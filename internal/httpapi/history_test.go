package httpapi_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// TestRequirementHistory drives the real routes: edit a field, confirm as the
// customer, then read the requirement's history back. Proves the audit entry
// carries old and new values, that confirmation events appear, and that
// customers cannot read the trail (it names internal-note edits).
func TestRequirementHistory(t *testing.T) {
	w := setupWorld(t)

	body := func(method, path, cookie, payload string, out any) int {
		t.Helper()
		req, err := http.NewRequest(method, w.srv.URL+path, strings.NewReader(payload))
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
		if out != nil {
			_ = json.NewDecoder(resp.Body).Decode(out)
		}
		return resp.StatusCode
	}

	poc := "/api/pocs/" + w.pocID
	var sec struct {
		ID string `json:"id"`
	}
	if code := body("POST", poc+"/sections", w.operator, `{"name":"Ingest"}`, &sec); code != 201 {
		t.Fatalf("create section: %d", code)
	}
	var req struct {
		ID string `json:"id"`
	}
	if code := body("POST", poc+"/requirements", w.operator,
		`{"section_id":"`+sec.ID+`","capability":"Collect syslog"}`, &req); code != 201 {
		t.Fatalf("create requirement: %d", code)
	}

	if code := body("PATCH", poc+"/requirements/"+req.ID, w.operator, `{"fit":"meets"}`, nil); code != 200 {
		t.Fatalf("patch fit: %d", code)
	}
	if code := body("PATCH", poc+"/requirements/"+req.ID, w.operator, `{"fit":"partial","priority":"high"}`, nil); code != 200 {
		t.Fatalf("patch again: %d", code)
	}
	if code := body("POST", poc+"/requirements/"+req.ID+"/confirm", w.customer, `{"confirmation":"confirmed"}`, nil); code != 200 {
		t.Fatalf("customer confirm: %d", code)
	}

	var hist struct {
		Events []struct {
			Action string `json:"action"`
			Detail struct {
				Changes      map[string][2]string `json:"changes"`
				Confirmation string               `json:"confirmation"`
			} `json:"detail"`
		} `json:"events"`
	}
	if code := body("GET", poc+"/requirements/"+req.ID+"/history", w.operator, "", &hist); code != 200 {
		t.Fatalf("history: %d", code)
	}
	if len(hist.Events) < 3 {
		t.Fatalf("expected 3 events, got %d", len(hist.Events))
	}
	// Newest first: confirm, then fit partial+priority, then fit meets.
	if hist.Events[0].Action != "requirement.confirm" || hist.Events[0].Detail.Confirmation != "confirmed" {
		t.Fatalf("event 0: %+v", hist.Events[0])
	}
	ch := hist.Events[1].Detail.Changes
	if ch["fit"] != [2]string{"meets", "partial"} || ch["priority"] != [2]string{"unset", "high"} {
		t.Fatalf("event 1 changes: %+v", ch)
	}
	if ch := hist.Events[2].Detail.Changes; ch["fit"] != [2]string{"unknown", "meets"} {
		t.Fatalf("event 2 changes: %+v", ch)
	}

	// The trail is staff-only: it names internal-note edits.
	if code := body("GET", poc+"/requirements/"+req.ID+"/history", w.customer, "", nil); code != http.StatusForbidden {
		t.Fatalf("customer history: want 403, got %d", code)
	}
}
