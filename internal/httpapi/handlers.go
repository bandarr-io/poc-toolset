package httpapi

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/bandarr-io/poc-toolset/internal/auth"
	"github.com/bandarr-io/poc-toolset/internal/store"
)

func (a *API) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "env": a.cfg.Env})
}

func (a *API) dbcheck(w http.ResponseWriter, r *http.Request) {
	if err := a.store.Ping(r.Context()); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"status": "error", "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

// ------------------------------------------------------------- auth

type registerReq struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
}

// register creates an account, but only for an email an admin already placed on
// the allowlist. There is no open registration.
func (a *API) register(w http.ResponseWriter, r *http.Request) {
	var req registerReq
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	req.Email = strings.TrimSpace(req.Email)
	if req.Email == "" {
		writeErr(w, http.StatusBadRequest, "email is required")
		return
	}
	// Hashing is deliberately expensive; do not let an anonymous caller spend
	// our CPU freely. Same limiter discipline as login and reset.
	if !a.limiter.Allow("register|" + a.clientIP(r)) {
		writeErr(w, http.StatusTooManyRequests, "too many attempts, try again later")
		return
	}
	// 12 is a floor, not a policy. Long passphrases beat short complexity rules.
	if len(req.Password) < 12 {
		writeErr(w, http.StatusBadRequest, "password must be at least 12 characters")
		return
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not process password")
		return
	}

	u, err := a.store.Register(r.Context(), req.Email, req.DisplayName, hash)
	switch {
	case errors.Is(err, store.ErrNotInvited):
		// Deliberately the same message for "not invited" and "already used":
		// an outsider should not be able to probe who has been invited.
		writeErr(w, http.StatusForbidden, "that email cannot register")
		return
	case errors.Is(err, store.ErrInviteExpired):
		writeErr(w, http.StatusForbidden, "that invitation has expired")
		return
	case errors.Is(err, store.ErrEmailTaken):
		writeErr(w, http.StatusForbidden, "that email cannot register")
		return
	case err != nil:
		writeErr(w, http.StatusInternalServerError, "could not create account")
		return
	}

	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, Action: "user.register",
		EntityType: "user", EntityID: u.ID, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusCreated, publicUser(u))
}

type loginReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (a *API) login(w http.ResponseWriter, r *http.Request) {
	var req loginReq
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}

	// Rate limit on address as well as email, so neither a single account nor a
	// single source can be hammered.
	key := strings.ToLower(strings.TrimSpace(req.Email)) + "|" + a.clientIP(r)
	if !a.limiter.Allow(key) {
		a.audit(r.Context(), store.AuditEntry{
			ActorEmail: req.Email, Action: "auth.login.rate_limited", IP: a.clientIP(r),
		})
		writeErr(w, http.StatusTooManyRequests, "too many attempts, try again later")
		return
	}

	u, hash, err := a.store.GetUserByEmail(r.Context(), req.Email)
	if err != nil || u.Status != "active" || hash == "" {
		// Spend the time anyway so a missing account is not distinguishable from
		// a wrong password by how long the response takes.
		_ = auth.VerifyPassword(req.Password, dummyHash)
		writeErr(w, http.StatusUnauthorized, "invalid email or password")
		return
	}
	if err := auth.VerifyPassword(req.Password, hash); err != nil {
		a.audit(r.Context(), store.AuditEntry{
			ActorID: u.ID, ActorEmail: u.Email, Action: "auth.login.failed", IP: a.clientIP(r),
		})
		writeErr(w, http.StatusUnauthorized, "invalid email or password")
		return
	}

	token, tokenHash, err := auth.NewSessionToken()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not start session")
		return
	}
	expires := time.Now().Add(a.cfg.SessionTTL)
	if err := a.store.CreateSession(r.Context(), u.ID, tokenHash, expires, r.UserAgent(), a.clientIP(r)); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not start session")
		return
	}

	a.limiter.Reset(key)
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,
		Secure:   a.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, Action: "auth.login", IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusOK, publicUser(u))
}

func (a *API) logout(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	if c, err := r.Cookie(sessionCookie); err == nil {
		_ = a.store.DeleteSession(r.Context(), auth.HashSessionToken(c.Value))
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: a.cfg.CookieSecure, SameSite: http.SameSiteLaxMode,
	})
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, Action: "auth.logout", IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusOK, map[string]string{"status": "signed out"})
}

func (a *API) me(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	writeJSON(w, http.StatusOK, publicUser(u))
}

// ------------------------------------------------------------- pocs

func (a *API) listPOCs(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	pocs, err := a.store.ListPOCs(r.Context(), u)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not list POCs")
		return
	}
	out := make([]map[string]any, 0, len(pocs))
	for _, p := range pocs {
		out = append(out, publicPOC(p))
	}
	writeJSON(w, http.StatusOK, map[string]any{"pocs": out})
}

