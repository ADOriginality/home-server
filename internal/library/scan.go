package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/adoriginality/home-server/internal/config"
	"github.com/adoriginality/home-server/internal/db"
)

// Kind is the library section a file lives in.
type Kind string

const (
	KindMovie Kind = "movie"
	KindShow  Kind = "show"
)

// Scanner keeps the database in sync with the Movies and Shows folders.
type Scanner struct {
	DB     *db.DB
	Paths  config.Paths
	Movies string // library folder relative to the drive root, e.g. "Media/Movies"
	Shows  string
	Videos string // Media/Videos: clips grouped into collections by folder
	Prober Prober
	Log    *slog.Logger
	// Concurrency is the number of ffprobe processes run at once. Kept low
	// because the drive may be a spinning USB disk.
	Concurrency int
	// AfterScan, when set, runs after each successful background scan
	// (used to fetch TMDB metadata for new titles).
	AfterScan func(ctx context.Context)

	busy atomic.Bool
	wg   sync.WaitGroup
}

// Result summarizes one scan.
type Result struct {
	Found       int   `json:"found"`
	Added       int   `json:"added"`
	Changed     int   `json:"changed"`
	Renamed     int   `json:"renamed"`
	Removed     int   `json:"removed"`
	Unchanged   int   `json:"unchanged"`
	Probed      int   `json:"probed"`
	ProbeErrors int   `json:"probe_errors"`
	Unplaced    int   `json:"unplaced"`
	Movies      int   `json:"movies"`
	Shows       int   `json:"shows"`
	Episodes    int   `json:"episodes"`
	DurationMS  int64 `json:"duration_ms"`
}

// ErrBusy is returned when a scan is already running.
var ErrBusy = errors.New("a library scan is already running")

type foundFile struct {
	kind  Kind
	rel   string // relative to the drive root, forward slashes
	inLib string // relative to the Movies or Shows folder
	abs   string
	size  int64
	mtime int64
}

type existingFile struct {
	id       int64
	rel      string
	size     int64
	mtime    int64
	unprobed bool
}

type probeOutcome struct {
	res *ProbeResult
	err error
}

// Scan runs one synchronous scan. It returns ErrBusy if another scan is in
// progress.
func (s *Scanner) Scan(ctx context.Context) (Result, error) {
	if !s.busy.CompareAndSwap(false, true) {
		return Result{}, ErrBusy
	}
	defer s.busy.Store(false)
	return s.scan(ctx)
}

// Busy reports whether a scan is running.
func (s *Scanner) Busy() bool { return s.busy.Load() }

func (s *Scanner) log() *slog.Logger {
	if s.Log == nil {
		return slog.New(slog.DiscardHandler)
	}
	return s.Log
}

func (s *Scanner) scan(ctx context.Context) (Result, error) {
	start := time.Now()
	var res Result

	found, unreadable, err := s.walk(ctx)
	if err != nil {
		return res, err
	}
	res.Found = len(found)

	existing, err := s.loadExisting(ctx)
	if err != nil {
		return res, err
	}

	// Work out what changed. Keyed by path + size + mtime, per the spec.
	foundByRel := make(map[string]*foundFile, len(found))
	for i := range found {
		foundByRel[found[i].rel] = &found[i]
	}
	gone := map[string]existingFile{}
	for rel, e := range existing {
		if _, ok := foundByRel[rel]; !ok {
			gone[rel] = e
		}
	}
	// A folder that could not be read (a loose cable, a drive hiccup) says
	// nothing about its files: keep them, with their watch progress and
	// kids rules, and look again on the next scan.
	if len(unreadable) > 0 {
		kept := 0
		for rel := range gone {
			for _, u := range unreadable {
				if rel == u || strings.HasPrefix(rel, u+"/") {
					delete(gone, rel)
					kept++
					break
				}
			}
		}
		if kept > 0 {
			s.log().Warn("part of the library could not be read; keeping its entries until the next scan",
				"folders", unreadable, "files_kept", kept)
		}
	}
	// A vanished file and a new file with the same size and mtime is a
	// rename or move: keep the row (and later, its watch progress).
	type sig struct{ size, mtime int64 }
	goneBySig := map[sig][]string{}
	for rel, e := range gone {
		k := sig{e.size, e.mtime}
		goneBySig[k] = append(goneBySig[k], rel)
	}
	renames := map[string]int64{} // new rel -> existing id
	var toProbe []*foundFile
	for i := range found {
		f := &found[i]
		e, ok := existing[f.rel]
		switch {
		case ok && e.size == f.size && e.mtime == f.mtime:
			if e.unprobed {
				toProbe = append(toProbe, f)
			} else {
				res.Unchanged++
			}
		case ok:
			res.Changed++
			toProbe = append(toProbe, f)
		default:
			k := sig{f.size, f.mtime}
			if cands := goneBySig[k]; len(cands) == 1 {
				old := gone[cands[0]]
				renames[f.rel] = old.id
				delete(gone, cands[0])
				delete(goneBySig, k)
				res.Renamed++
				if old.unprobed {
					toProbe = append(toProbe, f)
				}
			} else {
				res.Added++
				toProbe = append(toProbe, f)
			}
		}
	}
	res.Removed = len(gone)

	probes := s.probeAll(ctx, toProbe)
	if err := ctx.Err(); err != nil {
		return res, err
	}
	res.Probed = len(probes)
	for _, p := range probes {
		if p.err != nil {
			res.ProbeErrors++
		}
	}

	if err := s.apply(ctx, found, gone, renames, probes, &res); err != nil {
		return res, err
	}
	res.DurationMS = time.Since(start).Milliseconds()
	s.log().Info("library scan finished",
		"found", res.Found, "added", res.Added, "changed", res.Changed,
		"renamed", res.Renamed, "removed", res.Removed, "unplaced", res.Unplaced,
		"probe_errors", res.ProbeErrors, "movies", res.Movies, "shows", res.Shows,
		"episodes", res.Episodes, "ms", res.DurationMS)
	return res, nil
}

