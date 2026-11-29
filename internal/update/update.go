// Package update lets DriveFlix update itself from its GitHub releases:
// it checks for a newer build, downloads only the program file into the
// DriveFlix folder on the drive, verifies it, and swaps it in. The previous
// program is kept so a bad update can be undone automatically.
package update

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DefaultRepo is where releases are published.
const DefaultRepo = "ADOriginality/home-server"

// File names next to the running program.
const (
	newSuffix    = ".new"
	oldSuffix    = ".old"
	failedSuffix = ".failed"
)

// Status is what the admin page shows.
type Status struct {
	Supported bool   `json:"supported"` // false for development builds
	Current   string `json:"current"`
	Build     int    `json:"build"` // this program's build number (0 if unknown)
	Latest    int    `json:"latest,omitempty"`
	Available bool   `json:"available"`
	Notes     string `json:"notes,omitempty"`
	SizeBytes int64  `json:"size_bytes,omitempty"`
	CheckedAt string `json:"checked_at,omitempty"`
	Error     string `json:"error,omitempty"`
	// State is idle, checking, downloading, ready (about to restart) or failed.
	State    string  `json:"state"`
	Progress float64 `json:"progress,omitempty"`
	// RolledBack is set when the last update did not start and the
	// previous version was put back.
	RolledBack string `json:"rolled_back,omitempty"`
}

// Manager checks for and installs updates.
type Manager struct {
	Version string // e.g. "0.0.56+abc1234"
	Exe     string // full path of the running program
	Repo    string
	// APIBase is the GitHub API address (overridden in tests).
	APIBase string
	// AssetName is the release file to download.
	AssetName string
	Client    *http.Client
	Log       func(msg string, args ...any)

	mu      sync.Mutex
	st      Status
	asset   string // download URL of the program
	sumURL  string // download URL of its SHA-256
	working bool
}

var reBuild = regexp.MustCompile(`^0\.0\.(\d+)`)

// BuildNumber reads the build number out of a version like "0.0.56+abc".
func BuildNumber(version string) int {
	m := reBuild.FindStringSubmatch(version)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// TagNumber reads the build number out of a release tag like "build-56".
func TagNumber(tag string) int {
	n, err := strconv.Atoi(strings.TrimPrefix(tag, "build-"))
	if err != nil || !strings.HasPrefix(tag, "build-") {
		return 0
	}
	return n
}

// DefaultAssetName is the program file published with each release.
func DefaultAssetName() string {
	if runtime.GOOS == "windows" {
		return "DriveFlix.exe"
	}
	return "driveflix-" + runtime.GOOS + "-" + runtime.GOARCH
}

func (m *Manager) init() {
	if m.Repo == "" {
		m.Repo = DefaultRepo
	}
	if m.APIBase == "" {
		m.APIBase = "https://api.github.com"
	}
	if m.AssetName == "" {
		m.AssetName = DefaultAssetName()
	}
	if m.Client == nil {
		m.Client = &http.Client{Timeout: 0} // per request contexts set the limits
	}
	if m.st.State == "" {
		m.st.State = "idle"
	}
	m.st.Current = m.Version
	m.st.Build = BuildNumber(m.Version)
	m.st.Supported = m.st.Build > 0 && m.Exe != ""
}

func (m *Manager) logf(msg string, args ...any) {
	if m.Log != nil {
		m.Log(msg, args...)
	}
}

// Status returns the current state.
func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.init()
	return m.st
}

// NoteRollback records that the previous update was undone.
func (m *Manager) NoteRollback(msg string) {
	m.mu.Lock()
	m.init()
	m.st.RolledBack = msg
	m.mu.Unlock()
}

type release struct {
	TagName string `json:"tag_name"`
	Body    string `json:"body"`
	Assets  []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
		Size int64  `json:"size"`
	} `json:"assets"`
}

