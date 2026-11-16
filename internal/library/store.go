package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

// Summary is what the status page shows about the library.
type Summary struct {
	Movies   int            `json:"movies"`
	Shows    int            `json:"shows"`
	Episodes int            `json:"episodes"`
	Files    int            `json:"files"`
	Unplaced []UnplacedFile `json:"unplaced"`
	Problems []UnplacedFile `json:"problems"`
	Scanning bool           `json:"scanning"`
	LastScan *Job           `json:"last_scan"`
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
		{`SELECT COUNT(*) FROM titles WHERE kind = 'show'`, &sum.Shows},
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
	ID       int64  `json:"id"`
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	Year     int    `json:"year,omitempty"`
	TMDBID   int    `json:"tmdb_id,omitempty"`
	Episodes int    `json:"episodes"`
	Seasons  int    `json:"seasons"`
	AddedAt  string `json:"added_at"`
}

// ListTitles returns titles A to Z, optionally filtered by kind.
func (s *Scanner) ListTitles(ctx context.Context, kind string) ([]TitleListItem, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT t.id, t.kind, t.name, COALESCE(t.year, 0), COALESCE(t.tmdb_id, 0), t.added_at,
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
		var t TitleListItem
		if err := rows.Scan(&t.ID, &t.Kind, &t.Name, &t.Year, &t.TMDBID, &t.AddedAt, &t.Episodes, &t.Seasons); err != nil {
			return nil, err
		}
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
}

type EpisodeDetail struct {
	ID        int64       `json:"id"`
	Number    int         `json:"number"`
	NumberEnd int         `json:"number_end"`
	Name      string      `json:"name,omitempty"`
	Files     []MediaFile `json:"files"`
}

type SeasonDetail struct {
	Number   int             `json:"number"`
	Episodes []EpisodeDetail `json:"episodes"`
}

// TitleDetail is a title with its seasons, episodes and files.
type TitleDetail struct {
	TitleListItem
	Files   []MediaFile    `json:"files"` // movie files and extras
	Seasons []SeasonDetail `json:"seasons"`
}

// ErrNotFound is returned for unknown ids.
var ErrNotFound = errors.New("not found")

const fileCols = `m.id, m.rel_path, m.size, m.part, m.is_extra, COALESCE(m.duration_s, 0),
	COALESCE(m.video_codec, ''), COALESCE(m.width, 0), COALESCE(m.height, 0), COALESCE(m.bitrate, 0),
	m.audio_codecs, m.subtitle_tracks, COALESCE(m.probe_error, '')`

func scanFile(rows *sql.Rows) (MediaFile, int64, error) {
	var f MediaFile
	var epID sql.NullInt64
	var audio, subs string
	err := rows.Scan(&f.ID, &f.RelPath, &f.Size, &f.Part, &f.Extra, &f.DurationS, &f.VideoCodec,
		&f.Width, &f.Height, &f.Bitrate, &audio, &subs, &f.ProbeError, &epID)
	f.Audio, f.Subtitles = json.RawMessage(audio), json.RawMessage(subs)
	return f, epID.Int64, err
}

// GetTitle returns one title with everything under it.
func (s *Scanner) GetTitle(ctx context.Context, id int64) (TitleDetail, error) {
	var d TitleDetail
	err := s.DB.QueryRowContext(ctx, `
		SELECT t.id, t.kind, t.name, COALESCE(t.year, 0), COALESCE(t.tmdb_id, 0), t.added_at
		FROM titles t WHERE t.id = ?`, id).
		Scan(&d.ID, &d.Kind, &d.Name, &d.Year, &d.TMDBID, &d.AddedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return d, ErrNotFound
	}
	if err != nil {
		return d, err
	}
	d.Files, d.Seasons = []MediaFile{}, []SeasonDetail{}

	rows, err := s.DB.QueryContext(ctx, `SELECT `+fileCols+`, m.episode_id FROM media_files m
		WHERE m.title_id = ? ORDER BY m.is_extra, m.part, m.rel_path`, id)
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
		SELECT se.season_number, e.id, e.episode_number, e.episode_end, COALESCE(e.name, '')
		FROM seasons se JOIN episodes e ON e.season_id = se.id
		WHERE se.title_id = ? ORDER BY se.season_number, e.episode_number`, id)
	if err != nil {
		return d, err
	}
	defer erows.Close()
	for erows.Next() {
		var sn int
		var e EpisodeDetail
		if err := erows.Scan(&sn, &e.ID, &e.Number, &e.NumberEnd, &e.Name); err != nil {
			return d, err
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
