// Command pocd is the POC operating system server.
//
// At step 1 of the build order this is deliberately trivial: it exists to prove
// the deploy path -- that a container can bind $PORT, reach a managed Postgres,
// run a migration, terminate TLS behind the platform's proxy, and log to stdout.
// Step 2 grows the real schema and auth into this same skeleton.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"poc-toolset/internal/config"
	"poc-toolset/internal/db"
)

func main() {
	// CONSTRAINTS.md rule 4: log to stdout, never to a file.
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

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

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           routes(pool, cfg),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("listening", "port", cfg.Port, "env", cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	// Platforms send SIGTERM on every deploy and restart. Shut down cleanly.
	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		slog.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}

func routes(pool *sql.DB, cfg config.Config) http.Handler {
	mux := http.NewServeMux()

	// Liveness. The platform polls this; if it fails the container is killed
	// and restarted, forever, which is the classic wrong-port symptom.
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"status": "ok",
			"env":    cfg.Env,
		})
	})

	// Proves the app actually reached Postgres and that migrations ran there.
	mux.HandleFunc("GET /dbcheck", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		var one int
		if err := pool.QueryRowContext(ctx, "SELECT 1").Scan(&one); err != nil {
			slog.Error("dbcheck failed", "err", err)
			writeJSON(w, http.StatusInternalServerError, map[string]any{
				"status": "error", "error": err.Error(),
			})
			return
		}
		version, _ := db.Version(pool)

		var note string
		var notedAt time.Time
		_ = pool.QueryRowContext(ctx,
			"SELECT note, noted_at FROM deploy_proof ORDER BY id DESC LIMIT 1").
			Scan(&note, &notedAt)

		writeJSON(w, http.StatusOK, map[string]any{
			"status":            "ok",
			"migration_version": version,
			"proof_note":        note,
			"proof_noted_at":    notedAt,
		})
	})

	// TEMPORARY -- step 1 only. Shows how the platform's proxy presents the
	// request, which is what decides whether secure session cookies will work
	// in step 2. Delete this handler before any real data exists.
	mux.HandleFunc("GET /_proxy", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"tls_direct":          r.TLS != nil,
			"x_forwarded_proto":   r.Header.Get("X-Forwarded-Proto"),
			"x_forwarded_for":     r.Header.Get("X-Forwarded-For"),
			"host":                r.Host,
			"cookies_would_be_secure": r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
		})
	})

	return mux
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
