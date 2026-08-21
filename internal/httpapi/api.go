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
	"time"

	"poc-toolset/internal/auth"
	"poc-toolset/internal/config"
	"poc-toolset/internal/store"
)

const sessionCookie = "pocd_session"

type API struct {
	store   *store.Store
	cfg     config.Config
	limiter *auth.Limiter
}

func New(s *store.Store, cfg config.Config) *API {
	return &API{
		store:   s,
		cfg:     cfg,
		limiter: auth.NewLimiter(10, 15*time.Minute),
	}
}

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

	mux.HandleFunc("POST /api/auth/register", a.register)
	mux.HandleFunc("POST /api/auth/login", a.login)
	mux.HandleFunc("POST /api/auth/logout", a.requireAuth(a.logout))
	mux.HandleFunc("GET /api/auth/me", a.requireAuth(a.me))

	mux.HandleFunc("GET /api/pocs", a.requireAuth(a.listPOCs))
	mux.HandleFunc("POST /api/pocs", a.requireRole(a.createPOC, store.RoleAdmin, store.RoleOperator))
	mux.HandleFunc("GET /api/pocs/{id}", a.requireAuth(a.getPOC))

	mux.HandleFunc("POST /api/invites", a.requireRole(a.invite, store.RoleAdmin))

	return a.withLogging(mux)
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
