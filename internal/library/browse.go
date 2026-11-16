package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// CompletedAt is how far into a video counts as "watched".
const CompletedAt = 0.92

// FileProgress is one user's position in one file.
type FileProgress struct {
	PositionS float64 `json:"position_s"`
	DurationS float64 `json:"duration_s,omitempty"`
	Completed bool    `json:"completed"`
	UpdatedAt string  `json:"updated_at,omitempty"`
}

// SaveProgress records a playback position. It returns whether the file
// now counts as watched.
func (s *Scanner) SaveProgress(ctx context.Context, userID, fileID int64, pos, dur float64) (bool, error) {
	if pos < 0 {
		pos = 0
	}
	if dur <= 0 {
		var d sql.NullFloat64
		if err := s.DB.QueryRowContext(ctx, `SELECT duration_s FROM media_files WHERE id = ?`, fileID).Scan(&d); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return false, ErrNotFound
			}
			return false, err
		}
		dur = d.Float64
	}
	completed := dur > 0 && pos >= dur*CompletedAt
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO watch_progress (user_id, media_file_id, position_s, duration_s, completed, updated_at)
		VALUES (?, ?, ?, NULLIF(?, 0), ?, ?)
		ON CONFLICT (user_id, media_file_id) DO UPDATE SET position_s = excluded.position_s,
			duration_s = COALESCE(excluded.duration_s, watch_progress.duration_s),
			completed = MAX(watch_progress.completed, excluded.completed), updated_at = excluded.updated_at`,
		userID, fileID, pos, dur, completed, nowStr())
	if err != nil && strings.Contains(err.Error(), "FOREIGN KEY") {
		return false, ErrNotFound
	}
	return completed, err
}

// SetWatched marks every main file of a title (or one file) watched or
// unwatched for a user.
func (s *Scanner) SetWatched(ctx context.Context, userID, titleID, fileID int64, watched bool) error {
	q := `SELECT id FROM media_files WHERE is_extra = 0 AND title_id = ?`
	arg := titleID
	if fileID > 0 {
		q, arg = `SELECT id FROM media_files WHERE id = ?`, fileID
	}
	rows, err := s.DB.QueryContext(ctx, q, arg)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		ids = append(ids, id)
	}
	rows.Close()
	if len(ids) == 0 {
		return ErrNotFound
	}
	for _, id := range ids {
		var err error
		if watched {
			_, err = s.DB.ExecContext(ctx, `INSERT INTO watch_progress (user_id, media_file_id, position_s, completed, updated_at)
				VALUES (?, ?, 0, 1, ?) ON CONFLICT (user_id, media_file_id) DO UPDATE SET completed = 1, position_s = 0,
				updated_at = excluded.updated_at`, userID, id, nowStr())
		} else {
			_, err = s.DB.ExecContext(ctx, `DELETE FROM watch_progress WHERE user_id = ? AND media_file_id = ?`, userID, id)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// PlayFile is everything the player needs about one file.
type PlayFile struct {
	ID          int64           `json:"id"`
	RelPath     string          `json:"-"`
	TitleID     int64           `json:"title_id"`
	Kind        string          `json:"kind"`
	TitleName   string          `json:"title_name"`
	Season      int             `json:"season,omitempty"`
	Episode     int             `json:"episode,omitempty"`
	EpisodeName string          `json:"episode_name,omitempty"`
	Part        int             `json:"part,omitempty"`
	DurationS   float64         `json:"duration_s"`
	VideoCodec  string          `json:"video_codec"`
	AudioCodecs []string        `json:"-"`
	Audio       json.RawMessage `json:"audio"`
	Subtitles   []SubtitleTrack `json:"-"`
	BackdropURL string          `json:"backdrop_url,omitempty"`
	ThumbURL    string          `json:"thumb_url,omitempty"`
	Size        int64           `json:"size"`
}

// Label is a short human description, e.g. "The Office S2 E3: The Dundies".
func (p PlayFile) Label() string {
	if p.Kind == "show" && p.Episode > 0 {
		l := fmt.Sprintf("%s S%d E%d", p.TitleName, p.Season, p.Episode)
		if p.EpisodeName != "" {
			l += ": " + p.EpisodeName
		}
		return l
	}
	if p.Part > 0 {
		return fmt.Sprintf("%s (part %d)", p.TitleName, p.Part)
	}
	return p.TitleName
}

// GetPlayFile loads a media file for playback or download.
func (s *Scanner) GetPlayFile(ctx context.Context, fileID int64) (PlayFile, error) {
	var p PlayFile
	var audio, subs, backdrop, fetched, thumb string
	var mtime int64
	err := s.DB.QueryRowContext(ctx, `
		SELECT m.id, m.rel_path, COALESCE(m.title_id, 0), COALESCE(t.kind, ''), COALESCE(t.name, ''),
			COALESCE(se.season_number, 0), COALESCE(e.episode_number, 0), COALESCE(e.name, ''), m.part,
			COALESCE(m.duration_s, 0), COALESCE(m.video_codec, ''), m.audio_codecs, m.subtitle_tracks,
			COALESCE(t.backdrop_path, ''), COALESCE(t.metadata_fetched_at, ''), m.size,
			COALESCE(m.thumb_path, ''), m.mtime
		FROM media_files m
		LEFT JOIN titles t ON t.id = m.title_id
		LEFT JOIN episodes e ON e.id = m.episode_id
		LEFT JOIN seasons se ON se.id = e.season_id
		WHERE m.id = ?`, fileID).Scan(&p.ID, &p.RelPath, &p.TitleID, &p.Kind, &p.TitleName, &p.Season, &p.Episode,
		&p.EpisodeName, &p.Part, &p.DurationS, &p.VideoCodec, &audio, &subs, &backdrop, &fetched, &p.Size,
		&thumb, &mtime)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	if err != nil {
		return p, err
	}
	p.Audio = json.RawMessage(audio)
	var tracks []AudioTrack
	_ = json.Unmarshal([]byte(audio), &tracks)
	for _, a := range tracks {
		p.AudioCodecs = append(p.AudioCodecs, a.Codec)
	}
	_ = json.Unmarshal([]byte(subs), &p.Subtitles)
	if backdrop != "" {
		p.BackdropURL = fmt.Sprintf("/api/v1/images/backdrop/%d?v=%s", p.TitleID, imageVersion(fetched))
	}
	if thumb != "" {
		p.ThumbURL = fmt.Sprintf("/api/v1/images/thumb/%d?v=%d", p.ID, mtime)
	}
	return p, nil
}

// playPref ranks files so that browser playable ones win when the same
// episode or part exists twice (for example an MKV rip and its MP4).
const playPref = `CASE WHEN lower(m.rel_path) LIKE '%.mp4' OR lower(m.rel_path) LIKE '%.m4v' THEN 0
	WHEN m.video_codec = 'h264' THEN 1 ELSE 2 END`

// orderedFiles returns a title's main files in viewing order, one per
// episode (or movie part), preferring MP4.
func (s *Scanner) orderedFiles(ctx context.Context, titleID int64) ([]int64, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id FROM (
			SELECT m.id, se.season_number AS sn, e.episode_number AS en, m.part, m.rel_path,
				ROW_NUMBER() OVER (PARTITION BY COALESCE(m.episode_id, 0), m.part ORDER BY `+playPref+`, m.rel_path) AS pick
			FROM media_files m
			LEFT JOIN episodes e ON e.id = m.episode_id
			LEFT JOIN seasons se ON se.id = e.season_id
			WHERE m.title_id = ? AND m.is_extra = 0
		) WHERE pick = 1
		ORDER BY CASE WHEN sn = 0 THEN 1 ELSE 0 END, sn, en, part, rel_path`, titleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// NextFile returns the file after fileID in its title (next episode or
