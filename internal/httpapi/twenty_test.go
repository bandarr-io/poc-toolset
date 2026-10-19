package httpapi_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	aipkg "github.com/bandarr-io/poc-toolset/internal/ai"
	"github.com/bandarr-io/poc-toolset/internal/auth"
	"github.com/bandarr-io/poc-toolset/internal/blob"
	"github.com/bandarr-io/poc-toolset/internal/config"
	"github.com/bandarr-io/poc-toolset/internal/db"
	"github.com/bandarr-io/poc-toolset/internal/httpapi"
	"github.com/bandarr-io/poc-toolset/internal/store"
	"github.com/bandarr-io/poc-toolset/internal/twenty"
)

const (
	evalID     = "11111111-1111-4111-8111-111111111111"
	otherEval  = "99999999-9999-4999-8999-999999999999"
	personID   = "22222222-2222-4222-8222-222222222222"
	callID     = "33333333-3333-4333-8333-333333333333"
	foreignCal = "44444444-4444-4444-8444-444444444444"
	claimID    = "55555555-5555-4555-8555-555555555555"
	signalID   = "66666666-6666-4666-8666-666666666666"
	person2    = "77777777-7777-4777-8777-777777777777"
	call2      = "88888888-8888-4888-8888-888888888888"
	signal2    = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
)

// fakeCRM is one deal in Twenty, plus a second evaluation whose call must
// never be reachable through the first.
type fakeCRM struct {
	mu       sync.Mutex
	outcome  string // what Twenty already holds
	endDate  string
	writes   []twenty.Writeback
	asked    []string // transcript ids requested
	evalName string
}

func (f *fakeCRM) SearchEvaluations(_ context.Context, q string) ([]twenty.EvaluationSummary, error) {
	return []twenty.EvaluationSummary{{ID: evalID, Name: f.evalName}}, nil
}

func (f *fakeCRM) Evaluation(_ context.Context, id string) (twenty.Evaluation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch id {
	case evalID:
		return twenty.Evaluation{ID: evalID, Name: f.evalName, Outcome: f.outcome, ActualEndDate: f.endDate,
			Opportunity: twenty.Opportunity{ID: "opp-1", Name: "Globex SIEM",
				DecisionCriteria: "Sub-5s search over a year of data decides it", DecisionCriteriaStrength: "WEAK"}}, nil
	case otherEval:
		return twenty.Evaluation{ID: otherEval, Name: "Someone else's POC"}, nil
	}
	return twenty.Evaluation{}, twenty.ErrNotFound
}

func (f *fakeCRM) Context(ctx context.Context, id string) (twenty.Context, error) {
	ev, err := f.Evaluation(ctx, id)
	if err != nil {
		return twenty.Context{}, err
	}
	if id == otherEval {
		return twenty.Context{Evaluation: ev, Calls: []twenty.Call{{ID: foreignCal, Name: "Other deal call"}}}, nil
	}
	return twenty.Context{
		Evaluation: ev,
		Roles: []twenty.DealRole{{ID: "dr-1", RoleType: "DETRACTOR", Influence: "HIGH",
			Person: twenty.Person{ID: personID, Name: "Pat Jones", JobTitle: "SOC Manager", Email: "pat@globex.example"}},
			{ID: "dr-2", RoleType: "CHAMPION", Person: twenty.Person{ID: person2, Name: "Sam Lee", JobTitle: "CISO", Email: "sam@globex.example"}},
			// The same person in a second role is still one stakeholder.
			{ID: "dr-3", RoleType: "ECONOMIC_BUYER", Person: twenty.Person{ID: person2, Name: "Sam Lee", JobTitle: "CISO", Email: "sam@globex.example"}}},
		Calls: []twenty.Call{{ID: callID, Name: "Globex discovery", Date: "2026-10-01", Type: "TECHNICAL_DISCOVERY",
			Status: "COMPLETED", HasTranscript: true,
			Attendees: []twenty.Attendee{{Name: "Pat Jones", PersonID: personID}, {Name: "Walk In"}}},
			{ID: call2, Name: "Globex workshop", Date: "2026-10-08", Type: "WORKSHOP", Status: "PLANNED", HasTranscript: true,
				Attendees: []twenty.Attendee{{Name: "Sam Lee", PersonID: person2}, {Name: "Pat Jones", PersonID: personID}}}},
		Claims: []twenty.Claim{{ID: claimID, Name: "Ingest 2TB/day of firewall logs", Context: "LIVE_IN_MEETING", Status: "AWAITING", RaisedAt: "2026-10-01"}},
		Signals: []twenty.Signal{{ID: signalID, Name: "Federated search over S3", Area: "Search", Priority: "HIGH", Status: "RAISED"},
			{ID: signal2, Name: "FedRAMP High", Area: "Compliance", Priority: "MEDIUM", Status: "RAISED"}},
	}, nil
}

