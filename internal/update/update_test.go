package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func fakeProgram(tag string) []byte {
	head := "\x7fELF"
	if runtime.GOOS == "windows" {
		head = "MZ\x90\x00"
	}
	return append([]byte(head+tag), make([]byte, 2<<20)...)
}

// fakeGitHub serves one release with the given tag and program.
func fakeGitHub(t *testing.T, tag string, program []byte, sum string, withAssets bool) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/releases/latest":
			assets := ""
			if withAssets {
				assets = fmt.Sprintf(`{"name":%q,"browser_download_url":%q,"size":%d},{"name":%q,"browser_download_url":%q,"size":64}`,
					DefaultAssetName(), srv.URL+"/dl/program", len(program), DefaultAssetName()+".sha256", srv.URL+"/dl/sum")
			}
			fmt.Fprintf(w, `{"tag_name":%q,"body":"DriveFlix\n\n## What changed since build-1\n\n### Nice things\n\n## Build details\n\nCommit: x","assets":[%s]}`, tag, assets)
		case "/dl/program":
			w.Write(program)
		case "/dl/sum":
			fmt.Fprintf(w, "%s  %s\n", sum, DefaultAssetName())
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func sumOf(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func newManager(t *testing.T, version string, srv *httptest.Server) (*Manager, string) {
	exe := filepath.Join(t.TempDir(), "DriveFlix.exe")
	os.WriteFile(exe, []byte("the running version"), 0o755)
	return &Manager{Version: version, Exe: exe, Repo: "o/r", APIBase: srv.URL}, exe
}

func TestNumbers(t *testing.T) {
	if BuildNumber("0.0.56+abc1234") != 56 || BuildNumber("dev") != 0 || BuildNumber("dev-abc") != 0 {
		t.Fatal("BuildNumber")
	}
	if TagNumber("build-57") != 57 || TagNumber("v1.2") != 0 || TagNumber("build-x") != 0 {
		t.Fatal("TagNumber")
	}
}

func TestCheckFindsNewerBuild(t *testing.T) {
	prog := fakeProgram("v57")
	srv := fakeGitHub(t, "build-57", prog, sumOf(prog), true)
	m, _ := newManager(t, "0.0.56+abc", srv)
	st := m.Check(context.Background())
	if !st.Supported || !st.Available || st.Latest != 57 || st.Build != 56 || st.Error != "" {
		t.Fatalf("status %+v", st)
	}
	if !strings.HasPrefix(st.Notes, "## What changed") || strings.Contains(st.Notes, "Build details") {
		t.Fatalf("notes %q", st.Notes)
	}
	// Same build: nothing to do.
	m2, _ := newManager(t, "0.0.57+abc", srv)
	if st := m2.Check(context.Background()); st.Available {
		t.Fatalf("offered the build it already is: %+v", st)
	}
	// Development builds never update themselves.
	m3, _ := newManager(t, "dev", srv)
	if st := m3.Check(context.Background()); st.Supported || st.Available {
		t.Fatalf("dev build: %+v", st)
	}
}

func TestCheckExplainsProblems(t *testing.T) {
	prog := fakeProgram("v57")
	// A release made before self update existed has no program file.
	srv := fakeGitHub(t, "build-57", prog, sumOf(prog), false)
	m, _ := newManager(t, "0.0.56", srv)
	if st := m.Check(context.Background()); st.Available || !strings.Contains(st.Error, "by hand") {
		t.Fatalf("status %+v", st)
	}
	// A private repository answers "not found".
	m.Repo = "o/private"
	if st := m.Check(context.Background()); !strings.Contains(st.Error, "public") {
		t.Fatalf("status %+v", st)
	}
}

func TestDownloadVerifiesAndSwaps(t *testing.T) {
	prog := fakeProgram("v57")
	srv := fakeGitHub(t, "build-57", prog, sumOf(prog), true)
	m, exe := newManager(t, "0.0.56", srv)
	if err := m.Download(context.Background()); err == nil {
		t.Fatal("installed without checking first")
	}
	m.Check(context.Background())
	if err := m.Download(context.Background()); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != string(prog) {
		t.Fatal("new program is not in place")
	}
	if b, _ := os.ReadFile(exe + ".old"); string(b) != "the running version" {
		t.Fatal("previous program was not kept")
	}
	if _, err := os.Stat(exe + ".new"); err == nil {
		t.Fatal("temporary download left behind")
	}
	if st := m.Status(); st.State != "ready" {
		t.Fatalf("state %s", st.State)
	}
	// Undo.
	if err := Rollback(exe); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "the running version" {
		t.Fatal("rollback did not restore the previous program")
	}
	if b, _ := os.ReadFile(exe + ".failed"); string(b) != string(prog) {
		t.Fatal("failed program was not set aside")
	}
	CleanUp(exe)
	if _, err := os.Stat(exe + ".failed"); err == nil {
		t.Fatal("clean up left the failed program")
	}
}

func TestBadDownloadsAreRefused(t *testing.T) {
	prog := fakeProgram("v57")
	for name, c := range map[string]struct {
		program []byte
		sum     string
		want    string
	}{
		"wrong checksum":  {prog, sumOf([]byte("something else")), "checksum"},
		"unreadable sum":  {prog, "not-a-checksum", "checksum"},
		"not a program":   {make([]byte, 3<<20), sumOf(make([]byte, 3<<20)), "not a DriveFlix program"},
		"tiny error page": {[]byte("<html>error</html>"), sumOf([]byte("<html>error</html>")), "not a DriveFlix program"},
	} {
		srv := fakeGitHub(t, "build-57", c.program, c.sum, true)
		m, exe := newManager(t, "0.0.56", srv)
		m.Check(context.Background())
		err := m.Download(context.Background())
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err %v", name, err)
		}
		if b, _ := os.ReadFile(exe); string(b) != "the running version" {
			t.Errorf("%s: the running program was touched", name)
		}
		if _, err := os.Stat(exe + ".old"); err == nil {
			t.Errorf("%s: left an .old file", name)
		}
		if st := m.Status(); st.State != "failed" || st.Error == "" {
			t.Errorf("%s: status %+v", name, st)
		}
	}
}

func TestWaitHealthy(t *testing.T) {
	version := "0.0.56"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"version":%q}`, version)
	}))
	defer srv.Close()
	if WaitHealthy(context.Background(), srv.URL, 57, 1200*time.Millisecond) {
		t.Fatal("the old version counted as the new one")
	}
	version = "0.0.57+abc"
	if !WaitHealthy(context.Background(), srv.URL, 57, 3*time.Second) {
		t.Fatal("the new version was not noticed")
	}
	if WaitHealthy(context.Background(), "http://127.0.0.1:1/none", 1, 700*time.Millisecond) {
		t.Fatal("nothing listening counted as healthy")
	}
}
