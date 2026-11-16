package api

import (
	"net/http"

	"github.com/adoriginality/home-server/internal/remote"
)

// RemoteControl lets the admin see and change remote access.
type RemoteControl interface {
	Status() remote.Status
	// Configure saves the settings to config/driveflix.yaml and starts or
	// stops the Tailscale node. An empty authKey keeps the saved one.
	Configure(enabled bool, authKey string) error
}

func (d Deps) remoteStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, d.Remote.Status())
}

func (d Deps) configureRemote(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled bool   `json:"enabled"`
		AuthKey string `json:"auth_key"`
	}
	if !decode(w, r, &body) {
		return
	}
	if err := d.Remote.Configure(body.Enabled, body.AuthKey); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid", err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, d.Remote.Status())
}
