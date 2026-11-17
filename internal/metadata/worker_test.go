package metadata

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/adoriginality/home-server/internal/config"
	"github.com/adoriginality/home-server/internal/db"
)

// fakeTMDB serves a tiny slice of the TMDB API.
type fakeTMDB struct {
	mu       sync.Mutex
	hits     map[string]int
	fail429  int // respond 429 this many times first
	authSeen string
}

func (f *fakeTMDB) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.hits[r.URL.Path]++
	if a := r.Header.Get("Authorization"); a != "" {
		f.authSeen = a
	}
	if f.fail429 > 0 && !strings.HasPrefix(r.URL.Path, "/img/") {
		f.fail429--
		f.mu.Unlock()
		w.Header().Set("Retry-After", "0")
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	f.mu.Unlock()
	q := r.URL.Query()
	j := func(v any) { json.NewEncoder(w).Encode(v) }
	switch r.URL.Path {
	case "/search/movie":
		switch q.Get("query") {
		case "Beauty and the Beast":
			j(map[string]any{"results": []any{
				map[string]any{"id": 321612, "title": "Beauty and the Beast", "release_date": "2017-03-16"},
				map[string]any{"id": 10020, "title": "Beauty and the Beast", "release_date": "1991-11-13"},
				map[string]any{"id": 77777, "title": "Beauty and the Beast: The Enchanted Christmas", "release_date": "1997-11-11"},
			}})
		case "The Matrix":
			if y := q.Get("year"); y != "" && y != "1999" {
				j(map[string]any{"results": []any{}})
				return
			}
			j(map[string]any{"results": []any{
				map[string]any{"id": 604, "title": "The Matrix Reloaded", "release_date": "2003-05-15"},
				map[string]any{"id": 603, "title": "The Matrix", "release_date": "1999-03-30"},
			}})
		default:
			j(map[string]any{"results": []any{}})
		}
	case "/search/tv":
		if q.Get("query") == "Baby Signing Time" {
			j(map[string]any{"results": []any{map[string]any{"id": 100, "name": "Baby Signing Time", "first_air_date": "2005-01-01"}}})
			return
		}
		j(map[string]any{"results": []any{}})
	case "/movie/603":
		j(map[string]any{"id": 603, "title": "The Matrix", "release_date": "1999-03-30", "overview": "A hacker learns the truth.",
			"tagline": "Welcome to the Real World.", "vote_average": 8.2, "runtime": 136,
			"poster_path": "/matrix.jpg", "backdrop_path": "/matrix-bg.jpg",
			"genres":  []any{map[string]any{"name": "Action"}, map[string]any{"name": "Science Fiction"}},
			"credits": map[string]any{"cast": []any{map[string]any{"name": "Keanu Reeves", "character": "Neo"}}}})
	case "/movie/321612":
		j(map[string]any{"id": 321612, "title": "Beauty and the Beast", "release_date": "2017-03-16", "runtime": 129, "overview": "Live action."})
	case "/movie/10020":
		j(map[string]any{"id": 10020, "title": "Beauty and the Beast", "release_date": "1991-11-13", "runtime": 84, "overview": "Animated.",
			"release_dates": map[string]any{"results": []any{
				map[string]any{"iso_3166_1": "GB", "release_dates": []any{map[string]any{"certification": "U", "type": 3}}},
				map[string]any{"iso_3166_1": "US", "release_dates": []any{
					map[string]any{"certification": "", "type": 1},
					map[string]any{"certification": "G", "type": 3}}},
			}}})
	case "/movie/949":
		j(map[string]any{"id": 949, "title": "Heat", "release_date": "1995-12-15", "overview": "Cops and robbers.", "poster_path": "/heat.jpg"})
	case "/tv/100":
		j(map[string]any{"id": 100, "name": "Baby Signing Time", "first_air_date": "2005-01-01", "overview": "Signs for babies.",
			"poster_path": "/bst.jpg", "episode_run_time": []int{30}, "seasons": []any{map[string]any{"season_number": 1}},
			"content_ratings": map[string]any{"results": []any{map[string]any{"iso_3166_1": "US", "rating": "TV-Y"}}}})
	case "/tv/100/season/1":
		j(map[string]any{"episodes": []any{
			map[string]any{"episode_number": 1, "name": "My First Signs", "overview": "Mommy, daddy, milk.", "still_path": "/s1e1.jpg", "air_date": "2005-01-01"},
			map[string]any{"episode_number": 2, "name": "A New Day", "overview": "More signs."},
			map[string]any{"episode_number": 9, "name": "Not on the drive"},
		}})
	default:
		if strings.HasPrefix(r.URL.Path, "/img/") {
			w.Header().Set("Content-Type", "image/jpeg")
			w.Write([]byte("JPEGDATA" + r.URL.Path))
			return
		}
		http.NotFound(w, r)
	}
}

