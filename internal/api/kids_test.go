package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/adoriginality/home-server/internal/config"
)

// A kids account only reaches kid-safe titles, even with a copied link or
// a guessed file id.
func TestKidsAccountIsFenced(t *testing.T) {
	h, s, paths := newLibraryAPI(t)
	write := func(rel, body string) {
		abs := filepath.Join(paths.Root, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(abs), 0o755)
		os.WriteFile(abs, []byte(body), 0o644)
	}
	write("Media/Movies/Heat (1995)/Heat (1995).mp4", "grown up")
	write("Media/Videos/Kids/Ms Rachel/Colors.mp4", "kids video")
	if _, err := s.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	var heatFile, heatTitle, kidsFile int64
	s.DB.QueryRow(`SELECT id, title_id FROM media_files WHERE rel_path LIKE '%Heat%'`).Scan(&heatFile, &heatTitle)
	s.DB.QueryRow(`SELECT id FROM media_files WHERE rel_path LIKE '%Colors%'`).Scan(&kidsFile)
	id := func(n int64) string { return strconv.FormatInt(n, 10) }

	// Admin makes a kids account.
	rec := asAdmin(h, "POST", "/admin/users", `{"username":"kiddo","password":"rainbow-sprinkles-42","kids":true,"can_download":true}`)
	if rec.Code != 201 || !strings.Contains(rec.Body.String(), `"kids":true`) {
		t.Fatalf("create kids user: %d %s", rec.Code, rec.Body)
	}
	kid := signIn(t, h, "kiddo", "rainbow-sprinkles-42")

	if rec := send(h, "GET", "/auth/me", local, "", kid); !strings.Contains(rec.Body.String(), `"kids":true`) {
		t.Fatalf("me: %s", rec.Body)
	}
	rec = send(h, "GET", "/titles", local, "", kid)
	if strings.Contains(rec.Body.String(), "Heat") || !strings.Contains(rec.Body.String(), "Ms Rachel") {
		t.Fatalf("kids browse: %s", rec.Body)
	}
	for _, u := range []string{
		"/titles/" + id(heatTitle),
		"/media/" + id(heatFile) + "/playback",
		"/media/" + id(heatFile) + "/download-link",
		"/subs/" + id(heatFile) + "/x0.vtt",
	} {
		if rec := send(h, "GET", u, local, "", kid); rec.Code != http.StatusNotFound {
			t.Errorf("kids reached %s: %d", u, rec.Code)
		}
	}
	if rec := send(h, "POST", "/titles/"+id(heatTitle)+"/list", local, "", kid); rec.Code != http.StatusNotFound {
		t.Errorf("kids added a grown up title to My List: %d", rec.Code)
	}
	if rec := send(h, "GET", "/media/"+id(kidsFile)+"/playback", local, "", kid); rec.Code != 200 {
		t.Fatalf("kids video blocked: %d %s", rec.Code, rec.Body)
	}

	// The admin can allow one title for kids.
	if rec := asAdmin(h, "POST", "/admin/titles/"+id(heatTitle)+"/kids", `{"kids":"allow"}`); rec.Code != 204 {
		t.Fatalf("override: %d %s", rec.Code, rec.Body)
	}
	if rec := send(h, "GET", "/media/"+id(heatFile)+"/playback", local, "", kid); rec.Code != 200 {
		t.Fatalf("allowed title still blocked: %d", rec.Code)
	}
	if rec := asAdmin(h, "POST", "/admin/titles/"+id(heatTitle)+"/kids", `{"kids":"maybe"}`); rec.Code != 400 {
		t.Fatalf("bad override: %d", rec.Code)
	}
	if rec := send(h, "POST", "/admin/titles/"+id(heatTitle)+"/kids", local, `{"kids":"allow"}`, kid); rec.Code != http.StatusForbidden {
		t.Fatalf("kid changed an override: %d", rec.Code)
	}
	// The admin account cannot become a kids account.
	if rec := asAdmin(h, "PATCH", "/admin/users/1", `{"kids":true}`); rec.Code != 400 {
		t.Fatalf("admin made kids: %d", rec.Code)
	}
}

func TestMyListAPI(t *testing.T) {
	h, _ := setupPlay(t)
	if rec := asAdmin(h, "POST", "/titles/1/list", ""); rec.Code != 204 {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", "/titles/1", local, nil); !strings.Contains(rec.Body.String(), `"in_list":true`) {
		t.Fatalf("in_list: %s", rec.Body)
	}
	if rec := do(h, "GET", "/home", local, nil); !strings.Contains(rec.Body.String(), `"id":"mylist"`) {
		t.Fatalf("home: %s", rec.Body)
	}
	if rec := do(h, "GET", "/mylist", local, nil); !strings.Contains(rec.Body.String(), `"name":"Up Show"`) {
		t.Fatalf("mylist: %s", rec.Body)
	}
	if rec := asAdmin(h, "DELETE", "/titles/1/list", ""); rec.Code != 204 {
		t.Fatalf("remove: %d", rec.Code)
	}
	if rec := asAdmin(h, "POST", "/titles/999/list", ""); rec.Code != 404 {
		t.Fatalf("unknown: %d", rec.Code)
	}
}