func (a *API) getPOC(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	p, err := a.store.GetPOC(r.Context(), u, r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not load POC")
		return
	}
	writeJSON(w, http.StatusOK, publicPOC(p))
}

type createPOCReq struct {
	CustomerName string `json:"customer_name"`
	Slug         string `json:"slug"`
}

func (a *API) createPOC(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req createPOCReq
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	if strings.TrimSpace(req.CustomerName) == "" || strings.TrimSpace(req.Slug) == "" {
		writeErr(w, http.StatusBadRequest, "customer_name and slug are required")
		return
	}

	p, err := a.store.CreatePOC(r.Context(), u, req.CustomerName, req.Slug)
	if errors.Is(err, store.ErrNotAllowed) {
		writeErr(w, http.StatusForbidden, "not permitted")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not create POC")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: p.ID, Action: "poc.create",
		EntityType: "poc", EntityID: p.ID,
		Detail: map[string]any{"customer_name": p.CustomerName}, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusCreated, publicPOC(p))
}

// ------------------------------------------------------------- invites

type inviteReq struct {
	Email     string `json:"email"`
	Role      string `json:"role"`
	POCID     string `json:"poc_id"`
	ExpiresIn string `json:"expires_in"`
}

func (a *API) invite(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req inviteReq
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}

	var expires time.Time
	if req.ExpiresIn != "" {
		d, err := time.ParseDuration(req.ExpiresIn)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "expires_in must be a duration such as 168h")
			return
		}
		expires = time.Now().Add(d)
	}

	inv, err := a.store.Invite(r.Context(), u, req.Email, store.Role(req.Role), req.POCID, expires)
	if errors.Is(err, store.ErrNotAllowed) {
		writeErr(w, http.StatusForbidden, "not permitted")
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	// Best effort, after the invite exists: the allowlist entry is the real
	// grant, the email is only a convenience.
	var engagement string
	if req.POCID != "" {
		if p, err := a.store.GetPOC(r.Context(), u, req.POCID); err == nil {
			engagement = p.CustomerName
		}
	}
	inviter := u.DisplayName
	if inviter == "" {
		inviter = u.Email
	}
	a.sendAsync(a.inviteEmail(inv.Email, store.Role(req.Role), inviter, engagement), "invite")

	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: req.POCID, Action: "invite.create",
		EntityType: "allowed_email", EntityID: inv.ID,
		Detail: map[string]any{"email": inv.Email, "role": string(inv.Role)}, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusCreated, map[string]any{
		"id": inv.ID, "email": inv.Email, "role": inv.Role,
	})
}

// ------------------------------------------------------------- shaping

// publicUser is what leaves the server. Password hashes never appear here.
func publicUser(u store.User) map[string]any {
	return map[string]any{
		"id":             u.ID,
		"email":          u.Email,
		"display_name":   u.DisplayName,
		"role":           u.Role,
		"digest_opt_out": u.DigestOptOut,
	}
}

func publicPOC(p store.POC) map[string]any {
	return map[string]any{
		"id":                  p.ID,
		"customer_name":       p.CustomerName,
		"slug":                p.Slug,
		"status":              p.Status,
		"universal_pass_fail": p.UniversalPassFail,
		"created_at":          p.CreatedAt,
		"is_template":         p.IsTemplate,
		"target_close_on":     nullDate(p.TargetCloseOn),
	}
}

func nullDate(t sql.NullTime) any {
	if !t.Valid {
		return nil
	}
	return t.Time.Format("2006-01-02")
}

// dummyHash is a real Argon2id hash of a random value, used to spend comparable
// time on logins for accounts that do not exist.
const dummyHash = "$argon2id$v=19$m=65536,t=3,p=2$YWJjZGVmZ2hpamtsbW5vcA$" +
	"kZ7VuGZBhTIJKrPfLwMHBmcAqPKk8gLbBBHXqPZQMlA"

// clientError receives browser-side crash reports and logs them. No auth --
// crashes happen on the login page too -- so the body is size-capped and the
// content goes nowhere but the log.
func (a *API) clientError(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Message string `json:"message"`
		Detail  string `json:"detail"`
		URL     string `json:"url"`
		UA      string `json:"ua"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	clip := func(s string, n int) string {
		if len(s) > n {
			return s[:n]
		}
		return s
	}
	slog.Error("client error",
		"message", clip(req.Message, 500), "detail", clip(req.Detail, 1500),
		"url", clip(req.URL, 300), "ua", clip(req.UA, 200), "ip", a.clientIP(r))
	w.WriteHeader(http.StatusNoContent)
}