// next part), or 0.
func (s *Scanner) NextFile(ctx context.Context, fileID int64) (int64, error) {
	var titleID sql.NullInt64
	if err := s.DB.QueryRowContext(ctx, `SELECT title_id FROM media_files WHERE id = ?`, fileID).Scan(&titleID); err != nil {
		return 0, err
	}
	ids, err := s.orderedFiles(ctx, titleID.Int64)
	if err != nil {
		return 0, err
	}
	for i, id := range ids {
		if id == fileID && i+1 < len(ids) {
			return ids[i+1], nil
		}
	}
	return 0, nil
}

// ProgressFor returns a user's progress for the given files.
func (s *Scanner) ProgressFor(ctx context.Context, userID int64) (map[int64]FileProgress, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT media_file_id, position_s, COALESCE(duration_s, 0), completed, updated_at
		FROM watch_progress WHERE user_id = ?`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]FileProgress{}
	for rows.Next() {
		var id int64
		var p FileProgress
		if err := rows.Scan(&id, &p.PositionS, &p.DurationS, &p.Completed, &p.UpdatedAt); err != nil {
			return nil, err
		}
		out[id] = p
	}
	return out, rows.Err()
}

// PlayTarget is what the big Play/Resume button starts.
type PlayTarget struct {
	FileID    int64   `json:"file_id"`
	Label     string  `json:"label"`
	PositionS float64 `json:"position_s"`
	Resume    bool    `json:"resume"`
}

// UserTitle is a title with one user's progress filled in.
type UserTitle struct {
	TitleDetail
	Watched bool        `json:"watched"`
	Play    *PlayTarget `json:"play"`
}

// GetUserTitle returns a title with progress and the next thing to play.
func (s *Scanner) GetUserTitle(ctx context.Context, userID, titleID int64) (UserTitle, error) {
	d, err := s.GetTitle(ctx, titleID)
	if err != nil {
		return UserTitle{}, err
	}
	prog, err := s.ProgressFor(ctx, userID)
	if err != nil {
		return UserTitle{}, err
	}
	fill := func(fs []MediaFile) {
		for i := range fs {
			if p, ok := prog[fs[i].ID]; ok {
				p := p
				fs[i].Progress = &p
			}
		}
	}
	fill(d.Files)
	for si := range d.Seasons {
		for ei := range d.Seasons[si].Episodes {
			fill(d.Seasons[si].Episodes[ei].Files)
		}
	}
	ut := UserTitle{TitleDetail: d}
	ids, err := s.orderedFiles(ctx, titleID)
	if err != nil || len(ids) == 0 {
		return ut, err
	}
	ut.Play, ut.Watched = s.nextUp(ctx, ids, prog)
	return ut, nil
}

// nextUp picks the file to play: the most recently touched unfinished file,
// else the first unwatched one after the last watched, else the start.
func (s *Scanner) nextUp(ctx context.Context, ids []int64, prog map[int64]FileProgress) (*PlayTarget, bool) {
	var (
		pick       int64
		pos        float64
		latest     string
		lastDone   = -1
		allWatched = true
	)
	for i, id := range ids {
		p, ok := prog[id]
		if !ok || !p.Completed {
			allWatched = false
		}
		if ok && !p.Completed && p.PositionS > 30 && p.UpdatedAt > latest {
			pick, pos, latest = id, p.PositionS, p.UpdatedAt
		}
		if ok && p.Completed {
			lastDone = i
		}
	}
	if pick == 0 {
		pos = 0
		switch {
		case lastDone >= 0 && lastDone+1 < len(ids):
			pick = ids[lastDone+1]
		default:
			pick = ids[0]
		}
	}
	pf, err := s.GetPlayFile(ctx, pick)
	if err != nil {
		return nil, allWatched
	}
	return &PlayTarget{FileID: pick, Label: pf.Label(), PositionS: pos, Resume: pos > 0}, allWatched
}

// ContinueItem is one card in the Continue Watching row.
type ContinueItem struct {
	TitleListItem
	FileThumbURL string  `json:"file_thumb_url,omitempty"`
	FileID       int64   `json:"file_id"`
	Label        string  `json:"label"`
	PositionS    float64 `json:"position_s"`
	DurationS    float64 `json:"duration_s"`
}

// ContinueWatching lists titles a user is partway through, newest first.
func (s *Scanner) ContinueWatching(ctx context.Context, userID int64, limit int) ([]ContinueItem, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT m.title_id, MAX(w.updated_at) AS last FROM watch_progress w
		JOIN media_files m ON m.id = w.media_file_id
		WHERE w.user_id = ? AND m.title_id IS NOT NULL AND m.is_extra = 0
		GROUP BY m.title_id ORDER BY last DESC LIMIT ?`, userID, limit*2)
	if err != nil {
		return nil, err
	}
	var titleIDs []int64
	for rows.Next() {
		var id int64
		var last string
		rows.Scan(&id, &last)
		titleIDs = append(titleIDs, id)
	}
	rows.Close()
	prog, err := s.ProgressFor(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := []ContinueItem{}
	for _, tid := range titleIDs {
		if len(out) >= limit {
			break
		}
		ids, err := s.orderedFiles(ctx, tid)
		if err != nil || len(ids) == 0 {
			continue
		}
		target, watched := s.nextUp(ctx, ids, prog)
		if target == nil || watched {
			continue
		}
		if !target.Resume {
			// Only "next episode" when something in this title was finished.
			if p, ok := prog[target.FileID]; ok && p.Completed {
				continue
			}
		}
		t, err := scanTitle(s.DB.QueryRowContext(ctx, `SELECT `+titleCols+` FROM titles t WHERE t.id = ?`, tid))
		if err != nil {
			continue
		}
		pf, _ := s.GetPlayFile(ctx, target.FileID)
		out = append(out, ContinueItem{TitleListItem: t, FileThumbURL: pf.ThumbURL, FileID: target.FileID, Label: pf.Label(),
			PositionS: target.PositionS, DurationS: pf.DurationS})
	}
	return out, nil
}