// skipName reports names the scanner never descends into or indexes:
// hidden files, macOS "._" sidecar files that appear on exFAT drives, and
// Windows system folders.
func skipName(name string) bool {
	if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "$") {
		return true
	}
	switch strings.ToLower(name) {
	case "system volume information", "@eadir", "#recycle":
		return true
	}
	return false
}

// walk lists the video files in the library folders. It also returns the
// folders (relative to the drive root) it could not read.
func (s *Scanner) walk(ctx context.Context) ([]foundFile, []string, error) {
	var out []foundFile
	var unreadable []string
	bad := func(p string) {
		if rel, err := s.Paths.Rel(p); err == nil {
			unreadable = append(unreadable, rel)
		}
	}
	for _, lib := range []struct {
		kind Kind
		rel  string
	}{{KindMovie, s.Movies}, {KindShow, s.Shows}, {KindVideo, s.Videos}} {
		if lib.rel == "" {
			continue
		}
		root, err := s.Paths.Abs(lib.rel)
		if err != nil {
			return nil, nil, err
		}
		// The library folders are created at startup, so a missing one
		// means the drive is not answering, not that everything was deleted.
		if _, err := os.Stat(root); err != nil {
			s.log().Warn("library folder is not readable", "folder", lib.rel, "err", err)
			unreadable = append(unreadable, path.Clean(filepath.ToSlash(lib.rel)))
			continue
		}
		err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				s.log().Warn("cannot read during scan", "path", p, "err", err)
				bad(p)
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if p == root {
				return nil
			}
			if skipName(d.Name()) {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if d.IsDir() || !IsVideo(d.Name()) {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				bad(p)
				return nil
			}
			rel, err := s.Paths.Rel(p)
			if err != nil {
				return nil
			}
			inLib, _ := filepath.Rel(root, p)
			out = append(out, foundFile{
				kind:  lib.kind,
				rel:   rel,
				inLib: filepath.ToSlash(inLib),
				abs:   p,
				size:  info.Size(),
				mtime: info.ModTime().Unix(),
			})
			return nil
		})
		if err != nil {
			return nil, nil, err
		}
	}
	return out, unreadable, nil
}

