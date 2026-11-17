// Package server builds the DriveFlix HTTP handler: the JSON API under
// /api/v1 and the embedded web UI at /.
package server

import (
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/adoriginality/home-server/internal/api"
)

// Options are the dependencies the HTTP layer needs.
type Options struct {
	Log *slog.Logger
	API api.Deps
	UI  fs.FS // built frontend; may be empty
}

// New returns the root handler.
func New(o Options) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(securityHeaders)
	r.Use(requestLogger(o.Log))
	// Squeeze text (pages, scripts, API answers, subtitles) for slow and
	// metered connections. Video is already compressed and passes through.
	r.Use(middleware.Compress(5, "text/html", "text/css", "text/javascript", "application/javascript",
		"application/json", "text/vtt", "image/svg+xml", "application/manifest+json"))

	r.Mount("/api/v1", api.Router(o.API))
	r.Handle("/*", uiHandler(o.UI))
	return r
}

// securityHeaders applies the headers listed under "Transport and exposure"
// in docs/LAUNCH.md.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy",
			"default-src 'self'; img-src 'self' data: blob:; media-src 'self' blob:; "+
				"style-src 'self'; script-src 'self'; connect-src 'self'; "+
				"object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

func requestLogger(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)
			log.Debug("http",
				"method", r.Method,
				"path", r.URL.Path,
				"status", ww.Status(),
				"bytes", ww.BytesWritten(),
				"dur_ms", time.Since(start).Milliseconds(),
			)
		})
	}
}
