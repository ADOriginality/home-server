// Package api holds the JSON handlers mounted at /api/v1. All responses are
// JSON; errors use {"error": {"code", "message"}}.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/adoriginality/home-server/internal/auth"
	"github.com/adoriginality/home-server/internal/config"
	"github.com/adoriginality/home-server/internal/db"
	"github.com/adoriginality/home-server/internal/library"
	"github.com/adoriginality/home-server/internal/metadata"
	"github.com/adoriginality/home-server/internal/update"
)

// Deps are shared by every handler.
type Deps struct {
	Version  string
	Started  time.Time
	DB       *db.DB
	Paths    config.Paths
	Library  *library.Scanner
	Metadata *metadata.Worker
	Saver    *library.SaverCopier // data saver copies; may be nil
	Log      *slog.Logger         // may be nil
	Update   *update.Manager      // self update; may be nil
	// streams remembers checked stream links for a few seconds (set by Router).
	streams *streamCache
	Auth    *auth.Service
	Signer  *auth.Signer
	Remote  RemoteControl
	// Config is the configuration DriveFlix started with; settings saved
	// later that only apply after a restart are compared against it.
	Config config.Config
	// RecoveredFrom names the backup restored at startup, if the database
	// was damaged.
	RecoveredFrom string
	// Shutdown asks the program to stop cleanly.
	Shutdown func(reason string)
	// AppCtx lives as long as the server; background jobs started from a
	// request use it so they outlive the request but stop on shutdown.
	AppCtx context.Context
}

// Router returns the /api/v1 sub router.
//
// Public: health, sign in status, login, logout, first run setup (this
// computer only). Everything else needs a session; /admin needs the admin
// role. Every state changing call needs X-Requested-With (CSRF guard,
// together with SameSite=Strict cookies).
func Router(d Deps) http.Handler {
	d.streams = newStreamCache()
	r := chi.NewRouter()
	// Any change (profiles, kids rules, settings, a scan) drops remembered
	// stream links, so new rules apply to the very next request.
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet && r.Method != http.MethodHead && !strings.Contains(r.URL.Path, "/progress/") {
				d.streams.Clear()
			}
			next.ServeHTTP(w, r)
		})
	})
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		WriteError(w, http.StatusNotFound, "not_found", "no such endpoint")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	})
	r.Use(requireXHR)
	if d.Auth != nil {
		r.Use(d.authenticate)
	}
	r.Get("/health", d.health)
	if d.Auth == nil {
		return r
	}
	r.Get("/auth/status", d.authStatus)
	r.Post("/auth/setup", d.setup)
	r.Post("/auth/login", d.login)
	r.Post("/auth/logout", d.logout)

	r.Group(func(r chi.Router) {
		r.Use(requireUser)
		r.Get("/auth/me", d.me)
		r.Post("/auth/password", d.changePassword)
		r.Get("/profiles", d.listProfiles)
		r.Post("/profiles", d.createProfile)
		r.Patch("/profiles/{id}", d.updateProfile)
		r.Delete("/profiles/{id}", d.deleteProfile)
		r.Post("/profiles/{id}/select", d.selectProfile)
		r.Get("/auth/devices", d.listDevices)
		r.Delete("/auth/devices/{id}", d.signOutDevice)
		if d.Library != nil {
			r.Get("/profiles/{id}/history", d.profileHistory)
			r.Post("/profiles/{id}/screen-time/reset", d.resetScreenTime)
		}
	})
	r.Group(func(r chi.Router) {
		r.Use(requireUser)
		r.Use(d.requireProfile)
		if d.Library != nil {
			r.Get("/images/{kind}/{id}", d.serveImage)
			r.Get("/home", d.home)
			r.Get("/titles", d.browse)
			r.Get("/genres", d.genres)
			r.Get("/titles/{id}", d.userTitle)
			r.Post("/titles/{id}/watched", d.setWatched)
			r.Get("/mylist", d.myList)
			r.Post("/titles/{id}/list", d.setInList)
			r.Delete("/titles/{id}/list", d.setInList)
			r.Post("/titles/{id}/kids", d.setKidsRule)
			r.Get("/media/{id}/playback", d.playback)
			r.Get("/subs/{id}/{track}", d.subtitles)
			r.Put("/progress/{id}", d.saveProgress)
			r.Delete("/progress/title/{id}", d.clearProgress)
			r.Get("/media/{id}/download-link", d.downloadLink)
		}
	})
	if d.Library != nil && d.Signer != nil {
		// Signed URL instead of the session: works in <video> on every
		// browser and expires, so a copied link stops working.
		r.Get("/stream/{id}", d.streamFile)
		r.Get("/download/{id}", d.download)
	}

	r.Route("/admin", func(r chi.Router) {
		r.Use(d.requireAdmin)
		r.Get("/users", d.listUsers)
		r.Post("/users", d.createUser)
		r.Patch("/users/{id}", d.updateUser)
		r.Post("/users/{id}/revoke-sessions", d.revokeUserSessions)
		r.Post("/sessions/revoke-all", d.revokeAll)
		r.Get("/auth-log", d.authLog)
		r.Post("/login-pause/resume", d.resumeLogins)
		r.Get("/status", d.adminStatus)
		r.Get("/settings", d.getSettings)
		r.Patch("/settings", d.updateSettings)
		r.Post("/saver/delete", d.deleteSaverCopies)
		r.Post("/backup", d.backupNow)
		r.Get("/update", d.updateStatus)
		r.Post("/update/check", d.updateCheck)
		r.Post("/update/install", d.updateInstall)
		r.Get("/logs", d.adminLogs)
		r.Post("/shutdown", d.shutdown)
		if d.Remote != nil {
			r.Get("/remote", d.remoteStatus)
			r.Post("/remote", d.configureRemote)
		}
		if d.Library != nil {
			r.Get("/library", d.librarySummary)
			r.Post("/scan", d.startScan)
			r.Get("/jobs", d.listJobs)
			r.Get("/metadata/search", d.metadataSearch)
			r.Post("/metadata/refresh", d.refreshMetadata)
			r.Post("/titles/{id}/match", d.fixMatch)
		}
	})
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

// logWarn writes to the app log when one is set up.
func (d Deps) logWarn(msg string, args ...any) {
	if d.Log != nil {
		d.Log.Warn(msg, args...)
	}
}

// internalError logs the real problem and tells the browser only that
// something went wrong, so file paths and database details stay private.
func (d Deps) internalError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, context.Canceled) {
		return // the viewer went away
	}
	d.logWarn("request failed", "path", r.URL.Path, "err", err)
	WriteError(w, http.StatusInternalServerError, "internal", "Something went wrong on the server. Try again; the log in Admin has the details.")
}