type env struct {
	t     *testing.T
	db    *db.DB
	paths config.Paths
	fake  *fakeTMDB
	srv   *httptest.Server
	w     *Worker
}

func newEnv(t *testing.T) *env {
	t.Helper()
	paths := config.NewPaths(t.TempDir())
	paths.EnsureLayout(nil)
	d, err := db.Open(paths.DB)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if _, err := d.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	fake := &fakeTMDB{hits: map[string]int{}}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	c := NewClient("testkey")
	c.APIBase, c.ImageBase, c.MinInterval = srv.URL, srv.URL+"/img", 0
	return &env{t: t, db: d, paths: paths, fake: fake, srv: srv,
		w: &Worker{DB: d, Paths: paths, Client: c}}
}

func (e *env) title(kind, name string, year, tmdb int) int64 {
	e.t.Helper()
	var tm any
	if tmdb > 0 {
		tm = tmdb
	}
	r, err := e.db.Exec(`INSERT INTO titles (kind, library_key, tmdb_id, name, sort_name, year, added_at)
		VALUES (?, ?, ?, ?, ?, NULLIF(?, 0), 'now')`, kind, "Media/"+name, tm, name, strings.ToLower(name), year)
	if err != nil {
		e.t.Fatal(err)
	}
	id, _ := r.LastInsertId()
	return id
}

func (e *env) str(q string, args ...any) string {
	e.t.Helper()
	var s string
	if err := e.db.QueryRow(q, args...).Scan(&s); err != nil {
		e.t.Fatalf("%s: %v", q, err)
	}
	return s
}

func TestMovieMatchedByNameAndYear(t *testing.T) {
	e := newEnv(t)
	id := e.title("movie", "The Matrix", 1999, 0)
	res, err := e.w.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Matched != 1 || res.Images != 2 {
		t.Fatalf("result %+v", res)
	}
	got := e.str(`SELECT tmdb_id || '|' || name || '|' || overview || '|' || genres || '|' || cast_json || '|' ||
		runtime_min || '|' || metadata_status || '|' || poster_path FROM titles WHERE id = ?`, id)
	want := `603|The Matrix|A hacker learns the truth.|["Action","Science Fiction"]|[{"name":"Keanu Reeves","character":"Neo"}]|136|matched|data/images/posters/movie-603.jpg`
	if got != want {
		t.Fatalf("\n got %s\nwant %s", got, want)
	}
	b, err := os.ReadFile(e.paths.Root + "/data/images/posters/movie-603.jpg")
	if err != nil || string(b) != "JPEGDATA/img/w500/matrix.jpg" {
		t.Fatalf("poster not cached: %q %v", b, err)
	}
}

func TestTMDBIDTagSkipsSearch(t *testing.T) {
	e := newEnv(t)
	e.title("movie", "Heat", 1995, 949)
	if _, err := e.w.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if e.fake.hits["/search/movie"] != 0 || e.fake.hits["/movie/949"] != 1 {
		t.Fatalf("hits %v", e.fake.hits)
	}
}