func TestSettingsAPI(t *testing.T) {
	h, _, paths := newLibraryAPI(t)
	rec := do(h, "GET", "/admin/settings", local, nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"tmdb_key_set":false`) {
		t.Fatalf("get: %d %s", rec.Code, rec.Body)
	}
	if rec := asAdmin(h, "PATCH", "/admin/settings", `{"tmdb_key":"short"}`); rec.Code != 400 {
		t.Fatalf("short key accepted: %d", rec.Code)
	}
	if rec := asAdmin(h, "PATCH", "/admin/settings", `{"rescan_minutes":-5}`); rec.Code != 400 {
		t.Fatalf("bad rescan accepted: %d", rec.Code)
	}
	rec = asAdmin(h, "PATCH", "/admin/settings", `{"tmdb_key":"abcdef0123456789abcdef0123456789","bind_lan":true,"rescan_minutes":15}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"tmdb_key_hint":"ends in 6789"`) ||
		!strings.Contains(rec.Body.String(), `"restart_needed":true`) || strings.Contains(rec.Body.String(), "abcdef0123") {
		t.Fatalf("patch: %d %s", rec.Code, rec.Body)
	}
	c, err := config.Stored(paths.ConfigFile)
	if err != nil || c.TMDB.APIKey != "abcdef0123456789abcdef0123456789" || !c.Server.BindLAN || c.Library.RescanMinutes != 15 {
		t.Fatalf("saved %+v %v", c, err)
	}
}

// asAdmin sends a JSON request as the signed in admin.
func asAdmin(h http.Handler, method, target, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.RemoteAddr = local
	req.Header.Set("X-Requested-With", "test")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestDataSaverPlaybackAndDownload(t *testing.T) {
	h, s, paths := newLibraryAPI(t)
	_ = h
	dir := filepath.Join(paths.Media, "Movies", "Up (2009)")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "Up (2009).mp4"), []byte("FULL QUALITY VIDEO BYTES"), 0o644)
	if _, err := s.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	var id, size, mtime int64
	s.DB.QueryRow(`SELECT id, size, mtime FROM media_files`).Scan(&id, &size, &mtime)
	os.MkdirAll(paths.Saver, 0o755)
	os.WriteFile(filepath.Join(paths.Saver, strconv.FormatInt(id, 10)+".mp4"), []byte("small"), 0o644)
	s.DB.Exec(`INSERT INTO saver_copies (file_id, status, rel_path, size, source_size, source_mtime, created_at)
		VALUES (?, 'ready', ?, 5, ?, ?, 'now')`, id, "data/saver/"+strconv.FormatInt(id, 10)+".mp4", size, mtime)

	rec := do(h, "GET", "/media/"+strconv.FormatInt(id, 10)+"/playback", local, nil)
	var p struct {
		URL      string `json:"url"`
		SaverURL string `json:"saver_url"`
		AtHome   bool   `json:"at_home"`
	}
	json.Unmarshal(rec.Body.Bytes(), &p)
	if p.SaverURL == "" || !p.AtHome || !strings.Contains(p.SaverURL, "q=saver") {
		t.Fatalf("playback %s", rec.Body)
	}
	res := send(h, "GET", strings.TrimPrefix(p.SaverURL, "/api/v1"), local, "", nil)
	if res.Code != 200 || res.Body.String() != "small" {
		t.Fatalf("saver stream %d %q", res.Code, res.Body)
	}
	res = send(h, "GET", strings.TrimPrefix(p.URL, "/api/v1"), local, "", nil)
	if res.Body.String() != "FULL QUALITY VIDEO BYTES" {
		t.Fatalf("full stream %q", res.Body)
	}
	link := do(h, "GET", "/media/"+strconv.FormatInt(id, 10)+"/download-link", local, nil)
	var l struct {
		Saver struct {
			URL, Filename string
			Size          int64
		}
	}
	json.Unmarshal(link.Body.Bytes(), &l)
	if l.Saver.Size != 5 || !strings.HasSuffix(l.Saver.Filename, "(data saver).mp4") {
		t.Fatalf("link %s", link.Body)
	}
	if res := send(h, "GET", strings.TrimPrefix(l.Saver.URL, "/api/v1"), local, "", nil); res.Body.String() != "small" {
		t.Fatalf("saver download %q", res.Body)
	}
	// Away from home (a Tailscale address) the player is told to save data.
	if atHome(httptest.NewRequest("GET", "/", nil)) {
		// httptest uses 192.0.2.1, a documentation address, not a home one.
		t.Fatal("documentation address counted as home")
	}
}