// Check asks GitHub for the latest release.
func (m *Manager) Check(ctx context.Context) Status {
	m.mu.Lock()
	m.init()
	if !m.st.Supported || m.working {
		st := m.st
		m.mu.Unlock()
		return st
	}
	m.st.State = "checking"
	m.mu.Unlock()

	rel, err := m.latest(ctx)

	m.mu.Lock()
	defer m.mu.Unlock()
	m.st.State = "idle"
	m.st.CheckedAt = time.Now().UTC().Format(time.RFC3339)
	if err != nil {
		m.st.Error = err.Error()
		m.logf("update check failed", "err", err)
		return m.st
	}
	m.st.Error = ""
	m.st.Latest = TagNumber(rel.TagName)
	m.st.Notes = releaseNotes(rel.Body)
	m.asset, m.sumURL, m.st.SizeBytes = "", "", 0
	for _, a := range rel.Assets {
		switch a.Name {
		case m.AssetName:
			m.asset, m.st.SizeBytes = a.URL, a.Size
		case m.AssetName + ".sha256":
			m.sumURL = a.URL
		}
	}
	m.st.Available = m.st.Latest > m.st.Build && m.asset != "" && m.sumURL != ""
	if m.st.Latest > m.st.Build && !m.st.Available {
		m.st.Error = "A newer version exists, but it was published without the files needed to update in place. Update by hand this once."
	}
	return m.st
}

func (m *Manager) latest(ctx context.Context) (release, error) {
	var rel release
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", m.APIBase+"/repos/"+m.Repo+"/releases/latest", nil)
	if err != nil {
		return rel, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "DriveFlix-updater")
	res, err := m.Client.Do(req)
	if err != nil {
		return rel, errors.New("Could not reach GitHub. Check the internet connection and try again.")
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return rel, errors.New("No releases were found. If the GitHub repository is private, make it public so DriveFlix can see its updates.")
	case res.StatusCode == http.StatusForbidden || res.StatusCode == http.StatusTooManyRequests:
		return rel, errors.New("GitHub is limiting requests right now. Try again in an hour.")
	case res.StatusCode != http.StatusOK:
		return rel, fmt.Errorf("GitHub answered with an error (%d). Try again later.", res.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&rel); err != nil {
		return rel, errors.New("GitHub's answer could not be read. Try again later.")
	}
	return rel, nil
}

// releaseNotes keeps the "What changed" part of a release description.
func releaseNotes(body string) string {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	if i := strings.Index(body, "## What changed"); i >= 0 {
		body = body[i:]
	}
	if i := strings.Index(body, "## Build details"); i >= 0 {
		body = body[:i]
	}
	body = strings.TrimSpace(body)
	if len(body) > 6000 {
		body = body[:6000] + "\n..."
	}
	return body
}

// Download fetches and verifies the new program, then swaps it in. When it
// returns nil the caller restarts DriveFlix (see Handoff).
func (m *Manager) Download(ctx context.Context) error {
	m.mu.Lock()
	m.init()
	if !m.st.Available || m.asset == "" {
		m.mu.Unlock()
		return errors.New("There is no update to install. Check for updates first.")
	}
	if m.working {
		m.mu.Unlock()
		return errors.New("An update is already being installed.")
	}
	m.working = true
	m.st.State, m.st.Progress, m.st.Error = "downloading", 0, ""
	asset, sumURL, size := m.asset, m.sumURL, m.st.SizeBytes
	m.mu.Unlock()

	err := m.fetchAndSwap(ctx, asset, sumURL, size)

	m.mu.Lock()
	defer m.mu.Unlock()
	m.working = false
	if err != nil {
		m.st.State, m.st.Error = "failed", err.Error()
		m.logf("update failed", "err", err)
		return err
	}
	m.st.State, m.st.Progress = "ready", 1
	return nil
}

func (m *Manager) fetchAndSwap(ctx context.Context, asset, sumURL string, size int64) error {
	want, err := m.fetchSum(ctx, sumURL)
	if err != nil {
		return err
	}
	tmp := m.Exe + newSuffix
	defer os.Remove(tmp)
	got, err := m.fetchFile(ctx, asset, tmp, size)
	if err != nil {
		return err
	}
	if got != want {
		return errors.New("The download did not match its checksum, so it was not installed. Try again.")
	}
	if err := looksRunnable(tmp); err != nil {
		return err
	}
	return Swap(m.Exe)
}

func (m *Manager) fetchSum(ctx context.Context, url string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	req.Header.Set("User-Agent", "DriveFlix-updater")
	res, err := m.Client.Do(req)
	if err != nil {
		return "", errors.New("Could not download the update. Check the internet connection and try again.")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Could not download the update (%d). Try again later.", res.StatusCode)
	}
	line, _ := bufio.NewReader(io.LimitReader(res.Body, 4096)).ReadString('\n')
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return "", errors.New("The update's checksum could not be read, so it was not installed.")
	}
	sum := strings.ToLower(fields[0])
	if len(sum) != 64 {
		return "", errors.New("The update's checksum could not be read, so it was not installed.")
	}
	if _, err := hex.DecodeString(sum); err != nil {
		return "", errors.New("The update's checksum could not be read, so it was not installed.")
	}
	return sum, nil
}

