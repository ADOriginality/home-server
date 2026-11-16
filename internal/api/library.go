package api

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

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

func (d Deps) listTitles(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	if kind != "" && kind != "movie" && kind != "show" {
		WriteError(w, http.StatusBadRequest, "bad_request", "kind must be movie or show")
		return
	}
	list, err := d.Library.ListTitles(r.Context(), kind)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"titles": list})
}

func (d Deps) getTitle(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		WriteError(w, http.StatusBadRequest, "bad_request", "invalid title id")
		return
	}
	t, err := d.Library.GetTitle(r.Context(), id)
	if errors.Is(err, library.ErrNotFound) {
		WriteError(w, http.StatusNotFound, "not_found", "no such title")
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, t)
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

// localOnly allows admin routes only from this computer until accounts
// arrive in Phase 3. The public Funnel listener (Phase 5) will never serve
// them at all.
func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		ip := net.ParseIP(host)
		if err != nil || ip == nil || !ip.IsLoopback() {
			WriteError(w, http.StatusForbidden, "forbidden", "admin pages are only available on the DriveFlix computer")
			return
		}
		next.ServeHTTP(w, r)
	})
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