// BrowseQuery filters the title grid.
type BrowseQuery struct {
	Kind    string // movie, show or ""
	Genre   string
	Q       string // search text: titles, cast, episode names
	Sort    string // name, added, year, rating
	Watched string // "", "watched", "unwatched"
	Limit   int
	Offset  int
}

// Browse returns matching titles and the total count.
func (s *Scanner) Browse(ctx context.Context, userID int64, q BrowseQuery) ([]TitleListItem, int, error) {
	where := []string{"1 = 1"}
	var args []any
	if q.Kind != "" {
		where = append(where, "t.kind = ?")
		args = append(args, q.Kind)
	}
	if q.Genre != "" {
		where = append(where, "EXISTS (SELECT 1 FROM json_each(t.genres) g WHERE g.value = ?)")
		args = append(args, q.Genre)
	}
	if text := strings.TrimSpace(q.Q); text != "" {
		like := "%" + escapeLike(text) + "%"
		where = append(where, `(t.name LIKE ? ESCAPE '\' OR t.cast_json LIKE ? ESCAPE '\' OR EXISTS (
			SELECT 1 FROM episodes e JOIN seasons se ON se.id = e.season_id
			WHERE se.title_id = t.id AND e.name LIKE ? ESCAPE '\'))`)
		args = append(args, like, like, like)
	}
	watchedExpr := `NOT EXISTS (SELECT 1 FROM media_files m WHERE m.title_id = t.id AND m.is_extra = 0 AND NOT EXISTS (
		SELECT 1 FROM watch_progress w WHERE w.media_file_id = m.id AND w.user_id = ? AND w.completed = 1))`
	switch q.Watched {
	case "watched":
		where = append(where, watchedExpr)
		args = append(args, userID)
	case "unwatched":
		where = append(where, "NOT "+watchedExpr)
		args = append(args, userID)
	}
	order := "t.sort_name, t.year"
	switch q.Sort {
	case "added":
		order = "t.added_at DESC, t.sort_name"
	case "year":
		order = "t.year DESC, t.sort_name"
	case "rating":
		order = "COALESCE(t.rating, 0) DESC, t.sort_name"
	}
	cond := strings.Join(where, " AND ")
	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM titles t WHERE `+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if q.Limit <= 0 || q.Limit > 200 {
		q.Limit = 60
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+titleCols+`,
			(SELECT COUNT(*) FROM episodes e JOIN seasons se ON se.id = e.season_id WHERE se.title_id = t.id),
			(SELECT COUNT(*) FROM seasons se WHERE se.title_id = t.id)
		FROM titles t WHERE `+cond+` ORDER BY `+order+` LIMIT ? OFFSET ?`, append(args, q.Limit, q.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []TitleListItem{}
	for rows.Next() {
		var eps, seasons int
		t, err := scanTitle(rows, &eps, &seasons)
		if err != nil {
			return nil, 0, err
		}
		t.Episodes, t.Seasons = eps, seasons
		out = append(out, t)
	}
	return out, total, rows.Err()
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// Genres returns genres in the library, most common first.
func (s *Scanner) Genres(ctx context.Context) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT g.value, COUNT(*) AS n FROM titles t, json_each(t.genres) g
		GROUP BY g.value ORDER BY n DESC, g.value`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var g string
		var n int
		rows.Scan(&g, &n)
		out = append(out, g)
	}
	return out, rows.Err()
}

