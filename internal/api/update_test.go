package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/adoriginality/home-server/internal/auth"
	"github.com/adoriginality/home-server/internal/config"
	"github.com/adoriginality/home-server/internal/db"
	"github.com/adoriginality/home-server/internal/update"
)

func TestUpdateIsAdminOnlyAndNeedsAnUpdate(t *testing.T) {
	h, _, _ := newLibraryAPI(t)

	// Admin on this computer: the status answers, and a development build
	// says it does not update itself.
	rec := asAdmin(h, "GET", "/admin/update", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"supported":false`) {
		t.Fatalf("status: %d %s", rec.Code, rec.Body)
	}
	// Installing is refused when updates are not set up.
	if rec := asAdmin(h, "POST", "/admin/update/install", ""); rec.Code != http.StatusNotImplemented {
		t.Fatalf("install without updater: %d %s", rec.Code, rec.Body)
	}

	// Nobody but the admin may look or install.
	if rec := send(h, "POST", "/admin/update/install", local, "", nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("anonymous install: %d", rec.Code)
	}
	asAdmin(h, "POST", "/admin/users", `{"username":"family","password":"popcorn-movie-night-7"}`)
	viewer := signIn(t, h, "family", "popcorn-movie-night-7")
	for _, c := range []struct{ method, path string }{
		{"GET", "/admin/update"}, {"POST", "/admin/update/check"}, {"POST", "/admin/update/install"},
	} {
		if rec := send(h, c.method, c.path, local, "", viewer); rec.Code != http.StatusForbidden {
			t.Errorf("viewer %s %s: %d", c.method, c.path, rec.Code)
		}
	}
}

// The whole button press: check, install, new program in place, old one
// kept, and the server asked to restart with the reason "update".
func TestUpdateInstallSwapsAndAsksForRestart(t *testing.T) {
	head := "\x7fELF"
	if runtime.GOOS == "windows" {
		head = "MZ\x90\x00"
	}
	program := append([]byte(head), bytes.Repeat([]byte("n"), 2<<20)...)
	sum := sha256.Sum256(program)
	asset := update.DefaultAssetName()
	var gh *httptest.Server
	gh = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/releases/latest":
			json.NewEncoder(w).Encode(map[string]any{"tag_name": "build-8", "body": "## What changed since build-7\n\n- Better.\n\n## Build details\n",
				"assets": []map[string]any{
					{"name": asset, "browser_download_url": gh.URL + "/p", "size": len(program)},
					{"name": asset + ".sha256", "browser_download_url": gh.URL + "/s", "size": 64},
				}})
		case "/p":
			w.Write(program)
		case "/s":
			w.Write([]byte(hex.EncodeToString(sum[:]) + "  " + asset + "\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer gh.Close()

	exe := filepath.Join(t.TempDir(), "DriveFlix.exe")
	os.WriteFile(exe, []byte("old program"), 0o755)

	paths := config.NewPaths(t.TempDir())
	cfg := config.Default()
	paths.EnsureLayout(&cfg)
	d, err := db.Open(paths.DB)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	d.Migrate(context.Background())
	a := auth.NewService(d, slog.New(slog.DiscardHandler), nil)
	if _, err := a.Setup(context.Background(), "anthony", adminPW); err != nil {
		t.Fatal(err)
	}
	stopped := make(chan string, 1)
	raw := Router(Deps{Version: "0.0.7+abc", Started: time.Now(), DB: d, Paths: paths, Auth: a, AppCtx: context.Background(),
		Signer:   auth.NewSigner([]byte("0123456789abcdef0123456789abcdef")),
		Update:   &update.Manager{Version: "0.0.7+abc", Exe: exe, Repo: "o/r", APIBase: gh.URL},
		Shutdown: func(reason string) { stopped <- reason }})
	cookie := signIn(t, raw, "anthony", adminPW)

	// Before a check there is nothing to install.
	if rec := send(raw, "POST", "/admin/update/install", local, "", cookie); rec.Code != http.StatusConflict {
		t.Fatalf("install before check: %d %s", rec.Code, rec.Body)
	}
	rec := send(raw, "POST", "/admin/update/check", local, "", cookie)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"available":true`) || !strings.Contains(rec.Body.String(), `"latest":8`) {
		t.Fatalf("check: %d %s", rec.Code, rec.Body)
	}
	if rec := send(raw, "POST", "/admin/update/install", local, "", cookie); rec.Code != http.StatusAccepted {
		t.Fatalf("install: %d %s", rec.Code, rec.Body)
	}
	select {
	case reason := <-stopped:
		if reason != "update" {
			t.Fatalf("restart reason %q", reason)
		}
	case <-time.After(20 * time.Second):
		t.Fatalf("no restart asked for; status %s", send(raw, "GET", "/admin/update", local, "", cookie).Body)
	}
	if got, _ := os.ReadFile(exe); !bytes.Equal(got, program) {
		t.Fatal("the new program is not in place")
	}
	if old, _ := os.ReadFile(exe + ".old"); string(old) != "old program" {
		t.Fatalf("the previous program was not kept: %q", old)
	}
}
