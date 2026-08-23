// Package webui serves the compiled React application from inside the binary.
//
// The build output is embedded, so the deployed artifact is a single binary with
// no external asset host -- which is also what CONSTRAINTS.md requires of the
// frontend: fully bundled, no CDN, no runtime npm.
package webui

import (
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"strings"
)

// all: is required so Vite's hashed asset files are included.
//
//go:embed all:dist
var embedded embed.FS

// Handler serves the SPA. Unknown paths fall back to index.html so client-side
// routes survive a refresh; /api paths are never routed here.
func Handler() http.Handler {
	dist, err := fs.Sub(embedded, "dist")
	if err != nil {
		return notBuilt("could not open embedded assets")
	}
	if _, err := fs.Stat(dist, "index.html"); err != nil {
		// The binary was compiled without a frontend build. Say so plainly rather
		// than serving a blank page.
		return notBuilt("the web assets were not built into this binary — run `make web` and rebuild")
	}

	files := http.FileServer(http.FS(dist))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		clean := strings.TrimPrefix(r.URL.Path, "/")
		if clean == "" {
			clean = "index.html"
		}

		if _, err := fs.Stat(dist, clean); err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
			// Unknown path: hand back the app shell and let the client route.
			serveIndex(w, r, dist)
			return
		}

		// Vite fingerprints asset filenames, so they can be cached hard. The
		// shell must not be, or a deploy would not reach anyone.
		if strings.HasPrefix(clean, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	})
}

func serveIndex(w http.ResponseWriter, r *http.Request, dist fs.FS) {
	body, err := fs.ReadFile(dist, "index.html")
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(body)
	_ = r
}

func notBuilt(msg string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, msg, http.StatusServiceUnavailable)
	})
}

// Build returns the id stamped by the web build, or "" when the binary was
// compiled without one. Served as X-Pocd-Build so stale browsers can notice.
func Build() string {
	b, err := fs.ReadFile(embedded, "dist/build.txt")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
