// Package httpapi exposes the JSON API and enforces authentication.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/bandarr-io/poc-toolset/internal/ai"
	"github.com/bandarr-io/poc-toolset/internal/auth"
	"github.com/bandarr-io/poc-toolset/internal/blob"
	"github.com/bandarr-io/poc-toolset/internal/config"
	"github.com/bandarr-io/poc-toolset/internal/mail"
	"github.com/bandarr-io/poc-toolset/internal/store"
	"github.com/bandarr-io/poc-toolset/internal/twenty"
	"github.com/bandarr-io/poc-toolset/internal/webui"
)

const sessionCookie = "pocd_session"

type API struct {
	store   *store.Store
	cfg     config.Config
	limiter *auth.Limiter
	blob    blob.Store // nil when object storage is not configured
	ai      ai.Client  // nil when the copilot is not configured
	crm     twenty.CRM // nil when the Twenty integration is not configured
	jobs    *draftJobs // transcript drafts running in the background
	// jobsCtx is cancelled at shutdown so running drafts end as
	// "interrupted"; jobsWG lets shutdown wait for them to record that.
	jobsCtx  context.Context
	stopJobs context.CancelFunc
	jobsWG   sync.WaitGroup
	mail     mail.Sender
}

func New(s *store.Store, cfg config.Config, bs blob.Store) *API {
	return NewWithAI(s, cfg, bs, nil)
}

func NewWithAI(s *store.Store, cfg config.Config, bs blob.Store, aic ai.Client) *API {
	jobsCtx, stopJobs := context.WithCancel(context.Background())
	return &API{
		jobsCtx:  jobsCtx,
		stopJobs: stopJobs,
		store:    s,
		cfg:      cfg,
		limiter:  auth.NewLimiter(10, 15*time.Minute),
		blob:     bs,
		ai:       aic,
		jobs:     newDraftJobs(),
		mail: mail.NewFor(context.Background(), cfg.MailProvider, mail.Config{
			Host: cfg.SMTPHost, Port: cfg.SMTPPort,
			Username: cfg.SMTPUsername, Password: cfg.SMTPPassword,
			From: cfg.SMTPFrom, FromName: cfg.SMTPFromName,
		}),
	}
}

// StopJobs cancels running background jobs (transcript drafts) and waits up
// to timeout for each to record that it was interrupted. Called at shutdown,
// before the database closes.
func (a *API) StopJobs(timeout time.Duration) {
	a.stopJobs()
	done := make(chan struct{})
	go func() { a.jobsWG.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(timeout):
		slog.Warn("shutdown: background jobs did not finish recording in time")
	}
}

// SetMailer replaces the sender. Tests use it to substitute a recorder.
func (a *API) SetMailer(s mail.Sender) { a.mail = s }

type ctxKey int

const userKey ctxKey = iota

// userFrom returns the authenticated user, if any.
func userFrom(ctx context.Context) (store.User, bool) {
	u, ok := ctx.Value(userKey).(store.User)
	return u, ok
}

