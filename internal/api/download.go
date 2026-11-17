package api

import (
	"fmt"
	"net/http"
	"path"
	"regexp"
	"strings"

	"github.com/adoriginality/home-server/internal/library"
)

var reUnsafeName = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]+`)

// downloadName is the file name a phone or laptop saves, e.g.
// "Baby Signing Time S1 E2 My First Signs.mp4".
func downloadName(pf library.PlayFile) string {
	name := reUnsafeName.ReplaceAllString(pf.Label(), " ")
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		name = "video"
	}
	return name + strings.ToLower(path.Ext(pf.RelPath))
}

// downloadLink returns a signed, expiring download URL for the current user.
func (d Deps) downloadLink(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		WriteError(w, http.StatusBadRequest, "bad_request", "invalid file id")
		return
	}
	u, _ := CurrentUser(r.Context())
	if !u.CanDownload {
		WriteError(w, http.StatusForbidden, "downloads_off", "downloads are turned off for this account")
		return
	}
	pf, err := d.Library.GetPlayFile(r.Context(), id)
	if err != nil || d.kidsBlocked(r, u, id) {
		WriteError(w, http.StatusNotFound, "not_found", "no such file")
		return
	}
	tok := d.Signer.Sign(u.ID, fmt.Sprintf("download:%d", id))
	WriteJSON(w, http.StatusOK, map[string]any{
		"url":      fmt.Sprintf("/api/v1/download/%d?t=%s", id, tok),
		"filename": downloadName(pf),
		"size":     pf.Size,
		"playable": strings.HasSuffix(strings.ToLower(pf.RelPath), ".mp4") || strings.HasSuffix(strings.ToLower(pf.RelPath), ".m4v"),
	})
}

// download serves the original file as an attachment. Range requests let
// a dropped download resume instead of starting over.
func (d Deps) download(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		WriteError(w, http.StatusBadRequest, "bad_request", "invalid file id")
		return
	}
	u, err := d.verifyMediaToken(r, fmt.Sprintf("download:%d", id))
	if err != nil {
		WriteError(w, http.StatusForbidden, "bad_token", err.Error())
		return
	}
	if !u.CanDownload {
		WriteError(w, http.StatusForbidden, "downloads_off", "downloads are turned off for this account")
		return
	}
	pf, err := d.Library.GetPlayFile(r.Context(), id)
	if err != nil || d.kidsBlocked(r, u, id) {
		WriteError(w, http.StatusNotFound, "not_found", "no such file")
		return
	}
	d.serveMedia(w, r, pf, downloadName(pf))
}