func (s *Scanner) loadExisting(ctx context.Context) (map[string]existingFile, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, rel_path, size, mtime, probe_json IS NULL FROM media_files`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]existingFile{}
	for rows.Next() {
		var e existingFile
		if err := rows.Scan(&e.id, &e.rel, &e.size, &e.mtime, &e.unprobed); err != nil {
			return nil, err
		}
		out[e.rel] = e
	}
	return out, rows.Err()
}

func (s *Scanner) probeAll(ctx context.Context, files []*foundFile) map[string]probeOutcome {
	out := make(map[string]probeOutcome, len(files))
	if len(files) == 0 {
		return out
	}
	n := s.Concurrency
	if n <= 0 {
		n = 2
	}
	var mu sync.Mutex
	work := make(chan *foundFile)
	var wg sync.WaitGroup
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for f := range work {
				var po probeOutcome
				if s.Prober == nil {
					po.err = ErrNoFFprobe
				} else {
					po.res, po.err = s.Prober.Probe(ctx, f.abs)
				}
				if po.err != nil && ctx.Err() == nil {
					s.log().Warn("could not read video details", "file", f.rel, "err", po.err)
				}
				mu.Lock()
				out[f.rel] = po
				mu.Unlock()
			}
		}()
	}
	for _, f := range files {
		if ctx.Err() != nil {
			break
		}
		work <- f
	}
	close(work)
	wg.Wait()
	return out
}

type txCache struct {
	titles  map[string]int64 // library_key -> id
	seasons map[[2]int64]int64
	// videoNumber orders videos within a collection by file name.
	videoNumber map[string]int
	// videoTail is a name ending every video in a collection shares
	// (" _ BREATH - A 30 Day Yoga Journey"), dropped from episode names.
	videoTail map[string]string
	// sidecar is each video's title and description from its sidecar files.
	sidecar map[string][2]string
}

func (s *Scanner) apply(ctx context.Context, found []foundFile, gone map[string]existingFile,
	renames map[string]int64, probes map[string]probeOutcome, res *Result) error {

	now := time.Now().UTC().Format(time.RFC3339)
	// Read the little files next to videos before taking the database, so
	// a slow drive never makes people who are watching wait.
	sidecars := map[string][2]string{}
	for i := range found {
		if found[i].kind == KindVideo {
			name, desc := videoSidecar(found[i].abs)
			sidecars[found[i].rel] = [2]string{name, desc}
		}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, e := range gone {
		if _, err := tx.ExecContext(ctx, `DELETE FROM media_files WHERE id = ?`, e.id); err != nil {
			return err
		}
	}
	for rel, id := range renames {
		if _, err := tx.ExecContext(ctx, `UPDATE media_files SET rel_path = ?, updated_at = ? WHERE id = ?`, rel, now, id); err != nil {
			return err
		}
	}

	cache := txCache{titles: map[string]int64{}, seasons: map[[2]int64]int64{}, videoNumber: videoNumbers(found), videoTail: videoTails(found), sidecar: sidecars}
	for i := range found {
		f := &found[i]
		link, err := s.link(ctx, tx, &cache, f, now)
		if err != nil {
			return fmt.Errorf("%s: %w", f.rel, err)
		}
		if link.parseErr != "" {
			res.Unplaced++
		}
		po, probed := probes[f.rel]
		if err := upsertFile(ctx, tx, f, link, po, probed, now); err != nil {
			return fmt.Errorf("%s: %w", f.rel, err)
		}
	}

	// Drop library entries that no longer have any file.
	for _, q := range []string{
		`DELETE FROM episodes WHERE id NOT IN (SELECT episode_id FROM media_files WHERE episode_id IS NOT NULL)`,
		`DELETE FROM seasons WHERE id NOT IN (SELECT season_id FROM episodes)`,
		`DELETE FROM titles WHERE id NOT IN (SELECT title_id FROM media_files WHERE title_id IS NOT NULL)`,
	} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	for _, c := range []struct {
		q   string
		dst *int
	}{
		{`SELECT COUNT(*) FROM titles WHERE kind = 'movie'`, &res.Movies},
		{`SELECT COUNT(*) FROM titles WHERE kind = 'show' AND section = 'library'`, &res.Shows},
		{`SELECT COUNT(*) FROM episodes`, &res.Episodes},
	} {
		if err := tx.QueryRowContext(ctx, c.q).Scan(c.dst); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type fileLink struct {
	titleID   sql.NullInt64
	episodeID sql.NullInt64
	part      int
	extra     bool
	parseErr  string
}

func (s *Scanner) link(ctx context.Context, tx *sql.Tx, c *txCache, f *foundFile, now string) (fileLink, error) {
	var l fileLink
	switch f.kind {
	case KindMovie:
		m, err := ParseMovie(f.inLib)
		if err != nil {
			l.parseErr = err.Error()
			return l, nil
		}
		key := path.Join(s.Movies, m.Key)
		id, err := upsertTitle(ctx, tx, c, KindMovie, key, m.NameInfo, "library", false, now)
		if err != nil {
			return l, err
		}
		l.titleID = sql.NullInt64{Int64: id, Valid: true}
		l.part, l.extra = m.Part, m.Extra
	case KindShow:
		e, err := ParseEpisode(f.inLib)
		if err != nil {
			l.parseErr = err.Error()
			return l, nil
		}
		key := path.Join(s.Shows, e.Key)
		id, err := upsertTitle(ctx, tx, c, KindShow, key, e.Show, "library", false, now)
		if err != nil {
			return l, err
		}
		l.titleID = sql.NullInt64{Int64: id, Valid: true}
		l.extra = e.Extra
		if e.Extra {
			return l, nil
		}
		seasonID, err := upsertSeason(ctx, tx, c, id, e.Season)
		if err != nil {
			return l, err
		}
		var epID int64
		err = tx.QueryRowContext(ctx, `
			INSERT INTO episodes (season_id, episode_number, episode_end, name)
			VALUES (?, ?, ?, NULLIF(?, ''))
			ON CONFLICT (season_id, episode_number) DO UPDATE SET
				episode_end = MAX(episodes.episode_end, excluded.episode_end),
				name = COALESCE(NULLIF(episodes.name, ''), excluded.name)
			RETURNING id`,
			seasonID, e.Episode, e.EpisodeEnd, e.EpisodeName).Scan(&epID)
		if err != nil {
			return l, err
		}
		l.episodeID = sql.NullInt64{Int64: epID, Valid: true}
	case KindVideo:
		// A collection is stored like a show with one season; each video is
		// an episode, numbered by file name order.
		v := ParseVideo(f.inLib)
		key := path.Join(s.Videos, v.CollectionKey)
		if v.CollectionKey == "" {
			key = path.Join(s.Videos, "_other")
		}
		_, seen := c.titles[key]
		id, err := upsertTitle(ctx, tx, c, KindShow, key, NameInfo{Name: v.CollectionName}, "videos", v.Kids, now)
		if err != nil {
			return l, err
		}
		if !seen {
			// The category folder is the collection's only "genre".
			cats := "[]"
			if v.Category != "" {
				b, _ := json.Marshal([]string{v.Category})
				cats = string(b)
			}
			if _, err := tx.ExecContext(ctx, `UPDATE titles SET genres = ? WHERE id = ?`, cats, id); err != nil {
				return l, err
			}
		}
		l.titleID = sql.NullInt64{Int64: id, Valid: true}
		seasonID, err := upsertSeason(ctx, tx, c, id, 1)
		if err != nil {
			return l, err
		}
		name, desc := c.sidecar[f.rel][0], c.sidecar[f.rel][1]
		if name == "" {
			name = v.Title
		}
		name = trimTail(name, c.videoTail[v.CollectionKey])
		n := c.videoNumber[f.rel]
		var epID int64
		err = tx.QueryRowContext(ctx, `
			INSERT INTO episodes (season_id, episode_number, episode_end, name, overview)
			VALUES (?, ?, ?, ?, NULLIF(?, ''))
			ON CONFLICT (season_id, episode_number) DO UPDATE SET
				episode_end = excluded.episode_end, name = excluded.name, overview = excluded.overview
			RETURNING id`, seasonID, n, n, name, desc).Scan(&epID)
		if err != nil {
			return l, err
		}
		l.episodeID = sql.NullInt64{Int64: epID, Valid: true}
	}
	return l, nil
}

// videoNumbers numbers the videos of each collection 1, 2, 3... in file
// name order (yt-dlp names can start with an upload date or index).
func videoNumbers(found []foundFile) map[string]int {
	byColl := map[string][]string{}
	for _, f := range found {
		if f.kind == KindVideo {
			k := ParseVideo(f.inLib).CollectionKey
			byColl[k] = append(byColl[k], f.rel)
		}
	}
	out := map[string]int{}
	for _, rels := range byColl {
		// Natural order: "Day 2" before "Day 10".
		sort.Slice(rels, func(i, j int) bool { return naturalLess(rels[i], rels[j]) })
		for i, r := range rels {
			out[r] = i + 1
		}
	}
	return out
}

func upsertTitle(ctx context.Context, tx *sql.Tx, c *txCache, kind Kind, key string, ni NameInfo, section string, kidsFolder bool, now string) (int64, error) {
	if id, ok := c.titles[key]; ok {
		return id, nil
	}
	var id int64
	// Once TMDB metadata exists (Phase 2), the folder name no longer
	// overrides the matched name and year.
	err := tx.QueryRowContext(ctx, `
		INSERT INTO titles (kind, library_key, tmdb_id, name, sort_name, year, added_at, section, kids_folder)
		VALUES (?, ?, NULLIF(?, 0), ?, ?, NULLIF(?, 0), ?, ?, ?)
		ON CONFLICT (library_key) DO UPDATE SET
			section = excluded.section, kids_folder = excluded.kids_folder,
			-- A new [tmdbid-N] tag on the folder means "use this one": fetch again.
			metadata_status = CASE WHEN excluded.tmdb_id IS NOT NULL AND excluded.tmdb_id != COALESCE(titles.tmdb_id, 0)
				THEN 'pending' ELSE titles.metadata_status END,
			tmdb_id   = COALESCE(excluded.tmdb_id, titles.tmdb_id),
			name      = CASE WHEN titles.metadata_fetched_at IS NULL THEN excluded.name ELSE titles.name END,
			sort_name = CASE WHEN titles.metadata_fetched_at IS NULL THEN excluded.sort_name ELSE titles.sort_name END,
			year      = CASE WHEN titles.metadata_fetched_at IS NULL THEN excluded.year ELSE titles.year END
		RETURNING id`,
		string(kind), key, ni.TMDBID, ni.Name, SortName(ni.Name), ni.Year, now, section, kidsFolder).Scan(&id)
	if err != nil {
		return 0, err
	}
	c.titles[key] = id
	return id, nil
}

func upsertSeason(ctx context.Context, tx *sql.Tx, c *txCache, titleID int64, n int) (int64, error) {
	k := [2]int64{titleID, int64(n)}
	if id, ok := c.seasons[k]; ok {
		return id, nil
	}
	var id int64
	err := tx.QueryRowContext(ctx, `
		INSERT INTO seasons (title_id, season_number) VALUES (?, ?)
		ON CONFLICT (title_id, season_number) DO UPDATE SET season_number = excluded.season_number
		RETURNING id`, titleID, n).Scan(&id)
	if err != nil {
		return 0, err
	}
	c.seasons[k] = id
	return id, nil
}

func upsertFile(ctx context.Context, tx *sql.Tx, f *foundFile, l fileLink, po probeOutcome, probed bool, now string) error {
	parseErr := sql.NullString{String: l.parseErr, Valid: l.parseErr != ""}
	if !probed {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO media_files (title_id, episode_id, rel_path, size, mtime, part, is_extra, parse_error, added_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (rel_path) DO UPDATE SET
				title_id = excluded.title_id, episode_id = excluded.episode_id,
				size = excluded.size, mtime = excluded.mtime, part = excluded.part,
				is_extra = excluded.is_extra, parse_error = excluded.parse_error`,
			l.titleID, l.episodeID, f.rel, f.size, f.mtime, l.part, l.extra, parseErr, now, now)
		return err
	}

	var (
		duration, bitrate, width, height any
		vcodec, probeJSON, probeErr      any
		audio, subs                      = "[]", "[]"
	)
	if r := po.res; r != nil {
		duration, bitrate = nullZeroF(r.DurationS), nullZeroI(r.Bitrate)
		width, height = nullZeroI(int64(r.Width)), nullZeroI(int64(r.Height))
		if r.VideoCodec != "" {
			vcodec = r.VideoCodec
		}
		a, _ := json.Marshal(r.Audio)
		sb, _ := json.Marshal(r.Subtitles)
		audio, subs = string(a), string(sb)
		probeJSON = string(r.Raw)
	}
	if po.err != nil {
		probeErr = po.err.Error()
		if errors.Is(po.err, ErrNoFFprobe) {
			probeJSON = nil // retry once ffprobe is in bin/
		} else if probeJSON == nil {
			probeJSON = "{}" // unreadable file: do not retry until it changes
		}
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO media_files (title_id, episode_id, rel_path, size, mtime, part, is_extra, parse_error,
			duration_s, video_codec, audio_codecs, width, height, bitrate, subtitle_tracks, probe_json, probe_error,
			added_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (rel_path) DO UPDATE SET
			title_id = excluded.title_id, episode_id = excluded.episode_id,
			size = excluded.size, mtime = excluded.mtime, part = excluded.part,
			is_extra = excluded.is_extra, parse_error = excluded.parse_error,
			duration_s = excluded.duration_s, video_codec = excluded.video_codec,
			audio_codecs = excluded.audio_codecs, width = excluded.width, height = excluded.height,
			bitrate = excluded.bitrate, subtitle_tracks = excluded.subtitle_tracks,
			probe_json = excluded.probe_json, probe_error = excluded.probe_error,
			thumb_path = NULL, updated_at = excluded.updated_at`,
		l.titleID, l.episodeID, f.rel, f.size, f.mtime, l.part, l.extra, parseErr,
		duration, vcodec, audio, width, height, bitrate, subs, probeJSON, probeErr, now, now)
	return err
}

func nullZeroF(v float64) any {
	if v == 0 {
		return nil
	}
	return v
}

func nullZeroI(v int64) any {
	if v == 0 {
		return nil
	}
	return v
}
