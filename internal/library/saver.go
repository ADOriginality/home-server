package library

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Data saver copies are 480p H.264 at about 1 Mbps: roughly 450 MB an hour
// instead of 1.5 to 3 GB, made once in the background (never while you
// watch) and kept in data/saver.
const (
	SaverMaxHeight  = 480
	saverVideoKbps  = 900
	saverAudioKbps  = 96
	SaverKbps       = saverVideoKbps + saverAudioKbps
	saverSmallKbps  = 1600 // files already this light are streamed as they are
	saverSmallLines = 540
)

// SaverCopier makes data saver copies with ffmpeg, one file at a time.
type SaverCopier struct {
	S      *Scanner
	FFmpeg string // empty turns copies off
	// Off is checked before each file so the admin can turn copies off.
	Off atomic.Bool
	// RemoteOnly makes viewers away from home always get the data saver
	// copy when one exists (no full quality over the internet).
	RemoteOnly atomic.Bool

	busy    atomic.Bool
	wg      sync.WaitGroup
	mu      sync.Mutex
	cancel  context.CancelFunc
	total   int
	done    int
	current string
}

// SaverStatus is shown on the admin page.
type SaverStatus struct {
	Running   bool   `json:"running"`
	Done      int    `json:"done"`
	Total     int    `json:"total"`
	Current   string `json:"current,omitempty"`
	Ready     int    `json:"ready"`
	Waiting   int    `json:"waiting"`
	Failed    int    `json:"failed"`
	SizeBytes int64  `json:"size_bytes"`
}

// SaverCopy describes the data saver version of a file.
type SaverCopy struct {
	Abs  string // file to serve
	Size int64
	// Original means the source is already light and is served as is.
	Original bool
}

func (c *SaverCopier) enabled() bool {
	return c.FFmpeg != "" && !c.Off.Load()
}

// Status reports progress and totals.
func (c *SaverCopier) Status(ctx context.Context) SaverStatus {
	c.mu.Lock()
	st := SaverStatus{Running: c.busy.Load(), Done: c.done, Total: c.total, Current: c.current}
	c.mu.Unlock()
	db := c.S.DB
	db.QueryRowContext(ctx, `SELECT COUNT(*) FROM saver_copies WHERE status IN ('ready', 'original')`).Scan(&st.Ready)
	db.QueryRowContext(ctx, `SELECT COUNT(*) FROM saver_copies WHERE status = 'error'`).Scan(&st.Failed)
	db.QueryRowContext(ctx, `SELECT COUNT(*) FROM media_files m LEFT JOIN saver_copies s ON s.file_id = m.id
		WHERE m.video_codec IS NOT NULL AND m.is_extra = 0 AND (s.file_id IS NULL OR s.source_size != m.size OR s.source_mtime != m.mtime)`).Scan(&st.Waiting)
	// Only the copy files count toward space used.
	db.QueryRowContext(ctx, `SELECT COALESCE(SUM(size), 0) FROM saver_copies WHERE status = 'ready'`).Scan(&st.SizeBytes)
	return st
}

// Wait blocks until a running batch has stopped.
func (c *SaverCopier) Wait() { c.wg.Wait() }

// Stop cancels a running batch (the current file is discarded).
func (c *SaverCopier) Stop() {
	c.mu.Lock()
	if c.cancel != nil {
		c.cancel()
	}
	c.mu.Unlock()
}

// SaverCopy returns the data saver copy for a file, if there is one that still
// matches the file on the drive.
func (s *Scanner) SaverCopy(ctx context.Context, fileID int64) (SaverCopy, bool) {
	var status, rel string
	var size int64
	err := s.DB.QueryRowContext(ctx, `SELECT s.status, COALESCE(s.rel_path, ''), s.size FROM saver_copies s
		JOIN media_files m ON m.id = s.file_id
		WHERE s.file_id = ? AND s.status IN ('ready', 'original') AND s.source_size = m.size AND s.source_mtime = m.mtime`,
		fileID).Scan(&status, &rel, &size)
	if err != nil {
		return SaverCopy{}, false
	}
	if status == "original" {
		return SaverCopy{Original: true, Size: size}, true
	}
	abs, err := s.Paths.Abs(rel)
	if err != nil || !strings.HasPrefix(rel, "data/saver/") {
		return SaverCopy{}, false
	}
	if fi, err := os.Stat(abs); err != nil || fi.IsDir() {
		return SaverCopy{}, false
	}
	return SaverCopy{Abs: abs, Size: size}, true
}

