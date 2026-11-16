package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSafeJoinRejectsEscapes(t *testing.T) {
	base := t.TempDir()
	bad := []string{
		"..",
		"../secret.txt",
		"Media/../../secret.txt",
		`Media\..\..\secret.txt`,
		"/etc/passwd",
		`\Windows\System32`,
		`\\server\share\movie.mp4`,
		"//server/share/movie.mp4",
		`C:\Windows\win.ini`,
		"E:/DriveFlix/Media/x.mp4",
		"c:relative.txt",
		"Media/\x00evil",
	}
	for _, rel := range bad {
		if got, err := SafeJoin(base, rel); !errors.Is(err, ErrUnsafePath) {
			t.Errorf("SafeJoin(%q) = %q, %v; want ErrUnsafePath", rel, got, err)
		}
	}
}

func TestSafeJoinAcceptsInsidePaths(t *testing.T) {
	base := t.TempDir()
	cases := map[string]string{
		"":                       base,
		".":                      base,
		"Media/Movies":           filepath.Join(base, "Media", "Movies"),
		`Media\Movies\a.mp4`:     filepath.Join(base, "Media", "Movies", "a.mp4"),
		"Media/./Shows/../Shows": filepath.Join(base, "Media", "Shows"),
		"Media/Movies/Alien: Director's Cut (1979)/x.mp4": filepath.Join(base, "Media", "Movies", "Alien: Director's Cut (1979)", "x.mp4"),
	}
	for rel, want := range cases {
		got, err := SafeJoin(base, rel)
		if err != nil {
			t.Errorf("SafeJoin(%q) error: %v", rel, err)
			continue
		}
		if got != want {
			t.Errorf("SafeJoin(%q) = %q, want %q", rel, got, want)
		}
	}
}

func TestRelIsPortable(t *testing.T) {
	p := NewPaths(t.TempDir())
	abs := filepath.Join(p.Media, "Movies", "The Matrix (1999)", "The Matrix (1999).mp4")
	rel, err := p.Rel(abs)
	if err != nil {
		t.Fatal(err)
	}
	if want := "Media/Movies/The Matrix (1999)/The Matrix (1999).mp4"; rel != want {
		t.Fatalf("Rel = %q, want %q", rel, want)
	}
	if _, err := p.Rel(filepath.Dir(p.Root)); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("Rel outside root: got %v, want ErrUnsafePath", err)
	}
}

// TestDriveLetterChange simulates the drive mounting under a different
// letter: the whole DriveFlix folder moves to a new absolute location, and a
// path stored on the first "drive" must resolve to the same file on the second.
func TestDriveLetterChange(t *testing.T) {
	mounts := t.TempDir()
	driveE := filepath.Join(mounts, "E", "DriveFlix")
	driveF := filepath.Join(mounts, "F", "DriveFlix")

	pe := NewPaths(driveE)
	cfg := Default()
	if err := pe.EnsureLayout(&cfg); err != nil {
		t.Fatal(err)
	}
	movie := filepath.Join(pe.Media, "Movies", "Heat (1995)", "Heat (1995).mp4")
	if err := os.MkdirAll(filepath.Dir(movie), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(movie, []byte("movie bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	stored, err := pe.Rel(movie) // what the database keeps
	if err != nil {
		t.Fatal(err)
	}

	// "Unplug" from E: and "replug" as F:.
	if err := os.MkdirAll(filepath.Dir(driveF), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(driveE, driveF); err != nil {
		t.Fatal(err)
	}

	root, err := ResolveRoot(driveF)
	if err != nil {
		t.Fatal(err)
	}
	pf := NewPaths(root)
	got, err := pf.Abs(stored)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(got)
	if err != nil {
		t.Fatalf("stored path %q did not resolve on new drive: %v", stored, err)
	}
	if string(b) != "movie bytes" {
		t.Fatalf("unexpected contents %q", b)
	}
	if filepath.Dir(filepath.Dir(got)) == filepath.Dir(filepath.Dir(movie)) {
		t.Fatal("resolved path still points at the old drive")
	}
}

func TestResolveRootDefaultsToExeDir(t *testing.T) {
	root, err := ResolveRoot("")
	if err != nil {
		t.Fatal(err)
	}
	exe, _ := os.Executable()
	exe, _ = filepath.EvalSymlinks(exe)
	if root != filepath.Dir(exe) {
		t.Fatalf("ResolveRoot(\"\") = %q, want %q", root, filepath.Dir(exe))
	}
}

func TestResolveRootMakesOverrideAbsolute(t *testing.T) {
	t.Chdir(t.TempDir())
	root, err := ResolveRoot("dev-drive")
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(root) {
		t.Fatalf("root %q is not absolute", root)
	}
}

func TestResetTranscodeWipesOldSegments(t *testing.T) {
	p := NewPaths(t.TempDir())
	if err := p.EnsureLayout(nil); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(p.Transcode, "session1", "0.ts")
	_ = os.MkdirAll(filepath.Dir(stale), 0o755)
	_ = os.WriteFile(stale, []byte("x"), 0o644)
	if err := p.ResetTranscode(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("stale segment survived: %v", err)
	}
	if fi, err := os.Stat(p.Transcode); err != nil || !fi.IsDir() {
		t.Fatalf("transcode dir missing after reset: %v", err)
	}
}

func TestToolAddsExeOnWindows(t *testing.T) {
	p := NewPaths(t.TempDir())
	got := filepath.Base(p.Tool("ffmpeg"))
	if got != "ffmpeg"+exeSuffix {
		t.Fatalf("Tool = %q", got)
	}
}
