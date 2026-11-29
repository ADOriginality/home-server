package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config mirrors config/driveflix.yaml. Library paths are relative to Root.
type Config struct {
	Server  ServerConfig  `yaml:"server"`
	Library LibraryConfig `yaml:"library"`
	TMDB    TMDBConfig    `yaml:"tmdb"`
	// DataSaver makes small copies of each video for watching away from
	// home or on mobile data.
	DataSaver DataSaverConfig `yaml:"data_saver"`
	Remote    RemoteConfig    `yaml:"remote"`
	Log       LogConfig       `yaml:"log"`
	Update    UpdateConfig    `yaml:"update"`
}

type UpdateConfig struct {
	// AutoCheck looks for a new version once a day. Installing is always
	// a button in Admin.
	AutoCheck bool `yaml:"auto_check"`
	// Repo is the GitHub repository releases come from ("owner/name").
	Repo string `yaml:"repo"`
	// APIURL overrides the GitHub API address (for testing).
	APIURL string `yaml:"api_url,omitempty"`
}

type ServerConfig struct {
	// Port for the local (and optional LAN) listener.
	Port int `yaml:"port"`
	// BindLAN listens on every interface instead of 127.0.0.1 only.
	BindLAN bool `yaml:"bind_lan"`
}

type LibraryConfig struct {
	Movies string `yaml:"movies"`
	Shows  string `yaml:"shows"`
	// Videos holds clips such as downloaded lessons, one folder per
	// collection. A Kids subfolder marks them safe for kids accounts.
	Videos string `yaml:"videos"`
	// RescanMinutes is how often the library is rescanned. 0 turns
	// automatic rescans off (a scan still runs at startup).
	RescanMinutes int `yaml:"rescan_minutes"`
}

type DataSaverConfig struct {
	// Copies turns the background copy maker on (the default).
	Copies bool `yaml:"copies"`
	// RemoteOnly gives viewers away from home the data saver copy only,
	// so a full quality stream never uses the home upload or mobile data.
	RemoteOnly bool `yaml:"remote_only"`
}

type TMDBConfig struct {
	// APIKey can also come from the DRIVEFLIX_TMDB_API_KEY environment variable.
	APIKey string `yaml:"api_key"`
}

type RemoteConfig struct {
	Enabled  bool   `yaml:"enabled"`
	Hostname string `yaml:"hostname"`
	// AuthKey is a Tailscale auth key, only needed for the first connection;
	// after that the node's identity is kept in data/tailscale.
	AuthKey string `yaml:"auth_key"`
}

type LogConfig struct {
	// Level is one of debug, info, warn, error.
	Level string `yaml:"level"`
}

// Default returns the settings used on first run.
func Default() Config {
	return Config{
		Server:    ServerConfig{Port: 8484},
		Library:   LibraryConfig{Movies: "Media/Movies", Shows: "Media/Shows", Videos: "Media/Videos", RescanMinutes: 30},
		Remote:    RemoteConfig{Enabled: false, Hostname: "driveflix"},
		DataSaver: DataSaverConfig{Copies: true},
		Update:    UpdateConfig{AutoCheck: true, Repo: "ADOriginality/home-server"},
		Log:       LogConfig{Level: "info"},
	}
}

const header = `# DriveFlix settings. Paths are relative to the DriveFlix folder,
# so the drive works under any drive letter.
`

// Load reads the config file, creating it with defaults when missing.
// Unknown keys are rejected so typos are caught at startup.
func Load(file string) (Config, bool, error) {
	cfg := Default()
	raw, err := os.ReadFile(file)
	created := false
	switch {
	case errors.Is(err, os.ErrNotExist):
		if err := Save(file, cfg); err != nil {
			return cfg, false, err
		}
		created = true
	case err != nil:
		return cfg, false, fmt.Errorf("read config: %w", err)
	default:
		dec := yaml.NewDecoder(bytes.NewReader(raw))
		dec.KnownFields(true)
		if err := dec.Decode(&cfg); err != nil && !errors.Is(err, io.EOF) {
			return cfg, false, fmt.Errorf("parse %s: %w", file, err)
		}
	}
	if k := strings.TrimSpace(os.Getenv("DRIVEFLIX_TMDB_API_KEY")); k != "" {
		cfg.TMDB.APIKey = k
	}
	return cfg, created, cfg.Validate()
}

// Save writes cfg to file.
func Save(file string, cfg Config) error {
	out, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, append([]byte(header), out...), 0o600); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	return os.Rename(tmp, file)
}

// Validate checks values that would otherwise fail in confusing ways later.
func (c Config) Validate() error {
	if c.Server.Port < 1 || c.Server.Port > 65535 {
		return fmt.Errorf("server.port %d is out of range", c.Server.Port)
	}
	for name, rel := range map[string]string{"library.movies": c.Library.Movies, "library.shows": c.Library.Shows} {
		if rel == "" {
			return fmt.Errorf("%s must not be empty", name)
		}
		if _, err := SafeJoin("/root", rel); err != nil {
			return fmt.Errorf("%s must be a path inside the DriveFlix folder: %w", name, err)
		}
	}
	if c.Library.Videos != "" {
		if _, err := SafeJoin("/root", c.Library.Videos); err != nil {
			return fmt.Errorf("library.videos must be a path inside the DriveFlix folder: %w", err)
		}
	}
	if c.Library.RescanMinutes < 0 {
		return fmt.Errorf("library.rescan_minutes must be 0 or more")
	}
	switch c.Log.Level {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("log.level %q must be debug, info, warn or error", c.Log.Level)
	}
	return nil
}

// Update reads the config file as stored (ignoring environment overrides),
// applies fn and writes it back, so settings changed in the app never copy
// an environment-only secret onto the drive.
func Update(file string, fn func(*Config)) (Config, error) {
	cfg, err := Stored(file)
	if err != nil {
		return cfg, err
	}
	fn(&cfg)
	if err := cfg.Validate(); err != nil {
		return cfg, err
	}
	return cfg, Save(file, cfg)
}

// Stored reads the config file as saved on the drive, without environment
// overrides. A missing file gives the defaults.
func Stored(file string) (Config, error) {
	cfg := Default()
	raw, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return cfg, err
	}
	if len(raw) > 0 {
		dec := yaml.NewDecoder(bytes.NewReader(raw))
		dec.KnownFields(true)
		if err := dec.Decode(&cfg); err != nil && !errors.Is(err, io.EOF) {
			return cfg, fmt.Errorf("parse %s: %w", file, err)
		}
	}
	return cfg, nil
}
