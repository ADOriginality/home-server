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
func (s *Scanner) SaveProgress(ctx context.Context, profileID, fileID int64, pos, dur float64) (bool, error) {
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
		INSERT INTO watch_progress (profile_id, media_file_id, position_s, duration_s, completed, updated_at)
		VALUES (?, ?, ?, NULLIF(?, 0), ?, ?)
		ON CONFLICT (profile_id, media_file_id) DO UPDATE SET position_s = excluded.position_s,
			duration_s = COALESCE(excluded.duration_s, watch_progress.duration_s),
			completed = MAX(watch_progress.completed, excluded.completed), updated_at = excluded.updated_at`,
		profileID, fileID, pos, dur, completed, nowStr())
	if err != nil && strings.Contains(err.Error(), "FOREIGN KEY") {
		return false, ErrNotFound
	}
	return completed, err
}

// SetWatched marks every main file of a title (or one file) watched or
// unwatched for a user.
func (s *Scanner) SetWatched(ctx context.Context, profileID, titleID, fileID int64, watched bool) error {
	q := `SELECT id FROM media_files WHERE is_extra = 0 AND title_id = ?`
	arg := titleID
	if fileID > 0 {
		// The file must belong to the title that was checked.
		rows, err := s.DB.QueryContext(ctx, `SELECT id FROM media_files WHERE id = ? AND title_id = ?`, fileID, titleID)
		if err != nil {
			return err
		}
		return s.markWatched(ctx, profileID, rows, watched)
	}
	rows, err := s.DB.QueryContext(ctx, q, arg)
	if err != nil {
		return err
	}
	return s.markWatched(ctx, profileID, rows, watched)
}

func (s *Scanner) markWatched(ctx context.Context, profileID int64, rows *sql.Rows, watched bool) error {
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
			_, err = s.DB.ExecContext(ctx, `INSERT INTO watch_progress (profile_id, media_file_id, position_s, completed, updated_at)
				VALUES (?, ?, 0, 1, ?) ON CONFLICT (profile_id, media_file_id) DO UPDATE SET completed = 1, position_s = 0,
				updated_at = excluded.updated_at`, profileID, id, nowStr())
		} else {
			_, err = s.DB.ExecContext(ctx, `DELETE FROM watch_progress WHERE profile_id = ? AND media_file_id = ?`, profileID, id)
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
	Section     string          `json:"section"`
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
	MTime       int64           `json:"-"`
}

// Label is a short human description, e.g. "The Office S2 E3: The Dundies".
func (p PlayFile) Label() string {
	if p.Section == "videos" {
		// Clips have no seasons: "Sign Language: Colors".
		if p.EpisodeName != "" {
			return p.TitleName + ": " + p.EpisodeName
		}
		return p.TitleName
	}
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
		SELECT m.id, m.rel_path, COALESCE(m.title_id, 0), COALESCE(t.kind, ''), COALESCE(t.section, ''), COALESCE(t.name, ''),
			COALESCE(se.season_number, 0), COALESCE(e.episode_number, 0), COALESCE(e.name, ''), m.part,
			COALESCE(m.duration_s, 0), COALESCE(m.video_codec, ''), m.audio_codecs, m.subtitle_tracks,
			COALESCE(t.backdrop_path, ''), COALESCE(t.metadata_fetched_at, ''), m.size,
			COALESCE(m.thumb_path, ''), m.mtime
		FROM media_files m
		LEFT JOIN titles t ON t.id = m.title_id
		LEFT JOIN episodes e ON e.id = m.episode_id
		LEFT JOIN seasons se ON se.id = e.season_id
		WHERE m.id = ?`, fileID).Scan(&p.ID, &p.RelPath, &p.TitleID, &p.Kind, &p.Section, &p.TitleName, &p.Season, &p.Episode,
		&p.EpisodeName, &p.Part, &p.DurationS, &p.VideoCodec, &audio, &subs, &backdrop, &fetched, &p.Size,
		&thumb, &mtime)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	p.MTime = mtime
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
func (s *Scanner) ProgressFor(ctx context.Context, profileID int64) (map[int64]FileProgress, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT media_file_id, position_s, COALESCE(duration_s, 0), completed, updated_at
		FROM watch_progress WHERE profile_id = ?`, profileID)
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
	InList  bool        `json:"in_list"`
	Play    *PlayTarget `json:"play"`
}

// GetUserTitle returns a title with progress and the next thing to play.
func (s *Scanner) GetUserTitle(ctx context.Context, v Viewer, titleID int64) (UserTitle, error) {
	d, err := s.GetTitle(ctx, titleID)
	if err != nil {
		return UserTitle{}, err
	}
	rule, allowed, err := s.KidsRule(ctx, v, titleID)
	if err != nil {
		return UserTitle{}, err
	}
	if v.Kids && !allowed {
		return UserTitle{}, ErrNotFound // kids profiles cannot tell it exists
	}
	d.KidsOverride, d.KidsAllowed = rule, allowed
	profileID := v.Profile
	prog, err := s.ProgressFor(ctx, profileID)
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
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM my_list WHERE profile_id = ? AND title_id = ?`,
		profileID, titleID).Scan(&n); err == nil {
		ut.InList = n > 0
	}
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
func (s *Scanner) ContinueWatching(ctx context.Context, v Viewer, limit int) ([]ContinueItem, error) {
	profileID := v.Profile
	rows, err := s.DB.QueryContext(ctx, `
		SELECT m.title_id, MAX(w.updated_at) AS last FROM watch_progress w
		JOIN media_files m ON m.id = w.media_file_id
		JOIN titles t ON t.id = m.title_id
		WHERE w.profile_id = ? AND m.is_extra = 0 AND (`+v.filter()+`)
		GROUP BY m.title_id ORDER BY last DESC LIMIT ?`, profileID, limit*2)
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
	prog, err := s.ProgressFor(ctx, profileID)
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
	Kind    string // movie, show, video (Videos section) or ""
	Genre   string
	Q       string // search text: titles, cast, episode names
	Sort    string // name, added, year, rating
	Watched string // "", "watched", "unwatched"
	Limit   int
	Offset  int
}

