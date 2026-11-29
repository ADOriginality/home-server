package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/adoriginality/home-server/internal/auth"
	"github.com/adoriginality/home-server/internal/config"
	"github.com/adoriginality/home-server/internal/db"
	"github.com/adoriginality/home-server/internal/library"
)

type stubProber struct{}

func (stubProber) Probe(context.Context, string) (*library.ProbeResult, error) {
	return &library.ProbeResult{VideoCodec: "h264", Width: 720, Height: 480, DurationS: 60,
		Audio: []library.AudioTrack{}, Subtitles: []library.SubtitleTrack{}, Raw: []byte("{}")}, nil
}

func newLibraryAPI(t *testing.T) (http.Handler, *library.Scanner, config.Paths) {
	t.Helper()
	paths := config.NewPaths(t.TempDir())
	cfg := config.Default()
	paths.EnsureLayout(&cfg)
	d, err := db.Open(paths.DB)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	d.Migrate(context.Background())
	s := &library.Scanner{DB: d, Paths: paths, Movies: "Media/Movies", Shows: "Media/Shows", Videos: "Media/Videos", Prober: stubProber{}}
	t.Cleanup(s.Wait)
	a := auth.NewService(d, slog.New(slog.DiscardHandler), nil)
	if _, err := a.Setup(context.Background(), "anthony", adminPW); err != nil {
		t.Fatal(err)
	}
	raw := Router(Deps{Version: "t", Started: time.Now(), DB: d, Paths: paths, Library: s, Auth: a, Saver: &library.SaverCopier{S: s},
		Signer: auth.NewSigner([]byte("0123456789abcdef0123456789abcdef")), AppCtx: context.Background()})
	cookie := signIn(t, raw, "anthony", adminPW)
	// Requests in these tests act as the signed in admin unless they set
	// their own Cookie header.
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") == "" {
			r.AddCookie(cookie)
		}
		raw.ServeHTTP(w, r)
	})
	return h, s, paths
}

const adminPW = "correct-giraffe-lamp-42"

func signIn(t *testing.T, h http.Handler, user, pw string) *http.Cookie {
	t.Helper()
	body := `{"username":"` + user + `","password":"` + pw + `"}`
	req := httptest.NewRequest("POST", "/auth/login", strings.NewReader(body))
	req.RemoteAddr = local
	req.Header.Set("X-Requested-With", "test")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("sign in %s: %d %s", user, rec.Code, rec.Body)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == SessionCookie {
			return c
		}
	}
	t.Fatal("no session cookie")
	return nil
}

func do(h http.Handler, method, target, remote string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	req.RemoteAddr = remote
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

const local = "127.0.0.1:5555"

func TestScanEndpointAndLibraryReads(t *testing.T) {
	h, s, paths := newLibraryAPI(t)
	movie := filepath.Join(paths.Media, "Movies", "Up (2009)", "Up (2009).mp4")
	os.MkdirAll(filepath.Dir(movie), 0o755)
	os.WriteFile(movie, []byte("x"), 0o644)

	rec := do(h, "POST", "/admin/scan", local, map[string]string{"X-Requested-With": "fetch"})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("scan: %d %s", rec.Code, rec.Body)
	}
	s.Wait()

	rec = do(h, "GET", "/admin/library", local, nil)
	var sum library.Summary
	json.Unmarshal(rec.Body.Bytes(), &sum)
	if sum.Movies != 1 || sum.LastScan == nil || sum.LastScan.Status != "done" {
		t.Fatalf("summary %s", rec.Body)
	}

	rec = do(h, "GET", "/titles?kind=movie", local, nil)
	var list struct{ Titles []library.TitleListItem }
	json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Titles) != 1 || list.Titles[0].Name != "Up" || list.Titles[0].Year != 2009 {
		t.Fatalf("titles %s", rec.Body)
	}

	rec = do(h, "GET", "/titles/"+itoa(list.Titles[0].ID), local, nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"video_codec":"h264"`) {
		t.Fatalf("title detail %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", "/titles/999", local, nil); rec.Code != 404 {
		t.Fatalf("missing title: %d", rec.Code)
	}
	if rec := do(h, "GET", "/titles/abc", local, nil); rec.Code != 400 {
		t.Fatalf("bad id: %d", rec.Code)
	}
	if rec := do(h, "GET", "/titles?kind=music", local, nil); rec.Code != 400 {
		t.Fatalf("bad kind: %d", rec.Code)
	}

	rec = do(h, "GET", "/admin/jobs", local, nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"status":"done"`) {
		t.Fatalf("jobs %d %s", rec.Code, rec.Body)
	}
}

