package stream

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// SegmentSeconds is the length of each HLS segment.
const SegmentSeconds = 6

// Quality is a transcode preset from docs/LAUNCH.md.
type Quality struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Height int    `json:"height,omitempty"`
	Kbps   int    `json:"kbps,omitempty"`
}

// Qualities in menu order.
var Qualities = []Quality{
	{ID: "original", Label: "Original"},
	{ID: "720", Label: "720p (4 Mbps)", Height: 720, Kbps: 4000},
	{ID: "480", Label: "480p (1.5 Mbps)", Height: 480, Kbps: 1500},
	{ID: "360", Label: "360p (0.7 Mbps)", Height: 360, Kbps: 700},
}

// QualityByID returns a preset, defaulting to Original.
func QualityByID(id string) Quality {
	for _, q := range Qualities {
		if q.ID == id {
			return q
		}
	}
	return Qualities[0]
}

var (
	// ErrTooManyStreams is returned when the converting limit is reached.
	ErrTooManyStreams = errors.New("two videos are already being converted; stop one and try again")
	// ErrNoSession is returned for unknown or expired sessions.
	ErrNoSession = errors.New("this stream has expired; start playback again")
)

// Manager runs ffmpeg HLS sessions in data/transcode.
type Manager struct {
	FFmpeg    string
	Dir       string
	Log       *slog.Logger
	MaxActive int           // concurrent ffmpeg processes (spinning drives: 2)
	IdleStop  time.Duration // stop ffmpeg after no segment requests
	Expire    time.Duration // delete a session's files after this long idle

	mu       sync.Mutex
	encoder  Encoder
	sessions map[string]*Session
}

// Session is one viewer watching one file at one quality.
type Session struct {
	ID       string
	key      string
	UserID   int64
	FileID   int64
	Input    string
	Mode     Mode
	Quality  Quality
	Duration float64
	dir      string

	mu         sync.Mutex
	cmd        *exec.Cmd
	cancel     context.CancelFunc
	exited     chan struct{}
	exitErr    error
	startSeg   int
	lastAccess time.Time
}

// SetEncoder records the encoder chosen by DetectEncoder.
func (m *Manager) SetEncoder(e Encoder) {
	m.mu.Lock()
	m.encoder = e
	m.mu.Unlock()
}

// Encoder returns the encoder in use.
func (m *Manager) Encoder() Encoder {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.encoder.Name == "" {
		return CPUEncoder
	}
	return m.encoder
}

func (m *Manager) log() *slog.Logger {
	if m.Log == nil {
		return slog.New(slog.DiscardHandler)
	}
	return m.Log
}

// Open returns the session for this user, file, mode and quality, creating
// it if needed. No ffmpeg runs until a segment is requested.
func (m *Manager) Open(userID, fileID int64, input string, mode Mode, q Quality, duration float64) (*Session, error) {
	if m.FFmpeg == "" {
		return nil, errors.New("ffmpeg is missing from the bin folder, so this file cannot be converted")
	}
	if duration <= 0 {
		return nil, errors.New("the length of this video is unknown, so it cannot be converted")
	}
	key := fmt.Sprintf("%d:%d:%s:%s", userID, fileID, mode, q.ID)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.sessions == nil {
		m.sessions = map[string]*Session{}
	}
	for _, s := range m.sessions {
		if s.key == key {
			s.touch()
			return s, nil
		}
	}
	b := make([]byte, 12)
	rand.Read(b)
	id := hex.EncodeToString(b)
	s := &Session{ID: id, key: key, UserID: userID, FileID: fileID, Input: input, Mode: mode, Quality: q,
		Duration: duration, dir: filepath.Join(m.Dir, id), lastAccess: time.Now()}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return nil, err
	}
	m.sessions[id] = s
	return s, nil
}

// Get returns a session by id.
func (m *Manager) Get(id string) (*Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	if !ok {
		return nil, ErrNoSession
	}
	return s, nil
}

func (s *Session) touch() {
	s.mu.Lock()
	s.lastAccess = time.Now()
	s.mu.Unlock()
}

// Segments is the number of segments in the playlist.
func (s *Session) Segments() int {
	return int(math.Ceil(s.Duration / SegmentSeconds))
}

// Master returns the master playlist; query is appended to the variant URL.
func (s *Session) Master(query string) string {
	bw := 8_000_000
	res := ""
	if s.Quality.Kbps > 0 {
		bw = (s.Quality.Kbps + 200) * 1000
		res = fmt.Sprintf(",RESOLUTION=%dx%d", s.Quality.Height*16/9/2*2, s.Quality.Height)
	}
	codecs := ""
	if s.Mode == Transcode {
		codecs = `,CODECS="avc1.640028,mp4a.40.2"`
	}
	return fmt.Sprintf("#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-STREAM-INF:BANDWIDTH=%d%s%s\nindex.m3u8%s\n", bw, res, codecs, query)
}