// Browse returns matching titles and the total count.
func (s *Scanner) Browse(ctx context.Context, v Viewer, q BrowseQuery) ([]TitleListItem, int, error) {
	profileID := v.Profile
	where := []string{"1 = 1"}
	var args []any
	switch q.Kind {
	case "movie":
		where = append(where, "t.kind = 'movie'")
	case "show":
		where = append(where, "t.kind = 'show' AND t.section = 'library'")
	case "video":
		where = append(where, "t.section = 'videos'")
	case "library": // movies and shows
		where = append(where, "t.section = 'library'")
	}
	if v.Kids {
		where = append(where, v.filter())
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
		SELECT 1 FROM watch_progress w WHERE w.media_file_id = m.id AND w.profile_id = ? AND w.completed = 1))`
	switch q.Watched {
	case "watched":
		where = append(where, watchedExpr)
		args = append(args, profileID)
	case "unwatched":
		where = append(where, "NOT "+watchedExpr)
		args = append(args, profileID)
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

// Genres returns genres, most common first: of movies and shows, or with
// kind "video" the categories (top folders) of Media/Videos, A to Z.
func (s *Scanner) Genres(ctx context.Context, v Viewer, kind string) ([]string, error) {
	where, order := "t.section = 'library'", "n DESC, g.value"
	switch kind {
	case "movie":
		where = "t.kind = 'movie'"
	case "show":
		where = "t.kind = 'show' AND t.section = 'library'"
	case "video":
		where, order = "t.section = 'videos'", "g.value COLLATE NOCASE"
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT g.value, COUNT(*) AS n FROM titles t, json_each(t.genres) g
		WHERE `+where+` AND (`+v.filter()+`)
		GROUP BY g.value ORDER BY `+order)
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