func (f *fakeCRM) Transcripts(_ context.Context, ids []string) (map[string]string, error) {
	f.mu.Lock()
	f.asked = append(f.asked, ids...)
	f.mu.Unlock()
	out := map[string]string{}
	for _, id := range ids {
		if id == callID {
			out[id] = "PAT: We absolutely need to search a year of firewall logs in under five seconds.\nDAN: Understood."
		}
		if id == call2 {
			out[id] = "SAM: Every analyst must sign in through our Okta tenant, that one is not negotiable."
		}
	}
	return out, nil
}

func (f *fakeCRM) TranscriptSizes(ctx context.Context, ids []string) (map[string]int, error) {
	f.mu.Lock()
	asked := len(f.asked)
	f.mu.Unlock()
	texts, err := f.Transcripts(ctx, ids)
	f.mu.Lock()
	f.asked = f.asked[:asked] // sizing is not a draft read
	f.mu.Unlock()
	sizes := map[string]int{}
	for id, t := range texts {
		sizes[id] = len(t)
	}
	return sizes, err
}

func (f *fakeCRM) RecordOutcome(_ context.Context, id string, w twenty.Writeback) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if id != evalID {
		panic("wrote to the wrong evaluation")
	}
	f.writes = append(f.writes, w)
	return nil
}

