package api

import (
	"context"
	"net/http"
	"time"

	"github.com/adoriginality/home-server/internal/update"
)

func (d Deps) updateStatus(w http.ResponseWriter, r *http.Request) {
	st := update.Status{Current: d.Version, State: "idle"}
	if d.Update != nil {
		st = d.Update.Status()
	}
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, st)
}

// updateCheck asks GitHub now.
func (d Deps) updateCheck(w http.ResponseWriter, r *http.Request) {
	if d.Update == nil {
		d.updateStatus(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, d.Update.Check(r.Context()))
}

// updateInstall downloads and verifies the new version in the background,
// then restarts DriveFlix into it. The page follows along with
// /admin/update and then /health.
func (d Deps) updateInstall(w http.ResponseWriter, r *http.Request) {
	if d.Update == nil || d.Shutdown == nil {
		WriteError(w, http.StatusNotImplemented, "unsupported", "Updates are not available in this build.")
		return
	}
	st := d.Update.Status()
	if !st.Available {
		WriteError(w, http.StatusConflict, "no_update", "There is no update to install. Check for updates first.")
		return
	}
	if st.State == "downloading" || st.State == "ready" {
		WriteJSON(w, http.StatusAccepted, st)
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(d.appCtx(), 40*time.Minute)
		defer cancel()
		if err := d.Update.Download(ctx); err != nil {
			return // shown on the admin page
		}
		time.Sleep(1500 * time.Millisecond) // let the page see "ready"
		d.Shutdown("update")
	}()
	WriteJSON(w, http.StatusAccepted, d.Update.Status())
}
