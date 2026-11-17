package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"strconv"
	"strings"
)

// Summary is what the status page shows about the library.
type Summary struct {
	Movies   int            `json:"movies"`
	Shows    int            `json:"shows"`
	Videos   int            `json:"videos"` // clip collections in Media/Videos
	Episodes int            `json:"episodes"`
	Files    int            `json:"files"`
	Unplaced []UnplacedFile `json:"unplaced"`
	Problems []UnplacedFile `json:"problems"`
	// NeedsMatch lists titles TMDB could not match (or that failed).
	NeedsMatch []TitleListItem `json:"needs_match"`
	Scanning   bool            `json:"scanning"`
	// Filled in by the API layer.
	TMDBConfigured  bool `json:"tmdb_configured"`
	MetadataRunning bool `json:"metadata_running"`
	LastScan        *Job `json:"last_scan"`
}

// UnplacedFile is a file the scanner could not sort or could not read.
type UnplacedFile struct {
	RelPath string `json:"rel_path"`
	Reason  string `json:"reason"`
}

// Summary counts the library and lists files that need attention.
func (s *Scanner) Summary(ctx context.Context) (Summary, error) {
	sum := Summary{Unplaced: []UnplacedFile{}, Problems: []UnplacedFile{}, Scanning: s.Busy()}
	for _, c := range []struct {
		q   string
		dst *int
	}{
		{`SELECT COUNT(*) FROM titles WHERE kind = 'movie'`, &sum.Movies},
		{`SELECT COUNT(*) FROM titles WHERE kind = 'show' AND section = 'library'`, &sum.Shows},
		{`SELECT COUNT(*) FROM titles WHERE section = 'videos'`, &sum.Videos},
		{`SELECT COUNT(*) FROM episodes`, &sum.Episodes},
		{`SELECT COUNT(*) FROM media_files`, &sum.Files},
	} {
		if err := s.DB.QueryRowContext(ctx, c.q).Scan(c.dst); err != nil {
			return sum, err
		}
	}
	var err error
	if sum.Unplaced, err = s.fileList(ctx, `SELECT rel_path, parse_error FROM media_files
		WHERE parse_error IS NOT NULL ORDER BY rel_path LIMIT 200`); err != nil {
		return sum, err
	}
	if sum.Problems, err = s.fileList(ctx, `SELECT rel_path, probe_error FROM media_files
		WHERE probe_error IS NOT NULL ORDER BY rel_path LIMIT 200`); err != nil {
		return sum, err
	}
	sum.NeedsMatch = []TitleListItem{}
	nrows, err := s.DB.QueryContext(ctx, `SELECT `+titleCols+` FROM titles t
		WHERE t.metadata_status IN ('unmatched', 'error') ORDER BY t.sort_name LIMIT 200`)
	if err != nil {
		return sum, err
	}
	for nrows.Next() {
		t, err := scanTitle(nrows)
		if err != nil {
			nrows.Close()
			return sum, err
		}
		sum.NeedsMatch = append(sum.NeedsMatch, t)
	}
	nrows.Close()
	if recent, err := s.RecentJobs(ctx, 20); err == nil {
		for i := range recent {
			if recent[i].Type == "scan" {
				sum.LastScan = &recent[i]
				break
			}
		}
	}
	return sum, nil
}

