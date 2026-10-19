package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/bandarr-io/poc-toolset/internal/auth"
	"github.com/bandarr-io/poc-toolset/internal/blob"
	"github.com/bandarr-io/poc-toolset/internal/config"
	"github.com/bandarr-io/poc-toolset/internal/db"
	"github.com/bandarr-io/poc-toolset/internal/httpapi"
	"github.com/bandarr-io/poc-toolset/internal/store"
)

// fakeAI returns a canned completion and records what it was asked. When
// respond is set it chooses the reply per call. It is safe for the parallel
// calls a batched transcript draft makes.
type fakeAI struct {
	mu         sync.Mutex
	lastSystem string
	lastUser   string
	reply      string
	respond    func(system, user string) string
	fail       func(system, user string) error // when set and non-nil, the call fails
	hang       bool                            // block until the request context ends
	users      []string                        // every user message, in arrival order
}

func (f *fakeAI) Complete(ctx context.Context, system, user string, _ int) (string, error) {
	f.mu.Lock()
	if f.hang {
		f.mu.Unlock()
		<-ctx.Done()
		return "", ctx.Err()
	}
	defer f.mu.Unlock()
	f.lastSystem, f.lastUser = system, user
	f.users = append(f.users, user)
	if f.fail != nil {
		if err := f.fail(system, user); err != nil {
			return "", err
		}
	}
	if f.respond != nil {
		return f.respond(system, user), nil
	}
	return f.reply, nil
}

func (f *fakeAI) CompleteDoc(_ context.Context, system, user string, doc []byte, mediaType string, _ int) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastSystem, f.lastUser = system, user+" [doc:"+mediaType+"]"
	return f.reply, nil
}

// TestAIEndpoints proves the copilot seam: the draft endpoint parses model
// JSON (fences tolerated), the brief endpoint feeds real engagement facts to
// the model and never internal notes, customers are refused, and with no
// client configured the endpoints answer 503.
func TestAIEndpoints(t *testing.T) {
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
	fake := &fakeAI{reply: "```json\n{\"sections\":[{\"name\":\"Ingest\",\"requirements\":[{\"capability\":\"Collect syslog\",\"description\":\"CEF too\",\"priority\":\"high\",\"key_requirement\":true}]}],\"use_cases\":[{\"name\":\"SOC triage\",\"description\":\"end to end\"}]}\n```"}
	api := httpapi.NewWithAI(st, config.Config{SessionTTL: time.Hour}, blob.NewMemory(), fake)
	srv := httptest.NewServer(api.Routes())
	t.Cleanup(srv.Close)

	mk := func(email string, role store.Role, pocID string) string {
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
		_ = u
		return token
	}
	adminTok := mk("admin@elastic.co", store.RoleAdmin, "")
	adminU, _ := st.UserBySession(ctx, auth.HashSessionToken(adminTok))
	poc, err := st.CreatePOC(ctx, adminU, "AI Corp", "ai-corp")
	if err != nil {
		t.Fatal(err)
	}
	sec, _ := st.CreateSection(ctx, adminU, poc.ID, store.Section{Name: "Ingest"})
	req, _ := st.CreateRequirement(ctx, adminU, poc.ID, sec.ID, "Collect syslog")
	notes := "INTERNAL: budget is soft"
	if _, err := st.UpdateRequirement(ctx, adminU, poc.ID, req.ID, store.RequirementInput{ElasticOnlyNotes: &notes}); err != nil {
		t.Fatal(err)
	}
	custTok := mk("cust@ai.example", store.RoleCustomer, poc.ID)

	call := func(tok, method, path, payload string, out any) int {
		r, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(payload))
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(&http.Cookie{Name: "pocd_session", Value: tok})
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if out != nil {
			_ = json.NewDecoder(resp.Body).Decode(out)
		}
		return resp.StatusCode
	}

	var prop struct {
		Sections []struct {
			Name         string `json:"name"`
			Requirements []struct {
				Capability string `json:"capability"`
			} `json:"requirements"`
		} `json:"sections"`
	}
	longText := strings.Repeat("The system shall collect syslog from all sites. ", 3)
	if code := call(adminTok, "POST", "/api/pocs/"+poc.ID+"/ai/draft", `{"text":`+strconv(longText)+`}`, &prop); code != 200 {
		t.Fatalf("draft: %d", code)
	}
	if len(prop.Sections) != 1 || prop.Sections[0].Requirements[0].Capability != "Collect syslog" {
		t.Fatalf("draft parse: %+v", prop)
	}

	fake.reply = "All good. Confirm the syslog requirement this week."
	var brief struct {
		Brief string `json:"brief"`
	}
	if code := call(adminTok, "POST", "/api/pocs/"+poc.ID+"/ai/brief", "{}", &brief); code != 200 {
		t.Fatalf("brief: %d", code)
	}
	if brief.Brief == "" {
		t.Fatal("empty brief")
	}
	if !strings.Contains(fake.lastUser, "Collect syslog") {
		t.Fatal("brief facts missing requirement")
	}
	if strings.Contains(fake.lastUser, "INTERNAL: budget is soft") {
		t.Fatal("internal notes leaked into the model prompt")
	}

	if code := call(custTok, "POST", "/api/pocs/"+poc.ID+"/ai/brief", "{}", nil); code != http.StatusForbidden {
		t.Fatalf("customer brief: want 403, got %d", code)
	}

	// Without a client the endpoints answer 503, and status says disabled.
	apiOff := httpapi.New(st, config.Config{SessionTTL: time.Hour}, blob.NewMemory())
	srvOff := httptest.NewServer(apiOff.Routes())
	t.Cleanup(srvOff.Close)
	r, _ := http.NewRequest("POST", srvOff.URL+"/api/pocs/"+poc.ID+"/ai/brief", strings.NewReader("{}"))
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(&http.Cookie{Name: "pocd_session", Value: adminTok})
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("disabled brief: want 503, got %d", resp.StatusCode)
	}
}