func (a *API) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", a.health)
	mux.HandleFunc("GET /dbcheck", a.dbcheck)

	mux.HandleFunc("POST /api/client-error", a.clientError)
	mux.HandleFunc("GET /api/auth/methods", a.authMethods)
	mux.HandleFunc("GET /api/auth/google/start", a.googleStart)
	mux.HandleFunc("GET /api/auth/google/callback", a.googleCallback)
	mux.HandleFunc("POST /api/auth/register", a.register)
	mux.HandleFunc("POST /api/auth/login", a.login)
	mux.HandleFunc("POST /api/auth/logout", a.requireAuth(a.logout))
	mux.HandleFunc("PUT /api/me/digest", a.requireAuth(a.setDigestPref))
	mux.HandleFunc("GET /api/auth/me", a.requireAuth(a.me))

	mux.HandleFunc("GET /api/pocs", a.requireAuth(a.listPOCs))
	mux.HandleFunc("POST /api/pocs", a.requireRole(a.createPOC, store.RoleAdmin, store.RoleOperator))
	mux.HandleFunc("GET /api/pocs/{id}", a.requireAuth(a.getPOC))
	mux.HandleFunc("GET /api/portfolio", a.requireAuth(a.portfolio))
	mux.HandleFunc("GET /api/search", a.requireAuth(a.search))

	mux.HandleFunc("POST /api/invites", a.requireRole(a.invite, store.RoleAdmin))
	mux.HandleFunc("GET /api/invites", a.requireRole(a.listInvites, store.RoleAdmin))
	mux.HandleFunc("DELETE /api/invites/{inviteID}", a.requireRole(a.revokeInvite, store.RoleAdmin))
	mux.HandleFunc("GET /api/users", a.requireRole(a.listUsers, store.RoleAdmin))
	mux.HandleFunc("PATCH /api/users/{userID}", a.requireRole(a.patchUser, store.RoleAdmin))
	mux.HandleFunc("POST /api/users/{userID}/reset", a.requireRole(a.createReset, store.RoleAdmin))
	mux.HandleFunc("GET /api/audit", a.requireRole(a.listAudit, store.RoleAdmin))
	// Unauthenticated by nature: the token is the credential.
	mux.HandleFunc("POST /api/auth/forgot", a.forgotPassword)
	mux.HandleFunc("POST /api/auth/reset", a.consumeReset)
	mux.HandleFunc("POST /api/auth/password", a.requireAuth(a.changePassword))

	// Content. Reads are open to anyone who can see the POC -- the store scopes
	// them and PublicRequirement drops Elastic-only notes for customers. Writes
	// are Elastic staff only, with one exception: recording a confirmation.
	// elastic gates the authoring surfaces: admins and operators. Read-only
	// staff are excluded here and let through by staffRead below.
	elastic := func(h http.HandlerFunc) http.HandlerFunc {
		return a.requireRole(h, store.RoleAdmin, store.RoleOperator)
	}
	// staffRead gates the read-only staff surfaces -- the shared pages and
	// anything an observer or a leadership viewer legitimately looks at. The
	// store still decides what each of them may see.
	staffRead := func(h http.HandlerFunc) http.HandlerFunc {
		return a.requireRole(h, store.RoleAdmin, store.RoleOperator, store.RoleViewer)
	}

	mux.HandleFunc("PATCH /api/pocs/{id}", elastic(a.patchPOC))
	mux.HandleFunc("DELETE /api/pocs/{id}", a.requireRole(a.deletePOC, store.RoleAdmin))
	mux.HandleFunc("GET /api/pocs/{id}/members", staffRead(a.listMembers))
	mux.HandleFunc("POST /api/pocs/{id}/members", elastic(a.addMember))
	mux.HandleFunc("PUT /api/pocs/{id}/members/{userID}/role", elastic(a.setMemberRole))
	mux.HandleFunc("DELETE /api/pocs/{id}/members/{userID}", elastic(a.removeMember))
	mux.HandleFunc("GET /api/staff", elastic(a.staffDirectory))
	mux.HandleFunc("POST /api/pocs/{id}/logo", elastic(a.uploadPOCLogo))
	mux.HandleFunc("GET /api/pocs/{id}/logo", a.requireAuth(a.getPOCLogo))
	mux.HandleFunc("DELETE /api/pocs/{id}/logo", elastic(a.deletePOCLogo))
	mux.HandleFunc("GET /api/pocs/{id}/opportunity", staffRead(a.getOpportunity))
	mux.HandleFunc("PUT /api/pocs/{id}/opportunity", elastic(a.setOpportunity))
	// Twenty CRM link: staff-only, like the Salesforce link above.
	mux.HandleFunc("GET /api/twenty/status", staffRead(a.twentyStatus))
	mux.HandleFunc("GET /api/twenty/evaluations", elastic(a.twentySearch))
	mux.HandleFunc("GET /api/pocs/{id}/twenty", staffRead(a.getTwenty))
	mux.HandleFunc("PUT /api/pocs/{id}/twenty", elastic(a.setTwenty))
	mux.HandleFunc("POST /api/pocs/{id}/twenty/import", elastic(a.importTwenty))
	mux.HandleFunc("POST /api/pocs/{id}/twenty/import-all", elastic(a.importAllTwenty))
	mux.HandleFunc("PUT /api/pocs/{id}/target", elastic(a.setTarget))

	mux.HandleFunc("GET /api/pocs/{id}/teams", a.requireAuth(a.listTeams))
	mux.HandleFunc("POST /api/pocs/{id}/teams", elastic(a.createTeam))
	mux.HandleFunc("PATCH /api/pocs/{id}/teams/{teamID}", elastic(a.updateTeam))
	mux.HandleFunc("DELETE /api/pocs/{id}/teams/{teamID}", elastic(a.deleteTeam))

	mux.HandleFunc("GET /api/pocs/{id}/sections", a.requireAuth(a.listSections))
	mux.HandleFunc("POST /api/pocs/{id}/sections", elastic(a.createSection))
	mux.HandleFunc("PATCH /api/pocs/{id}/sections/{sectionID}", elastic(a.updateSection))
	mux.HandleFunc("DELETE /api/pocs/{id}/sections/{sectionID}", elastic(a.deleteSection))

	mux.HandleFunc("GET /api/pocs/{id}/requirements", a.requireAuth(a.listRequirements))
	mux.HandleFunc("POST /api/pocs/{id}/requirements", elastic(a.createRequirement))
	mux.HandleFunc("GET /api/pocs/{id}/requirements/{reqID}", a.requireAuth(a.getRequirement))
	mux.HandleFunc("PATCH /api/pocs/{id}/requirements/{reqID}", elastic(a.patchRequirement))
	mux.HandleFunc("DELETE /api/pocs/{id}/requirements/{reqID}", elastic(a.deleteRequirement))
	// Customers may confirm; the store re-checks that they can see the POC.
	mux.HandleFunc("POST /api/pocs/{id}/requirements/{reqID}/confirm", a.requireAuth(a.confirmRequirement))

	mux.HandleFunc("GET /api/pocs/{id}/use-cases", a.requireAuth(a.listUseCases))
	mux.HandleFunc("POST /api/pocs/{id}/use-cases", elastic(a.createUseCase))
	mux.HandleFunc("PATCH /api/pocs/{id}/use-cases/{ucID}", elastic(a.updateUseCase))
	mux.HandleFunc("DELETE /api/pocs/{id}/use-cases/{ucID}", elastic(a.deleteUseCase))
	mux.HandleFunc("PUT /api/pocs/{id}/use-cases/{ucID}/requirements", elastic(a.setUseCaseRequirements))

	// The scorecard is readable by anyone on the engagement -- the customer sees
	// the same numbers the Elastic team does.
	mux.HandleFunc("GET /api/pocs/{id}/scorecard", a.requireAuth(a.scorecard))
	mux.HandleFunc("GET /api/pocs/{id}/activity", staffRead(a.activity))

	// Comments: customers may post, which with confirmation is the whole of what
	// they can write.
	mux.HandleFunc("GET /api/pocs/{id}/comments", a.requireAuth(a.listComments))
	mux.HandleFunc("POST /api/pocs/{id}/comments", a.requireAuth(a.addComment))
	mux.HandleFunc("DELETE /api/pocs/{id}/comments/{commentID}", a.requireAuth(a.deleteComment))

	// Running the engagement. Reads are open to everyone on it; writes are
	// Elastic staff only.
	mux.HandleFunc("GET /api/pocs/{id}/meetings", a.requireAuth(a.listMeetings))
	mux.HandleFunc("POST /api/pocs/{id}/meetings", elastic(a.createMeeting))
	mux.HandleFunc("PATCH /api/pocs/{id}/meetings/{meetingID}", elastic(a.patchMeeting))
	mux.HandleFunc("DELETE /api/pocs/{id}/meetings/{meetingID}", elastic(a.deleteMeeting))
	mux.HandleFunc("PUT /api/pocs/{id}/meetings/{meetingID}/attendees", elastic(a.putAttendees))

	// Recurring meetings. The occurrences are ordinary meetings on the routes
	// above; these manage only the pattern that generates them.
	mux.HandleFunc("GET /api/pocs/{id}/meeting-series", a.requireAuth(a.listMeetingSeries))
	mux.HandleFunc("POST /api/pocs/{id}/meeting-series", elastic(a.createMeetingSeries))
	mux.HandleFunc("PUT /api/pocs/{id}/meeting-series/{seriesID}", elastic(a.putMeetingSeries))
	mux.HandleFunc("DELETE /api/pocs/{id}/meeting-series/{seriesID}", elastic(a.deleteMeetingSeries))

	// Open questions. Staff author them; whichever side owes the answer
	// supplies it, so the answer route is open to customers too.
	// The engagement's cast list. Readable by everyone on it -- the customer's
	// own people are on it -- and written by staff, like the rest of authoring.
	mux.HandleFunc("GET /api/pocs/{id}/stakeholders", a.requireAuth(a.listStakeholders))
	mux.HandleFunc("POST /api/pocs/{id}/stakeholders", elastic(a.createStakeholder))
	mux.HandleFunc("PATCH /api/pocs/{id}/stakeholders/{stakeholderID}", elastic(a.patchStakeholder))
	mux.HandleFunc("DELETE /api/pocs/{id}/stakeholders/{stakeholderID}", elastic(a.deleteStakeholder))

	mux.HandleFunc("GET /api/pocs/{id}/questions", a.requireAuth(a.listQuestions))
	mux.HandleFunc("POST /api/pocs/{id}/questions", elastic(a.createQuestion))
	mux.HandleFunc("PATCH /api/pocs/{id}/questions/{questionID}", elastic(a.patchQuestion))
	mux.HandleFunc("POST /api/pocs/{id}/questions/{questionID}/answer", a.requireAuth(a.answerQuestion))
	mux.HandleFunc("DELETE /api/pocs/{id}/questions/{questionID}", elastic(a.deleteQuestion))

	mux.HandleFunc("GET /api/pocs/{id}/action-items", a.requireAuth(a.listActions))
	mux.HandleFunc("POST /api/pocs/{id}/action-items", elastic(a.createAction))
	mux.HandleFunc("PATCH /api/pocs/{id}/action-items/{itemID}", elastic(a.patchAction))
	mux.HandleFunc("DELETE /api/pocs/{id}/action-items/{itemID}", elastic(a.deleteAction))

	mux.HandleFunc("GET /api/pocs/{id}/sync", a.requireAuth(a.weeklySync))
	mux.HandleFunc("POST /api/pocs/{id}/digest/send", elastic(a.sendDigestNow))

	// Reuse. The catalog is not POC-scoped -- it is the shared library -- so it
	// is restricted to Elastic staff at the store layer as well as here.
	mux.HandleFunc("GET /api/ai/status", elastic(a.aiStatus))
	mux.HandleFunc("POST /api/pocs/{id}/ai/draft", elastic(a.aiDraft))
	mux.HandleFunc("POST /api/pocs/{id}/ai/draft-file", elastic(a.aiDraftFile))
	mux.HandleFunc("POST /api/pocs/{id}/ai/brief", elastic(a.aiBrief))
	mux.HandleFunc("POST /api/pocs/{id}/ai/draft-calls", elastic(a.aiDraftCalls))
	mux.HandleFunc("GET /api/pocs/{id}/ai/draft-calls/{job}", elastic(a.aiDraftCallsJob))
	mux.HandleFunc("GET /api/pocs/{id}/requirements/{reqID}/history", staffRead(a.requirementHistory))
	mux.HandleFunc("POST /api/pocs/{id}/clone", elastic(a.clonePOC))
	mux.HandleFunc("GET /api/insights", staffRead(a.insights))
	mux.HandleFunc("GET /api/templates", staffRead(a.listTemplates))
	mux.HandleFunc("POST /api/templates", elastic(a.createTemplate))
	mux.HandleFunc("POST /api/pocs/{id}/save-as-template", elastic(a.saveAsTemplate))
	mux.HandleFunc("GET /api/catalog", staffRead(a.listCatalog))
	mux.HandleFunc("DELETE /api/catalog/{entryID}", elastic(a.deleteCatalogEntry))
	mux.HandleFunc("POST /api/pocs/{id}/catalog-add", elastic(a.addToCatalog))
	mux.HandleFunc("POST /api/pocs/{id}/catalog-insert", elastic(a.insertFromCatalog))

	// The report. Readable by anyone on the engagement.
	mux.HandleFunc("GET /api/pocs/{id}/report.pdf", a.requireAuth(a.reportPDF))
	mux.HandleFunc("POST /api/pocs/{id}/reports", elastic(a.archiveReport))
	mux.HandleFunc("GET /api/pocs/{id}/reports", a.requireAuth(a.listReports))
	mux.HandleFunc("GET /api/pocs/{id}/reports/{reportID}/pdf", a.requireAuth(a.archivedReportPDF))
	mux.HandleFunc("GET /api/pocs/{id}/signoffs", a.requireAuth(a.listSignoffs))
	mux.HandleFunc("POST /api/pocs/{id}/signoffs", a.requireAuth(a.signReport))

	// Evidence: staff upload and delete; everyone on the engagement views.
	mux.HandleFunc("POST /api/pocs/{id}/evidence", elastic(a.uploadEvidence))
	mux.HandleFunc("GET /api/pocs/{id}/evidence", a.requireAuth(a.listEvidence))
	mux.HandleFunc("GET /api/pocs/{id}/evidence/{evidenceID}/file", a.requireAuth(a.downloadEvidence))
	mux.HandleFunc("DELETE /api/pocs/{id}/evidence/{evidenceID}", elastic(a.deleteEvidence))

	// Everything that is not an API route is the single-page app.
	mux.Handle("/", webui.Handler())

	return a.withLogging(a.withSecurityHeaders(mux))
}