func (s *Scanner) fileList(ctx context.Context, q string) ([]UnplacedFile, error) {
	rows, err := s.DB.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UnplacedFile{}
	for rows.Next() {
		var u UnplacedFile
		if err := rows.Scan(&u.RelPath, &u.Reason); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// TitleListItem is one row of the browse list.
type TitleListItem struct {
	ID             int64    `json:"id"`
	Kind           string   `json:"kind"`
	Name           string   `json:"name"`
	Year           int      `json:"year,omitempty"`
	TMDBID         int      `json:"tmdb_id,omitempty"`
	Episodes       int      `json:"episodes"`
	Seasons        int      `json:"seasons"`
	AddedAt        string   `json:"added_at"`
	Overview       string   `json:"overview,omitempty"`
	Rating         float64  `json:"rating,omitempty"`
	Genres         []string `json:"genres"`
	PosterURL      string   `json:"poster_url,omitempty"`
	BackdropURL    string   `json:"backdrop_url,omitempty"`
	ThumbURL       string   `json:"thumb_url,omitempty"`
	MetadataStatus string   `json:"metadata_status"`
	// Section is "library" (movies and shows) or "videos".
	Section       string `json:"section"`
	Certification string `json:"certification,omitempty"`
	KidsOverride  string `json:"kids_override,omitempty"` // "allow", "deny" or ""
	KidsAllowed   bool   `json:"kids_allowed"`
	MetadataError string `json:"metadata_error,omitempty"`
}

// KidsCertifications are the US ratings kids accounts see automatically:
// G movies and TV-Y, TV-Y7, TV-G shows.
var KidsCertifications = []string{"G", "TV-Y", "TV-Y7", "TV-G"}

// KidSafeSQL is true for titles a kids account may see (titles table
// aliased t): an admin "allow" wins, an admin "deny" blocks, otherwise
// collections in Media/Videos/Kids and titles rated G/TV-Y/TV-Y7/TV-G.
// Everything unrated stays hidden.
const KidSafeSQL = `COALESCE(t.kids_override, '') = 'allow' OR (COALESCE(t.kids_override, '') != 'deny' AND
	(t.kids_folder = 1 OR COALESCE(t.certification, '') IN ('G', 'TV-Y', 'TV-Y7', 'TV-G')))`

// titleCols are the columns scanned by scanTitle, for a titles table aliased t.
const titleCols = `t.id, t.kind, t.name, COALESCE(t.year, 0), COALESCE(t.tmdb_id, 0), t.added_at,
	COALESCE(t.overview, ''), COALESCE(t.rating, 0), t.genres, COALESCE(t.poster_path, ''),
	COALESCE(t.backdrop_path, ''), t.metadata_status, COALESCE(t.metadata_error, ''),
	COALESCE(t.metadata_fetched_at, ''),
	COALESCE((SELECT m.id || ':' || m.mtime FROM media_files m WHERE m.title_id = t.id
		AND m.thumb_path IS NOT NULL AND m.thumb_path != '' ORDER BY m.is_extra, m.rel_path LIMIT 1), ''),
	t.section, COALESCE(t.certification, ''), COALESCE(t.kids_override, ''), (` + KidSafeSQL + `)`

type rowScanner interface{ Scan(dest ...any) error }

func scanTitle(r rowScanner, extra ...any) (TitleListItem, error) {
	var t TitleListItem
	var genres, poster, backdrop, fetched, thumb string
	dest := append([]any{&t.ID, &t.Kind, &t.Name, &t.Year, &t.TMDBID, &t.AddedAt, &t.Overview, &t.Rating,
		&genres, &poster, &backdrop, &t.MetadataStatus, &t.MetadataError, &fetched, &thumb,
		&t.Section, &t.Certification, &t.KidsOverride, &t.KidsAllowed}, extra...)
	if err := r.Scan(dest...); err != nil {
		return t, err
	}
	t.Genres = []string{}
	_ = json.Unmarshal([]byte(genres), &t.Genres)
	v := imageVersion(fetched)
	if poster != "" {
		t.PosterURL = fmt.Sprintf("/api/v1/images/poster/%d?v=%s", t.ID, v)
	}
	if backdrop != "" {
		t.BackdropURL = fmt.Sprintf("/api/v1/images/backdrop/%d?v=%s", t.ID, v)
	}
	if id, ver, ok := strings.Cut(thumb, ":"); ok {
		t.ThumbURL = fmt.Sprintf("/api/v1/images/thumb/%s?v=%s", id, ver)
	}
	return t, nil
}

// imageVersion turns a timestamp into a short cache busting token.
func imageVersion(ts string) string {
	h := fnv.New32a()
	h.Write([]byte(ts))
	return strconv.FormatUint(uint64(h.Sum32()), 36)
}

// ListTitles returns titles A to Z, optionally filtered by kind.
func (s *Scanner) ListTitles(ctx context.Context, kind string) ([]TitleListItem, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT `+titleCols+`,
			(SELECT COUNT(*) FROM episodes e JOIN seasons se ON se.id = e.season_id WHERE se.title_id = t.id),
			(SELECT COUNT(*) FROM seasons se WHERE se.title_id = t.id)
		FROM titles t
		WHERE (? = '' OR t.kind = ?)
		ORDER BY t.sort_name, t.year`, kind, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TitleListItem{}
	for rows.Next() {
		var eps, seasons int
		t, err := scanTitle(rows, &eps, &seasons)
		if err != nil {
			return nil, err
		}
		t.Episodes, t.Seasons = eps, seasons
		out = append(out, t)
	}
	return out, rows.Err()
}

// MediaFile is a file as returned by the API.
type MediaFile struct {
	ID         int64           `json:"id"`
	RelPath    string          `json:"rel_path"`
	Size       int64           `json:"size"`
	Part       int             `json:"part,omitempty"`
	Extra      bool            `json:"extra,omitempty"`
	DurationS  float64         `json:"duration_s,omitempty"`
	VideoCodec string          `json:"video_codec,omitempty"`
	Width      int             `json:"width,omitempty"`
	Height     int             `json:"height,omitempty"`
	Bitrate    int64           `json:"bitrate,omitempty"`
	Audio      json.RawMessage `json:"audio"`
	Subtitles  json.RawMessage `json:"subtitles"`
	ProbeError string          `json:"probe_error,omitempty"`
	Progress   *FileProgress   `json:"progress,omitempty"`
	ThumbURL   string          `json:"thumb_url,omitempty"`
}

type EpisodeDetail struct {
	ID        int64       `json:"id"`
	Number    int         `json:"number"`
	NumberEnd int         `json:"number_end"`
	Name      string      `json:"name,omitempty"`
	Overview  string      `json:"overview,omitempty"`
	AirDate   string      `json:"air_date,omitempty"`
	StillURL  string      `json:"still_url,omitempty"`
	Files     []MediaFile `json:"files"`
}

type SeasonDetail struct {
	Number   int             `json:"number"`
	Episodes []EpisodeDetail `json:"episodes"`
}

// TitleDetail is a title with its seasons, episodes and files.
type TitleDetail struct {
	TitleListItem
	Tagline    string          `json:"tagline,omitempty"`
	RuntimeMin int             `json:"runtime_min,omitempty"`
	Cast       json.RawMessage `json:"cast"`
	Files      []MediaFile     `json:"files"` // movie files and extras
	Seasons    []SeasonDetail  `json:"seasons"`
}

// ErrNotFound is returned for unknown ids.
var ErrNotFound = errors.New("not found")

const fileCols = `m.id, m.rel_path, m.size, m.part, m.is_extra, COALESCE(m.duration_s, 0),
	COALESCE(m.video_codec, ''), COALESCE(m.width, 0), COALESCE(m.height, 0), COALESCE(m.bitrate, 0),
	m.audio_codecs, m.subtitle_tracks, COALESCE(m.probe_error, ''), COALESCE(m.thumb_path, ''), m.mtime`

func scanFile(rows *sql.Rows) (MediaFile, int64, error) {
	var f MediaFile
	var epID sql.NullInt64
	var audio, subs string
	var thumb string
	var mtime int64
	err := rows.Scan(&f.ID, &f.RelPath, &f.Size, &f.Part, &f.Extra, &f.DurationS, &f.VideoCodec,
		&f.Width, &f.Height, &f.Bitrate, &audio, &subs, &f.ProbeError, &thumb, &mtime, &epID)
	if thumb != "" {
		f.ThumbURL = fmt.Sprintf("/api/v1/images/thumb/%d?v=%d", f.ID, mtime)
	}
	f.Audio, f.Subtitles = json.RawMessage(audio), json.RawMessage(subs)
	return f, epID.Int64, err
}

// GetTitle returns one title with everything under it.
func (s *Scanner) GetTitle(ctx context.Context, id int64) (TitleDetail, error) {
	var d TitleDetail
	var cast string
	item, err := scanTitle(s.DB.QueryRowContext(ctx, `
		SELECT `+titleCols+`, COALESCE(t.tagline, ''), COALESCE(t.runtime_min, 0), t.cast_json
		FROM titles t WHERE t.id = ?`, id), &d.Tagline, &d.RuntimeMin, &cast)
	d.TitleListItem = item
	d.Cast = json.RawMessage(cast)
	if errors.Is(err, sql.ErrNoRows) {
		return d, ErrNotFound
	}
	if err != nil {
		return d, err
	}
	d.Files, d.Seasons = []MediaFile{}, []SeasonDetail{}

	rows, err := s.DB.QueryContext(ctx, `SELECT `+fileCols+`, m.episode_id FROM media_files m
		WHERE m.title_id = ? ORDER BY m.is_extra, m.part, `+playPref+`, m.rel_path`, id)
	if err != nil {
		return d, err
	}
	byEpisode := map[int64][]MediaFile{}
	for rows.Next() {
		f, epID, err := scanFile(rows)
		if err != nil {
			rows.Close()
			return d, err
		}
		if epID != 0 {
			byEpisode[epID] = append(byEpisode[epID], f)
		} else {
			d.Files = append(d.Files, f)
		}
	}
	rows.Close()

	erows, err := s.DB.QueryContext(ctx, `
		SELECT se.season_number, e.id, e.episode_number, e.episode_end, COALESCE(e.name, ''),
			COALESCE(e.overview, ''), COALESCE(e.air_date, ''), COALESCE(e.still_path, '')
		FROM seasons se JOIN episodes e ON e.season_id = se.id
		WHERE se.title_id = ? ORDER BY se.season_number, e.episode_number`, id)
	if err != nil {
		return d, err
	}
	defer erows.Close()
	for erows.Next() {
		var sn int
		var e EpisodeDetail
		var still string
		if err := erows.Scan(&sn, &e.ID, &e.Number, &e.NumberEnd, &e.Name, &e.Overview, &e.AirDate, &still); err != nil {
			return d, err
		}
		if still != "" {
			e.StillURL = fmt.Sprintf("/api/v1/images/still/%d?v=%s", e.ID, imageVersion(still))
		}
		e.Files = byEpisode[e.ID]
		if e.Files == nil {
			e.Files = []MediaFile{}
		}
		if n := len(d.Seasons); n == 0 || d.Seasons[n-1].Number != sn {
			d.Seasons = append(d.Seasons, SeasonDetail{Number: sn})
		}
		last := &d.Seasons[len(d.Seasons)-1]
		last.Episodes = append(last.Episodes, e)
	}
	d.fillCounts()
	return d, erows.Err()
}

// fillCounts sets the list counters from the loaded seasons.
func (d *TitleDetail) fillCounts() {
	d.TitleListItem.Seasons = len(d.Seasons)
	n := 0
	for _, s := range d.Seasons {
		n += len(s.Episodes)
	}
	d.TitleListItem.Episodes = n
}

// ImagePath returns the cached image file (relative to the drive root) for
// a title poster or backdrop, or an episode still.
func (s *Scanner) ImagePath(ctx context.Context, kind string, id int64) (string, error) {
	var q string
	switch kind {
	case "poster":
		q = `SELECT COALESCE(poster_path, '') FROM titles WHERE id = ?`
	case "backdrop":
		q = `SELECT COALESCE(backdrop_path, '') FROM titles WHERE id = ?`
	case "still":
		q = `SELECT COALESCE(still_path, '') FROM episodes WHERE id = ?`
	case "thumb":
		q = `SELECT COALESCE(thumb_path, '') FROM media_files WHERE id = ?`
	default:
		return "", ErrNotFound
	}
	var rel string
	err := s.DB.QueryRowContext(ctx, q, id).Scan(&rel)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && rel == "") {
		return "", ErrNotFound
	}
	return rel, err
}