func TestScanRequiresXHRHeader(t *testing.T) {
	h, s, _ := newLibraryAPI(t)
	if rec := do(h, "POST", "/admin/scan", local, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("POST without X-Requested-With: %d", rec.Code)
	}
	if s.Busy() {
		t.Fatal("scan started despite CSRF failure")
	}
}

func TestScanWhileBusy(t *testing.T) {
	h, s, _ := newLibraryAPI(t)
	// Start a job and immediately ask for another: the second either finds
	// the first still running (409) or starts after it finished (202).
	first := do(h, "POST", "/admin/scan", local, map[string]string{"X-Requested-With": "fetch"})
	second := do(h, "POST", "/admin/scan", local, map[string]string{"X-Requested-With": "fetch"})
	s.Wait()
	if first.Code != http.StatusAccepted {
		t.Fatalf("first: %d", first.Code)
	}
	if second.Code != http.StatusAccepted && second.Code != http.StatusConflict {
		t.Fatalf("second: %d", second.Code)
	}
}

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestImageServingAndPathGuard(t *testing.T) {
	h, s, paths := newLibraryAPI(t)
	movie := filepath.Join(paths.Media, "Movies", "Up (2009)", "Up (2009).mp4")
	os.MkdirAll(filepath.Dir(movie), 0o755)
	os.WriteFile(movie, []byte("x"), 0o644)
	if _, err := s.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	img := filepath.Join(paths.Images, "posters", "movie-14160.jpg")
	os.MkdirAll(filepath.Dir(img), 0o755)
	os.WriteFile(img, []byte("JPEG"), 0o644)
	os.WriteFile(filepath.Join(paths.ConfigDir, "secret.txt"), []byte("TOPSECRET"), 0o600)

	s.DB.Exec(`UPDATE titles SET poster_path = 'data/images/posters/movie-14160.jpg',
		backdrop_path = 'config/secret.txt', metadata_fetched_at = 'x'`)
	rec := do(h, "GET", "/images/poster/1", local, nil)
	if rec.Code != 200 || rec.Body.String() != "JPEG" || !strings.Contains(rec.Header().Get("Cache-Control"), "max-age") {
		t.Fatalf("poster: %d %q", rec.Code, rec.Body)
	}
	// A stored path outside data/images is refused even if the row says so.
	rec = do(h, "GET", "/images/backdrop/1", local, nil)
	if rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), "TOPSECRET") {
		t.Fatalf("backdrop outside images: %d %s", rec.Code, rec.Body)
	}
	s.DB.Exec(`UPDATE titles SET backdrop_path = 'data/images/../../config/secret.txt'`)
	if rec := do(h, "GET", "/images/backdrop/1", local, nil); strings.Contains(rec.Body.String(), "TOPSECRET") {
		t.Fatal("traversal through data/images leaked a file")
	}
	if rec := do(h, "GET", "/images/still/99", local, nil); rec.Code != 404 {
		t.Fatalf("missing still: %d", rec.Code)
	}
	if rec := do(h, "GET", "/images/other/1", local, nil); rec.Code != 404 {
		t.Fatalf("unknown kind: %d", rec.Code)
	}
	// Title JSON points at the image endpoint.
	rec = do(h, "GET", "/titles/1", local, nil)
	if !strings.Contains(rec.Body.String(), `"poster_url":"/api/v1/images/poster/1?v=`) {
		t.Fatalf("poster_url missing: %s", rec.Body)
	}
}

func TestMetadataEndpointsNeedKey(t *testing.T) {
	h, _, _ := newLibraryAPI(t)
	hdr := map[string]string{"X-Requested-With": "x"}
	if rec := do(h, "GET", "/admin/metadata/search?kind=movie&q=up", local, nil); rec.Code != http.StatusPreconditionFailed {
		t.Fatalf("search: %d", rec.Code)
	}
	if rec := do(h, "POST", "/admin/metadata/refresh", local, hdr); rec.Code != http.StatusPreconditionFailed {
		t.Fatalf("refresh: %d", rec.Code)
	}
	rec := do(h, "GET", "/admin/library", local, nil)
	if !strings.Contains(rec.Body.String(), `"tmdb_configured":false`) {
		t.Fatalf("summary: %s", rec.Body)
	}
}