// HomeRow is one horizontal row on the home screen.
type HomeRow struct {
	ID     string          `json:"id"`
	Title  string          `json:"title"`
	Titles []TitleListItem `json:"titles,omitempty"`
	Items  []ContinueItem  `json:"items,omitempty"`
}

// Home is the home screen: a hero title and rows.
type Home struct {
	Hero *TitleListItem `json:"hero"`
	Rows []HomeRow      `json:"rows"`
}

// HomeScreen builds the home rows for a user.
func (s *Scanner) HomeScreen(ctx context.Context, userID int64) (Home, error) {
	h := Home{Rows: []HomeRow{}}
	cw, err := s.ContinueWatching(ctx, userID, 20)
	if err != nil {
		return h, err
	}
	if len(cw) > 0 {
		h.Rows = append(h.Rows, HomeRow{ID: "continue", Title: "Continue Watching", Items: cw})
	}
	add := func(id, title string, q BrowseQuery) error {
		q.Limit = 30
		list, _, err := s.Browse(ctx, userID, q)
		if err != nil {
			return err
		}
		if len(list) > 0 {
			h.Rows = append(h.Rows, HomeRow{ID: id, Title: title, Titles: list})
		}
		return nil
	}
	if err := add("recent", "Recently Added", BrowseQuery{Sort: "added"}); err != nil {
		return h, err
	}
	if err := add("movies", "Movies", BrowseQuery{Kind: "movie"}); err != nil {
		return h, err
	}
	if err := add("shows", "Shows", BrowseQuery{Kind: "show"}); err != nil {
		return h, err
	}
	genres, err := s.Genres(ctx)
	if err != nil {
		return h, err
	}
	for i, g := range genres {
		if i == 4 {
			break
		}
		if err := add("genre:"+g, g, BrowseQuery{Genre: g, Sort: "rating"}); err != nil {
			return h, err
		}
	}
	// Hero: a title with a backdrop, changing through the day.
	var heroID int64
	err = s.DB.QueryRowContext(ctx, `SELECT id FROM titles WHERE backdrop_path IS NOT NULL
		ORDER BY (id * 7919 + ?) % 1000 LIMIT 1`, time.Now().Unix()/3600).Scan(&heroID)
	if err == nil {
		t, err := scanTitle(s.DB.QueryRowContext(ctx, `SELECT `+titleCols+` FROM titles t WHERE t.id = ?`, heroID))
		if err == nil {
			h.Hero = &t
		}
	}
	return h, nil
}
