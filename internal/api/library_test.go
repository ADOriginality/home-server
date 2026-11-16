package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	s := &library.Scanner{DB: d, Paths: paths, Movies: "Media/Movies", Shows: "Media/Shows", Prober: stubProber{}}
	t.Cleanup(s.Wait)
	h := Router(Deps{Version: "t", Started: time.Now(), DB: d, Paths: paths, Library: s, AppCtx: context.Background()})
	return h, s, paths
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

	rec = do(h, "GET", "/library/summary", local, nil)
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

func TestAdminRoutesAreLocalOnly(t *testing.T) {
	h, _, _ := newLibraryAPI(t)
	for _, remote := range []string{"192.168.1.20:4000", "100.101.102.103:443", "[2001:db8::1]:80"} {
		if rec := do(h, "GET", "/admin/jobs", remote, nil); rec.Code != http.StatusForbidden {
			t.Errorf("%s: %d", remote, rec.Code)
		}
	}
	if rec := do(h, "GET", "/admin/jobs", "[::1]:80", nil); rec.Code != 200 {
		t.Errorf("ipv6 loopback refused: %d", rec.Code)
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