func TestUnmatchedTitle(t *testing.T) {
	e := newEnv(t)
	id := e.title("movie", "Home Video Christmas", 2019, 0)
	res, _ := e.w.Run(context.Background())
	if res.Unmatched != 1 {
		t.Fatalf("result %+v", res)
	}
	if s := e.str(`SELECT metadata_status FROM titles WHERE id = ?`, id); s != "unmatched" {
		t.Fatalf("status %s", s)
	}
	// Searched with the year, then again without it.
	if e.fake.hits["/search/movie"] != 2 {
		t.Fatalf("searches %d", e.fake.hits["/search/movie"])
	}
	// Not retried on the next run (only after a week).
	res, _ = e.w.Run(context.Background())
	if res.Checked != 0 {
		t.Fatalf("unmatched retried immediately: %+v", res)
	}
}

func TestShowEpisodesFilled(t *testing.T) {
	e := newEnv(t)
	id := e.title("show", "Baby Signing Time", 2005, 0)
	r, _ := e.db.Exec(`INSERT INTO seasons (title_id, season_number) VALUES (?, 1)`, id)
	sid, _ := r.LastInsertId()
	e.db.Exec(`INSERT INTO episodes (season_id, episode_number, episode_end) VALUES (?, 1, 1), (?, 2, 2)`, sid, sid)
	res, err := e.w.Run(context.Background())
	if err != nil || res.Matched != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	if got := e.str(`SELECT name || '|' || overview || '|' || still_path FROM episodes WHERE episode_number = 1`); got != "My First Signs|Mommy, daddy, milk.|data/images/stills/tv-100-s01e01.jpg" {
		t.Fatalf("episode 1: %s", got)
	}
	if got := e.str(`SELECT name FROM episodes WHERE episode_number = 2`); got != "A New Day" {
		t.Fatalf("episode 2: %s", got)
	}
	var n int
	e.db.QueryRow(`SELECT COUNT(*) FROM episodes`).Scan(&n)
	if n != 2 {
		t.Fatal("episodes not on the drive must not be created")
	}
}

func TestOfflineLeavesTitlesPending(t *testing.T) {
	e := newEnv(t)
	id := e.title("movie", "The Matrix", 1999, 0)
	e.srv.Close()
	e.w.Client.HTTP.Timeout = 2 * time.Second
	res, err := e.w.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !res.Offline {
		t.Fatalf("result %+v", res)
	}
	if s := e.str(`SELECT metadata_status FROM titles WHERE id = ?`, id); s != "pending" {
		t.Fatalf("status %s", s)
	}
}

// TestPostersWorkOfflineAfterOneOnlineScan is the Phase 2 gate.
func TestPostersWorkOfflineAfterOneOnlineScan(t *testing.T) {
	e := newEnv(t)
	id := e.title("movie", "The Matrix", 1999, 0)
	if _, err := e.w.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	e.srv.Close() // internet gone
	res, err := e.w.Run(context.Background())
	if err != nil || res.Checked != 0 {
		t.Fatalf("fresh metadata should not be refetched: %+v %v", res, err)
	}
	rel := e.str(`SELECT poster_path FROM titles WHERE id = ?`, id)
	abs, err := e.paths.Abs(rel)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(abs); err != nil {
		t.Fatalf("poster missing offline: %v", err)
	}
	if ov := e.str(`SELECT overview FROM titles WHERE id = ?`, id); ov == "" {
		t.Fatal("overview missing offline")
	}
}

func TestRefreshAfter150Days(t *testing.T) {
	e := newEnv(t)
	id := e.title("movie", "Heat", 1995, 949)
	e.w.Run(context.Background())
	old := time.Now().Add(-151 * 24 * time.Hour).UTC().Format(time.RFC3339)
	e.db.Exec(`UPDATE titles SET metadata_fetched_at = ? WHERE id = ?`, old, id)
	res, _ := e.w.Run(context.Background())
	if res.Matched != 1 || e.fake.hits["/movie/949"] != 2 {
		t.Fatalf("not refreshed: %+v %v", res, e.fake.hits)
	}
	recent := time.Now().Add(-149 * 24 * time.Hour).UTC().Format(time.RFC3339)
	e.db.Exec(`UPDATE titles SET metadata_fetched_at = ? WHERE id = ?`, recent, id)
	if res, _ := e.w.Run(context.Background()); res.Checked != 0 {
		t.Fatalf("refreshed too early: %+v", res)
	}
}

