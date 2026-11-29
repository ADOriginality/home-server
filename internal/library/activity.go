package library

import (
	"context"
	"sync"
	"time"
)

// screenClock remembers when each profile last reported playback, so
// watching time can be added up from the player's regular progress saves.
type screenClock struct {
	mu   sync.Mutex
	last map[int64]time.Time
}

var clock = screenClock{last: map[int64]time.Time{}}

// maxTick is the most one progress save can add. The player saves every 10
// seconds while playing and not at all while paused.
const maxTick = 15 * time.Second

func today(now time.Time) string { return now.Local().Format("2006-01-02") }

// TrackWatching adds the time since the profile's previous progress save
// (when recent) to today's screen time.
func (s *Scanner) TrackWatching(ctx context.Context, profileID int64, now time.Time) error {
	clock.mu.Lock()
	prev, ok := clock.last[profileID]
	clock.last[profileID] = now
	clock.mu.Unlock()
	if !ok {
		return nil
	}
	d := now.Sub(prev)
	if d <= 0 || d > 60*time.Second {
		return nil // a new sitting: the first save starts the clock
	}
	if d > maxTick {
		d = maxTick
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO screen_time (profile_id, day, seconds) VALUES (?, ?, ?)
		ON CONFLICT (profile_id, day) DO UPDATE SET seconds = seconds + excluded.seconds`,
		profileID, today(now), d.Seconds())
	return err
}

// ScreenTimeToday returns the seconds a profile has watched today.
func (s *Scanner) ScreenTimeToday(ctx context.Context, profileID int64, now time.Time) float64 {
	var secs float64
	s.DB.QueryRowContext(ctx, `SELECT COALESCE((SELECT seconds FROM screen_time WHERE profile_id = ? AND day = ?), 0)`,
		profileID, today(now)).Scan(&secs)
	return secs
}

// ResetScreenTime clears today's count, which gives a kid more time.
func (s *Scanner) ResetScreenTime(ctx context.Context, profileID int64, now time.Time) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM screen_time WHERE profile_id = ? AND day = ?`, profileID, today(now))
	return err
}

// HistoryItem is one thing a profile watched.
type HistoryItem struct {
	FileID    int64   `json:"file_id"`
	TitleID   int64   `json:"title_id"`
	Label     string  `json:"label"`
	ThumbURL  string  `json:"thumb_url,omitempty"`
	PositionS float64 `json:"position_s"`
	DurationS float64 `json:"duration_s"`
	Completed bool    `json:"completed"`
	WatchedAt string  `json:"watched_at"`
}

// History lists what a profile watched, newest first.
func (s *Scanner) History(ctx context.Context, profileID int64, limit int) ([]HistoryItem, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT media_file_id, position_s, COALESCE(duration_s, 0), completed, updated_at
		FROM watch_progress WHERE profile_id = ? ORDER BY updated_at DESC LIMIT ?`, profileID, limit)
	if err != nil {
		return nil, err
	}
	out := []HistoryItem{}
	for rows.Next() {
		var h HistoryItem
		if err := rows.Scan(&h.FileID, &h.PositionS, &h.DurationS, &h.Completed, &h.WatchedAt); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, h)
	}
	rows.Close()
	for i := range out {
		if pf, err := s.GetPlayFile(ctx, out[i].FileID); err == nil {
			out[i].Label, out[i].TitleID, out[i].ThumbURL = pf.Label(), pf.TitleID, pf.ThumbURL
			if out[i].DurationS == 0 {
				out[i].DurationS = pf.DurationS
			}
		}
	}
	return out, rows.Err()
}

// ClearProgress forgets a profile's progress on a title, which removes it
// from Continue Watching.
func (s *Scanner) ClearProgress(ctx context.Context, profileID, titleID int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM watch_progress WHERE profile_id = ?
		AND media_file_id IN (SELECT id FROM media_files WHERE title_id = ?)`, profileID, titleID)
	return err
}

// SomeoneWatching reports playback within the last 90 seconds.
func (s *Scanner) SomeoneWatching(ctx context.Context, now time.Time) bool {
	var n int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM watch_progress WHERE updated_at >= ?`,
		now.Add(-90*time.Second).UTC().Format(time.RFC3339)).Scan(&n)
	return n > 0
}

// StorageUse is the space videos take, by section.
type StorageUse struct {
	Movies int64 `json:"movies"`
	Shows  int64 `json:"shows"`
	Videos int64 `json:"videos"`
	Saver  int64 `json:"saver"`
}

// Storage adds up file sizes by section.
func (s *Scanner) Storage(ctx context.Context) StorageUse {
	var u StorageUse
	s.DB.QueryRowContext(ctx, `SELECT
		COALESCE(SUM(CASE WHEN t.kind = 'movie' THEN m.size END), 0),
		COALESCE(SUM(CASE WHEN t.kind = 'show' AND t.section = 'library' THEN m.size END), 0),
		COALESCE(SUM(CASE WHEN t.section = 'videos' THEN m.size END), 0)
		FROM media_files m JOIN titles t ON t.id = m.title_id`).Scan(&u.Movies, &u.Shows, &u.Videos)
	s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(size), 0) FROM saver_copies WHERE status = 'ready'`).Scan(&u.Saver)
	return u
}
