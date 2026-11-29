package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/adoriginality/home-server/internal/config"
	"github.com/adoriginality/home-server/internal/library"
	"github.com/adoriginality/home-server/internal/metadata"
)

// serveImage serves cached artwork from data/images.
func (d Deps) serveImage(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "bad_request", "invalid id")
		return
	}
	// Kids profiles cannot peek at pictures of titles hidden from them.
	if !d.Library.KidSafeImage(r.Context(), CurrentViewer(r.Context()), chi.URLParam(r, "kind"), id) {
		WriteError(w, http.StatusNotFound, "not_found", "no image")
		return
	}
	rel, err := d.Library.ImagePath(r.Context(), chi.URLParam(r, "kind"), id)
	if errors.Is(err, library.ErrNotFound) {
		WriteError(w, http.StatusNotFound, "not_found", "no image")
		return
	}
	if err != nil {
		d.internalError(w, r, err)
		return
	}
	d.serveDataFile(w, r, rel, "data/images/")
}

// serveDataFile serves a file stored under the drive root after checking
// that it resolves inside the allowed folder.
func (d Deps) serveDataFile(w http.ResponseWriter, r *http.Request, rel, allowedPrefix string) {
	// Resolve ".." before checking the folder, so "data/images/../../x"
	// cannot slip past the prefix check.
	clean := path.Clean(strings.ReplaceAll(rel, `\`, "/"))
	if !strings.HasPrefix(clean, allowedPrefix) {
		WriteError(w, http.StatusForbidden, "forbidden", "path not allowed")
		return
	}
	abs, err := config.SafeJoin(d.Paths.Root, clean)
	if err != nil {
		WriteError(w, http.StatusForbidden, "forbidden", "path not allowed")
		return
	}
	f, err := os.Open(abs)
	if err != nil {
		WriteError(w, http.StatusNotFound, "not_found", "file missing")
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || fi.IsDir() {
		WriteError(w, http.StatusNotFound, "not_found", "file missing")
		return
	}
	// URLs carry ?v=<version>, so the bytes behind one URL never change.
	w.Header().Set("Cache-Control", "private, max-age=2592000, immutable")
	http.ServeContent(w, r, fi.Name(), fi.ModTime(), f)
}

func (d Deps) metadataSearch(w http.ResponseWriter, r *http.Request) {
	if d.Metadata == nil || !d.Metadata.Enabled() {
		WriteError(w, http.StatusPreconditionFailed, "no_tmdb_key", "add your TMDB API key to config/driveflix.yaml first")
		return
	}
	q := r.URL.Query()
	kind := q.Get("kind")
	if kind != "movie" && kind != "show" {
		WriteError(w, http.StatusBadRequest, "bad_request", "kind must be movie or show")
		return
	}
	query := strings.TrimSpace(q.Get("q"))
	if query == "" {
		WriteError(w, http.StatusBadRequest, "bad_request", "q is required")
		return
	}
	year, _ := strconv.Atoi(q.Get("year"))
	res, err := d.Metadata.Client.Search(r.Context(), kind, query, year)
	if err != nil {
		WriteError(w, http.StatusBadGateway, "tmdb", err.Error())
		return
	}
	if len(res) > 20 {
		res = res[:20]
	}
	WriteJSON(w, http.StatusOK, map[string]any{"results": res})
}

func (d Deps) fixMatch(w http.ResponseWriter, r *http.Request) {
	if d.Metadata == nil || !d.Metadata.Enabled() {
		WriteError(w, http.StatusPreconditionFailed, "no_tmdb_key", "add your TMDB API key to config/driveflix.yaml first")
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "bad_request", "invalid title id")
		return
	}
	var body struct {
		TMDBID int `json:"tmdb_id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil || body.TMDBID <= 0 {
		WriteError(w, http.StatusBadRequest, "bad_request", "tmdb_id is required")
		return
	}
	err = d.Metadata.Match(r.Context(), id, body.TMDBID)
	switch {
	case errors.Is(err, metadata.ErrNotFound):
		WriteError(w, http.StatusNotFound, "not_found", "that TMDB id was not found")
	case err != nil:
		WriteError(w, http.StatusBadGateway, "tmdb", err.Error())
	default:
		t, _ := d.Library.GetTitle(r.Context(), id)
		WriteJSON(w, http.StatusOK, t)
	}
}

func (d Deps) refreshMetadata(w http.ResponseWriter, r *http.Request) {
	if d.Metadata == nil || !d.Metadata.Enabled() {
		WriteError(w, http.StatusPreconditionFailed, "no_tmdb_key", "add your TMDB API key to config/driveflix.yaml first")
		return
	}
	ctx := d.AppCtx
	if ctx == nil {
		ctx = context.Background()
	}
	id, err := d.Metadata.StartJob(ctx)
	if errors.Is(err, metadata.ErrBusy) {
		WriteError(w, http.StatusConflict, "busy", "metadata update already running")
		return
	}
	if err != nil {
		d.internalError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusAccepted, map[string]any{"job_id": id})
}
