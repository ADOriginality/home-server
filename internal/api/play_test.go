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
)

type playResp struct {
	Mode      string
	URL       string
	ResumeS   float64 `json:"resume_s"`
	Subtitles []struct{ ID, Label, URL string }
	Next      *struct {
		FileID int64 `json:"file_id"`
		Label  string
	}
}

func setupPlay(t *testing.T) (http.Handler, string) {
	h, s, paths := newLibraryAPI(t)
	dir := filepath.Join(paths.Media, "Shows", "Up Show (2009)", "Season 01")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "S01E01.mp4"), []byte("0123456789ABCDEFGHIJ"), 0o644)
	os.WriteFile(filepath.Join(dir, "S01E01.en.srt"), []byte("1\n00:00:01,000 --> 00:00:02,000\nHi\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "S01E02.mkv"), []byte("x"), 0o644)
	if _, err := s.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	return h, dir
}

func getPlayback(t *testing.T, h http.Handler, id string) playResp {
	t.Helper()
	rec := do(h, "GET", "/media/"+id+"/playback", local, nil)
	if rec.Code != 200 {
		t.Fatalf("playback %s: %d %s", id, rec.Code, rec.Body)
	}
	var p playResp
	json.Unmarshal(rec.Body.Bytes(), &p)
	return p
}

func TestDirectPlayWithRange(t *testing.T) {
	h, _ := setupPlay(t)
	p := getPlayback(t, h, "1")
	if p.Mode != "direct" || !strings.HasPrefix(p.URL, "/api/v1/stream/1?t=") {
		t.Fatalf("playback %+v", p)
	}
	if p.Next == nil || p.Next.FileID != 2 {
		t.Fatalf("next episode: %+v", p.Next)
	}
	if len(p.Subtitles) != 1 || p.Subtitles[0].Label != "English" {
		t.Fatalf("subtitles %+v", p.Subtitles)
	}
	url := strings.TrimPrefix(p.URL, "/api/v1")

	// Full file.
	req := httptest.NewRequest("GET", url, nil)
	req.Header.Set("Cookie", "none=1") // token only, no session
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || rec.Body.String() != "0123456789ABCDEFGHIJ" || rec.Header().Get("Accept-Ranges") != "bytes" {
		t.Fatalf("full: %d %q %v", rec.Code, rec.Body, rec.Header())
	}
	// Range request (seeking): 206 with Content-Range.
	req = httptest.NewRequest("GET", url, nil)
	req.Header.Set("Cookie", "none=1")
	req.Header.Set("Range", "bytes=10-14")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusPartialContent || rec.Body.String() != "ABCDE" || rec.Header().Get("Content-Range") != "bytes 10-14/20" {
		t.Fatalf("range: %d %q %q", rec.Code, rec.Body, rec.Header().Get("Content-Range"))
	}
	if ct := rec.Header().Get("Content-Type"); ct != "video/mp4" {
		t.Fatalf("content type %q", ct)
	}
}

func TestStreamTokenChecks(t *testing.T) {
	h, _ := setupPlay(t)
	p := getPlayback(t, h, "1")
	url := strings.TrimPrefix(p.URL, "/api/v1")
	for name, u := range map[string]string{
		"no token":   "/stream/1",
		"other file": strings.Replace(url, "/stream/1?", "/stream/2?", 1),
		"tampered":   url[:len(url)-2] + "zz",
		"garbage":    "/stream/1?t=abc",
	} {
		if rec := send(h, "GET", u, local, "", nil); rec.Code != http.StatusForbidden {
			t.Errorf("%s: %d", name, rec.Code)
		}
	}
}

func TestSubtitleConversion(t *testing.T) {
	h, _ := setupPlay(t)
	rec := do(h, "GET", "/subs/1/x0.vtt", local, nil)
	if rec.Code != 200 || !strings.HasPrefix(rec.Body.String(), "WEBVTT") || !strings.Contains(rec.Body.String(), "00:00:01.000") {
		t.Fatalf("subs: %d %q", rec.Code, rec.Body)
	}
	for _, track := range []string{"x5.vtt", "e99.vtt", "zz.vtt", "x-1.vtt"} {
		if rec := do(h, "GET", "/subs/1/"+track, local, nil); rec.Code != 404 {
			t.Errorf("%s: %d", track, rec.Code)
		}
	}
}

func TestProgressAndResume(t *testing.T) {
	h, _ := setupPlay(t)
	put := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("PUT", "/progress/1", strings.NewReader(body))
		req.RemoteAddr = local
		req.Header.Set("X-Requested-With", "x")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	if rec := put(`{"position_s": 100, "duration_s": 1000}`); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"completed":false`) {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	if p := getPlayback(t, h, "1"); p.ResumeS != 100 {
		t.Fatalf("resume %v", p.ResumeS)
	}
	rec := do(h, "GET", "/home", local, nil)
	if !strings.Contains(rec.Body.String(), `"id":"continue"`) {
		t.Fatalf("home has no Continue Watching: %s", rec.Body)
	}
	if rec := put(`{"position_s": 950, "duration_s": 1000}`); !strings.Contains(rec.Body.String(), `"completed":true`) {
		t.Fatalf("completion: %s", rec.Body)
	}
	if rec := put(`{"position_s": 1}`); rec.Code != 200 {
		t.Fatalf("no duration: %d", rec.Code)
	}
	req := httptest.NewRequest("PUT", "/progress/999", strings.NewReader(`{"position_s":1,"duration_s":2}`))
	req.RemoteAddr = local
	req.Header.Set("X-Requested-With", "x")
	rw := httptest.NewRecorder()
	h.ServeHTTP(rw, req)
	if rw.Code != 404 {
		t.Fatalf("unknown file: %d", rw.Code)
	}
}

func TestViewerDoesNotSeeFolderPaths(t *testing.T) {
	h, _ := setupPlay(t)
	send(h, "POST", "/admin/users", local, "", nil) // ensure route exists
	req := httptest.NewRequest("POST", "/admin/users", strings.NewReader(`{"username":"family","password":"popcorn-movie-night-7"}`))
	req.RemoteAddr = local
	req.Header.Set("X-Requested-With", "x")
	h.ServeHTTP(httptest.NewRecorder(), req)
	viewer := signIn(t, h, "family", "popcorn-movie-night-7")
	rec := send(h, "GET", "/titles/1", local, "", viewer)
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "Media/Shows") {
		t.Fatalf("viewer sees paths: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", "/titles/1", local, nil); !strings.Contains(rec.Body.String(), "Media/Shows") {
		t.Fatal("admin should see paths")
	}
}

func TestContentDisposition(t *testing.T) {
	got := contentDisposition(`Amélie "2001".mp4`)
	if !strings.Contains(got, `filename="Am_lie _2001_.mp4"`) || !strings.Contains(got, "filename*=UTF-8''Am%C3%A9lie%20%222001%22.mp4") {
		t.Fatalf("got %s", got)
	}
}

func TestDownloadsRespectPermissionAndResume(t *testing.T) {
	h, _ := setupPlay(t)
	rec := do(h, "GET", "/media/1/download-link", local, nil)
	var link struct {
		URL, Filename string
		Size          int64
		Playable      bool
	}
	json.Unmarshal(rec.Body.Bytes(), &link)
	if rec.Code != 200 || link.Filename != "Up Show S1 E1.mp4" || !link.Playable || link.Size != 20 {
		t.Fatalf("link: %d %s", rec.Code, rec.Body)
	}
	url := strings.TrimPrefix(link.URL, "/api/v1")
	res := send(h, "GET", url, local, "", nil)
	if res.Code != 200 || !strings.HasPrefix(res.Header().Get("Content-Disposition"), "attachment;") || res.Body.Len() != 20 {
		t.Fatalf("download: %d %v", res.Code, res.Header())
	}
	// Resume a dropped download.
	req := httptest.NewRequest("GET", url, nil)
	req.Header.Set("Cookie", "none=1")
	req.Header.Set("Range", "bytes=15-")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusPartialContent || rr.Body.String() != "FGHIJ" {
		t.Fatalf("resume: %d %q", rr.Code, rr.Body)
	}
	// A stream token does not work as a download token.
	p := getPlayback(t, h, "1")
	if res := send(h, "GET", strings.Replace(strings.TrimPrefix(p.URL, "/api/v1"), "/stream/", "/download/", 1), local, "", nil); res.Code != http.StatusForbidden {
		t.Fatalf("stream token accepted for download: %d", res.Code)
	}

	// Viewer with downloads turned off.
	req = httptest.NewRequest("POST", "/admin/users", strings.NewReader(`{"username":"family","password":"popcorn-movie-night-7","can_download":false}`))
	req.RemoteAddr = local
	req.Header.Set("X-Requested-With", "x")
	h.ServeHTTP(httptest.NewRecorder(), req)
	viewer := signIn(t, h, "family", "popcorn-movie-night-7")
	if res := send(h, "GET", "/media/1/download-link", local, "", viewer); res.Code != http.StatusForbidden {
		t.Fatalf("viewer without downloads got a link: %d", res.Code)
	}
}

func TestAdminStatusAndShutdown(t *testing.T) {
	h, _ := setupPlay(t)
	req := httptest.NewRequest("PUT", "/progress/1", strings.NewReader(`{"position_s":5,"duration_s":100}`))
	req.RemoteAddr = local
	req.Header.Set("X-Requested-With", "x")
	h.ServeHTTP(httptest.NewRecorder(), req)
	rec := do(h, "GET", "/admin/status", local, nil)
	body := rec.Body.String()
	if rec.Code != 200 || !strings.Contains(body, `"total_bytes"`) || !strings.Contains(body, `"label":"Up Show S1 E1"`) {
		t.Fatalf("status: %d %s", rec.Code, body)
	}
	if rec := do(h, "GET", "/admin/logs", local, nil); rec.Code != 200 {
		t.Fatalf("logs: %d", rec.Code)
	}
	// Shutdown is wired by main; without it the endpoint says so.
	if rec := do(h, "POST", "/admin/shutdown", local, map[string]string{"X-Requested-With": "x"}); rec.Code != http.StatusNotImplemented {
		t.Fatalf("shutdown: %d", rec.Code)
	}
}