// HomeScreen builds the home rows for a user. Kids accounts only see
// kid-safe titles, with Videos near the top.
func (s *Scanner) HomeScreen(ctx context.Context, v Viewer) (Home, error) {
	kids := v.Kids
	h := Home{Rows: []HomeRow{}}
	cw, err := s.ContinueWatching(ctx, v, 20)
	if err != nil {
		return h, err
	}
	if len(cw) > 0 {
		h.Rows = append(h.Rows, HomeRow{ID: "continue", Title: "Continue Watching", Items: cw})
	}
	mine, err := s.MyList(ctx, v)
	if err != nil {
		return h, err
	}
	if len(mine) > 0 {
		h.Rows = append(h.Rows, HomeRow{ID: "mylist", Title: "My List", Titles: mine})
	}
	add := func(id, title string, q BrowseQuery) error {
		q.Limit = 30
		list, _, err := s.Browse(ctx, v, q)
		if err != nil {
			return err
		}
		if len(list) > 0 {
			h.Rows = append(h.Rows, HomeRow{ID: id, Title: title, Titles: list})
		}
		return nil
	}
	rows := []struct {
		id, title string
		q         BrowseQuery
	}{
		{"shows", "Shows", BrowseQuery{Kind: "show"}},
		{"movies", "Movies", BrowseQuery{Kind: "movie"}},
		{"videos", "Videos", BrowseQuery{Kind: "video"}},
	}
	if kids {
		// Videos first for kids, one row per category (Math, Sign
		// Language...) so lessons are easy to find.
		rows = rows[:2]
		cats, err := s.Genres(ctx, v, "video")
		if err != nil {
			return h, err
		}
		if len(cats) == 0 {
			rows = append(rows, struct {
				id, title string
				q         BrowseQuery
			}{"videos", "Videos", BrowseQuery{Kind: "video"}})
		}
		for i := len(cats) - 1; i >= 0; i-- {
			rows = append([]struct {
				id, title string
				q         BrowseQuery
			}{{"videos:" + cats[i], cats[i], BrowseQuery{Kind: "video", Genre: cats[i]}}}, rows...)
		}
	}
	for _, r := range rows {
		if err := add(r.id, r.title, r.q); err != nil {
			return h, err
		}
	}
	genres, err := s.Genres(ctx, v, "")
	if err != nil {
		return h, err
	}
	for i, g := range genres {
		if i == 4 {
			break
		}
		if err := add("genre:"+g, g, BrowseQuery{Kind: "library", Genre: g, Sort: "rating"}); err != nil {
			return h, err
		}
	}
	// Hero: a title with a backdrop, changing through the day.
	var heroID int64
	err = s.DB.QueryRowContext(ctx, `SELECT t.id FROM titles t WHERE t.backdrop_path IS NOT NULL
		AND (`+v.filter()+`)
		ORDER BY (t.id * 7919 + ?) % 1000 LIMIT 1`, time.Now().Unix()/3600).Scan(&heroID)
	if err == nil {
		var eps, seasons int
		t, err := scanTitle(s.DB.QueryRowContext(ctx, `SELECT `+titleCols+`,
				(SELECT COUNT(*) FROM episodes e JOIN seasons se ON se.id = e.season_id WHERE se.title_id = t.id),
				(SELECT COUNT(*) FROM seasons se WHERE se.title_id = t.id)
			FROM titles t WHERE t.id = ?`, heroID), &eps, &seasons)
		if err == nil {
			t.Episodes, t.Seasons = eps, seasons
			h.Hero = &t
		}
	}
	return h, nil
}

// KidSafeFile reports whether a viewer may play or download a file
// (always true for grown up profiles).
func (s *Scanner) KidSafeFile(ctx context.Context, v Viewer, fileID int64) (bool, error) {
	var ok bool
	err := s.DB.QueryRowContext(ctx, `SELECT `+v.filter()+` FROM media_files m JOIN titles t ON t.id = m.title_id
		WHERE m.id = ?`, fileID).Scan(&ok)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return ok, err
}

var errBadRule = fmt.Errorf("kids setting must be allow, deny or empty")

// SetInList adds a title to (or removes it from) a user's My List.
func (s *Scanner) SetInList(ctx context.Context, profileID, titleID int64, in bool) error {
	var err error
	if in {
		_, err = s.DB.ExecContext(ctx, `INSERT INTO my_list (profile_id, title_id, added_at) VALUES (?, ?, ?)
			ON CONFLICT DO NOTHING`, profileID, titleID, nowStr())
		if err != nil && strings.Contains(err.Error(), "FOREIGN KEY") {
			return ErrNotFound
		}
	} else {
		_, err = s.DB.ExecContext(ctx, `DELETE FROM my_list WHERE profile_id = ? AND title_id = ?`, profileID, titleID)
	}
	return err
}

// MyList returns a user's saved titles, newest first.
func (s *Scanner) MyList(ctx context.Context, v Viewer) ([]TitleListItem, error) {
	profileID := v.Profile
	rows, err := s.DB.QueryContext(ctx, `SELECT `+titleCols+`,
			(SELECT COUNT(*) FROM episodes e JOIN seasons se ON se.id = e.season_id WHERE se.title_id = t.id),
			(SELECT COUNT(*) FROM seasons se WHERE se.title_id = t.id)
		FROM my_list l JOIN titles t ON t.id = l.title_id
		WHERE l.profile_id = ? AND (`+v.filter()+`)
		ORDER BY l.added_at DESC`, profileID)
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
