package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/bandarr-io/poc-toolset/internal/auth"
	"github.com/bandarr-io/poc-toolset/internal/store"
)

// Google Workspace sign-in, authorization-code flow against Google's OIDC
// endpoints. Deliberate shape:
//
//   - SSO is AUTHENTICATION only. Whether the address may use this app is still
//     decided by the allowlist: an existing active account signs in, an
//     allowlisted-but-unregistered address gets an account created (with no
//     password -- Google is its only door), and anyone else is turned away.
//   - The token exchange happens server-to-server over TLS and identity comes
//     from Google's userinfo endpoint, so no JWT verification stack is needed.
//   - A short-lived state cookie binds callback to start (CSRF).

const (
	googleAuthURL     = "https://accounts.google.com/o/oauth2/v2/auth"
	googleTokenURL    = "https://oauth2.googleapis.com/token"
	googleUserinfoURL = "https://openidconnect.googleapis.com/v1/userinfo"
	stateCookie       = "pocd_oauth_state"
)

func (a *API) googleEnabled() bool {
	return a.cfg.GoogleClientID != "" && a.cfg.GoogleClientSecret != "" && a.cfg.PublicURL != ""
}

func (a *API) googleRedirectURI() string {
	return a.cfg.PublicURL + "/api/auth/google/callback"
}

// authMethods tells the login page which doors exist.
func (a *API) authMethods(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"password": true,
		"google":   a.googleEnabled(),
	})
}

// googleStart sets the state cookie and hands the browser to Google.
func (a *API) googleStart(w http.ResponseWriter, r *http.Request) {
	if !a.googleEnabled() {
		writeErr(w, http.StatusNotFound, "Google sign-in is not configured")
		return
	}
	state, _, err := auth.NewSessionToken()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not start sign-in")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: stateCookie, Value: state, Path: "/api/auth/google",
		MaxAge: 600, HttpOnly: true, Secure: a.cfg.CookieSecure, SameSite: http.SameSiteLaxMode,
	})
	q := url.Values{
		"client_id":     {a.cfg.GoogleClientID},
		"redirect_uri":  {a.googleRedirectURI()},
		"response_type": {"code"},
		"scope":         {"openid email profile"},
		"state":         {state},
		"prompt":        {"select_account"},
	}
	http.Redirect(w, r, googleAuthURL+"?"+q.Encode(), http.StatusFound)
}

type googleUserinfo struct {
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
}

// googleCallback finishes the flow. Failures land back on the login page with a
// human-readable reason rather than a bare JSON error, because the actor here
// is a person mid-redirect, not an API client.
func (a *API) googleCallback(w http.ResponseWriter, r *http.Request) {
	deny := func(msg string) {
		http.Redirect(w, r, "/?sso_error="+url.QueryEscape(msg), http.StatusFound)
	}
	if !a.googleEnabled() {
		deny("Google sign-in is not configured")
		return
	}
	c, err := r.Cookie(stateCookie)
	if err != nil || c.Value == "" || c.Value != r.URL.Query().Get("state") {
		deny("Sign-in session expired — try again")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: stateCookie, Value: "", Path: "/api/auth/google", MaxAge: -1})

	code := r.URL.Query().Get("code")
	if code == "" {
		deny("Google did not complete the sign-in")
		return
	}

	info, err := a.exchangeGoogle(r.Context(), code)
	if err != nil {
		deny("Could not verify the sign-in with Google")
		return
	}
	if !info.EmailVerified || info.Email == "" {
		deny("Google reports that address as unverified")
		return
	}

	u, _, err := a.store.GetUserByEmail(r.Context(), info.Email)
	switch {
	case err == nil:
		if u.Status != "active" {
			deny("That account is disabled")
			return
		}
	case errors.Is(err, store.ErrNotFound):
		// Not registered yet: the allowlist decides. Register consumes the
		// invite atomically; empty password hash means Google is the only door.
		u, err = a.store.Register(r.Context(), info.Email, info.Name, "")
		if errors.Is(err, store.ErrNotInvited) || errors.Is(err, store.ErrInviteExpired) {
			deny("That Google account has not been invited to this app")
			return
		}
		if err != nil {
			deny("Could not create the account")
			return
		}
		a.audit(r.Context(), store.AuditEntry{
			ActorID: u.ID, ActorEmail: u.Email, Action: "user.register",
			EntityType: "user", EntityID: u.ID,
			Detail: map[string]any{"method": "google"}, IP: a.clientIP(r),
		})
	default:
		deny("Could not look up the account")
		return
	}

	token, tokenHash, err := auth.NewSessionToken()
	if err != nil {
		deny("Could not start a session")
		return
	}
	expires := time.Now().Add(a.cfg.SessionTTL)
	if err := a.store.CreateSession(r.Context(), u.ID, tokenHash, expires, r.UserAgent(), a.clientIP(r)); err != nil {
		deny("Could not start a session")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", Expires: expires,
		HttpOnly: true, Secure: a.cfg.CookieSecure, SameSite: http.SameSiteLaxMode,
	})
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, Action: "auth.login",
		Detail: map[string]any{"method": "google"}, IP: a.clientIP(r),
	})
	http.Redirect(w, r, "/", http.StatusFound)
}

// exchangeGoogle trades the code for tokens and asks Google who this is.
func (a *API) exchangeGoogle(ctx context.Context, code string) (googleUserinfo, error) {
	client := &http.Client{Timeout: 10 * time.Second}

	form := url.Values{
		"code":          {code},
		"client_id":     {a.cfg.GoogleClientID},
		"client_secret": {a.cfg.GoogleClientSecret},
		"redirect_uri":  {a.googleRedirectURI()},
		"grant_type":    {"authorization_code"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, googleTokenURL,
		strings.NewReader(form.Encode()))
	if err != nil {
		return googleUserinfo{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := client.Do(req)
	if err != nil {
		return googleUserinfo{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return googleUserinfo{}, fmt.Errorf("token exchange: HTTP %d", resp.StatusCode)
	}
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tok); err != nil || tok.AccessToken == "" {
		return googleUserinfo{}, fmt.Errorf("token exchange: no access token")
	}

	uiReq, err := http.NewRequestWithContext(ctx, http.MethodGet, googleUserinfoURL, nil)
	if err != nil {
		return googleUserinfo{}, err
	}
	uiReq.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	uiResp, err := client.Do(uiReq)
	if err != nil {
		return googleUserinfo{}, err
	}
	defer uiResp.Body.Close()
	if uiResp.StatusCode != http.StatusOK {
		return googleUserinfo{}, fmt.Errorf("userinfo: HTTP %d", uiResp.StatusCode)
	}
	var info googleUserinfo
	if err := json.NewDecoder(uiResp.Body).Decode(&info); err != nil {
		return googleUserinfo{}, err
	}
	return info, nil
}
