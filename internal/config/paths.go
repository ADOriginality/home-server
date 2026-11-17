// Package config resolves every DriveFlix path relative to the folder that
// holds DriveFlix.exe, so the drive can mount as E:, F: or any letter, and
// loads config/driveflix.yaml.
package config

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Paths holds absolute paths for the current run. Nothing here is ever
// persisted: the database stores paths relative to Root (see Rel/Abs).
type Paths struct {
	Root       string // folder containing DriveFlix.exe (X:\DriveFlix)
	Bin        string
	ConfigDir  string
	ConfigFile string
	Data       string
	DB         string
	Images     string
	Saver      string // data saver copies (data/saver)
	Subtitles  string
	Transcode  string
	Logs       string
	Backups    string
	Tailscale  string
	Media      string
	Rips       string
	Tools      string
}

// ErrUnsafePath is returned when a relative path would escape its base folder
// or is not relative at all.
var ErrUnsafePath = errors.New("unsafe path")

// ExeDir returns the directory holding the running executable, with symlinks
// resolved.
func ExeDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("locate executable: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return filepath.Dir(exe), nil
}

// ResolveRoot picks the drive root: the --root override when given (used in
// development and tests), otherwise the executable's own folder.
func ResolveRoot(override string) (string, error) {
	if override != "" {
		abs, err := filepath.Abs(override)
		if err != nil {
			return "", fmt.Errorf("resolve --root: %w", err)
		}
		return filepath.Clean(abs), nil
	}
	return ExeDir()
}

// NewPaths builds the standard layout under root. root must be absolute.
func NewPaths(root string) Paths {
	root = filepath.Clean(root)
	data := filepath.Join(root, "data")
	cfg := filepath.Join(root, "config")
	return Paths{
		Root:       root,
		Bin:        filepath.Join(root, "bin"),
		ConfigDir:  cfg,
		ConfigFile: filepath.Join(cfg, "driveflix.yaml"),
		Data:       data,
		DB:         filepath.Join(data, "driveflix.db"),
		Images:     filepath.Join(data, "images"),
		Saver:      filepath.Join(data, "saver"),
		Subtitles:  filepath.Join(data, "subtitles"),
		Transcode:  filepath.Join(data, "transcode"),
		Logs:       filepath.Join(data, "logs"),
		Backups:    filepath.Join(data, "backups"),
		Tailscale:  filepath.Join(data, "tailscale"),
		Media:      filepath.Join(root, "Media"),
		Rips:       filepath.Join(root, "Rips"),
		Tools:      filepath.Join(root, "Tools"),
	}
}

// EnsureLayout creates the folder tree if missing. It only ever creates
// folders inside Root.
func (p Paths) EnsureLayout(c *Config) error {
	dirs := []string{
		p.Bin, p.ConfigDir, p.Data, p.Images, p.Saver, p.Subtitles, p.Transcode,
		p.Logs, p.Backups, p.Media, p.Rips, p.Tools,
	}
	if c != nil {
		for _, rel := range []string{c.Library.Movies, c.Library.Shows, c.Library.Videos} {
			if rel == "" {
				continue
			}
			abs, err := p.Abs(rel)
			if err != nil {
				return fmt.Errorf("library path %q: %w", rel, err)
			}
			dirs = append(dirs, abs)
		}
		if c.Library.Videos != "" {
			if abs, err := p.Abs(c.Library.Videos + "/Kids"); err == nil {
				dirs = append(dirs, abs)
			}
		}
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return fmt.Errorf("create %s: %w", d, err)
		}
	}
	return nil
}

// ResetTranscode wipes temporary HLS segments left from a previous run.
func (p Paths) ResetTranscode() error {
	if err := os.RemoveAll(p.Transcode); err != nil {
		return err
	}
	return os.MkdirAll(p.Transcode, 0o755)
}

// Tool returns the path of a bundled binary in bin/, adding .exe on Windows.
func (p Paths) Tool(name string) string {
	return filepath.Join(p.Bin, name+exeSuffix)
}

// Rel converts an absolute path inside Root into the portable form stored in
// the database: forward slashes, no drive letter, e.g.
// "Media/Movies/The Matrix (1999)/The Matrix (1999).mp4".
func (p Paths) Rel(abs string) (string, error) {
	rel, err := filepath.Rel(p.Root, filepath.Clean(abs))
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrUnsafePath, err)
	}
	rel = filepath.ToSlash(rel)
	if rel == ".." || strings.HasPrefix(rel, "../") {
		return "", fmt.Errorf("%w: %s is outside %s", ErrUnsafePath, abs, p.Root)
	}
	return rel, nil
}

// Abs turns a stored relative path back into an absolute path under the
// current Root, refusing anything that would escape it.
func (p Paths) Abs(rel string) (string, error) {
	return SafeJoin(p.Root, rel)
}

// SafeJoin joins an untrusted relative path onto base and guarantees the
// result stays inside base. It rejects absolute paths, drive letters
// ("E:\x", "C:x"), UNC paths ("\\server\share") and any ".." that climbs
// out of base. Both "/" and "\" are treated as separators on every OS so a
// path behaves the same on the Windows host and the Linux test runner.
func SafeJoin(base, rel string) (string, error) {
	if rel == "" {
		return filepath.Clean(base), nil
	}
	if strings.ContainsRune(rel, 0) {
		return "", fmt.Errorf("%w: NUL byte", ErrUnsafePath)
	}
	norm := strings.ReplaceAll(rel, `\`, "/")
	if strings.HasPrefix(norm, "/") {
		return "", fmt.Errorf("%w: %q is absolute", ErrUnsafePath, rel)
	}
	if hasDriveLetter(norm) {
		return "", fmt.Errorf("%w: %q has a drive letter", ErrUnsafePath, rel)
	}
	cleaned := path.Clean(norm)
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", fmt.Errorf("%w: %q escapes its folder", ErrUnsafePath, rel)
	}
	if cleaned == "." {
		return filepath.Clean(base), nil
	}
	joined := filepath.Join(base, filepath.FromSlash(cleaned))
	// Belt and braces: confirm the final path is still under base.
	r, err := filepath.Rel(base, joined)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%w: %q escapes its folder", ErrUnsafePath, rel)
	}
	return joined, nil
}

func hasDriveLetter(s string) bool {
	if len(s) < 2 || s[1] != ':' {
		return false
	}
	c := s[0]
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}