func (m *Manager) fetchFile(ctx context.Context, url, dst string, size int64) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	req.Header.Set("User-Agent", "DriveFlix-updater")
	res, err := m.Client.Do(req)
	if err != nil {
		return "", errors.New("Could not download the update. Check the internet connection and try again.")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Could not download the update (%d). Try again later.", res.StatusCode)
	}
	if size <= 0 {
		size = res.ContentLength
	}
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return "", fmt.Errorf("Could not write the update to the drive: %v", err)
	}
	h := sha256.New()
	buf := make([]byte, 256<<10)
	var done int64
	const maxSize = 200 << 20
	for {
		n, rerr := res.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				return "", fmt.Errorf("Could not write the update to the drive (is it full?): %v", werr)
			}
			h.Write(buf[:n])
			done += int64(n)
			if done > maxSize {
				f.Close()
				return "", errors.New("The update is far larger than expected, so it was not installed.")
			}
			if size > 0 {
				m.mu.Lock()
				m.st.Progress = float64(done) / float64(size)
				m.mu.Unlock()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			return "", errors.New("The download was interrupted. Try again.")
		}
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// looksRunnable is a last sanity check that the file is a program for
// this kind of computer and not, say, an error page.
func looksRunnable(p string) error {
	f, err := os.Open(p)
	if err != nil {
		return err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	head := make([]byte, 4)
	io.ReadFull(f, head)
	ok := fi.Size() > 1<<20
	if runtime.GOOS == "windows" {
		ok = ok && head[0] == 'M' && head[1] == 'Z'
	} else {
		ok = ok && string(head) == "\x7fELF"
	}
	if !ok {
		return errors.New("The download is not a DriveFlix program, so it was not installed.")
	}
	return nil
}

// Swap puts exe+".new" in place of exe, keeping the current program as
// exe+".old". A running program can be renamed on Windows, just not
// overwritten, which is why this works while DriveFlix is running.
func Swap(exe string) error {
	old := exe + oldSuffix
	os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		return fmt.Errorf("Could not set the current version aside: %v", err)
	}
	if err := os.Rename(exe+newSuffix, exe); err != nil {
		// Put things back exactly as they were.
		os.Rename(old, exe)
		return fmt.Errorf("Could not put the new version in place: %v", err)
	}
	return nil
}

// Rollback undoes Swap: the new program is set aside as exe+".failed" and
// the previous one returns.
func Rollback(exe string) error {
	old := exe + oldSuffix
	if _, err := os.Stat(old); err != nil {
		return errors.New("the previous version is no longer on the drive")
	}
	os.Remove(exe + failedSuffix)
	if err := os.Rename(exe, exe+failedSuffix); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return os.Rename(old, exe)
}

// CleanUp removes leftovers from earlier updates (best effort). The
// previous version is kept: it is the safety net for the next start.
func CleanUp(exe string) {
	os.Remove(exe + newSuffix)
	os.Remove(exe + failedSuffix)
}

// WaitHealthy polls the health address until a DriveFlix with a build
// number of at least want answers, or the time runs out.
func WaitHealthy(ctx context.Context, url string, want int, timeout time.Duration) bool {
	client := &http.Client{Timeout: 3 * time.Second}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) && ctx.Err() == nil {
		if res, err := client.Get(url); err == nil {
			var h struct {
				Version string `json:"version"`
			}
			json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&h)
			res.Body.Close()
			if res.StatusCode == http.StatusOK && BuildNumber(h.Version) >= want {
				return true
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	return false
}

// ExePath returns the running program's real path.
func ExePath() string {
	p, err := os.Executable()
	if err != nil {
		return ""
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	return p
}