type saverJob struct {
	id          int64
	rel         string
	size, mtime int64
	dur         float64
	height      int
	label       string
}

// Start runs a batch in the background unless one is running.
func (c *SaverCopier) Start(parent context.Context) {
	if !c.enabled() || !c.busy.CompareAndSwap(false, true) {
		return
	}
	// The stop handle exists before the work starts, so Stop always works.
	ctx, cancel := context.WithCancel(parent)
	c.mu.Lock()
	c.cancel = cancel
	c.mu.Unlock()
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		defer c.busy.Store(false)
		defer cancel()
		if _, err := c.run(ctx); err != nil && !errors.Is(err, context.Canceled) {
			c.S.log().Warn("data saver copies", "err", err)
		}
	}()
}

func (c *SaverCopier) run(ctx context.Context) (int, error) {
	defer func() {
		c.mu.Lock()
		c.cancel, c.current, c.total, c.done = nil, "", 0, 0
		c.mu.Unlock()
	}()
	c.cleanOrphans(ctx)

	// Newest first, so what was just added is ready soonest. A failed file
	// is retried only when it changes.
	rows, err := c.S.DB.QueryContext(ctx, `SELECT m.id, m.rel_path, m.size, m.mtime, COALESCE(m.duration_s, 0),
			COALESCE(m.height, 0), COALESCE(t.name, '')
		FROM media_files m LEFT JOIN titles t ON t.id = m.title_id
		LEFT JOIN saver_copies s ON s.file_id = m.id
		WHERE m.video_codec IS NOT NULL AND m.is_extra = 0
			AND (s.file_id IS NULL OR s.source_size != m.size OR s.source_mtime != m.mtime)
		ORDER BY m.id DESC`)
	if err != nil {
		return 0, err
	}
	var jobs []saverJob
	for rows.Next() {
		var j saverJob
		if err := rows.Scan(&j.id, &j.rel, &j.size, &j.mtime, &j.dur, &j.height, &j.label); err != nil {
			rows.Close()
			return 0, err
		}
		jobs = append(jobs, j)
	}
	rows.Close()
	c.mu.Lock()
	c.total = len(jobs)
	c.mu.Unlock()

	made := 0
	for i, j := range jobs {
		if ctx.Err() != nil || !c.enabled() {
			return made, ctx.Err()
		}
		// Never compete with someone who is watching: wait until the
		// drive and processor are free again.
		for c.S.SomeoneWatching(ctx, time.Now()) {
			c.mu.Lock()
			c.done, c.current = i, "waiting while someone is watching"
			c.mu.Unlock()
			select {
			case <-ctx.Done():
				return made, ctx.Err()
			case <-time.After(30 * time.Second):
			}
		}
		c.mu.Lock()
		c.done, c.current = i, j.label
		c.mu.Unlock()
		if err := c.one(ctx, j); err != nil {
			if ctx.Err() != nil {
				return made, ctx.Err()
			}
			c.S.log().Warn("could not make a data saver copy", "file", j.rel, "err", err)
		} else {
			made++
		}
	}
	if made > 0 {
		c.S.log().Info("data saver copies made", "count", made)
	}
	return made, nil
}

// lightEnough reports whether a file streams cheaply already.
func lightEnough(size int64, dur float64, height int) bool {
	if dur <= 0 || height <= 0 {
		return false
	}
	kbps := float64(size) * 8 / dur / 1000
	return height <= saverSmallLines && kbps <= saverSmallKbps
}

