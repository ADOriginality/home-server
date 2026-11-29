package api

import (
	"bufio"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/adoriginality/home-server/internal/db"
	"github.com/adoriginality/home-server/internal/sysinfo"
)

type watching struct {
	Username string `json:"username"`
	Label    string `json:"label"`
	Seen     string `json:"seen"`
}

// adminStatus is the dashboard: version, uptime, drive space, backups,
// remote address and who is watching right now.
func (d Deps) adminStatus(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{
		"version":  d.Version,
		"uptime_s": int64(time.Since(d.Started).Seconds()),
		"watching": []watching{},
	}
	if disk, err := sysinfo.DiskSpace(d.Paths.Root); err == nil {
		out["disk"] = disk
		out["low_space"] = disk.FreeBytes < sysinfo.LowSpaceBytes
	}
	if t := db.LastBackup(d.Paths.Backups); !t.IsZero() {
		out["last_backup"] = t.UTC().Format(time.RFC3339)
	}
	if d.RecoveredFrom != "" {
		out["recovered_from"] = d.RecoveredFrom
	}
	if d.Remote != nil {
		out["remote"] = d.Remote.Status()
	}
	if d.Library != nil {
		out["storage"] = d.Library.Storage(r.Context())
		rows, err := d.DB.QueryContext(r.Context(), `SELECT p.name, w.media_file_id, w.updated_at
			FROM watch_progress w JOIN profiles p ON p.id = w.profile_id
			WHERE w.updated_at >= ? ORDER BY w.updated_at DESC LIMIT 10`,
			time.Now().Add(-2*time.Minute).UTC().Format(time.RFC3339))
		if err == nil {
			var list []watching
			var ids []int64
			for rows.Next() {
				var wt watching
				var id int64
				rows.Scan(&wt.Username, &id, &wt.Seen)
				list = append(list, wt)
				ids = append(ids, id)
			}
			rows.Close()
			for i, id := range ids {
				if pf, err := d.Library.GetPlayFile(r.Context(), id); err == nil {
					list[i].Label = pf.Label()
				}
			}
			if list != nil {
				out["watching"] = list
			}
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, out)
}

// adminLogs returns the last lines of data/logs/driveflix.log.
func (d Deps) adminLogs(w http.ResponseWriter, r *http.Request) {
	f, err := os.Open(filepath.Join(d.Paths.Logs, "driveflix.log"))
	if err != nil {
		WriteJSON(w, http.StatusOK, map[string]any{"lines": []string{}})
		return
	}
	defer f.Close()
	if fi, err := f.Stat(); err == nil && fi.Size() > 256<<10 {
		f.Seek(fi.Size()-256<<10, 0)
	}
	var lines []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	if len(lines) > 300 {
		lines = lines[len(lines)-300:]
	}
	if len(lines) > 0 && !strings.HasPrefix(lines[0], "{") {
		lines = lines[1:] // partial first line after seeking
	}
	WriteJSON(w, http.StatusOK, map[string]any{"lines": lines})
}

// shutdown stops DriveFlix cleanly ("Safe to unplug"): streams stop, the
// database is checkpointed and closed.
func (d Deps) shutdown(w http.ResponseWriter, r *http.Request) {
	if d.Shutdown == nil {
		WriteError(w, http.StatusNotImplemented, "unsupported", "not available")
		return
	}
	WriteJSON(w, http.StatusAccepted, map[string]any{"stopping": true})
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	go d.Shutdown("unplug")
}

// backupNow copies the database to data/backups right away.
func (d Deps) backupNow(w http.ResponseWriter, r *http.Request) {
	if _, err := d.DB.Backup(r.Context(), d.Paths.Backups, time.Now()); err != nil {
		WriteError(w, http.StatusInternalServerError, "backup", "The backup could not be written: "+err.Error())
		return
	}
	d.adminStatus(w, r)
}
