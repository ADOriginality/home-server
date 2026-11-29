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
	"time"

	"github.com/adoriginality/home-server/internal/config"
)

// A kids profile only reaches kid-safe titles, even with a copied link or
// a guessed file id, and cannot switch to a grown up profile without the
// account password.
func TestKidsProfileIsFenced(t *testing.T) {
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

	// The grown up adds a kids profile, then hands the device over.
	rec := asAdmin(h, "POST", "/profiles", `{"name":"Daughter","kids":true,"maturity":"little"}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"name":"Daughter"`) {
		t.Fatalf("create kids profile: %d %s", rec.Code, rec.Body)
	}
	var st struct {
		Profiles []struct {
			ID   int64
			Name string
			Kids bool
		}
	}
	json.Unmarshal(rec.Body.Bytes(), &st)
	var kidID, dadID int64
	for _, p := range st.Profiles {
		if p.Kids {
			kidID = p.ID
		} else {
			dadID = p.ID
		}
	}
	if rec := asAdmin(h, "POST", "/profiles/"+id(kidID)+"/select", `{}`); rec.Code != 200 {
		t.Fatalf("select kids: %d %s", rec.Code, rec.Body)
	}
	if rec := asAdmin(h, "GET", "/auth/status", ""); !strings.Contains(rec.Body.String(), `"kids":true`) {
		t.Fatalf("status: %s", rec.Body)
	}
	rec = asAdmin(h, "GET", "/titles", "")
	if strings.Contains(rec.Body.String(), "Heat") || !strings.Contains(rec.Body.String(), "Ms Rachel") {
		t.Fatalf("kids browse: %s", rec.Body)
	}
	for _, u := range []string{
		"/titles/" + id(heatTitle),
		"/media/" + id(heatFile) + "/playback",
		"/media/" + id(heatFile) + "/download-link",
		"/subs/" + id(heatFile) + "/x0.vtt",
	} {
		if rec := asAdmin(h, "GET", u, ""); rec.Code != http.StatusNotFound {
			t.Errorf("kids reached %s: %d", u, rec.Code)
		}
	}
	if rec := asAdmin(h, "POST", "/titles/"+id(heatTitle)+"/list", ""); rec.Code != http.StatusNotFound {
		t.Errorf("kids added a grown up title to My List: %d", rec.Code)
	}
	if rec := asAdmin(h, "GET", "/media/"+id(kidsFile)+"/playback", ""); rec.Code != 200 {
		t.Fatalf("kids video blocked: %d %s", rec.Code, rec.Body)
	}
	// A kids profile on the admin account cannot reach admin pages.
	if rec := asAdmin(h, "GET", "/admin/users", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("kid reached admin: %d", rec.Code)
	}
	// A kids profile cannot change profiles or kids rules.
	if rec := asAdmin(h, "POST", "/profiles", `{"name":"Sneaky"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("kid made a profile: %d", rec.Code)
	}
	if rec := asAdmin(h, "POST", "/titles/"+id(heatTitle)+"/kids", `{"kids":"allow"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("kid changed a rule: %d", rec.Code)
	}
	// Leaving the kids profile needs the account password.
	if rec := asAdmin(h, "POST", "/profiles/"+id(dadID)+"/select", `{}`); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "need_password") {
		t.Fatalf("left kids without password: %d %s", rec.Code, rec.Body)
	}
	if rec := asAdmin(h, "POST", "/profiles/"+id(dadID)+"/select", `{"password":"wrong password here"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("wrong password accepted: %d", rec.Code)
	}
	if rec := asAdmin(h, "POST", "/profiles/"+id(dadID)+"/select", `{"password":"`+adminPW+`"}`); rec.Code != 200 {
		t.Fatalf("right password refused: %d %s", rec.Code, rec.Body)
	}
	// The grown up allows one title for the kids on this account.
	if rec := asAdmin(h, "POST", "/titles/"+id(heatTitle)+"/kids", `{"kids":"allow"}`); rec.Code != 204 {
		t.Fatalf("allow: %d %s", rec.Code, rec.Body)
	}
	if rec := asAdmin(h, "GET", "/titles/"+id(heatTitle), ""); !strings.Contains(rec.Body.String(), `"kids_override":"allow"`) {
		t.Fatalf("rule not shown: %s", rec.Body)
	}
	// A PIN locks the grown up profile.
	if rec := asAdmin(h, "PATCH", "/profiles/"+id(dadID), `{"pin":"12a4"}`); rec.Code != 400 {
		t.Fatalf("bad pin accepted: %d", rec.Code)
	}
	if rec := asAdmin(h, "PATCH", "/profiles/"+id(dadID), `{"pin":"2468"}`); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"locked":true`) {
		t.Fatalf("pin: %d %s", rec.Code, rec.Body)
	}
	asAdmin(h, "POST", "/profiles/"+id(kidID)+"/select", `{}`)
	if rec := asAdmin(h, "POST", "/profiles/"+id(dadID)+"/select", `{"pin":"1111"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("wrong pin accepted: %d", rec.Code)
	}
	if rec := asAdmin(h, "POST", "/profiles/"+id(dadID)+"/select", `{"pin":"2468"}`); rec.Code != 200 {
		t.Fatalf("right pin refused: %d %s", rec.Code, rec.Body)
	}
	// The last grown up profile cannot be removed or made a kids profile.
	if rec := asAdmin(h, "DELETE", "/profiles/"+id(dadID), ""); rec.Code != 400 {
		t.Fatalf("deleted the last grown up: %d", rec.Code)
	}
	if rec := asAdmin(h, "PATCH", "/profiles/"+id(dadID), `{"kids":true}`); rec.Code != 400 {
		t.Fatalf("made the last grown up a kid: %d", rec.Code)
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

func TestScreenTimeHistoryAndDevices(t *testing.T) {
	h, s, paths := newLibraryAPI(t)
	dir := filepath.Join(paths.Media, "Videos", "Kids", "Songs")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "One.mp4"), []byte("video"), 0o644)
	if _, err := s.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	var fileID, titleID int64
	s.DB.QueryRow(`SELECT id, title_id FROM media_files`).Scan(&fileID, &titleID)
	fid, tid := strconv.FormatInt(fileID, 10), strconv.FormatInt(titleID, 10)

	rec := asAdmin(h, "POST", "/profiles", `{"name":"Kid","kids":true}`)
	var st struct {
		Profiles []struct {
			ID   int64
			Kids bool
		}
	}
	json.Unmarshal(rec.Body.Bytes(), &st)
	var kid, dad string
	for _, p := range st.Profiles {
		if p.Kids {
			kid = strconv.FormatInt(p.ID, 10)
		} else {
			dad = strconv.FormatInt(p.ID, 10)
		}
	}
	if rec := asAdmin(h, "PATCH", "/profiles/"+kid, `{"daily_minutes":5000}`); rec.Code != 400 {
		t.Fatalf("silly limit accepted: %d", rec.Code)
	}
	if rec := asAdmin(h, "PATCH", "/profiles/"+kid, `{"daily_minutes":1}`); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"daily_minutes":1`) {
		t.Fatalf("limit: %d %s", rec.Code, rec.Body)
	}
	asAdmin(h, "POST", "/profiles/"+kid+"/select", `{}`)
	rec = asAdmin(h, "GET", "/media/"+fid+"/playback", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"time_left_s":60`) {
		t.Fatalf("playback with time left: %d %s", rec.Code, rec.Body)
	}
	var pb struct{ URL string }
	json.Unmarshal(rec.Body.Bytes(), &pb)
	if rec := asAdmin(h, "PUT", "/progress/"+fid, `{"position_s":10,"duration_s":100}`); rec.Code != 200 {
		t.Fatalf("progress: %d %s", rec.Code, rec.Body)
	}
	// Use up the minute.
	var kidID int64
	kidID, _ = strconv.ParseInt(kid, 10, 64)
	s.DB.Exec(`INSERT INTO screen_time (profile_id, day, seconds) VALUES (?, ?, 61)
		ON CONFLICT (profile_id, day) DO UPDATE SET seconds = 61`, kidID, time.Now().Local().Format("2006-01-02"))
	if rec := asAdmin(h, "GET", "/media/"+fid+"/playback", ""); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "time_up") {
		t.Fatalf("playback after time is up: %d %s", rec.Code, rec.Body)
	}
	if rec := send(h, "GET", strings.TrimPrefix(pb.URL, "/api/v1"), local, "", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("stream after time is up: %d", rec.Code)
	}
	if rec := asAdmin(h, "PUT", "/progress/"+fid, `{"position_s":20,"duration_s":100}`); !strings.Contains(rec.Body.String(), `"time_left_s":0`) {
		t.Fatalf("progress should report no time left: %s", rec.Body)
	}
	// Kids cannot look at history, reset the clock or sign devices out.
	for _, c := range [][2]string{{"GET", "/profiles/" + kid + "/history"}, {"POST", "/profiles/" + kid + "/screen-time/reset"}, {"DELETE", "/auth/devices/abcdefabcdef"}} {
		if rec := asAdmin(h, c[0], c[1], ""); rec.Code != http.StatusForbidden {
			t.Errorf("kid %s %s: %d", c[0], c[1], rec.Code)
		}
	}
	asAdmin(h, "POST", "/profiles/"+dad+"/select", `{"password":"`+adminPW+`"}`)
	rec = asAdmin(h, "GET", "/profiles/"+kid+"/history", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"label":"Songs: One"`) || !strings.Contains(rec.Body.String(), `"today_minutes":1`) {
		t.Fatalf("history: %d %s", rec.Code, rec.Body)
	}
	if rec := asAdmin(h, "POST", "/profiles/"+kid+"/screen-time/reset", ""); rec.Code != 200 {
		t.Fatalf("reset: %d", rec.Code)
	}
	asAdmin(h, "POST", "/profiles/"+kid+"/select", `{}`)
	if rec := asAdmin(h, "GET", "/media/"+fid+"/playback", ""); rec.Code != 200 {
		t.Fatalf("playback after reset: %d", rec.Code)
	}
	// Remove from Continue Watching.
	if rec := asAdmin(h, "GET", "/home", ""); !strings.Contains(rec.Body.String(), `"id":"continue"`) {
		t.Fatalf("no continue row: %s", rec.Body)
	}
	if rec := asAdmin(h, "DELETE", "/progress/title/"+tid, ""); rec.Code != 204 {
		t.Fatalf("clear: %d", rec.Code)
	}
	if rec := asAdmin(h, "GET", "/home", ""); strings.Contains(rec.Body.String(), `"id":"continue"`) {
		t.Fatal("still in continue watching")
	}
	asAdmin(h, "POST", "/profiles/"+dad+"/select", `{"password":"`+adminPW+`"}`)

	// Devices: this one is listed and marked current; a second sign in can
	// be signed out from here.
	other := signIn(t, h, "anthony", adminPW)
	rec = asAdmin(h, "GET", "/auth/devices", "")
	var dv struct {
		Devices []struct {
			ID      string
			Current bool
		}
	}
	json.Unmarshal(rec.Body.Bytes(), &dv)
	if len(dv.Devices) != 2 {
		t.Fatalf("devices: %s", rec.Body)
	}
	for _, d := range dv.Devices {
		if !d.Current {
			if rec := asAdmin(h, "DELETE", "/auth/devices/"+d.ID, ""); rec.Code != 200 {
				t.Fatalf("sign out device: %d %s", rec.Code, rec.Body)
			}
		}
	}
	if rec := send(h, "GET", "/auth/me", local, "", other); rec.Code != http.StatusUnauthorized {
		t.Fatalf("signed out device still works: %d", rec.Code)
	}
	// Admin extras.
	if rec := asAdmin(h, "POST", "/admin/backup", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"last_backup"`) || !strings.Contains(rec.Body.String(), `"storage"`) {
		t.Fatalf("backup: %d %s", rec.Code, rec.Body)
	}
}

func profileIDs(t *testing.T, body []byte) map[string]string {
	t.Helper()
	var st struct {
		Profiles []struct {
			ID   int64
			Name string
		}
	}
	json.Unmarshal(body, &st)
	out := map[string]string{}
	for _, p := range st.Profiles {
		out[p.Name] = strconv.FormatInt(p.ID, 10)
	}
	return out
}

func TestProfileSecurity(t *testing.T) {
	h, s, paths := newLibraryAPI(t)
	dir := filepath.Join(paths.Media, "Movies", "Heat (1995)")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "Heat (1995).mp4"), []byte("grown up"), 0o644)
	s.Scan(context.Background())
	var heatFile, heatTitle int64
	s.DB.QueryRow(`SELECT id, title_id FROM media_files`).Scan(&heatFile, &heatTitle)
	os.MkdirAll(filepath.Join(paths.Images, "thumbs"), 0o755)
	os.WriteFile(filepath.Join(paths.Images, "thumbs", "1.jpg"), []byte("jpg"), 0o644)
	s.DB.Exec(`UPDATE media_files SET thumb_path = 'data/images/thumbs/1.jpg' WHERE id = ?`, heatFile)

	asAdmin(h, "POST", "/profiles", `{"name":"Big Kid","kids":true,"maturity":"teen"}`)
	rec := asAdmin(h, "POST", "/profiles", `{"name":"Little Kid","kids":true,"maturity":"little"}`)
	ids := profileIDs(t, rec.Body.Bytes())
	dad, big, little := ids["anthony"], ids["Big Kid"], ids["Little Kid"]

	// Pictures: fine for the grown up, hidden from kids.
	asAdmin(h, "POST", "/profiles/"+dad+"/select", `{}`)
	thumb := "/images/thumb/" + strconv.FormatInt(heatFile, 10)
	if rec := asAdmin(h, "GET", thumb, ""); rec.Code != 200 {
		t.Fatalf("grown up image: %d", rec.Code)
	}
	asAdmin(h, "POST", "/profiles/"+little+"/select", `{}`)
	if rec := asAdmin(h, "GET", thumb, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("kid saw a hidden title's picture: %d", rec.Code)
	}
	// A little kid cannot hop into the big kid's profile.
	if rec := asAdmin(h, "POST", "/profiles/"+big+"/select", `{}`); rec.Code != http.StatusForbidden {
		t.Fatalf("kid switched to a sibling: %d %s", rec.Code, rec.Body)
	}
	// Nor change the account password from a kids profile.
	if rec := asAdmin(h, "POST", "/auth/password", `{"current_password":"`+adminPW+`","new_password":"another-long-password-1"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("kid changed the password: %d", rec.Code)
	}
	asAdmin(h, "POST", "/profiles/"+dad+"/select", `{"password":"`+adminPW+`"}`)

	// PIN: changing or removing it needs the PIN (or the password).
	asAdmin(h, "PATCH", "/profiles/"+dad, `{"pin":"2468"}`)
	if rec := asAdmin(h, "PATCH", "/profiles/"+dad, `{"pin":""}`); rec.Code != http.StatusForbidden {
		t.Fatalf("PIN removed without the PIN: %d %s", rec.Code, rec.Body)
	}
	if rec := asAdmin(h, "PATCH", "/profiles/"+dad, `{"pin":"","current_pin":"2468"}`); rec.Code != 200 || strings.Contains(rec.Body.String(), `"locked":true`) {
		t.Fatalf("PIN not removed with the PIN: %d %s", rec.Code, rec.Body)
	}
	asAdmin(h, "PATCH", "/profiles/"+dad, `{"pin":"2468"}`)

	// Guessing the PIN locks it after five wrong tries, even for the right one.
	asAdmin(h, "POST", "/profiles/"+little+"/select", `{}`)
	last := 0
	for i := 0; i < 6; i++ {
		last = asAdmin(h, "POST", "/profiles/"+dad+"/select", `{"pin":"0000"}`).Code
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("sixth wrong PIN: %d", last)
	}
	if rec := asAdmin(h, "POST", "/profiles/"+dad+"/select", `{"pin":"2468"}`); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("right PIN during the lock: %d", rec.Code)
	}

	// Deleting a kids profile signs its devices out instead of leaving
	// them with no profile.
	other := signIn(t, h, "anthony", adminPW) // a second device, no profile yet: grown up
	if rec := send(h, "POST", "/profiles/"+big+"/select", local, `{}`, other); rec.Code != 200 {
		t.Fatalf("second device select: %d %s", rec.Code, rec.Body)
	}
	fresh := signIn(t, h, "anthony", adminPW)
	if rec := send(h, "DELETE", "/profiles/"+big, local, "", fresh); rec.Code != 200 {
		t.Fatalf("delete profile: %d %s", rec.Code, rec.Body)
	}
	if rec := send(h, "GET", "/profiles", local, "", other); rec.Code != http.StatusUnauthorized {
		t.Fatalf("device of a deleted kids profile still signed in: %d", rec.Code)
	}
}

