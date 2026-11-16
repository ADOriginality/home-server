package library

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/adoriginality/home-server/internal/config"
	"github.com/adoriginality/home-server/internal/db"
)

// fakeProber records which files were probed.
type fakeProber struct {
	mu    sync.Mutex
	calls []string
	err   error
}

func (f *fakeProber) Probe(_ context.Context, abs string) (*ProbeResult, error) {
	f.mu.Lock()
	f.calls = append(f.calls, filepath.Base(abs))
	f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	return &ProbeResult{DurationS: 60, VideoCodec: "h264", Width: 720, Height: 480,
		Audio: []AudioTrack{{Codec: "aac", Channels: 2}}, Subtitles: []SubtitleTrack{}, Raw: []byte(`{}`)}, nil
}

func (f *fakeProber) reset() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	c := f.calls
	f.calls = nil
	return c
}

type fixture struct {
	t      *testing.T
	paths  config.Paths
	db     *db.DB
	prober *fakeProber
	s      *Scanner
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	paths := config.NewPaths(t.TempDir())
	cfg := config.Default()
	if err := paths.EnsureLayout(&cfg); err != nil {
		t.Fatal(err)
	}
	d, err := db.Open(paths.DB)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if _, err := d.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	p := &fakeProber{}
	return &fixture{t: t, paths: paths, db: d, prober: p, s: &Scanner{
		DB: d, Paths: paths, Movies: "Media/Movies", Shows: "Media/Shows", Prober: p,
	}}
}

// write creates a file under the drive root with the given content.
func (f *fixture) write(rel, content string) string {
	f.t.Helper()
	abs := filepath.Join(f.paths.Root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		f.t.Fatal(err)
	}
	return abs
}

func (f *fixture) scan() Result {
	f.t.Helper()
	r, err := f.s.Scan(context.Background())
	if err != nil {
		f.t.Fatal(err)
	}
	return r
}

