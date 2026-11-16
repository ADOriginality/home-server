package server

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/adoriginality/home-server/internal/api"
	"github.com/adoriginality/home-server/internal/config"
	"github.com/adoriginality/home-server/internal/db"
)

func newTestServer(t *testing.T, ui fstest.MapFS) (*httptest.Server, config.Paths) {
	t.Helper()
	paths := config.NewPaths(t.TempDir())
	if err := paths.EnsureLayout(nil); err != nil {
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
	h := New(Options{
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		API: api.Deps{Version: "test", Started: time.Now(), DB: d, Paths: paths},
		UI:  ui,
	})
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv, paths
}

func get(t *testing.T, url string) (*http.Response, string) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

func TestHealth(t *testing.T) {
	srv, paths := newTestServer(t, nil)
	resp, body := get(t, srv.URL+"/api/v1/health")
	if resp.StatusCode != 200 {
		t.Fatalf("status %d: %s", resp.StatusCode, body)
	}
	var h map[string]any
	if err := json.Unmarshal([]byte(body), &h); err != nil {
		t.Fatal(err)
	}
	if h["status"] != "ok" || h["version"] != "test" || h["schema_version"].(float64) < 1 {
		t.Fatalf("unexpected health %v", h)
	}
	if h["ffmpeg"] != false {
		t.Fatalf("ffmpeg reported present: %v", h)
	}
	// Dropping an ffmpeg binary into bin/ flips the flag.
	os.WriteFile(paths.Tool("ffmpeg"), []byte("x"), 0o755)
	_, body = get(t, srv.URL+"/api/v1/health")
	if !strings.Contains(body, `"ffmpeg":true`) {
		t.Fatalf("ffmpeg not detected: %s", body)
	}
}

func TestSecurityHeaders(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	resp, _ := get(t, srv.URL+"/")
	for _, h := range []string{"Content-Security-Policy", "X-Content-Type-Options", "Referrer-Policy"} {
		if resp.Header.Get(h) == "" {
			t.Errorf("missing %s", h)
		}
	}
	if !strings.Contains(resp.Header.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Error("CSP must forbid framing")
	}
}

func TestUnknownAPIRouteIsJSON404(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	resp, body := get(t, srv.URL+"/api/v1/nope")
	if resp.StatusCode != 404 || !strings.Contains(body, `"code":"not_found"`) {
		t.Fatalf("got %d %s", resp.StatusCode, body)
	}
}

func TestUIServing(t *testing.T) {
	ui := fstest.MapFS{
		"index.html":           {Data: []byte("<html>app</html>")},
		"assets/app-1.js":      {Data: []byte("console.log(1)")},
		"manifest.webmanifest": {Data: []byte("{}")},
	}
	srv, _ := newTestServer(t, ui)

	resp, body := get(t, srv.URL+"/")
	if resp.StatusCode != 200 || body != "<html>app</html>" {
		t.Fatalf("index: %d %q", resp.StatusCode, body)
	}
	// Client side routes fall back to index.html.
	if _, body := get(t, srv.URL+"/title/42"); body != "<html>app</html>" {
		t.Fatalf("spa fallback: %q", body)
	}
	resp, _ = get(t, srv.URL+"/assets/app-1.js")
	if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Cache-Control"), "immutable") {
		t.Fatalf("asset: %d %q", resp.StatusCode, resp.Header.Get("Cache-Control"))
	}
	if resp, _ := get(t, srv.URL+"/assets/missing.js"); resp.StatusCode != 404 {
		t.Fatalf("missing asset: %d", resp.StatusCode)
	}
	// No directory listing.
	if _, body := get(t, srv.URL+"/assets/"); strings.Contains(body, "app-1.js") {
		t.Fatal("directory listing exposed")
	}
}

func TestUIRejectsTraversal(t *testing.T) {
	ui := fstest.MapFS{"index.html": {Data: []byte("app")}}
	srv, paths := newTestServer(t, ui)
	secret := filepath.Join(paths.ConfigDir, "secret.txt")
	os.WriteFile(secret, []byte("TOPSECRET"), 0o600)
	for _, p := range []string{"/../config/secret.txt", "/..%2fconfig%2fsecret.txt", "/%2e%2e/%2e%2e/config/secret.txt"} {
		req, _ := http.NewRequest("GET", srv.URL+p, nil)
		req.URL.Opaque = p // send the raw path, unnormalised
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if strings.Contains(string(b), "TOPSECRET") {
			t.Fatalf("%s leaked a file outside the UI", p)
		}
	}
}

func TestUINotBuiltFallback(t *testing.T) {
	srv, _ := newTestServer(t, fstest.MapFS{".gitkeep": {}})
	resp, body := get(t, srv.URL+"/")
	if resp.StatusCode != 200 || !strings.Contains(body, "DriveFlix is running") {
		t.Fatalf("got %d %q", resp.StatusCode, body)
	}
}

func TestUIRejectsPost(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	resp, err := http.Post(srv.URL+"/", "text/plain", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("status %d", resp.StatusCode)
	}
}

func TestManifestAndServiceWorkerHeaders(t *testing.T) {
	srv, _ := newTestServer(t, fstest.MapFS{
		"index.html":           {Data: []byte("app")},
		"manifest.webmanifest": {Data: []byte("{}")},
		"sw.js":                {Data: []byte("//")},
	})
	resp, _ := get(t, srv.URL+"/manifest.webmanifest")
	if ct := resp.Header.Get("Content-Type"); ct != "application/manifest+json" {
		t.Fatalf("manifest type %q", ct)
	}
	resp, _ = get(t, srv.URL+"/sw.js")
	if resp.Header.Get("Cache-Control") != "no-cache" {
		t.Fatalf("sw.js cache %q", resp.Header.Get("Cache-Control"))
	}
}