// ------------------------------------------------------------- middleware

func (a *API) authenticate(r *http.Request) (store.User, bool) {
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		return store.User{}, false
	}
	u, err := a.store.UserBySession(r.Context(), auth.HashSessionToken(c.Value))
	if err != nil {
		return store.User{}, false
	}
	return u, true
}

func (a *API) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := a.authenticate(r)
		if !ok {
			writeErr(w, http.StatusUnauthorized, "authentication required")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), userKey, u)))
	}
}

func (a *API) requireRole(next http.HandlerFunc, roles ...store.Role) http.HandlerFunc {
	return a.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		u, _ := userFrom(r.Context())
		for _, want := range roles {
			if u.Role == want {
				next(w, r)
				return
			}
		}
		writeErr(w, http.StatusForbidden, "not permitted")
	})
}

// withSecurityHeaders sets the browser-side hardening headers on every
// response. The app is fully self-contained -- no CDN scripts, no external
// fonts -- so the CSP allows only same-origin, plus the inline style
// attributes React uses. HSTS is sent only when cookies are already
// Secure-only, i.e. when the deployment actually speaks HTTPS.
func (a *API) withSecurityHeaders(next http.Handler) http.Handler {
	build := webui.Build()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		if build != "" {
			// Lets a browser running an older bundle notice and reload itself.
			h.Set("X-Pocd-Build", build)
		}
		h.Set("Content-Security-Policy",
			"default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; "+
				"img-src 'self' data: blob:; media-src 'self'; connect-src 'self'; "+
				"object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if a.cfg.CookieSecure {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

func (a *API) withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		slog.Info("request",
			"method", r.Method, "path", r.URL.Path,
			"dur_ms", time.Since(start).Milliseconds())
	})
}

// clientIP respects X-Forwarded-For only when explicitly told to trust the proxy;
// otherwise a client could forge its own address into the audit log.
func (a *API) clientIP(r *http.Request) string {
	if a.cfg.TrustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			return strings.TrimSpace(strings.Split(xff, ",")[0])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return ""
	}
	return host
}

// ------------------------------------------------------------- helpers

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decode(r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func (a *API) audit(ctx context.Context, e store.AuditEntry) {
	if err := a.store.Audit(ctx, e); err != nil {
		// An audit write must never fail the user's operation, but losing one
		// is serious enough to be loud in the logs.
		slog.Error("audit write failed", "action", e.Action, "err", err)
	}
}

var errBadInput = errors.New("invalid request body")

// SweepLimiter drops expired rate-limit windows periodically. Without it the
// attempt map only ever grows -- slowly, but a long-lived server would carry
// every address that ever failed a login.
func (a *API) SweepLimiter(ctx context.Context) {
	t := time.NewTicker(30 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			a.limiter.Sweep()
			a.jobs.sweep() // finished transcript drafts, an hour after they end
		}
	}
}
