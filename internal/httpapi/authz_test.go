package httpapi_test

import (
	"context"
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
	"github.com/bandarr-io/poc-toolset/internal/store"
)

// The authorization walls -- 401 without a session, 403 for the wrong role,
// 404 for the wrong engagement -- were verified by hand with curl throughout
// the build. This locks them into make test, at the route level, where a
// middleware regression would otherwise be silent.

type world struct {
	srv      *httptest.Server
	admin    string // session cookies
	operator string
	customer string
	pocID    string
	otherPOC string
}

func setupWorld(t *testing.T) *world {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping route tests")
	}
	ctx := context.Background()
	pool, err := db.Open(ctx, url)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { pool.Close() })
	if err := db.Migrate(pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := pool.Exec(`TRUNCATE audit_events, sessions, password_resets, evidence, reports,
		comments, use_case_requirements, meeting_attendees, meeting_requirements, meetings,
		meeting_series, open_questions, action_items, stakeholders,
		requirement_teams, requirements, use_cases, sections, teams, catalog_entries,
		poc_memberships, pocs, allowed_emails, users RESTART IDENTITY CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	st := store.New(pool)
	cfg := config.Config{SessionTTL: time.Hour, CookieSecure: false}
	api := httpapi.New(st, cfg, blob.NewMemory())
	srv := httptest.NewServer(api.Routes())
	t.Cleanup(srv.Close)

	mkUser := func(email string, role store.Role, pocID string) (store.User, string) {
		if _, err := pool.Exec(
			`INSERT INTO allowed_emails (email, role, poc_id) VALUES ($1, $2, nullif($3,'')::uuid)`,
			email, string(role), pocID); err != nil {
			t.Fatal(err)
		}
		hash, _ := auth.HashPassword("correct-horse-battery-staple")
		u, err := st.Register(ctx, email, email, hash)
		if err != nil {
			t.Fatalf("register %s: %v", email, err)
		}
		token, tokenHash, _ := auth.NewSessionToken()
		if err := st.CreateSession(ctx, u.ID, tokenHash, time.Now().Add(time.Hour), "", ""); err != nil {
			t.Fatal(err)
		}
		return u, token
	}

	adminU, adminTok := mkUser("admin@elastic.co", store.RoleAdmin, "")
	opU, opTok := mkUser("op@elastic.co", store.RoleOperator, "")

	poc, err := st.CreatePOC(ctx, opU, "Leidos", "leidos-authz")
	if err != nil {
		t.Fatal(err)
	}
	other, err := st.CreatePOC(ctx, adminU, "Other", "other-authz")
	if err != nil {
		t.Fatal(err)
	}
	_, custTok := mkUser("cust@leidos.com", store.RoleCustomer, poc.ID)

	return &world{
		srv: srv, admin: adminTok, operator: opTok, customer: custTok,
		pocID: poc.ID, otherPOC: other.ID,
	}
}

func (w *world) do(t *testing.T, method, path, cookie string) int {
	t.Helper()
	req, err := http.NewRequest(method, w.srv.URL+path, strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: "pocd_session", Value: cookie})
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestRouteAuthorization(t *testing.T) {
	w := setupWorld(t)
	poc := "/api/pocs/" + w.pocID

	cases := []struct {
		name   string
		method string
		path   string
		cookie string
		want   int
	}{
		// No session: everything protected is 401.
		{"anon poc list", "GET", "/api/pocs", "", 401},
		{"anon scorecard", "GET", poc + "/scorecard", "", 401},
		{"anon report", "GET", poc + "/report.pdf", "", 401},
		{"anon users", "GET", "/api/users", "", 401},

		// Customers read their engagement.
		{"customer scorecard", "GET", poc + "/scorecard", w.customer, 200},
		{"customer requirements", "GET", poc + "/requirements", w.customer, 200},
		{"customer reports list", "GET", poc + "/reports", w.customer, 200},

		// Customers never write content or reach staff surfaces.
		{"customer create req", "POST", poc + "/requirements", w.customer, 403},
		{"customer create meeting", "POST", poc + "/meetings", w.customer, 403},
		{"customer create question", "POST", poc + "/questions", w.customer, 403},
		// Rejected on role before the id is ever looked up.
		{"customer edit question", "PATCH", poc + "/questions/00000000-0000-0000-0000-000000000000", w.customer, 403},
		{"customer create series", "POST", poc + "/meeting-series", w.customer, 403},
		{"customer edit series", "PUT", poc + "/meeting-series/00000000-0000-0000-0000-000000000000", w.customer, 403},
		{"customer delete series", "DELETE", poc + "/meeting-series/00000000-0000-0000-0000-000000000000", w.customer, 403},
		// The roster is readable by the customer -- their own people are on it --
		// but writing it is authoring, and authoring is staff-only.
		{"customer read roster", "GET", poc + "/stakeholders", w.customer, 200},
		{"customer add stakeholder", "POST", poc + "/stakeholders", w.customer, 403},
		{"customer edit stakeholder", "PATCH", poc + "/stakeholders/00000000-0000-0000-0000-000000000000", w.customer, 403},
		{"customer delete stakeholder", "DELETE", poc + "/stakeholders/00000000-0000-0000-0000-000000000000", w.customer, 403},
		{"customer upload evidence", "POST", poc + "/evidence", w.customer, 403},
		{"customer archive report", "POST", poc + "/reports", w.customer, 403},
		{"customer clone", "POST", poc + "/clone", w.customer, 403},
		{"customer catalog", "GET", "/api/catalog", w.customer, 403},
		{"customer activity", "GET", poc + "/activity", w.customer, 403},
		{"customer admin users", "GET", "/api/users", w.customer, 403},
		{"customer invites", "GET", "/api/invites", w.customer, 403},

		// Operators are not admins.
		{"operator users", "GET", "/api/users", w.operator, 403},
		{"operator invites", "GET", "/api/invites", w.operator, 403},

		// The wrong engagement reads as not found, never forbidden.
		{"operator other poc", "GET", "/api/pocs/" + w.otherPOC + "/scorecard", w.operator, 404},
		{"customer other poc", "GET", "/api/pocs/" + w.otherPOC + "/requirements", w.customer, 404},

		// Sanity: the doors that should open, open.
		{"operator own scorecard", "GET", poc + "/scorecard", w.operator, 200},
		{"admin users", "GET", "/api/users", w.admin, 200},
		{"admin other poc", "GET", "/api/pocs/" + w.otherPOC + "/scorecard", w.admin, 200},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := w.do(t, c.method, c.path, c.cookie); got != c.want {
				t.Fatalf("%s %s as %q: got %d want %d", c.method, c.path, c.name, got, c.want)
			}
		})
	}
}
