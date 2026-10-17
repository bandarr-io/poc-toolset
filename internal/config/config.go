// Package config loads all runtime configuration from the environment.
//
// CONSTRAINTS.md rule 1: configuration comes from environment variables only.
// Nothing here reads a file, and nothing has a hardcoded host, port, or credential.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	// Port is the TCP port to listen on. Platforms inject this; rule 3.
	Port string

	// DatabaseURL is a single Postgres connection string; rule 2.
	DatabaseURL string

	// Env is a free-form label ("local", "pi", "production") used only in logs.
	Env string

	// CookieSecure controls the Secure attribute on the session cookie.
	//
	// This must be true anywhere reachable over HTTPS. It is configurable rather
	// than hardcoded because the development box serves plain HTTP over Tailscale,
	// where a Secure cookie would never be sent -- discovered by the /_proxy check
	// in step 1.
	CookieSecure bool

	// TrustProxy makes the app believe X-Forwarded-* headers. Only enable it
	// behind a proxy that overwrites them; otherwise a client can forge its IP.
	TrustProxy bool

	// SessionTTL is how long a login lasts.
	SessionTTL time.Duration

	// BootstrapAdminEmail is allowlisted as an admin when the database has no
	// users at all. Ignored once anyone exists.
	BootstrapAdminEmail string

	// Google Workspace sign-in (OIDC). Optional: with no client ID the login
	// page shows only the password form. SSO is authentication only -- the
	// allowlist remains the authorization gate.
	GoogleClientID     string
	GoogleClientSecret string
	// PublicURL is the externally visible origin, needed to build the OAuth
	// redirect URI (e.g. https://nexus.tail9f3c0e.ts.net).
	PublicURL string

	// Object storage for evidence files (S3 API; MinIO today). All optional:
	// with no endpoint the evidence feature reports itself unconfigured.
	// SMTP settings turn outbound email on. Empty host or from means email is
	// disabled: the app behaves identically, messages are logged not sent.
	SMTPHost     string
	SMTPPort     string
	SMTPUsername string
	SMTPPassword string
	SMTPFrom     string
	SMTPFromName string
	// MailProvider is "ses" to send through Amazon SES with the AWS
	// credential chain, or empty/"smtp" for a classic SMTP server.
	MailProvider string

	// BedrockModelID turns the AI copilot on. Empty (the default) means the
	// feature does not exist: no endpoints answer, no UI shows. AWS credentials
	// and region come from the standard AWS env/chain; rule 1, env-only.
	BedrockModelID string

	// Twenty CRM. Both set turns the integration on; either empty means the
	// feature does not exist. The key is Touchstone's own workspace API key,
	// never one shared with other tooling.
	TwentyURL    string
	TwentyAPIKey string

	BlobEndpoint  string
	BlobAccessKey string
	BlobSecretKey string
	BlobBucket    string
	BlobUseSSL    bool
}

func Load() (Config, error) {
	sessionTTL, err := time.ParseDuration(getenv("SESSION_TTL", "168h"))
	if err != nil {
		return Config{}, fmt.Errorf("SESSION_TTL: %w", err)
	}

	c := Config{
		Port:                getenv("PORT", "8080"),
		DatabaseURL:         os.Getenv("DATABASE_URL"),
		Env:                 getenv("APP_ENV", "local"),
		CookieSecure:        getbool("SESSION_COOKIE_SECURE", true),
		TrustProxy:          getbool("TRUST_PROXY", false),
		SessionTTL:          sessionTTL,
		BootstrapAdminEmail: os.Getenv("BOOTSTRAP_ADMIN_EMAIL"),
		GoogleClientID:      os.Getenv("GOOGLE_CLIENT_ID"),
		GoogleClientSecret:  os.Getenv("GOOGLE_CLIENT_SECRET"),
		PublicURL:           strings.TrimRight(os.Getenv("PUBLIC_URL"), "/"),
		SMTPHost:            os.Getenv("SMTP_HOST"),
		SMTPPort:            getenv("SMTP_PORT", "587"),
		SMTPUsername:        os.Getenv("SMTP_USERNAME"),
		SMTPPassword:        os.Getenv("SMTP_PASSWORD"),
		SMTPFrom:            os.Getenv("SMTP_FROM"),
		SMTPFromName:        getenv("SMTP_FROM_NAME", "Touchstone"),
		MailProvider:        os.Getenv("MAIL_PROVIDER"),
		BedrockModelID:      os.Getenv("BEDROCK_MODEL_ID"),
		TwentyURL:           strings.TrimRight(os.Getenv("TWENTY_URL"), "/"),
		TwentyAPIKey:        os.Getenv("TWENTY_API_KEY"),
		BlobEndpoint:        os.Getenv("BLOB_ENDPOINT"),
		BlobAccessKey:       os.Getenv("BLOB_ACCESS_KEY"),
		BlobSecretKey:       os.Getenv("BLOB_SECRET_KEY"),
		BlobBucket:          getenv("BLOB_BUCKET", "evidence"),
		BlobUseSSL:          getbool("BLOB_USE_SSL", false),
	}
	if c.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	return c, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// getbool defaults to the safer value when unset or unparseable.
func getbool(key string, fallback bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}
