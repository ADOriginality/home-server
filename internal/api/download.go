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
	v := CurrentViewer(r.Context())
	if err != nil || d.kidsBlocked(r, v, id) {
		WriteError(w, http.StatusNotFound, "not_found", "no such file")
		return
	}
	if d.timeUp(w, r, v) {
		return
	}
	tok := d.Signer.Sign(v.Profile, fmt.Sprintf("download:%d", id))
	out := map[string]any{
		"url":      fmt.Sprintf("/api/v1/download/%d?t=%s", id, tok),
		"filename": downloadName(pf),
		"size":     pf.Size,
		"playable": strings.HasSuffix(strings.ToLower(pf.RelPath), ".mp4") || strings.HasSuffix(strings.ToLower(pf.RelPath), ".m4v"),
	}
	// The data saver copy is a third the size or less: better for phones.
	if cp, ok := d.Library.SaverCopy(r.Context(), id); ok && !cp.Original {
		out["saver"] = map[string]any{
			"url":      fmt.Sprintf("/api/v1/download/%d?q=saver&t=%s", id, tok),
			"filename": strings.TrimSuffix(downloadName(pf), path.Ext(downloadName(pf))) + " (data saver).mp4",
			"size":     cp.Size,
		}
	}
	WriteJSON(w, http.StatusOK, out)
}

// download serves the original file as an attachment. Range requests let
// a dropped download resume instead of starting over.
func (d Deps) download(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		WriteError(w, http.StatusBadRequest, "bad_request", "invalid file id")
		return
	}
	u, v, err := d.verifyMediaToken(r, fmt.Sprintf("download:%d", id))
	if err != nil {
		WriteError(w, http.StatusForbidden, "bad_token", err.Error())
		return
	}
	if !u.CanDownload {
		WriteError(w, http.StatusForbidden, "downloads_off", "downloads are turned off for this account")
		return
	}
	pf, err := d.Library.GetPlayFile(r.Context(), id)
	if err != nil || d.kidsBlocked(r, v, id) {
		WriteError(w, http.StatusNotFound, "not_found", "no such file")
		return
	}
	if d.timeUp(w, r, v) {
		return
	}
	if r.URL.Query().Get("q") == "saver" {
		if cp, ok := d.Library.SaverCopy(r.Context(), id); ok && !cp.Original {
			name := strings.TrimSuffix(downloadName(pf), path.Ext(downloadName(pf))) + " (data saver).mp4"
			d.serveFile(w, r, cp.Abs, "video/mp4", name)
			return
		}
	}
	d.serveMedia(w, r, pf, downloadName(pf))
}