// Playlist returns a complete VOD playlist; segments are made on demand.
func (s *Session) Playlist(query string) string {
	var b strings.Builder
	b.WriteString("#EXTM3U\n#EXT-X-VERSION:3\n")
	fmt.Fprintf(&b, "#EXT-X-TARGETDURATION:%d\n#EXT-X-MEDIA-SEQUENCE:0\n#EXT-X-PLAYLIST-TYPE:VOD\n", SegmentSeconds)
	n := s.Segments()
	for i := 0; i < n; i++ {
		d := float64(SegmentSeconds)
		if i == n-1 {
			d = s.Duration - float64(i*SegmentSeconds)
			if d <= 0 {
				d = 0.1
			}
		}
		fmt.Fprintf(&b, "#EXTINF:%.3f,\n%d.ts%s\n", d, i, query)
	}
	b.WriteString("#EXT-X-ENDLIST\n")
	return b.String()
}

func (s *Session) segPath(n int) string { return filepath.Join(s.dir, strconv.Itoa(n)+".ts") }

func exists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Size() > 0
}

func (s *Session) running() bool {
	if s.cmd == nil {
		return false
	}
	select {
	case <-s.exited:
		return false
	default:
		return true
	}
}

// produced returns the highest finished segment in the current run.
func (s *Session) produced() int {
	n := s.startSeg - 1
	for exists(s.segPath(n + 1)) {
		n++
	}
	return n
}

// Segment returns the path of segment n once ffmpeg has finished it,
// (re)starting ffmpeg at n when the viewer jumps ahead or back.
func (m *Manager) Segment(ctx context.Context, s *Session, n int) (string, error) {
	if n < 0 || n >= s.Segments() {
		return "", ErrNoSession
	}
	s.touch()
	p := s.segPath(n)
	if exists(p) {
		return p, nil
	}
	s.mu.Lock()
	if !s.running() || n < s.startSeg || n > s.produced()+3 {
		if err := m.start(s, n); err != nil {
			s.mu.Unlock()
			return "", err
		}
	}
	exited := s.exited
	s.mu.Unlock()

	deadline := time.NewTimer(45 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		if exists(p) {
			return p, nil
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-deadline.C:
			return "", errors.New("converting is too slow on this PC; try a lower quality")
		case <-exited:
			if exists(p) {
				return p, nil
			}
			s.mu.Lock()
			err := s.exitErr
			s.mu.Unlock()
			if err == nil {
				err = errors.New("converting stopped early")
			}
			return "", err
		case <-tick.C:
		}
	}
}

// start launches ffmpeg at segment n. Caller holds s.mu.
func (m *Manager) start(s *Session, n int) error {
	if s.cancel != nil {
		s.cancel()
		<-s.exited
	}
	if !m.reserve(s) {
		return ErrTooManyStreams
	}
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, m.FFmpeg, m.args(s, n)...)
	HideWindow(cmd)
	var stderr strings.Builder
	cmd.Stderr = &limitedWriter{w: &stderr, n: 4000}
	if err := cmd.Start(); err != nil {
		cancel()
		return fmt.Errorf("could not start ffmpeg: %w", err)
	}
	s.cmd, s.cancel, s.startSeg, s.exitErr = cmd, cancel, n, nil
	exited := make(chan struct{})
	s.exited = exited
	m.log().Info("converting started", "file_id", s.FileID, "mode", s.Mode, "quality", s.Quality.ID,
		"from_s", n*SegmentSeconds, "encoder", m.Encoder().Name)
	go func() {
		err := cmd.Wait()
		s.mu.Lock()
		if err != nil && ctx.Err() == nil {
			msg := strings.TrimSpace(stderr.String())
			if i := strings.LastIndex(msg, "\n"); i >= 0 {
				msg = msg[i+1:]
			}
			s.exitErr = fmt.Errorf("converting failed: %s", msg)
			m.log().Warn("ffmpeg failed", "file_id", s.FileID, "err", strings.TrimSpace(stderr.String()))
		}
		s.mu.Unlock()
		close(exited)
	}()
	return nil
}

// reserve checks the concurrent ffmpeg limit, stopping an idle session if
// that makes room.
func (m *Manager) reserve(want *Session) bool {
	max := m.MaxActive
	if max <= 0 {
		max = 2
	}
	m.mu.Lock()
	var active []*Session
	for _, s := range m.sessions {
		if s != want && s.cmd != nil && s.isRunningLocked() {
			active = append(active, s)
		}
	}
	m.mu.Unlock()
	if len(active) < max {
		return true
	}
	// Stop the session that has been idle longest, if idle for 15s+.
	sort.Slice(active, func(i, j int) bool { return active[i].lastSeen().Before(active[j].lastSeen()) })
	if time.Since(active[0].lastSeen()) > 15*time.Second {
		active[0].stop()
		return true
	}
	return false
}

