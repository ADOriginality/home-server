package logging

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetupWritesJSONFileAndConsole(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")
	var console bytes.Buffer
	log, closer, err := Setup(dir, "info", &console)
	if err != nil {
		t.Fatal(err)
	}
	log.Debug("hidden")
	log.Info("hello", "port", 8484)
	closer.Close()

	raw, err := os.ReadFile(filepath.Join(dir, "driveflix.log"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 1 {
		t.Fatalf("want 1 line (debug filtered), got %d: %s", len(lines), raw)
	}
	var rec map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &rec); err != nil {
		t.Fatal(err)
	}
	if rec["msg"] != "hello" || rec["port"] != float64(8484) {
		t.Fatalf("record %v", rec)
	}
	if !strings.Contains(console.String(), "hello") {
		t.Fatalf("console missing message: %q", console.String())
	}
}

func TestRotatesLargeLog(t *testing.T) {
	dir := t.TempDir()
	big := filepath.Join(dir, "driveflix.log")
	os.WriteFile(big, bytes.Repeat([]byte("x"), maxLogBytes+1), 0o644)
	_, closer, err := Setup(dir, "info", nil)
	if err != nil {
		t.Fatal(err)
	}
	closer.Close()
	if _, err := os.Stat(big + ".1"); err != nil {
		t.Fatalf("old log not rotated: %v", err)
	}
}

func TestParseLevel(t *testing.T) {
	if ParseLevel("DEBUG") != slog.LevelDebug || ParseLevel("nonsense") != slog.LevelInfo {
		t.Fatal("ParseLevel mapping wrong")
	}
}
