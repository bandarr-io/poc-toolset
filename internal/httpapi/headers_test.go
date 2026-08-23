package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bandarr-io/poc-toolset/internal/config"
)

// TestSecurityHeaders proves every response carries the hardening headers,
// and that HSTS follows the Secure-cookie setting rather than being sent
// over plain HTTP where it would be meaningless.
func TestSecurityHeaders(t *testing.T) {
	for _, secure := range []bool{false, true} {
		a := New(nil, config.Config{CookieSecure: secure}, nil)
		h := a.withSecurityHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))

		for _, name := range []string{
			"Content-Security-Policy", "X-Content-Type-Options",
			"X-Frame-Options", "Referrer-Policy", "Permissions-Policy",
		} {
			if rec.Header().Get(name) == "" {
				t.Errorf("secure=%v: %s not set", secure, name)
			}
		}
		if got := rec.Header().Get("Strict-Transport-Security") != ""; got != secure {
			t.Errorf("HSTS present=%v, want %v", got, secure)
		}
	}
}