func (s *Session) isRunningLocked() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running()
}

func (s *Session) lastSeen() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastAccess
}

func (s *Session) stop() {
	s.mu.Lock()
	cancel, exited := s.cancel, s.exited
	s.cancel = nil
	s.mu.Unlock()
	if cancel != nil {
		cancel()
		<-exited
	}
}

func (m *Manager) args(s *Session, n int) []string {
	offset := strconv.Itoa(n * SegmentSeconds)
	a := []string{"-hide_banner", "-loglevel", "error", "-nostdin"}
	if n > 0 {
		a = append(a, "-ss", offset)
	}
	a = append(a, "-i", s.Input, "-map", "0:v:0", "-map", "0:a:0?", "-sn", "-dn")
	if s.Mode == Remux {
		a = append(a, "-c:v", "copy")
	} else {
		vf := "yadif=deint=interlaced"
		if s.Quality.Height > 0 {
			vf += fmt.Sprintf(",scale=-2:'min(ih,%d)'", s.Quality.Height)
		}
		enc := m.Encoder()
		a = append(a, "-vf", vf)
		a = append(a, enc.videoArgs(s.Quality.Kbps)...)
		a = append(a, "-force_key_frames", fmt.Sprintf("expr:gte(t,n_forced*%d)", SegmentSeconds))
		if enc.Kind == "cpu" {
			a = append(a, "-sc_threshold", "0")
		}
	}
	a = append(a, "-c:a", "aac", "-b:a", "160k", "-ac", "2",
		"-output_ts_offset", offset, "-max_muxing_queue_size", "2048",
		"-f", "hls", "-hls_time", strconv.Itoa(SegmentSeconds), "-hls_list_size", "0",
		"-hls_flags", "temp_file+independent_segments", "-hls_segment_type", "mpegts",
		"-start_number", strconv.Itoa(n),
		"-hls_segment_filename", filepath.Join(s.dir, "%d.ts"),
		filepath.Join(s.dir, "ffmpeg.m3u8"))
	return a
}

// Cleanup stops idle ffmpeg processes and deletes expired sessions.
func (m *Manager) Cleanup() {
	idle, expire := m.IdleStop, m.Expire
	if idle == 0 {
		idle = 60 * time.Second
	}
	if expire == 0 {
		expire = 10 * time.Minute
	}
	m.mu.Lock()
	var stop, drop []*Session
	for id, s := range m.sessions {
		since := time.Since(s.lastSeen())
		if since > expire {
			drop = append(drop, s)
			delete(m.sessions, id)
		} else if since > idle {
			stop = append(stop, s)
		}
	}
	m.mu.Unlock()
	for _, s := range stop {
		s.stop()
	}
	for _, s := range drop {
		s.stop()
		os.RemoveAll(s.dir)
	}
}

// RunJanitor calls Cleanup periodically until ctx ends, then stops all.
func (m *Manager) RunJanitor(ctx context.Context) {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			m.StopAll()
			return
		case <-t.C:
			m.Cleanup()
		}
	}
}

// StopAll stops every ffmpeg process.
func (m *Manager) StopAll() {
	m.mu.Lock()
	all := make([]*Session, 0, len(m.sessions))
	for _, s := range m.sessions {
		all = append(all, s)
	}
	m.mu.Unlock()
	for _, s := range all {
		s.stop()
	}
}

// ActiveStream describes a stream for the admin dashboard.
type ActiveStream struct {
	FileID     int64  `json:"file_id"`
	UserID     int64  `json:"user_id"`
	Mode       Mode   `json:"mode"`
	Quality    string `json:"quality"`
	Converting bool   `json:"converting"`
	IdleS      int    `json:"idle_s"`
}

// Active lists sessions used in the last two minutes.
func (m *Manager) Active() []ActiveStream {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []ActiveStream{}
	for _, s := range m.sessions {
		idle := time.Since(s.lastSeen())
		if idle > 2*time.Minute {
			continue
		}
		out = append(out, ActiveStream{FileID: s.FileID, UserID: s.UserID, Mode: s.Mode, Quality: s.Quality.ID,
			Converting: s.isRunningLocked(), IdleS: int(idle.Seconds())})
	}
	return out
}

type limitedWriter struct {
	w interface{ WriteString(string) (int, error) }
	n int
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	if l.n > 0 {
		s := string(p)
		if len(s) > l.n {
			s = s[:l.n]
		}
		l.n -= len(s)
		l.w.WriteString(s)
	}
	return len(p), nil
}
