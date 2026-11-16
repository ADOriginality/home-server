package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadCreatesDefaultFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "driveflix.yaml")
	cfg, created, err := Load(file)
	if err != nil {
		t.Fatal(err)
	}
	if !created {
		t.Fatal("expected config file to be created")
	}
	if cfg.Server.Port != Default().Server.Port {
		t.Fatalf("port = %d", cfg.Server.Port)
	}
	again, created, err := Load(file)
	if err != nil || created {
		t.Fatalf("second load: created=%v err=%v", created, err)
	}
	if again != cfg {
		t.Fatalf("round trip mismatch: %+v vs %+v", again, cfg)
	}
}

func TestLoadOverridesAndKeepsDefaults(t *testing.T) {
	file := filepath.Join(t.TempDir(), "driveflix.yaml")
	os.WriteFile(file, []byte("server:\n  port: 9000\n"), 0o600)
	cfg, _, err := Load(file)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.Port != 9000 {
		t.Fatalf("port = %d", cfg.Server.Port)
	}
	if cfg.Library.Movies != "Media/Movies" {
		t.Fatalf("movies default lost: %q", cfg.Library.Movies)
	}
}

func TestLoadEmptyFileMeansDefaults(t *testing.T) {
	file := filepath.Join(t.TempDir(), "driveflix.yaml")
	os.WriteFile(file, nil, 0o600)
	if _, _, err := Load(file); err != nil {
		t.Fatal(err)
	}
}

func TestLoadRejectsBadValues(t *testing.T) {
	cases := map[string]string{
		"typo key":         "sever:\n  port: 1\n",
		"bad port":         "server:\n  port: 70000\n",
		"absolute library": "library:\n  movies: 'D:\\Movies'\n",
		"escaping library": "library:\n  shows: ../Shows\n",
		"bad log level":    "log:\n  level: loud\n",
		"negative rescan":  "library:\n  rescan_minutes: -5\n",
	}
	for name, body := range cases {
		file := filepath.Join(t.TempDir(), "driveflix.yaml")
		os.WriteFile(file, []byte(body), 0o600)
		if _, _, err := Load(file); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestTMDBKeyFromEnvironment(t *testing.T) {
	t.Setenv("DRIVEFLIX_TMDB_API_KEY", " abc123 ")
	file := filepath.Join(t.TempDir(), "driveflix.yaml")
	cfg, _, err := Load(file)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TMDB.APIKey != "abc123" {
		t.Fatalf("api key = %q", cfg.TMDB.APIKey)
	}
	raw, _ := os.ReadFile(file)
	if strings.Contains(string(raw), "abc123") {
		t.Fatal("environment key must not be written to the drive")
	}
}

func TestUpdateDoesNotPersistEnvKey(t *testing.T) {
	t.Setenv("DRIVEFLIX_TMDB_API_KEY", "envsecret")
	file := filepath.Join(t.TempDir(), "driveflix.yaml")
	Load(file)
	cfg, err := Update(file, func(c *Config) { c.Remote.Enabled = true; c.Remote.AuthKey = "tskey-abc" })
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(file)
	if strings.Contains(string(raw), "envsecret") {
		t.Fatal("environment key written to the drive")
	}
	if !cfg.Remote.Enabled || !strings.Contains(string(raw), "tskey-abc") {
		t.Fatalf("update not saved: %s", raw)
	}
}