func (f *fixture) count(q string, args ...any) int {
	f.t.Helper()
	var n int
	if err := f.db.QueryRow(q, args...).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func TestScanBuildsLibrary(t *testing.T) {
	f := newFixture(t)
	f.write("Media/Movies/The Matrix (1999)/The Matrix (1999).mp4", "m1")
	f.write("Media/Movies/The Matrix (1999)/extras/Making Of.mp4", "x1")
	f.write("Media/Movies/Heat (1995) [tmdbid-949]/Heat (1995).mkv", "m2")
	f.write("Media/Movies/Heat (1995) [tmdbid-949]/Heat (1995).srt", "subs") // not a video
	f.write("Media/Shows/The Office (2005)/Season 01/The Office (2005) - S01E01.mp4", "e1")
	f.write("Media/Shows/The Office (2005)/Season 01/The Office (2005) - S01E02 - Diversity Day.mp4", "e2")
	f.write("Media/Shows/The Office (2005)/Season 02/The Office (2005) - S02E01-E02.mp4", "e3")
	f.write("Media/Shows/The Office (2005)/Season 02/title_t00.mkv", "bad")
	f.write("Media/Shows/Loose S01E01.mp4", "loose")
	f.write("Media/Movies/README.txt", "readme")
	f.write("Media/Movies/._The Matrix (1999).mp4", "mac sidecar")
	f.write("Media/Movies/.hidden/Secret (2000).mp4", "hidden")

	r := f.scan()
	if r.Found != 8 || r.Added != 8 || r.Probed != 8 || r.Unplaced != 2 {
		t.Fatalf("result %+v", r)
	}
	if r.Movies != 2 || r.Shows != 1 || r.Episodes != 3 {
		t.Fatalf("counts %+v", r)
	}
	if n := f.count(`SELECT COUNT(*) FROM titles WHERE name = 'Heat' AND year = 1995 AND tmdb_id = 949`); n != 1 {
		t.Fatal("Heat not stored with year and tmdb id")
	}
	if n := f.count(`SELECT COUNT(*) FROM media_files WHERE is_extra = 1`); n != 1 {
		t.Fatalf("extras = %d", n)
	}
	if n := f.count(`SELECT COUNT(*) FROM episodes WHERE episode_number = 1 AND episode_end = 2`); n != 1 {
		t.Fatal("multi episode file not stored as E01-E02")
	}
	if n := f.count(`SELECT COUNT(*) FROM episodes WHERE name = 'Diversity Day'`); n != 1 {
		t.Fatal("episode name from file not stored")
	}
	if n := f.count(`SELECT COUNT(*) FROM media_files WHERE rel_path LIKE '%/._%' OR rel_path LIKE '%.hidden%'`); n != 0 {
		t.Fatal("hidden or ._ files were indexed")
	}
	// Stored paths are relative to the drive root with forward slashes.
	var rel string
	f.db.QueryRow(`SELECT rel_path FROM media_files WHERE rel_path LIKE '%Diversity%'`).Scan(&rel)
	if rel != "Media/Shows/The Office (2005)/Season 01/The Office (2005) - S01E02 - Diversity Day.mp4" {
		t.Fatalf("rel_path %q", rel)
	}

	sum, err := f.s.Summary(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(sum.Unplaced) != 2 || sum.Files != 8 {
		t.Fatalf("summary %+v", sum)
	}
}

func TestRescanOnlyProbesNewOrChangedFiles(t *testing.T) {
	f := newFixture(t)
	f.write("Media/Movies/A (2000)/A (2000).mp4", "a")
	f.write("Media/Movies/B (2001)/B (2001).mp4", "b")
	f.scan()
	f.prober.reset()

	r := f.scan()
	if r.Unchanged != 2 || r.Probed != 0 || len(f.prober.reset()) != 0 {
		t.Fatalf("unchanged rescan probed files: %+v", r)
	}

	// Change one file's content (size changes) and add another.
	f.write("Media/Movies/A (2000)/A (2000).mp4", "a but longer now")
	f.write("Media/Movies/C (2002)/C (2002).mp4", "c")
	r = f.scan()
	if r.Changed != 1 || r.Added != 1 || r.Unchanged != 1 || r.Probed != 2 {
		t.Fatalf("result %+v", r)
	}
	if calls := f.prober.reset(); len(calls) != 2 {
		t.Fatalf("probed %v", calls)
	}
}

func TestRenameKeepsRow(t *testing.T) {
	f := newFixture(t)
	old := f.write("Media/Movies/Wrong Name (1999)/Wrong Name (1999).mp4", "matrix bytes")
	f.scan()
	var oldID int64
	f.db.QueryRow(`SELECT id FROM media_files`).Scan(&oldID)
	f.prober.reset()

	// Move the file into a correctly named folder, keeping its mtime.
	newAbs := filepath.Join(f.paths.Root, "Media", "Movies", "The Matrix (1999)", "The Matrix (1999).mp4")
	os.MkdirAll(filepath.Dir(newAbs), 0o755)
	if err := os.Rename(old, newAbs); err != nil {
		t.Fatal(err)
	}
	os.Remove(filepath.Dir(old))

	r := f.scan()
	if r.Renamed != 1 || r.Added != 0 || r.Removed != 0 || r.Probed != 0 {
		t.Fatalf("result %+v", r)
	}
	var id int64
	var name string
	f.db.QueryRow(`SELECT m.id, t.name FROM media_files m JOIN titles t ON t.id = m.title_id`).Scan(&id, &name)
	if id != oldID || name != "The Matrix" {
		t.Fatalf("after rename: id %d (was %d), title %q", id, oldID, name)
	}
	if n := f.count(`SELECT COUNT(*) FROM titles`); n != 1 {
		t.Fatalf("old title not cleaned up: %d titles", n)
	}
}

func TestRemovedFilesCleanUp(t *testing.T) {
	f := newFixture(t)
	f.write("Media/Movies/Keep (2000)/Keep (2000).mp4", "k")
	gone := f.write("Media/Shows/Gone Show (2001)/Season 01/S01E01.mp4", "g")
	f.scan()
	os.Remove(gone)
	r := f.scan()
	if r.Removed != 1 || r.Shows != 0 || r.Movies != 1 {
		t.Fatalf("result %+v", r)
	}
	for _, table := range []string{"episodes", "seasons"} {
		if n := f.count(`SELECT COUNT(*) FROM ` + table); n != 0 {
			t.Errorf("%s not cleaned up: %d rows", table, n)
		}
	}
}

func TestMissingFFprobeRetriesLater(t *testing.T) {
	f := newFixture(t)
	f.prober.err = ErrNoFFprobe
	f.write("Media/Movies/A (2000)/A (2000).mp4", "a")
	r := f.scan()
	if r.ProbeErrors != 1 {
		t.Fatalf("result %+v", r)
	}
	f.prober.err = nil
	f.prober.reset()
	r = f.scan()
	if r.Probed != 1 || r.ProbeErrors != 0 {
		t.Fatalf("file not re-probed once ffprobe appeared: %+v", r)
	}
	if n := f.count(`SELECT COUNT(*) FROM media_files WHERE video_codec = 'h264' AND probe_error IS NULL`); n != 1 {
		t.Fatal("probe data not stored")
	}
}

func TestUnreadableFileIsNotReprobedEveryScan(t *testing.T) {
	f := newFixture(t)
	f.prober.err = errors.New("ffprobe: Invalid data found when processing input")
	f.write("Media/Movies/Broken (2000)/Broken (2000).mp4", "junk")
	f.scan()
	f.prober.reset()
	r := f.scan()
	if r.Probed != 0 {
		t.Fatalf("broken file re-probed: %+v", r)
	}
	sum, _ := f.s.Summary(context.Background())
	if len(sum.Problems) != 1 {
		t.Fatalf("problem file not reported: %+v", sum.Problems)
	}
}

func TestScanIsExclusive(t *testing.T) {
	f := newFixture(t)
	f.s.busy.Store(true)
	if _, err := f.s.Scan(context.Background()); !errors.Is(err, ErrBusy) {
		t.Fatalf("got %v", err)
	}
	if _, err := f.s.StartJob(context.Background()); !errors.Is(err, ErrBusy) {
		t.Fatalf("got %v", err)
	}
}

func TestJobsRecordResults(t *testing.T) {
	f := newFixture(t)
	f.write("Media/Movies/A (2000)/A (2000).mp4", "a")
	id, err := f.s.StartJob(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	f.s.Wait()
	jobs, err := f.s.RecentJobs(context.Background(), 5)
	if err != nil || len(jobs) != 1 {
		t.Fatalf("jobs %v %v", jobs, err)
	}
	j := jobs[0]
	if j.ID != id || j.Status != "done" || j.FinishedAt == "" {
		t.Fatalf("job %+v", j)
	}
	// A job left "running" by a crash is marked failed on next start.
	f.db.Exec(`INSERT INTO jobs (type, status, created_at) VALUES ('scan', 'running', 'x')`)
	f.s.MarkInterrupted(context.Background())
	if n := f.count(`SELECT COUNT(*) FROM jobs WHERE status = 'running'`); n != 0 {
		t.Fatal("stale job left running")
	}
}

func TestCancelledScanCommitsNothing(t *testing.T) {
	f := newFixture(t)
	f.write("Media/Movies/A (2000)/A (2000).mp4", "a")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := f.s.Scan(ctx); err == nil {
		t.Fatal("expected cancellation error")
	}
	if n := f.count(`SELECT COUNT(*) FROM media_files`); n != 0 {
		t.Fatal("cancelled scan wrote rows")
	}
}

func TestGetTitle(t *testing.T) {
	f := newFixture(t)
	f.write("Media/Shows/Baby Signing Time (2005)/Season 01/Baby Signing Time (2005) - S01E02.mp4", "2")
	f.write("Media/Shows/Baby Signing Time (2005)/Season 01/Baby Signing Time (2005) - S01E01.mp4", "1")
	f.write("Media/Shows/Baby Signing Time (2005)/Specials/S00E01.mp4", "0")
	f.scan()
	list, err := f.s.ListTitles(context.Background(), "show")
	if err != nil || len(list) != 1 {
		t.Fatalf("list %v %v", list, err)
	}
	if list[0].Episodes != 3 || list[0].Seasons != 2 {
		t.Fatalf("list item %+v", list[0])
	}
	d, err := f.s.GetTitle(context.Background(), list[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Seasons) != 2 || d.Seasons[0].Number != 0 || d.Seasons[1].Episodes[0].Number != 1 {
		t.Fatalf("detail %+v", d)
	}
	if len(d.Seasons[1].Episodes[1].Files) != 1 {
		t.Fatal("episode files missing")
	}
	if _, err := f.s.GetTitle(context.Background(), 9999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}

func TestDriveLetterChangeKeepsLibrary(t *testing.T) {
	f := newFixture(t)
	f.write("Media/Movies/A (2000)/A (2000).mp4", "a")
	f.scan()
	f.db.Close()

	moved := filepath.Join(t.TempDir(), "F", "DriveFlix")
	os.MkdirAll(filepath.Dir(moved), 0o755)
	if err := os.Rename(f.paths.Root, moved); err != nil {
		t.Fatal(err)
	}
	paths := config.NewPaths(moved)
	d, err := db.Open(paths.DB)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	p := &fakeProber{}
	s := &Scanner{DB: d, Paths: paths, Movies: "Media/Movies", Shows: "Media/Shows", Prober: p}
	r, err := s.Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if r.Unchanged != 1 || r.Added != 0 || r.Removed != 0 || len(p.calls) != 0 {
		t.Fatalf("library did not survive the move: %+v", r)
	}
}

func TestNewFolderTMDBTagRefetches(t *testing.T) {
	f := newFixture(t)
	f.write("Media/Movies/Beauty and the Beast/Beauty and the Beast.mp4", "x")
	f.scan()
	// Pretend TMDB matched it (wrongly) earlier.
	f.db.Exec(`UPDATE titles SET tmdb_id = 321612, metadata_status = 'matched', metadata_fetched_at = '2026-11-16T00:00:00Z'`)
	f.scan() // nothing changed: stays matched
	if s := f.count(`SELECT COUNT(*) FROM titles WHERE metadata_status = 'matched'`); s != 1 {
		t.Fatal("unchanged rescan should keep the match")
	}
	// A folder whose [tmdbid-N] tag disagrees with the stored match: the tag
	// wins and the title is fetched again.
	f.write("Media/Movies/Up [tmdbid-14160]/Up.mp4", "y")
	f.scan()
	f.db.Exec(`UPDATE titles SET tmdb_id = 999, metadata_status = 'matched', metadata_fetched_at = 'x' WHERE library_key LIKE '%Up%'`)
	f.scan()
	var status string
	var id int
	f.db.QueryRow(`SELECT metadata_status, tmdb_id FROM titles WHERE library_key LIKE '%Up%'`).Scan(&status, &id)
	if status != "pending" || id != 14160 {
		t.Fatalf("folder tag should win and trigger a fetch: %s %d", status, id)
	}
}