func strconv(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// TestAIDraftFile drives the upload path: a spreadsheet is flattened to text
// for the model, a PDF goes through the native document path, junk types are
// refused. The fake tags document calls so the routing is provable.
func TestAIDraftFile(t *testing.T) {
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
	fake := &fakeAI{reply: `{"sections":[{"name":"Ingest","requirements":[{"capability":"From the file","description":"","priority":"high","key_requirement":false}]}]}`}
	api := httpapi.NewWithAI(st, config.Config{SessionTTL: time.Hour}, blob.NewMemory(), fake)
	srv := httptest.NewServer(api.Routes())
	t.Cleanup(srv.Close)

	if _, err := pool.Exec(`INSERT INTO allowed_emails (email, role) VALUES ('a@elastic.co','elastic_admin')`); err != nil {
		t.Fatal(err)
	}
	hash, _ := auth.HashPassword("correct-horse-battery-staple")
	adm, err := st.Register(ctx, "a@elastic.co", "a@elastic.co", hash)
	if err != nil {
		t.Fatal(err)
	}
	token, tokenHash, _ := auth.NewSessionToken()
	if err := st.CreateSession(ctx, adm.ID, tokenHash, time.Now().Add(time.Hour), "", ""); err != nil {
		t.Fatal(err)
	}
	poc, err := st.CreatePOC(ctx, adm, "File Corp", "file-corp")
	if err != nil {
		t.Fatal(err)
	}

	upload := func(name string, content []byte) (int, string) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, _ := mw.CreateFormFile("file", name)
		_, _ = fw.Write(content)
		mw.Close()
		req, _ := http.NewRequest("POST", srv.URL+"/api/pocs/"+poc.ID+"/ai/draft-file", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.AddCookie(&http.Cookie{Name: "pocd_session", Value: token})
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}

	// A real xlsx, built with the same library the server parses with.
	xf := excelize.NewFile()
	_ = xf.SetCellValue("Sheet1", "A1", "Requirement")
	_ = xf.SetCellValue("Sheet1", "A2", "The system shall collect syslog from all field sites at 2TB/day sustained")
	var xbuf bytes.Buffer
	_ = xf.Write(&xbuf)
	if code, body := upload("criteria.xlsx", xbuf.Bytes()); code != 200 {
		t.Fatalf("xlsx: %d %s", code, body)
	}
	if !strings.Contains(fake.lastUser, "collect syslog") {
		t.Fatalf("spreadsheet text did not reach the model: %q", fake.lastUser[:min(len(fake.lastUser), 200)])
	}

	// A PDF routes through the native document path (the fake tags it).
	if code, body := upload("rfp.pdf", []byte("%PDF-1.4 fake")); code != 200 {
		t.Fatalf("pdf: %d %s", code, body)
	}
	if !strings.Contains(fake.lastUser, "[doc:application/pdf]") {
		t.Fatalf("pdf did not use the document path: %q", fake.lastUser)
	}

	// Junk is refused with a helpful message.
	if code, body := upload("virus.exe", []byte("MZ")); code != 400 || !strings.Contains(body, "unsupported") {
		t.Fatalf("exe: %d %s", code, body)
	}
}
