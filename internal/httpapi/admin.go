package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/bandarr-io/poc-toolset/internal/auth"
	"github.com/bandarr-io/poc-toolset/internal/store"
)

// ---------------------------------------------------------------- users

func (a *API) listUsers(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	users, err := a.store.ListUsers(r.Context(), u)
	if err != nil {
		writeStoreErr(w, err, "could not list users")
		return
	}
	out := make([]map[string]any, 0, len(users))
	for _, usr := range users {
		m := publicUser(usr)
		m["status"] = usr.Status
		if usr.LastLoginAt.Valid {
			m["last_login_at"] = usr.LastLoginAt.Time
		} else {
			m["last_login_at"] = nil
		}
		out = append(out, m)
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": out})
}

func (a *API) patchUser(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req struct {
		Status string `json:"status"`
		Role   string `json:"role"`
	}
	if err := decode(r, &req); err != nil || (req.Status == "") == (req.Role == "") {
		writeErr(w, http.StatusBadRequest, "send exactly one of status or role")
		return
	}
	var usr store.User
	var err error
	action := "user.status"
	detail := map[string]any{}
	if req.Role != "" {
		before, _ := a.store.GetUserByID(r.Context(), r.PathValue("userID"))
		usr, err = a.store.SetUserRole(r.Context(), u, r.PathValue("userID"), store.Role(req.Role))
		action = "user.role"
		detail["changes"] = map[string][2]string{"role": {string(before.Role), req.Role}}
	} else {
		usr, err = a.store.SetUserStatus(r.Context(), u, r.PathValue("userID"), req.Status)
		detail["status"] = req.Status
	}
	if err != nil {
		writeStoreErr(w, err, "could not update user")
		return
	}
	detail["email"] = usr.Email
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, Action: action,
		EntityType: "user", EntityID: usr.ID,
		Detail: detail, IP: a.clientIP(r),
	})
	m := publicUser(usr)
	m["status"] = usr.Status
	writeJSON(w, http.StatusOK, m)
}

// ---------------------------------------------------------------- invites

func (a *API) listInvites(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	invites, err := a.store.ListOpenInvites(r.Context(), u)
	if err != nil {
		writeStoreErr(w, err, "could not list invites")
		return
	}
	out := make([]map[string]any, 0, len(invites))
	for _, inv := range invites {
		m := map[string]any{"id": inv.ID, "email": inv.Email, "role": inv.Role}
		if inv.POCID.Valid {
			m["poc_id"] = inv.POCID.String
		} else {
			m["poc_id"] = nil
		}
		if inv.ExpiresAt.Valid {
			m["expires_at"] = inv.ExpiresAt.Time
		} else {
			m["expires_at"] = nil
		}
		out = append(out, m)
	}
	writeJSON(w, http.StatusOK, map[string]any{"invites": out})
}

func (a *API) revokeInvite(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	id := r.PathValue("inviteID")
	if err := a.store.RevokeInvite(r.Context(), u, id); err != nil {
		writeStoreErr(w, err, "could not revoke invite")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, Action: "invite.revoke",
		EntityType: "allowed_email", EntityID: id, IP: a.clientIP(r),
	})
	w.WriteHeader(http.StatusNoContent)
}

// ---------------------------------------------------------------- resets

// createReset mints a one-time reset link the admin hands over out of band.
// The raw token appears exactly once, in this response.
func (a *API) createReset(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	userID := r.PathValue("userID")

	token, hash, err := auth.NewSessionToken()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not mint a reset token")
		return
	}
	if err := a.store.CreatePasswordReset(r.Context(), u, userID, hash, 24*time.Hour); err != nil {
		writeStoreErr(w, err, "could not create the reset")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, Action: "user.reset_issued",
		EntityType: "user", EntityID: userID, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusCreated, map[string]any{
		"token":      token,
		"path":       "/#/reset/" + token,
		"expires_in": "24h",
	})
}

// consumeReset is unauthenticated by nature -- the token is the credential.
// Rate limited by address so tokens cannot be guessed at volume.
func (a *API) consumeReset(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	if !a.limiter.Allow("reset|" + a.clientIP(r)) {
		writeErr(w, http.StatusTooManyRequests, "too many attempts, try again later")
		return
	}
	if len(req.Password) < 12 {
		writeErr(w, http.StatusBadRequest, "password must be at least 12 characters")
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not process password")
		return
	}
	usr, err := a.store.ConsumePasswordReset(r.Context(), auth.HashSessionToken(req.Token), hash)
	if errors.Is(err, store.ErrResetInvalid) {
		writeErr(w, http.StatusForbidden, err.Error())
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not reset the password")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: usr.ID, ActorEmail: usr.Email, Action: "user.reset_used", IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusOK, map[string]string{"status": "password set", "email": usr.Email})
}

// changePassword is the logged-in path: current password required, other
// sessions ended, this one kept.
func (a *API) changePassword(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	if len(req.New) < 12 {
		writeErr(w, http.StatusBadRequest, "password must be at least 12 characters")
		return
	}
	_, hash, err := a.store.GetUserByEmail(r.Context(), u.Email)
	if err != nil || auth.VerifyPassword(req.Current, hash) != nil {
		writeErr(w, http.StatusForbidden, "current password is incorrect")
		return
	}
	newHash, err := auth.HashPassword(req.New)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not process password")
		return
	}
	var keep []byte
	if c, err := r.Cookie(sessionCookie); err == nil {
		keep = auth.HashSessionToken(c.Value)
	}
	if err := a.store.ChangePassword(r.Context(), u, newHash, keep); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not change password")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, Action: "user.password_changed", IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusOK, map[string]string{"status": "password changed"})
}

// listAudit serves the global audit view: everything the app records,
// including auth events, newest first. Admin only, read only.
func (a *API) listAudit(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	q := r.URL.Query().Get("q")
	beforeID, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	events, err := a.store.ListAudit(r.Context(), u, q, beforeID, limit)
	if err != nil {
		writeStoreErr(w, err, "could not list audit events")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": events})
}

// forgotPassword is the self-service door: it emails a one-time link to the
// address if an active account owns it. The response never varies, so this
// cannot be used to discover which addresses have accounts. Rate-limited by
// IP, and a no-op when email is not configured -- there would be no way to
// deliver the link.
func (a *API) forgotPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	if !a.limiter.Allow("forgot|" + a.clientIP(r)) {
		writeErr(w, http.StatusTooManyRequests, "too many attempts; wait a few minutes")
		return
	}
	// The same answer in every case: found, not found, disabled, mail off.
	answer := func() {
		writeJSON(w, http.StatusOK, map[string]string{
			"status": "If an account exists for that address, a reset link is on its way.",
		})
	}
	email := strings.TrimSpace(req.Email)
	if email == "" || a.mail == nil || !a.mail.Enabled() {
		answer()
		return
	}

	token, hash, err := auth.NewSessionToken()
	if err != nil {
		answer()
		return
	}
	u, ok, err := a.store.CreateSelfServiceReset(r.Context(), email, hash, 24*time.Hour)
	if err != nil || !ok {
		answer()
		return
	}
	a.sendAsync(a.resetEmail(u.Email, a.appURL()+"/#/reset/"+token), "password reset")
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, Action: "user.reset_self_service",
		EntityType: "user", EntityID: u.ID, IP: a.clientIP(r),
	})
	answer()
}
