package metadata

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/adoriginality/home-server/internal/config"
	"github.com/adoriginality/home-server/internal/db"
)

// RefreshAfter is how old metadata may get before it is fetched again.
// TMDB's terms cap caching at six months; 150 days leaves a margin.
const RefreshAfter = 150 * 24 * time.Hour

// Worker matches titles to TMDB and stores their metadata and images.
type Worker struct {
	DB     *db.DB
	Paths  config.Paths
	Client *Client
	Log    *slog.Logger

	busy atomic.Bool
	wg   sync.WaitGroup
}

// Result summarizes one metadata run.
type Result struct {
	Checked   int    `json:"checked"`
	Matched   int    `json:"matched"`
	Unmatched int    `json:"unmatched"`
	Errors    int    `json:"errors"`
	Images    int    `json:"images"`
	Offline   bool   `json:"offline,omitempty"`
	Note      string `json:"note,omitempty"`
}

// ErrBusy is returned when a metadata run is already going.
var ErrBusy = errors.New("metadata update already running")

func (w *Worker) log() *slog.Logger {
	if w.Log == nil {
		return slog.New(slog.DiscardHandler)
	}
	return w.Log
}

// Enabled reports whether a TMDB key is configured.
func (w *Worker) Enabled() bool { return w.Client != nil && w.Client.Key() != "" }

type pendingTitle struct {
	id     int64
	kind   string
	name   string
	year   int
	tmdbID int
}

// Run updates every title that needs it: never fetched, older than
// RefreshAfter, failed earlier, or unmatched for over a week.
func (w *Worker) Run(ctx context.Context) (Result, error) {
	var res Result
	if !w.Enabled() {
		res.Note = "no TMDB API key configured"
		return res, nil
	}
	if !w.busy.CompareAndSwap(false, true) {
		return res, ErrBusy
	}
	defer w.busy.Store(false)

	now := time.Now().UTC()
	rows, err := w.DB.QueryContext(ctx, `
		SELECT id, kind, name, COALESCE(year, 0), COALESCE(tmdb_id, 0) FROM titles
		WHERE section = 'library' AND (metadata_status IN ('pending', 'error')
		   OR (metadata_status = 'matched' AND (metadata_fetched_at IS NULL OR metadata_fetched_at < ?))
		   OR (metadata_status = 'unmatched' AND (metadata_fetched_at IS NULL OR metadata_fetched_at < ?)))
		ORDER BY id`,
		now.Add(-RefreshAfter).Format(time.RFC3339), now.Add(-7*24*time.Hour).Format(time.RFC3339))
	if err != nil {
		return res, err
	}
	var todo []pendingTitle
	for rows.Next() {
		var t pendingTitle
		if err := rows.Scan(&t.id, &t.kind, &t.name, &t.year, &t.tmdbID); err != nil {
			rows.Close()
			return res, err
		}
		todo = append(todo, t)
	}
	rows.Close()

	for _, t := range todo {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		res.Checked++
		n, err := w.update(ctx, t)
		res.Images += n
		switch {
		case err == nil:
			res.Matched++
		case errors.Is(err, errUnmatched):
			res.Unmatched++
		case isOffline(err):
			// No internet: leave everything as is and try next time.
			res.Offline = true
			res.Note = "TMDB could not be reached; will try again later"
			w.log().Info("metadata skipped: offline", "err", err)
			return res, nil
		default:
			res.Errors++
			w.log().Warn("metadata update failed", "title", t.name, "err", err)
			w.setStatus(ctx, t.id, "error", err.Error())
		}
	}
	if res.Checked > 0 {
		w.log().Info("metadata update finished", "checked", res.Checked, "matched", res.Matched,
			"unmatched", res.Unmatched, "errors", res.Errors, "images", res.Images)
	}
	return res, nil
}

var errUnmatched = errors.New("no TMDB match")

func isOffline(err error) bool {
	var ne net.Error
	var dnsErr *net.DNSError
	var opErr *net.OpError
	return errors.As(err, &dnsErr) || errors.As(err, &opErr) || (errors.As(err, &ne) && ne.Timeout())
}

func (w *Worker) setStatus(ctx context.Context, id int64, status, msg string) {
	_, _ = w.DB.ExecContext(ctx, `UPDATE titles SET metadata_status = ?, metadata_error = NULLIF(?, ''),
		metadata_fetched_at = ? WHERE id = ?`, status, msg, time.Now().UTC().Format(time.RFC3339), id)
}