func (c *SaverCopier) one(ctx context.Context, j saverJob) error {
	now := time.Now().UTC().Format(time.RFC3339)
	record := func(status, rel string, size int64, msg string) error {
		_, err := c.S.DB.ExecContext(ctx, `INSERT INTO saver_copies (file_id, status, rel_path, size, source_size, source_mtime, error, created_at)
			VALUES (?, ?, NULLIF(?, ''), ?, ?, ?, NULLIF(?, ''), ?)
			ON CONFLICT (file_id) DO UPDATE SET status = excluded.status, rel_path = excluded.rel_path, size = excluded.size,
				source_size = excluded.source_size, source_mtime = excluded.source_mtime, error = excluded.error,
				created_at = excluded.created_at`, j.id, status, rel, size, j.size, j.mtime, msg, now)
		return err
	}
	if lightEnough(j.size, j.dur, j.height) {
		return record("original", "", j.size, "")
	}
	in, err := c.S.Paths.Abs(j.rel)
	if err != nil {
		return err
	}
	rel := path.Join("data", "saver", strconv.FormatInt(j.id, 10)+".mp4")
	out, err := c.S.Paths.Abs(rel)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	tmp := out + ".part.mp4"
	defer os.Remove(tmp)
	cmd := exec.CommandContext(ctx, c.FFmpeg, saverArgs(in, tmp)...)
	lowPriority(cmd)
	start := time.Now()
	if b, err := cmd.CombinedOutput(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		msg := strings.TrimSpace(string(b))
		if len(msg) > 300 {
			msg = msg[len(msg)-300:]
		}
		_ = record("error", "", 0, msg)
		return fmt.Errorf("%v: %s", err, msg)
	}
	fi, err := os.Stat(tmp)
	if err != nil {
		return err
	}
	// A copy bigger than the original saves nothing.
	if fi.Size() >= j.size {
		return record("original", "", j.size, "")
	}
	if err := os.Rename(tmp, out); err != nil {
		return err
	}
	c.S.log().Debug("data saver copy", "file", j.rel, "mb", fi.Size()>>20, "secs", int(time.Since(start).Seconds()))
	return record("ready", rel, fi.Size(), "")
}

// saverArgs is the ffmpeg command for one copy: 480p, about 1 Mbps,
// stereo AAC, ready to stream from the start (faststart).
func saverArgs(in, out string) []string {
	return []string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y", "-i", in,
		"-map", "0:v:0", "-map", "0:a:0?",
		"-vf", fmt.Sprintf("scale=-2:'min(%d,ih)':flags=bicubic,format=yuv420p", SaverMaxHeight),
		"-c:v", "libx264", "-preset", "veryfast", "-profile:v", "main", "-crf", "26",
		"-maxrate", strconv.Itoa(saverVideoKbps) + "k", "-bufsize", strconv.Itoa(saverVideoKbps*2) + "k",
		"-c:a", "aac", "-b:a", strconv.Itoa(saverAudioKbps) + "k", "-ac", "2",
		"-sn", "-dn", "-map_metadata", "-1", "-movflags", "+faststart", "-threads", "2", out}
}

// cleanOrphans deletes copy files whose video is gone from the library.
func (c *SaverCopier) cleanOrphans(ctx context.Context) {
	entries, err := os.ReadDir(c.S.Paths.Saver)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if strings.HasSuffix(name, ".part.mp4") {
			os.Remove(filepath.Join(c.S.Paths.Saver, name))
			continue
		}
		id, err := strconv.ParseInt(strings.TrimSuffix(name, ".mp4"), 10, 64)
		if err != nil {
			continue
		}
		var n int
		err = c.S.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM saver_copies WHERE file_id = ? AND status = 'ready'`, id).Scan(&n)
		if err == nil && n == 0 {
			os.Remove(filepath.Join(c.S.Paths.Saver, name))
		}
	}
}

// DeleteAll removes every copy (to free space).
func (c *SaverCopier) DeleteAll(ctx context.Context) error {
	c.Stop()
	c.wg.Wait() // the batch has fully stopped before files are removed
	if _, err := c.S.DB.ExecContext(ctx, `DELETE FROM saver_copies`); err != nil {
		return err
	}
	c.cleanOrphans(ctx)
	return nil
}
