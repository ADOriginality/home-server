// Package api holds the JSON handlers mounted at /api/v1. All responses are
// JSON; errors use {"error": {"code", "message"}}.
package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/adoriginality/home-server/internal/config"
	"github.com/adoriginality/home-server/internal/db"
	"github.com/adoriginality/home-server/internal/library"
	"github.com/adoriginality/home-server/internal/metadata"
)

// Deps are shared by every handler.
type Deps struct {
	Version  string
	Started  time.Time
	DB       *db.DB
	Paths    config.Paths
	Library  *library.Scanner
	Metadata *metadata.Worker
	// AppCtx lives as long as the server; background jobs started from a
	// request use it so they outlive the request but stop on shutdown.
	AppCtx context.Context
}

// Router returns the /api/v1 sub router.
func Router(d Deps) http.Handler {
	r := chi.NewRouter()
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		WriteError(w, http.StatusNotFound, "not_found", "no such endpoint")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	})
	r.Get("/health", d.health)
	if d.Library != nil {
		r.Get("/library/summary", d.librarySummary)
		r.Get("/titles", d.listTitles)
		r.Get("/titles/{id}", d.getTitle)
		r.Get("/images/{kind}/{id}", d.serveImage)
		r.Route("/admin", func(r chi.Router) {
			r.Use(localOnly, requireXHR)
			r.Post("/scan", d.startScan)
			r.Get("/jobs", d.listJobs)
			r.Get("/metadata/search", d.metadataSearch)
			r.Post("/metadata/refresh", d.refreshMetadata)
			r.Post("/titles/{id}/match", d.fixMatch)
		})
	}
	return r
}

type healthResponse struct {
	Status        string `json:"status"`
	Version       string `json:"version"`
	UptimeSeconds int64  `json:"uptime_s"`
	SchemaVersion int    `json:"schema_version"`
	Database      string `json:"database"`
	FFmpeg        bool   `json:"ffmpeg"`
	FFprobe       bool   `json:"ffprobe"`
}

func (d Deps) health(w http.ResponseWriter, r *http.Request) {
	resp := healthResponse{
		Status:        "ok",
		Version:       d.Version,
		UptimeSeconds: int64(time.Since(d.Started).Seconds()),
		Database:      "ok",
		FFmpeg:        fileExists(d.Paths.Tool("ffmpeg")),
		FFprobe:       fileExists(d.Paths.Tool("ffprobe")),
	}
	status := http.StatusOK
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if d.DB == nil {
		resp.Status, resp.Database = "degraded", "not open"
		status = http.StatusServiceUnavailable
	} else if v, err := d.DB.SchemaVersion(ctx); err != nil {
		resp.Status, resp.Database = "degraded", "error"
		status = http.StatusServiceUnavailable
	} else {
		resp.SchemaVersion = v
	}
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, status, resp)
}

func fileExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir()
}

// WriteJSON writes v as JSON with the given status.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// WriteError writes the standard error envelope.
func WriteError(w http.ResponseWriter, status int, code, message string) {
	WriteJSON(w, status, map[string]any{
		"error": map[string]string{"code": code, "message": message},
	})
}
