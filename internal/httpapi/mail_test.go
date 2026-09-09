package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/bandarr-io/poc-toolset/internal/auth"
	"github.com/bandarr-io/poc-toolset/internal/blob"
	"github.com/bandarr-io/poc-toolset/internal/config"
	"github.com/bandarr-io/poc-toolset/internal/db"
	"github.com/bandarr-io/poc-toolset/internal/httpapi"
	"github.com/bandarr-io/poc-toolset/internal/mail"
	"github.com/bandarr-io/poc-toolset/internal/store"
)

// TestEmailFlows covers the three things email does, and the two rules that
// keep it safe: the forgot-password endpoint must never reveal whether an
// account exists, and a failing mailer must never fail the user's operation.
func TestEmailFlows(t *testing.T) {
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
	if _, err := pool.Exec(`TRUNCATE audit_events, sessions, password_resets, poc_memberships, pocs, allowed_emails, users RESTART IDENTITY CASCADE`); err != nil {
		t.Fatal(err)
	}

	st := store.New(pool)
	rec := &mail.Recorder{}
	api := httpapi.NewWithAI(st, config.Config{SessionTTL: time.Hour, PublicURL: "https://example.test"}, blob.NewMemory(), nil)
	api.SetMailer(rec)
	srv := httptest.NewServer(api.Routes())
	t.Cleanup(srv.Close)

	if _, err := pool.Exec(`INSERT INTO allowed_emails (email, role) VALUES ('admin@elastic.co','elastic_admin')`); err != nil {
		t.Fatal(err)
	}
	hash, _ := auth.HashPassword("correct-horse-battery-staple")
	adm, err := st.Register(ctx, "admin@elastic.co", "Dan", hash)
	if err != nil {
		t.Fatal(err)
	}
	token, tokenHash, _ := auth.NewSessionToken()
	if err := st.CreateSession(ctx, adm.ID, tokenHash, time.Now().Add(time.Hour), "", ""); err != nil {
		t.Fatal(err)
	}

	post := func(path, body, cookie string, out any) int {
		req, _ := http.NewRequest("POST", srv.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: "pocd_session", Value: cookie})
		}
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
	settle := func() { time.Sleep(150 * time.Millisecond) } // sends are async

	// 1. Inviting someone emails them how to register.
	if code := post("/api/invites", `{"email":"newbie@elastic.co","role":"elastic_operator"}`, token, nil); code != 201 {
		t.Fatalf("invite: %d", code)
	}
	settle()
	if len(rec.Sent) != 1 {
		t.Fatalf("expected an invite email, got %d", len(rec.Sent))
	}
	inv := rec.Sent[0]
	if inv.To != "newbie@elastic.co" || !strings.Contains(inv.Body, "https://example.test") ||
		!strings.Contains(inv.Body, "newbie@elastic.co") {
		t.Fatalf("invite email content: %+v", inv)
	}

	// 2. Forgot-password: identical answer whether or not the account exists,
	//    and a link only goes to the address that has one.
	var a1, a2 struct {
		Status string `json:"status"`
	}
	if code := post("/api/auth/forgot", `{"email":"admin@elastic.co"}`, "", &a1); code != 200 {
		t.Fatalf("forgot known: %d", code)
	}
	if code := post("/api/auth/forgot", `{"email":"nobody@nowhere.test"}`, "", &a2); code != 200 {
		t.Fatalf("forgot unknown: %d", code)
	}
	if a1.Status != a2.Status {
		t.Fatalf("forgot-password leaks account existence: %q vs %q", a1.Status, a2.Status)
	}
	settle()
	var resets []mail.Message
	for _, m := range rec.Sent[1:] {
		if strings.Contains(m.Subject, "Reset") {
			resets = append(resets, m)
		}
	}
	if len(resets) != 1 || resets[0].To != "admin@elastic.co" {
		t.Fatalf("expected exactly one reset email to the real account, got %+v", resets)
	}
	if !strings.Contains(resets[0].Body, "https://example.test/#/reset/") {
		t.Fatalf("reset email lacks a usable link: %q", resets[0].Body)
	}

	// 3. The digest test-send reaches the caller.
	poc, err := st.CreatePOC(ctx, adm, "Globex", "globex-mail")
	if err != nil {
		t.Fatal(err)
	}
	before := len(rec.Sent)
	if code := post("/api/pocs/"+poc.ID+"/digest/send", "{}", token, nil); code != 200 {
		t.Fatalf("digest send: %d", code)
	}
	settle()
	if len(rec.Sent) != before+1 || rec.Sent[len(rec.Sent)-1].To != "admin@elastic.co" {
		t.Fatalf("digest did not reach the caller: %+v", rec.Sent[len(rec.Sent)-1:])
	}

	// 4. An unanswered question is outstanding work on its own. The emailed
	//    digest and the copy-as-markdown digest are separate code paths over
	//    the same sync view, and they must not disagree about that.
	q, err := st.CreateQuestion(ctx, adm, poc.ID, "What is the retention policy?")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpdateQuestion(ctx, adm, poc.ID, q.ID, store.QuestionInput{
		OwnerSide: strPtr("customer"),
	}); err != nil {
		t.Fatal(err)
	}
	before = len(rec.Sent)
	if code := post("/api/pocs/"+poc.ID+"/digest/send", "{}", token, nil); code != 200 {
		t.Fatalf("digest send: %d", code)
	}
	settle()
	body := rec.Sent[len(rec.Sent)-1].Body
	if strings.Contains(body, "Nothing outstanding") {
		t.Errorf("an open question left the digest saying nothing was outstanding:\n%s", body)
	}
	for _, want := range []string{"What is the retention policy?", "customer side to answer"} {
		if !strings.Contains(body, want) {
			t.Errorf("digest is missing %q:\n%s", want, body)
		}
	}

	// 4. With email disabled the same calls still succeed -- email is never
	//    load-bearing -- and the digest button reports 503 so the UI hides it.
	off := httpapi.NewWithAI(st, config.Config{SessionTTL: time.Hour}, blob.NewMemory(), nil)
	offSrv := httptest.NewServer(off.Routes())
	t.Cleanup(offSrv.Close)
	req, _ := http.NewRequest("POST", offSrv.URL+"/api/auth/forgot", strings.NewReader(`{"email":"admin@elastic.co"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("forgot with mail off: want 200, got %d", resp.StatusCode)
	}
}

// TestDigestSkipsUndeliverable: seeded demo accounts must never be mailed.
// Their addresses do not resolve, and a hard bounce is charged against the
// sending domain's reputation -- shared, in this deployment, with everyone
// else at the company.
func TestDigestSkipsUndeliverable(t *testing.T) {
	for _, addr := range []string{
		"builder@touchstone.demo", "someone@example.com", "x@foo.test",
		"y@bar.invalid", "z@host.localhost",
	} {
		if httpapi.Deliverable(addr) {
			t.Errorf("%s should not be mailed", addr)
		}
	}
	for _, addr := range []string{
		"daniel.barr@elastic.co", "dan@danslab.solutions", "a.b@sub.example.co.uk",
	} {
		if !httpapi.Deliverable(addr) {
			t.Errorf("%s should be mailed", addr)
		}
	}
}

func strPtr(v string) *string { return &v }