// match finds the TMDB id for a title by name and year.
func (w *Worker) match(ctx context.Context, t pendingTitle) (int, error) {
	if t.tmdbID > 0 {
		return t.tmdbID, nil
	}
	results, err := w.Client.Search(ctx, t.kind, t.name, t.year)
	if err != nil {
		return 0, err
	}
	if len(results) == 0 && t.year > 0 {
		// Year on the folder may be off by one or wrong; try without it.
		if results, err = w.Client.Search(ctx, t.kind, t.name, 0); err != nil {
			return 0, err
		}
	}
	if len(results) == 0 {
		return 0, errUnmatched
	}
	best := results[0]
	if t.year > 0 {
		for _, r := range results {
			if r.Year == t.year && strings.EqualFold(r.Name, t.name) {
				best = r
				break
			}
		}
		return best.ID, nil
	}
	// No year on the folder. If several movies share the exact name (for
	// example Beauty and the Beast 1991 and 2017), pick the one whose
	// running time is closest to the file on the drive.
	if t.kind == "movie" {
		if id, ok := w.closestRuntime(ctx, t.id, t.name, results); ok {
			return id, nil
		}
	}
	return best.ID, nil
}

// closestRuntime compares same-named candidates' runtimes with the
// title's longest main file. It returns false when it cannot decide.
func (w *Worker) closestRuntime(ctx context.Context, titleID int64, name string, results []SearchResult) (int, bool) {
	var same []SearchResult
	for _, r := range results {
		if strings.EqualFold(strings.TrimSpace(r.Name), strings.TrimSpace(name)) {
			same = append(same, r)
		}
	}
	if len(same) < 2 {
		return 0, false
	}
	if len(same) > 5 {
		same = same[:5]
	}
	var dur float64
	if err := w.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(duration_s), 0) FROM media_files
		WHERE title_id = ? AND is_extra = 0`, titleID).Scan(&dur); err != nil || dur < 600 {
		return 0, false
	}
	fileMin := dur / 60
	bestID, bestDiff := 0, math.MaxFloat64
	for _, r := range same {
		d, err := w.Client.Details(ctx, "movie", r.ID)
		if err != nil || d.RuntimeMin == 0 {
			continue
		}
		if diff := math.Abs(float64(d.RuntimeMin) - fileMin); diff < bestDiff {
			bestID, bestDiff = r.ID, diff
		}
	}
	// Trust it only if the closest film is within 15 minutes.
	if bestID == 0 || bestDiff > 15 {
		return 0, false
	}
	return bestID, true
}

// update fetches and stores metadata for one title, returning the number of
// images downloaded.
func (w *Worker) update(ctx context.Context, t pendingTitle) (int, error) {
	id, err := w.match(ctx, t)
	if errors.Is(err, errUnmatched) {
		w.setStatus(ctx, t.id, "unmatched", "no match on TMDB; use Fix match to pick one")
		return 0, err
	}
	if err != nil {
		return 0, err
	}
	d, err := w.Client.Details(ctx, t.kind, id)
	if errors.Is(err, ErrNotFound) {
		w.setStatus(ctx, t.id, "unmatched", fmt.Sprintf("TMDB id %d was not found", id))
		return 0, errUnmatched
	}
	if err != nil {
		return 0, err
	}

	prefix := "movie"
	if t.kind == "show" {
		prefix = "tv"
	}
	images := 0
	poster, ok := w.cacheImage(ctx, "w500", d.PosterPath, "posters", fmt.Sprintf("%s-%d", prefix, d.ID))
	if ok {
		images++
	}
	backdrop, ok := w.cacheImage(ctx, "w1280", d.BackdropPath, "backdrops", fmt.Sprintf("%s-%d", prefix, d.ID))
	if ok {
		images++
	}
	genres, _ := json.Marshal(d.Genres)
	cast, _ := json.Marshal(d.Cast)
	name := d.Name
	if name == "" {
		name = t.name
	}
	_, err = w.DB.ExecContext(ctx, `
		UPDATE titles SET tmdb_id = ?, name = ?, sort_name = ?, year = NULLIF(?, 0), overview = NULLIF(?, ''),
			tagline = NULLIF(?, ''), rating = NULLIF(?, 0), genres = ?, cast_json = ?, runtime_min = NULLIF(?, 0),
			certification = NULLIF(?, ''),
			poster_path = COALESCE(?, poster_path), backdrop_path = COALESCE(?, backdrop_path),
			metadata_status = 'matched', metadata_error = NULL, metadata_fetched_at = ?
		WHERE id = ?`,
		d.ID, name, sortName(name), d.Year, d.Overview, d.Tagline, d.Rating, string(genres), string(cast),
		d.RuntimeMin, d.Certification, poster, backdrop, time.Now().UTC().Format(time.RFC3339), t.id)
	if err != nil {
		return images, err
	}
	if t.kind == "show" {
		n, err := w.updateEpisodes(ctx, t.id, d.ID)
		images += n
		if err != nil && !errors.Is(err, ErrNotFound) {
			return images, err
		}
	}
	return images, nil
}

func (w *Worker) updateEpisodes(ctx context.Context, titleID int64, showID int) (int, error) {
	rows, err := w.DB.QueryContext(ctx, `SELECT id, season_number FROM seasons WHERE title_id = ? ORDER BY season_number`, titleID)
	if err != nil {
		return 0, err
	}
	type season struct {
		id int64
		n  int
	}
	var seasons []season
	for rows.Next() {
		var s season
		rows.Scan(&s.id, &s.n)
		seasons = append(seasons, s)
	}
	rows.Close()

	images := 0
	for _, s := range seasons {
		eps, err := w.Client.Season(ctx, showID, s.n)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return images, err
		}
		for _, e := range eps {
			var epID int64
			err := w.DB.QueryRowContext(ctx, `SELECT id FROM episodes WHERE season_id = ? AND episode_number = ?`,
				s.id, e.Number).Scan(&epID)
			if errors.Is(err, sql.ErrNoRows) {
				continue // episode not on the drive
			}
			if err != nil {
				return images, err
			}
			still, ok := w.cacheImage(ctx, "w300", e.StillPath, "stills", fmt.Sprintf("tv-%d-s%02de%02d", showID, s.n, e.Number))
			if ok {
				images++
			}
			if _, err := w.DB.ExecContext(ctx, `UPDATE episodes SET name = COALESCE(NULLIF(?, ''), name),
				overview = NULLIF(?, ''), air_date = NULLIF(?, ''), still_path = COALESCE(?, still_path) WHERE id = ?`,
				e.Name, e.Overview, e.AirDate, still, epID); err != nil {
				return images, err
			}
		}
	}
	return images, nil
}

// cacheImage downloads an image into data/images/<dir>/<name>.jpg and
// returns its path relative to the drive root. It reuses an existing file.
func (w *Worker) cacheImage(ctx context.Context, size, tmdbPath, dir, name string) (any, bool) {
	if tmdbPath == "" {
		return nil, false
	}
	ext := strings.ToLower(path.Ext(tmdbPath))
	if ext != ".png" && ext != ".webp" {
		ext = ".jpg"
	}
	rel := path.Join("data", "images", dir, name+ext)
	abs, err := w.Paths.Abs(rel)
	if err != nil {
		return nil, false
	}
	if fi, err := os.Stat(abs); err == nil && fi.Size() > 0 {
		return rel, false
	}
	b, err := w.Client.Image(ctx, size, tmdbPath)
	if err != nil {
		w.log().Warn("image download failed", "image", tmdbPath, "err", err)
		return nil, false
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return nil, false
	}
	tmp := abs + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return nil, false
	}
	if err := os.Rename(tmp, abs); err != nil {
		os.Remove(tmp)
		return nil, false
	}
	return rel, true
}

// Match sets a title's TMDB id by hand ("Fix match") and fetches its
// metadata right away. Cached images of the old match are kept on disk.
func (w *Worker) Match(ctx context.Context, titleID int64, tmdbID int) error {
	if !w.Enabled() {
		return ErrNoKey
	}
	var t pendingTitle
	err := w.DB.QueryRowContext(ctx, `SELECT id, kind, name, COALESCE(year, 0) FROM titles WHERE id = ?`, titleID).
		Scan(&t.id, &t.kind, &t.name, &t.year)
	if err != nil {
		return err
	}
	t.tmdbID = tmdbID
	if _, err := w.DB.ExecContext(ctx, `UPDATE titles SET tmdb_id = ?, poster_path = NULL, backdrop_path = NULL
		WHERE id = ?`, tmdbID, titleID); err != nil {
		return err
	}
	_, err = w.update(ctx, t)
	if errors.Is(err, errUnmatched) {
		return ErrNotFound
	}
	return err
}

func sortName(name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	for _, a := range []string{"the ", "a ", "an "} {
		if strings.HasPrefix(n, a) && len(n) > len(a) {
			return strings.TrimSpace(n[len(a):])
		}
	}
	return n
}
