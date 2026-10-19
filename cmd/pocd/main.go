// Command pocd is the POC operating system server.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"fmt"

	"github.com/bandarr-io/poc-toolset/internal/ai"
	"github.com/bandarr-io/poc-toolset/internal/blob"
	"github.com/bandarr-io/poc-toolset/internal/config"
	"github.com/bandarr-io/poc-toolset/internal/db"
	"github.com/bandarr-io/poc-toolset/internal/httpapi"
	"github.com/bandarr-io/poc-toolset/internal/store"
	"github.com/bandarr-io/poc-toolset/internal/twenty"
)

func main() {
	// CONSTRAINTS.md rule 4: log to stdout, never to a file.
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := db.Migrate(pool); err != nil {
		return err
	}
	version, _ := db.Version(pool)
	slog.Info("migrations applied", "version", version)

	st := store.New(pool)

	// On a database with no users at all, allowlist the bootstrap admin so there
	// is a way in. Silently does nothing once anyone exists.
	if seeded, err := st.BootstrapAdminInvite(ctx, cfg.BootstrapAdminEmail); err != nil {
		return err
	} else if seeded {
		slog.Info("bootstrap admin allowlisted -- register this address to claim it",
			"email", cfg.BootstrapAdminEmail)
	}

	if !cfg.CookieSecure {
		slog.Warn("session cookies are NOT marked Secure -- acceptable only for local or tailnet development")
	}

	// Object storage is optional: without it the app runs and the evidence
	// endpoints say so, rather than the whole server refusing to start.
	var bs blob.Store
	if cfg.BlobEndpoint != "" {
		bs, err = blob.New(ctx, blob.Config{
			Endpoint: cfg.BlobEndpoint, AccessKey: cfg.BlobAccessKey,
			SecretKey: cfg.BlobSecretKey, Bucket: cfg.BlobBucket, UseSSL: cfg.BlobUseSSL,
		})
		if err != nil {
			return fmt.Errorf("object storage: %w", err)
		}
		slog.Info("object storage connected", "endpoint", cfg.BlobEndpoint, "bucket", cfg.BlobBucket)
	} else {
		slog.Warn("object storage not configured -- evidence uploads disabled")
	}

	var aic ai.Client
	if cfg.BedrockModelID != "" {
		aic, err = ai.NewBedrock(ctx, cfg.BedrockModelID)
		if err != nil {
			return fmt.Errorf("bedrock: %w", err)
		}
		slog.Info("copilot enabled", "model", cfg.BedrockModelID)
	}
	api := httpapi.NewWithAI(st, cfg, bs, aic)
	if cfg.TwentyURL != "" && cfg.TwentyAPIKey != "" {
		api.SetCRM(twenty.New(cfg.TwentyURL, cfg.TwentyAPIKey))
		slog.Info("twenty integration enabled", "url", cfg.TwentyURL)
	}
	go purgeSessions(ctx, st)
	go api.SweepLimiter(ctx)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           api.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("listening", "port", cfg.Port, "env", cfg.Env, "cookie_secure", cfg.CookieSecure)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	// The weekly digest. Runs in-process on a ticker rather than as a cron
	// entry so the deployment stays one container; the guard makes a restart
	// storm harmless.
	go weeklyDigest(ctx, api)

	// Platforms send SIGTERM on every deploy and restart. Shut down cleanly.
	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		slog.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := srv.Shutdown(shutdownCtx)
		// Running transcript drafts are cancelled and record themselves as
		// interrupted before the process exits (Docker allows 10s).
		api.StopJobs(5 * time.Second)
		return err
	}
}

func purgeSessions(ctx context.Context, st *store.Store) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if n, err := st.PurgeExpiredSessions(ctx); err != nil {
				slog.Error("session purge failed", "err", err)
			} else if n > 0 {
				slog.Info("purged expired sessions", "count", n)
			}
		}
	}
}

// weeklyDigest fires once on the configured weekday and hour, in the server's
// local time. It checks every fifteen minutes and remembers the last date it
// sent, so restarts, clock drift, and a slow send cannot produce a second
// mailing on the same day.
func weeklyDigest(ctx context.Context, api *httpapi.API) {
	const sendWeekday = time.Monday
	const sendHour = 8

	var lastSent string // YYYY-MM-DD
	t := time.NewTicker(15 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			now := time.Now()
			today := now.Format("2006-01-02")
			if now.Weekday() != sendWeekday || now.Hour() != sendHour || lastSent == today {
				continue
			}
			lastSent = today
			slog.Info("weekly digest starting")
			api.SendWeeklyDigests(ctx)
		}
	}
}