func TestRetriesOn429AndBearerToken(t *testing.T) {
	e := newEnv(t)
	e.fake.fail429 = 2
	e.w.Client.APIKey = "eyJhbGciOiJIUzI1NiJ9.token"
	e.title("movie", "Heat", 1995, 949)
	res, err := e.w.Run(context.Background())
	if err != nil || res.Matched != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	if e.fake.authSeen != "Bearer eyJhbGciOiJIUzI1NiJ9.token" {
		t.Fatalf("auth header %q", e.fake.authSeen)
	}
}

func TestManualMatch(t *testing.T) {
	e := newEnv(t)
	id := e.title("movie", "Wrong Guess", 0, 0)
	e.w.Run(context.Background())
	if err := e.w.Match(context.Background(), id, 603); err != nil {
		t.Fatal(err)
	}
	if got := e.str(`SELECT name || '|' || metadata_status FROM titles WHERE id = ?`, id); got != "The Matrix|matched" {
		t.Fatalf("after match: %s", got)
	}
	if err := e.w.Match(context.Background(), id, 123456); err != ErrNotFound {
		t.Fatalf("bad id: %v", err)
	}
}

func TestNoKeyDoesNothing(t *testing.T) {
	e := newEnv(t)
	e.w.Client.APIKey = ""
	e.title("movie", "The Matrix", 1999, 0)
	res, err := e.w.Run(context.Background())
	if err != nil || res.Checked != 0 || res.Note == "" {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestSearchPicksExactYear(t *testing.T) {
	e := newEnv(t)
	got, err := e.w.match(context.Background(), pendingTitle{kind: "movie", name: "The Matrix", year: 1999})
	if err != nil || got != 603 {
		t.Fatalf("got %d %v (want 603, not the sequel listed first)", got, err)
	}
}

func TestSameNameMoviePickedByRuntime(t *testing.T) {
	e := newEnv(t)
	id := e.title("movie", "Beauty and the Beast", 0, 0)
	if _, err := e.db.Exec(`INSERT INTO media_files (title_id, rel_path, size, mtime, duration_s, added_at, updated_at)
		VALUES (?, 'Media/Movies/Beauty and the Beast/Beauty and the Beast.mp4', 1, 1, 5050, 'now', 'now')`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := e.w.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := e.str(`SELECT tmdb_id || '|' || overview FROM titles WHERE id = ?`, id); got != "10020|Animated." {
		t.Fatalf("picked %s, want the 84 minute animated film", got)
	}
}

func TestSameNameWithoutFileFallsBackToTopResult(t *testing.T) {
	e := newEnv(t)
	id := e.title("movie", "Beauty and the Beast", 0, 0)
	e.w.Run(context.Background())
	if got := e.str(`SELECT tmdb_id FROM titles WHERE id = ?`, id); got != "321612" {
		t.Fatalf("got %s", got)
	}
}

func TestCertificationsStored(t *testing.T) {
	e := newEnv(t)
	movie := e.title("movie", "Beauty and the Beast", 1991, 10020)
	show := e.title("show", "Baby Signing Time", 2005, 0)
	if _, err := e.w.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := e.str(`SELECT certification FROM titles WHERE id = ?`, movie); got != "G" {
		t.Fatalf("movie certification %q", got)
	}
	if got := e.str(`SELECT certification FROM titles WHERE id = ?`, show); got != "TV-Y" {
		t.Fatalf("show certification %q", got)
	}
}

func TestVideosSectionSkipsTMDB(t *testing.T) {
	e := newEnv(t)
	id := e.title("show", "Ms Rachel", 0, 0)
	e.db.Exec(`UPDATE titles SET section = 'videos' WHERE id = ?`, id)
	res, _ := e.w.Run(context.Background())
	if res.Checked != 0 || e.fake.hits["/search/tv"] != 0 {
		t.Fatalf("videos collection was sent to TMDB: %+v", res)
	}
}
