package api

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"

	"github.com/adoriginality/home-server/internal/config"
	"github.com/adoriginality/home-server/internal/library"
	"github.com/adoriginality/home-server/internal/metadata"
)

type settingsOut struct {
	TMDBKeySet    bool   `json:"tmdb_key_set"`
	TMDBKeyHint   string `json:"tmdb_key_hint,omitempty"`
	TMDBFromEnv   bool   `json:"tmdb_from_env,omitempty"`
	BindLAN       bool   `json:"bind_lan"`
	RescanMinutes int    `json:"rescan_minutes"`
	Port          int    `json:"port"`
	VideosFolder  string `json:"videos_folder"`
	// SaverCopies turns background data saver copies on or off.
	SaverCopies bool                 `json:"saver_copies"`
	SaverRemote bool                 `json:"saver_remote_only"`
	Saver       *library.SaverStatus `json:"saver,omitempty"`
	// RestartNeeded is true when a saved setting only applies after
	// DriveFlix is restarted.
	RestartNeeded bool `json:"restart_needed"`
}

func keyHint(k string) string {
	if len(k) < 8 {
		return ""
	}
	return "ends in " + k[len(k)-4:]
}

func (d Deps) settings() (settingsOut, error) {
	c, err := config.Stored(d.Paths.ConfigFile)
	if err != nil {
		return settingsOut{}, err
	}
	out := settingsOut{BindLAN: c.Server.BindLAN, RescanMinutes: c.Library.RescanMinutes, Port: c.Server.Port,
		VideosFolder: strings.ReplaceAll(c.Library.Videos, "/", `\`), SaverCopies: c.DataSaver.Copies,
		SaverRemote: c.DataSaver.RemoteOnly}
	if d.Saver != nil {
		st := d.Saver.Status(context.Background())
		out.Saver = &st
	}
	key := c.TMDB.APIKey
	if env := strings.TrimSpace(os.Getenv("DRIVEFLIX_TMDB_API_KEY")); env != "" {
		key, out.TMDBFromEnv = env, true
	}
	if d.Metadata != nil && d.Metadata.Client != nil && d.Metadata.Client.Key() != "" {
		key = d.Metadata.Client.Key()
	}
	out.TMDBKeySet = key != ""
	out.TMDBKeyHint = keyHint(key)
	out.RestartNeeded = c.Server.BindLAN != d.Config.Server.BindLAN ||
		c.Library.RescanMinutes != d.Config.Library.RescanMinutes
	return out, nil
}

func (d Deps) getSettings(w http.ResponseWriter, r *http.Request) {
	out, err := d.settings()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, out)
}

// updateSettings saves admin settings to config/driveflix.yaml. A new TMDB
// key works right away; the others apply after a restart.
func (d Deps) updateSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		TMDBKey       *string `json:"tmdb_key"`
		BindLAN       *bool   `json:"bind_lan"`
		RescanMinutes *int    `json:"rescan_minutes"`
		SaverCopies   *bool   `json:"saver_copies"`
		SaverRemote   *bool   `json:"saver_remote_only"`
	}
	if !decode(w, r, &body) {
		return
	}
	var key string
	if body.TMDBKey != nil {
		key = strings.TrimSpace(*body.TMDBKey)
		if key != "" && (len(key) < 16 || len(key) > 512 || strings.ContainsAny(key, " \t\r\n")) {
			WriteError(w, http.StatusBadRequest, "invalid", "That does not look like a TMDB key. Copy the API Key (or the longer Read Access Token) from themoviedb.org, Settings, API.")
			return
		}
	}
	if body.RescanMinutes != nil && (*body.RescanMinutes < 0 || *body.RescanMinutes > 1440) {
		WriteError(w, http.StatusBadRequest, "invalid", "Rescan every 0 to 1440 minutes (0 turns automatic rescans off).")
		return
	}
	_, err := config.Update(d.Paths.ConfigFile, func(c *config.Config) {
		if body.TMDBKey != nil {
			c.TMDB.APIKey = key
		}
		if body.BindLAN != nil {
			c.Server.BindLAN = *body.BindLAN
		}
		if body.RescanMinutes != nil {
			c.Library.RescanMinutes = *body.RescanMinutes
		}
		if body.SaverCopies != nil {
			c.DataSaver.Copies = *body.SaverCopies
		}
		if body.SaverRemote != nil {
			c.DataSaver.RemoteOnly = *body.SaverRemote
		}
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	if body.TMDBKey != nil && d.Metadata != nil && d.Metadata.Client != nil {
		d.Metadata.Client.SetKey(key)
		if key != "" {
			ctx := d.AppCtx
			if ctx == nil {
				ctx = context.Background()
			}
			if _, err := d.Metadata.StartJob(ctx); err != nil && !errors.Is(err, metadata.ErrBusy) {
				WriteError(w, http.StatusInternalServerError, "internal", err.Error())
				return
			}
		}
	}
	if body.SaverRemote != nil && d.Saver != nil {
		d.Saver.RemoteOnly.Store(*body.SaverRemote)
	}
	if body.SaverCopies != nil && d.Saver != nil {
		d.Saver.Off.Store(!*body.SaverCopies)
		if *body.SaverCopies {
			d.Saver.Start(d.appCtx())
		} else {
			d.Saver.Stop()
		}
	}
	d.getSettings(w, r)
}

func (d Deps) appCtx() context.Context {
	if d.AppCtx != nil {
		return d.AppCtx
	}
	return context.Background()
}

// deleteSaverCopies frees the space data saver copies use. They are made
// again later if copies stay turned on.
func (d Deps) deleteSaverCopies(w http.ResponseWriter, r *http.Request) {
	if d.Saver == nil {
		WriteError(w, http.StatusNotImplemented, "unavailable", "data saver copies are not available")
		return
	}
	if err := d.Saver.DeleteAll(r.Context()); err != nil {
		WriteError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	d.getSettings(w, r)
}