// TestTwentyIntegration proves the seams that matter: staff-only access, an
// engagement can reach only its own linked deal, imports never carry
// Elastic's read of a person to the customer-visible roster, transcript
// quotes are checked against the transcript, and the close writes back the
// outcome without overwriting what Twenty already holds.
func TestTwentyIntegration(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := db.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
	if err := db.Migrate(pool); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(`TRUNCATE audit_events, sessions, poc_memberships, pocs, allowed_emails, users RESTART IDENTITY CASCADE`); err != nil {
		t.Fatal(err)
	}
	st := store.New(pool)

	// The AI reply quotes the transcript once faithfully and once not at all.
	fakeAIReply := `{"sections":[{"name":"Search","requirements":[{"capability":"Search a year of firewall logs in under 5s",
	  "description":"","priority":"critical","key_requirement":true,
	  "evidence":[{"call_id":"` + callID + `","quote":"we absolutely need to search a year of firewall logs in under five seconds"},
	              {"call_id":"` + callID + `","quote":"Budget is approved for Q3"},
	              {"call_id":"` + foreignCal + `","quote":"anything"}]}]}]}`
	ai := &fakeAI{reply: fakeAIReply}
	crm := &fakeCRM{evalName: "Globex POC"}
	api := httpapi.NewWithAI(st, config.Config{SessionTTL: time.Hour}, blob.NewMemory(), ai)
	api.SetCRM(crm)
	srv := httptest.NewServer(api.Routes())
	t.Cleanup(srv.Close)

	off := httptest.NewServer(httpapi.New(st, config.Config{SessionTTL: time.Hour}, blob.NewMemory()).Routes())
	t.Cleanup(off.Close)

	mk := func(email string, role store.Role, pocID string) (store.User, string) {
		if _, err := pool.Exec(`INSERT INTO allowed_emails (email, role, poc_id) VALUES ($1, $2, nullif($3,'')::uuid)`,
			email, string(role), pocID); err != nil {
			t.Fatal(err)
		}
		hash, _ := auth.HashPassword("correct-horse-battery-staple")
		u, err := st.Register(ctx, email, email, hash)
		if err != nil {
			t.Fatal(err)
		}
		token, tokenHash, _ := auth.NewSessionToken()
		if err := st.CreateSession(ctx, u.ID, tokenHash, time.Now().Add(time.Hour), "", ""); err != nil {
			t.Fatal(err)
		}
		return u, token
	}
	opU, op := mk("op@elastic.co", store.RoleOperator, "")
	_, other := mk("other@elastic.co", store.RoleOperator, "")
	poc, err := st.CreatePOC(ctx, opU, "Globex", "globex-twenty")
	if err != nil {
		t.Fatal(err)
	}
	custU, cust := mk("cust@globex.example", store.RoleCustomer, poc.ID)
	sec, _ := st.CreateSection(ctx, opU, poc.ID, store.Section{Name: "Search"})

	call := func(base, tok, method, path, payload string) (int, map[string]any) {
		t.Helper()
		r, _ := http.NewRequest(method, base+path, strings.NewReader(payload))
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(&http.Cookie{Name: "pocd_session", Value: tok})
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		out := map[string]any{}
		_ = json.Unmarshal(raw, &out)
		return resp.StatusCode, out
	}
	p := "/api/pocs/" + poc.ID

	// Unconfigured, the feature does not exist.
	if code, out := call(off.URL, op, "GET", "/api/twenty/status", ""); code != 200 || out["enabled"] != false {
		t.Fatalf("status without CRM: %d %v", code, out)
	}
	if code, _ := call(off.URL, op, "GET", p+"/twenty", ""); code != http.StatusServiceUnavailable {
		t.Fatalf("unconfigured link read: want 503, got %d", code)
	}

	// Customers never reach any of it; another engagement's staff get 404.
	if code, _ := call(srv.URL, cust, "GET", p+"/twenty", ""); code != http.StatusForbidden {
		t.Fatalf("customer read the Twenty panel: %d", code)
	}
	if code, _ := call(srv.URL, other, "GET", p+"/twenty", ""); code != http.StatusNotFound {
		t.Fatalf("non-member read the Twenty panel: %d", code)
	}

	// Link: unknown ids are refused, and the name comes from Twenty.
	if code, _ := call(srv.URL, op, "PUT", p+"/twenty", `{"evaluation_id":"not-in-twenty"}`); code != http.StatusNotFound {
		t.Fatalf("linked an unknown evaluation: %d", code)
	}
	if code, out := call(srv.URL, op, "PUT", p+"/twenty", `{"evaluation_id":"`+evalID+`"}`); code != 200 || out["evaluation_name"] != "Globex POC" {
		t.Fatalf("link: %d %v", code, out)
	}

	// Person -> stakeholder. Job title travels; the deal role does not.
	if code, _ := call(srv.URL, op, "POST", p+"/twenty/import", `{"kind":"person","twenty_id":"`+personID+`"}`); code != http.StatusCreated {
		t.Fatalf("import person: %d", code)
	}
	people, err := st.ListStakeholders(ctx, custU, poc.ID)
	if err != nil || len(people) != 1 {
		t.Fatalf("stakeholders: %v %v", people, err)
	}
	if people[0].Role != "SOC Manager" || strings.Contains(strings.ToLower(people[0].Role), "detractor") {
		t.Fatalf("stakeholder role carried Elastic's read of the person: %q", people[0].Role)
	}

	// A record that is not on the linked deal cannot be imported by id.
	if code, _ := call(srv.URL, op, "POST", p+"/twenty/import", `{"kind":"call","twenty_id":"`+foreignCal+`"}`); code != http.StatusNotFound {
		t.Fatalf("imported another deal's call: %d", code)
	}

	// Call -> internal-only delivered meeting; the rostered attendee joins.
	if code, _ := call(srv.URL, op, "POST", p+"/twenty/import", `{"kind":"call","twenty_id":"`+callID+`"}`); code != http.StatusCreated {
		t.Fatalf("import call: %d", code)
	}
	meetings, err := st.ListMeetings(ctx, opU, poc.ID)
	if err != nil || len(meetings) != 1 {
		t.Fatalf("meetings: %v %v", meetings, err)
	}
	m := meetings[0]
	if !m.InternalOnly || m.Status != "delivered" || m.Kind != "discovery" {
		t.Fatalf("imported meeting: internal=%v status=%s kind=%s", m.InternalOnly, m.Status, m.Kind)
	}
	if !m.DeliveredOn.Valid || m.DeliveredOn.Time.Format("2006-01-02") != "2026-10-01" {
		t.Fatalf("imported call delivered on %v, want the call's own date 2026-10-01", m.DeliveredOn)
	}
	if len(m.Attendees) != 1 || m.Attendees[0].Name != "Pat Jones" {
		t.Fatalf("attendees: want only the rostered person, got %+v", m.Attendees)
	}
	if cm, _ := st.ListMeetings(ctx, custU, poc.ID); len(cm) != 0 {
		t.Fatalf("the customer can see an imported internal-only meeting")
	}

	// Claim -> requirement, with the claim's provenance in Elastic-only notes.
	if code, _ := call(srv.URL, op, "POST", p+"/twenty/import", `{"kind":"claim","twenty_id":"`+claimID+`"}`); code != http.StatusBadRequest {
		t.Fatalf("claim import without a section: %d", code)
	}
	if code, _ := call(srv.URL, op, "POST", p+"/twenty/import", `{"kind":"claim","twenty_id":"`+claimID+`","section_id":"`+sec.ID+`"}`); code != http.StatusCreated {
		t.Fatalf("import claim: %d", code)
	}
	reqs, _ := st.ListRequirements(ctx, opU, poc.ID)
	if len(reqs) != 1 || !strings.Contains(reqs[0].ElasticOnlyNotes, "From Twenty capability claim") {
		t.Fatalf("claim requirement: %+v", reqs)
	}

	// Signal -> question Elastic owes.
	if code, _ := call(srv.URL, op, "POST", p+"/twenty/import", `{"kind":"signal","twenty_id":"`+signalID+`"}`); code != http.StatusCreated {
		t.Fatalf("import signal: %d", code)
	}
	qs, _ := st.ListQuestions(ctx, opU, poc.ID)
	if len(qs) != 1 || qs[0].OwnerSide != "elastic" {
		t.Fatalf("signal question: %+v", qs)
	}

	// The panel marks all four as already imported.
	code, out := call(srv.URL, op, "GET", p+"/twenty", "")
	if code != 200 {
		t.Fatalf("read panel: %d", code)
	}
	if imps, _ := out["imports"].([]any); len(imps) != 4 {
		t.Fatalf("imports: want 4, got %v", out["imports"])
	}
	calls := out["context"].(map[string]any)["calls"].([]any)
	if c0 := calls[0].(map[string]any); c0["transcript_chars"].(float64) < 50 || c0["has_transcript"] != true {
		t.Fatalf("panel call is missing its transcript size: %v", c0)
	}
	if out["draft_limit"].(float64) != 2_500_000 {
		t.Fatalf("draft limit not reported: %v", out["draft_limit"])
	}

	// Add all: people first (the duplicate role is one person, the already
	// added one is skipped), then calls, whose attendees find both people.
	code, out = call(srv.URL, op, "POST", p+"/twenty/import-all", `{"kind":"person"}`)
	if code != 200 || out["added"] != float64(1) || out["skipped"] != float64(1) {
		t.Fatalf("add all people: %d %v", code, out)
	}
	code, out = call(srv.URL, op, "POST", p+"/twenty/import-all", `{"kind":"call"}`)
	if code != 200 || out["added"] != float64(1) || out["skipped"] != float64(1) {
		t.Fatalf("add all calls: %d %v", code, out)
	}
	meetings, _ = st.ListMeetings(ctx, opU, poc.ID)
	var workshop *store.Meeting
	for i := range meetings {
		if meetings[i].Title == "Globex workshop" {
			workshop = &meetings[i]
		}
	}
	if workshop == nil || len(workshop.Attendees) != 2 || workshop.Status != "scheduled" || !workshop.InternalOnly {
		t.Fatalf("added-all call: %+v", workshop)
	}
	if code, _ := call(srv.URL, op, "POST", p+"/twenty/import-all", `{"kind":"claim"}`); code != http.StatusBadRequest {
		t.Fatalf("add all claims without a section: %d", code)
	}
	if code, _ := call(srv.URL, cust, "POST", p+"/twenty/import-all", `{"kind":"person"}`); code != http.StatusForbidden {
		t.Fatalf("customer ran add all: %d", code)
	}

	// Draft from calls: a foreign call id is refused before anything is read.
	if code, _ := call(srv.URL, op, "POST", p+"/ai/draft-calls", `{"call_ids":["`+foreignCal+`"]}`); code != http.StatusBadRequest {
		t.Fatalf("drafted from another deal's call: %d", code)
	}
	if len(crm.asked) != 0 {
		t.Fatalf("a refused draft still fetched transcripts: %v", crm.asked)
	}
	// A draft runs in the background: the POST starts it, the panel polls.
	runDraft := func(ids string) map[string]any {
		t.Helper()
		code, out := call(srv.URL, op, "POST", p+"/ai/draft-calls", `{"call_ids":[`+ids+`]}`)
		if code != http.StatusAccepted {
			t.Fatalf("start draft: %d %v", code, out)
		}
		job := out["job_id"].(string)
		if code, _ := call(srv.URL, other, "GET", p+"/ai/draft-calls/"+job, ""); code != http.StatusNotFound {
			t.Fatalf("someone else read the draft job: %d", code)
		}
		for i := 0; i < 200; i++ {
			_, out = call(srv.URL, op, "GET", p+"/ai/draft-calls/"+job, "")
			if out["status"] != "running" {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if out["status"] != "done" {
			t.Fatalf("draft job: %v", out)
		}
		return out
	}
	out = runDraft(`"` + callID + `"`)
	if !strings.Contains(ai.lastUser, "- Ingest 2TB/day") {
		t.Fatal("the model was not told which requirements already exist")
	}
	// The deal's own notes reach the model, fenced as Elastic-internal.
	internal := ai.lastUser[strings.Index(ai.lastUser, "<elastic_internal>"):strings.Index(ai.lastUser, "</elastic_internal>")]
	if !strings.Contains(internal, "Sub-5s search over a year of data decides it") || !strings.Contains(internal, "(rated weak)") {
		t.Fatalf("decision criteria missing from the prompt's internal block: %q", internal)
	}
	if !strings.Contains(internal, "[awaiting] Ingest 2TB/day of firewall logs") {
		t.Fatalf("claims missing from the prompt's internal block: %q", internal)
	}
	if !strings.Contains(ai.lastSystem, "They are not evidence") {
		t.Fatal("the system prompt does not tell the model the CRM notes are not evidence")
	}
	prop := out["proposal"].(map[string]any)
	ev := prop["sections"].([]any)[0].(map[string]any)["requirements"].([]any)[0].(map[string]any)["evidence"].([]any)
	if len(ev) != 2 {
		t.Fatalf("evidence citing an unsupplied call must be dropped; got %d items", len(ev))
	}
	if ev[0].(map[string]any)["verified"] != true || ev[1].(map[string]any)["verified"] != false {
		t.Fatalf("quote verification: %v", ev)
	}
	if ev[0].(map[string]any)["call_name"] != "Globex discovery" {
		t.Fatalf("evidence was not labelled with its call: %v", ev[0])
	}

	// Several batches: each call is drafted on its own, then one merge pass.
	// The merge output is still quote-checked against the transcripts.
	restore := httpapi.SetDraftBatchChars(100)
	defer restore()
	ai.mu.Lock()
	ai.users = nil
	ai.respond = func(system, user string) string {
		if strings.Contains(system, "merge several partial drafts") {
			return `{"sections":[{"name":"Access","requirements":[{"capability":"SSO through the customer's Okta","priority":"critical",
			  "key_requirement":false,"evidence":[{"call_id":"` + call2 + `","quote":"Every analyst must sign in through our Okta tenant"}]},
			  {"capability":"Search a year of firewall logs in under 5s","priority":"critical","key_requirement":true,
			  "evidence":[{"call_id":"` + callID + `","quote":"search a year of firewall logs in under five seconds"}]}]}]}`
		}
		return fakeAIReply
	}
	ai.mu.Unlock()
	out = runDraft(`"` + callID + `","` + call2 + `"`)
	ai.mu.Lock()
	asks := append([]string(nil), ai.users...)
	ai.mu.Unlock()
	if len(asks) != 3 {
		t.Fatalf("want 2 batch drafts and 1 merge, got %d model calls", len(asks))
	}
	batchesWithBoth := 0
	for _, u := range asks[:2] {
		if strings.Contains(u, `<call id="`+callID) && strings.Contains(u, `<call id="`+call2) {
			batchesWithBoth++
		}
	}
	if batchesWithBoth != 0 || out["batches_total"].(float64) != 2 {
		t.Fatalf("calls were not split into batches: %v", out["batches_total"])
	}
	if strings.Contains(asks[2], "five seconds.\nDAN") {
		t.Fatal("the merge pass was sent transcript text; it should see only the drafts")
	}
	merged := out["proposal"].(map[string]any)["sections"].([]any)[0].(map[string]any)["requirements"].([]any)
	if len(merged) != 2 {
		t.Fatalf("merged draft: %v", merged)
	}
	for _, m := range merged {
		e := m.(map[string]any)["evidence"].([]any)[0].(map[string]any)
		if e["verified"] != true {
			t.Fatalf("merged evidence was not verified against its transcript: %v", e)
		}
	}
	// A batch that runs out of output room is split, not failed: one batch
	// holding both calls fails with ErrMaxTokens, each half is drafted on its
	// own, and the merge still runs.
	restoreBig := httpapi.SetDraftBatchChars(1_000_000)
	defer restoreBig()
	ai.mu.Lock()
	ai.users = nil
	ai.fail = func(system, user string) error {
		if strings.Contains(user, `<call id="`+callID) && strings.Contains(user, `<call id="`+call2) {
			return aipkg.ErrMaxTokens
		}
		return nil
	}
	ai.mu.Unlock()
	out = runDraft(`"` + callID + `","` + call2 + `"`)
	ai.mu.Lock()
	modelCalls := len(ai.users)
	ai.fail, ai.respond = nil, nil
	ai.mu.Unlock()
	if modelCalls != 4 || out["batches_total"].(float64) != 2 {
		t.Fatalf("want 1 overflowing batch, 2 halves, 1 merge; got %d model calls, %v batches", modelCalls, out["batches_total"])
	}
	if len(out["proposal"].(map[string]any)["sections"].([]any)) == 0 {
		t.Fatalf("split draft produced nothing: %v", out)
	}

	// Close with a pending verdict: only the end date is written.
	mark := true
	if _, err := st.UpdateRequirement(ctx, opU, poc.ID, reqs[0].ID, store.RequirementInput{IsUniversal: &mark}); err != nil {
		t.Fatal(err)
	}
	if code, _ := call(srv.URL, op, "PATCH", p, `{"status":"closed"}`); code != 200 {
		t.Fatalf("close: %d", code)
	}
	if len(crm.writes) != 1 || crm.writes[0].Outcome != "" || crm.writes[0].ActualEndDate == "" {
		t.Fatalf("pending close wrote %+v", crm.writes)
	}
	// closed -> archived is not a second close.
	if code, _ := call(srv.URL, op, "PATCH", p, `{"status":"archived"}`); code != 200 {
		t.Fatalf("archive: %d", code)
	}
	if len(crm.writes) != 1 {
		t.Fatalf("archiving a closed engagement wrote again: %+v", crm.writes)
	}

	// Reopen, let the customer confirm, close again: CRITERIA_MET, and the end
	// date Twenty now holds is kept.
	if code, _ := call(srv.URL, op, "PATCH", p, `{"status":"active"}`); code != 200 {
		t.Fatalf("reopen: %d", code)
	}
	if _, err := st.ConfirmRequirement(ctx, custU, poc.ID, reqs[0].ID, "confirmed"); err != nil {
		t.Fatal(err)
	}
	crm.endDate = crm.writes[0].ActualEndDate
	if code, _ := call(srv.URL, op, "PATCH", p, `{"status":"closed"}`); code != 200 {
		t.Fatalf("close again: %d", code)
	}
	if len(crm.writes) != 2 || crm.writes[1].Outcome != "CRITERIA_MET" || crm.writes[1].ActualEndDate != "" {
		t.Fatalf("passing close wrote %+v", crm.writes)
	}

	// An outcome already recorded in Twenty is never overwritten.
	crm.outcome = "ABANDONED_BY_CUSTOMER"
	call(srv.URL, op, "PATCH", p, `{"status":"active"}`)
	call(srv.URL, op, "PATCH", p, `{"status":"closed"}`)
	if len(crm.writes) != 2 {
		t.Fatalf("overwrote an outcome recorded in Twenty: %+v", crm.writes[len(crm.writes)-1])
	}

	// A closed engagement refuses add all: the lock stops the run.
	if code, _ := call(srv.URL, op, "POST", p+"/twenty/import-all", `{"kind":"signal"}`); code != http.StatusConflict {
		t.Fatalf("add all on a closed engagement: want 409, got %d", code)
	}

	// Every attempt leaves a trace: the refused foreign-call draft earlier,
	// each start, and a run cut off by shutdown, which ends as interrupted.
	countAudit := func(action string) int {
		var n int
		if err := pool.QueryRow(`SELECT count(*) FROM audit_events WHERE action = $1 AND poc_id = $2`, action, poc.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if countAudit("ai.draft_calls.refused") != 1 {
		t.Fatalf("the refused draft was not recorded: %d", countAudit("ai.draft_calls.refused"))
	}
	starts, ends := countAudit("ai.draft_calls.start"), countAudit("ai.draft_calls")
	if starts == 0 || starts != ends {
		t.Fatalf("starts %d and ends %d should match before the interrupted run", starts, ends)
	}
	ai.mu.Lock()
	ai.hang = true
	ai.mu.Unlock()
	code, out = call(srv.URL, op, "POST", p+"/ai/draft-calls", `{"call_ids":["`+callID+`"]}`)
	if code != http.StatusAccepted {
		t.Fatalf("start the draft to interrupt: %d %v", code, out)
	}
	job := out["job_id"].(string)
	api.StopJobs(5 * time.Second)
	_, out = call(srv.URL, op, "GET", p+"/ai/draft-calls/"+job, "")
	if out["status"] != "failed" || !strings.Contains(out["error"].(string), "interrupted") {
		t.Fatalf("a draft cut off by shutdown should end as interrupted: %v", out)
	}
	if countAudit("ai.draft_calls") != ends+1 {
		t.Fatal("the interrupted draft did not record how it ended")
	}
}
