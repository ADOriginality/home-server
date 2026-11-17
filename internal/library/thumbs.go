package library

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"time"
)

// Thumbnailer grabs a representative frame from each video with ffmpeg.
type Thumbnailer struct {
	S      *Scanner
	FFmpeg string // path to ffmpeg; empty disables thumbnails

	busy atomic.Bool
}

// thumbAt picks the seek point: 20% in, past opening credits and logos.
func thumbAt(duration float64) float64 {
	if duration <= 0 {
		return 5
	}
	return duration * 0.2
}

// Run makes thumbnails for every file that lacks one. It returns how many
// were made.
func (t *Thumbnailer) Run(ctx context.Context) (int, error) {
	if t.FFmpeg == "" || !t.busy.CompareAndSwap(false, true) {
		return 0, nil
	}
	defer t.busy.Store(false)
	rows, err := t.S.DB.QueryContext(ctx, `SELECT id, rel_path, COALESCE(duration_s, 0) FROM media_files
		WHERE thumb_path IS NULL AND video_codec IS NOT NULL ORDER BY is_extra, id`)
	if err != nil {
		return 0, err
	}
	type job struct {
		id  int64
		rel string
		dur float64
	}
	var jobs []job
	for rows.Next() {
		var j job
		rows.Scan(&j.id, &j.rel, &j.dur)
		jobs = append(jobs, j)
	}
	rows.Close()

	made := 0
	for _, j := range jobs {
		if ctx.Err() != nil {
			return made, ctx.Err()
		}
		rel := path.Join("data", "images", "thumbs", strconv.FormatInt(j.id, 10)+".jpg")
		out, err := t.S.Paths.Abs(rel)
		if err != nil {
			continue
		}
		in, err := t.S.Paths.Abs(j.rel)
		if err != nil {
			continue
		}
		stored := rel
		if err := t.grab(ctx, in, out, j.dur); err != nil {
			t.S.log().Warn("could not make a thumbnail", "file", j.rel, "err", err)
			stored = ""
		} else {
			made++
		}
		if _, err := t.S.DB.ExecContext(ctx, `UPDATE media_files SET thumb_path = ? WHERE id = ?`, stored, j.id); err != nil {
			return made, err
		}
	}
	if made > 0 {
		t.S.log().Info("thumbnails made", "count", made)
	}
	return made, nil
}

func (t *Thumbnailer) grab(ctx context.Context, in, out string, dur float64) error {
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	tmp := out + ".tmp.jpg"
	var cmd *exec.Cmd
	if img := sidecarImage(in); img != "" {
		// A thumbnail saved next to the video (YouTube downloads) is better
		// than any frame; convert it (it may be WebP) to a light JPEG.
		cmd = exec.CommandContext(ctx, t.FFmpeg, "-hide_banner", "-loglevel", "error", "-nostdin", "-y",
			"-i", img, "-vf", "scale=w='min(960,iw)':h=-2,setsar=1", "-frames:v", "1", "-q:v", "4", tmp)
	} else {
		// "thumbnail" picks the most representative of the next 50 frames,
		// which avoids black or blurry frames; scale keeps tiles light.
		cmd = exec.CommandContext(ctx, t.FFmpeg, "-hide_banner", "-loglevel", "error", "-nostdin", "-y",
			"-ss", strconv.FormatFloat(thumbAt(dur), 'f', 1, 64), "-i", in,
			"-vf", "thumbnail=50,scale=w='min(960,iw)':h=-2,setsar=1", "-frames:v", "1", "-q:v", "4", tmp)
	}
	hideWindow(cmd)
	if b, err := cmd.CombinedOutput(); err != nil {
		os.Remove(tmp)
		msg := string(b)
		if len(msg) > 200 {
			msg = msg[:200]
		}
		return fmt.Errorf("%v %s", err, msg)
	}
	return os.Rename(tmp, out)
}
