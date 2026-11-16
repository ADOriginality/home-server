package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/adoriginality/home-server/internal/library"
)

func (d Deps) librarySummary(w http.ResponseWriter, r *http.Request) {
	sum, err := d.Library.Summary(r.Context())
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	sum.TMDBConfigured = d.Metadata != nil && d.Metadata.Enabled()
	sum.MetadataRunning = d.Metadata != nil && d.Metadata.Busy()
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, sum)
}

func (d Deps) startScan(w http.ResponseWriter, r *http.Request) {
	ctx := d.AppCtx
	if ctx == nil {
		ctx = context.Background()
	}
	id, err := d.Library.StartJob(ctx)
	if errors.Is(err, library.ErrBusy) {
		WriteError(w, http.StatusConflict, "busy", "a library scan is already running")
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	WriteJSON(w, http.StatusAccepted, map[string]any{"job_id": id})
}

func (d Deps) listJobs(w http.ResponseWriter, r *http.Request) {
	jobs, err := d.Library.RecentJobs(r.Context(), 50)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"jobs": jobs})
}

// requireXHR is the CSRF check from the spec: state changing calls must
// carry X-Requested-With, which a cross site form cannot set.
func requireXHR(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			if r.Header.Get("X-Requested-With") == "" {
				WriteError(w, http.StatusForbidden, "csrf", "missing X-Requested-With header")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