// An old kids login (an account with only a kids profile) cannot make
// itself a grown up profile.
func TestKidsOnlyAccountCannotManage(t *testing.T) {
	h, s, _ := newLibraryAPI(t)
	asAdmin(h, "POST", "/admin/users", `{"username":"kiddo","password":"rainbow-sprinkles-42"}`)
	s.DB.Exec(`UPDATE profiles SET kids = 1 WHERE name = 'kiddo'`)
	kid := signIn(t, h, "kiddo", "rainbow-sprinkles-42")
	if rec := send(h, "POST", "/profiles", local, `{"name":"Sneaky","kids":false}`, kid); rec.Code != http.StatusForbidden {
		t.Fatalf("kids only account made a grown up profile: %d %s", rec.Code, rec.Body)
	}
}

func TestRemoteOnlyDataSaver(t *testing.T) {
	h, s, paths := newLibraryAPI(t)
	dir := filepath.Join(paths.Media, "Movies", "Up (2009)")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "Up (2009).mp4"), []byte("FULL QUALITY"), 0o644)
	s.Scan(context.Background())
	var id, size, mtime int64
	s.DB.QueryRow(`SELECT id, size, mtime FROM media_files`).Scan(&id, &size, &mtime)
	fid := strconv.FormatInt(id, 10)
	os.MkdirAll(paths.Saver, 0o755)
	os.WriteFile(filepath.Join(paths.Saver, fid+".mp4"), []byte("small"), 0o644)
	s.DB.Exec(`INSERT INTO saver_copies (file_id, status, rel_path, size, source_size, source_mtime, created_at)
		VALUES (?, 'ready', ?, 5, ?, ?, 'now')`, id, "data/saver/"+fid+".mp4", size, mtime)
	if rec := asAdmin(h, "PATCH", "/admin/settings", `{"saver_remote_only":true}`); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"saver_remote_only":true`) {
		t.Fatalf("setting: %d %s", rec.Code, rec.Body)
	}
	rec := asAdmin(h, "GET", "/media/"+fid+"/playback", "")
	var p struct{ URL string }
	json.Unmarshal(rec.Body.Bytes(), &p)
	full := strings.TrimPrefix(p.URL, "/api/v1")
	// At home: full quality. From the internet: the copy, even with the
	// full quality link.
	if rec := send(h, "GET", full, local, "", nil); rec.Body.String() != "FULL QUALITY" {
		t.Fatalf("at home: %q", rec.Body)
	}
	if rec := send(h, "GET", full, "203.0.113.9:4000", "", nil); rec.Body.String() != "small" {
		t.Fatalf("away from home: %q", rec.Body)
	}
}

// Remembered stream links must not outlive a rule change.
func TestRuleChangeAppliesToLinksInUse(t *testing.T) {
	h, s, paths := newLibraryAPI(t)
	dir := filepath.Join(paths.Media, "Videos", "Kids", "Songs")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "One.mp4"), []byte("kids video"), 0o644)
	s.Scan(context.Background())
	var fileID, titleID int64
	s.DB.QueryRow(`SELECT id, title_id FROM media_files`).Scan(&fileID, &titleID)
	fid, tid := strconv.FormatInt(fileID, 10), strconv.FormatInt(titleID, 10)
	ids := profileIDs(t, asAdmin(h, "POST", "/profiles", `{"name":"Kid","kids":true}`).Body.Bytes())
	asAdmin(h, "POST", "/profiles/"+ids["Kid"]+"/select", `{}`)
	var pb struct{ URL string }
	json.Unmarshal(asAdmin(h, "GET", "/media/"+fid+"/playback", "").Body.Bytes(), &pb)
	link := strings.TrimPrefix(pb.URL, "/api/v1")
	for i := 0; i < 3; i++ { // the second and third are served from memory
		if rec := send(h, "GET", link, local, "", nil); rec.Code != 200 || rec.Body.String() != "kids video" {
			t.Fatalf("stream %d: %d %q", i, rec.Code, rec.Body)
		}
	}
	asAdmin(h, "POST", "/profiles/"+ids["anthony"]+"/select", `{"password":"`+adminPW+`"}`)
	if rec := asAdmin(h, "POST", "/titles/"+tid+"/kids", `{"kids":"deny"}`); rec.Code != 204 {
		t.Fatalf("deny: %d", rec.Code)
	}
	if rec := send(h, "GET", link, local, "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("hidden title still streams on an old link: %d", rec.Code)
	}
}
