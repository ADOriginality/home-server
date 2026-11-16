// Package stream decides how a file is played, serves it with HTTP range
// support, and finds or converts subtitles to WebVTT.
package stream

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// Sidecar is a subtitle file next to a video, e.g. "Up (2009).en.srt".
type Sidecar struct {
	Path     string // absolute
	Language string // "en", "eng", "" when unknown
	Forced   bool
	Format   string // "srt" or "vtt"
}

var langNames = map[string]string{
	"en": "English", "eng": "English", "es": "Spanish", "spa": "Spanish", "fr": "French", "fre": "French",
	"fra": "French", "de": "German", "ger": "German", "deu": "German", "it": "Italian", "ita": "Italian",
	"pt": "Portuguese", "por": "Portuguese", "ja": "Japanese", "jpn": "Japanese", "zh": "Chinese",
	"chi": "Chinese", "zho": "Chinese", "ko": "Korean", "kor": "Korean", "asl": "ASL",
}

// LanguageName turns a code into a label, falling back to the code itself.
func LanguageName(code string) string {
	if n, ok := langNames[strings.ToLower(code)]; ok {
		return n
	}
	if code == "" {
		return "Unknown"
	}
	return strings.ToUpper(code)
}

// FindSidecars lists .srt and .vtt files that belong to the video at abs:
// same name, optionally followed by language and "forced"/"sdh" tags.
func FindSidecars(abs string) []Sidecar {
	dir := filepath.Dir(abs)
	stem := strings.TrimSuffix(filepath.Base(abs), filepath.Ext(abs))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []Sidecar
	for _, e := range entries {
		name := e.Name()
		ext := strings.ToLower(filepath.Ext(name))
		if e.IsDir() || (ext != ".srt" && ext != ".vtt") {
			continue
		}
		base := strings.TrimSuffix(name, filepath.Ext(name))
		if !strings.EqualFold(base, stem) && !strings.HasPrefix(strings.ToLower(base), strings.ToLower(stem)+".") {
			continue
		}
		sc := Sidecar{Path: filepath.Join(dir, name), Format: ext[1:]}
		for _, tag := range strings.Split(strings.ToLower(base[len(stem):]), ".") {
			switch tag {
			case "":
			case "forced":
				sc.Forced = true
			case "sdh", "cc", "hi", "default":
			default:
				if sc.Language == "" && len(tag) <= 3 {
					sc.Language = tag
				}
			}
		}
		out = append(out, sc)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

var reSRTTime = regexp.MustCompile(`(\d{1,2}:\d{2}:\d{2}),(\d{3})`)

// SRTToVTT converts SubRip text to WebVTT. It tolerates a UTF-8 BOM,
// Windows line endings and Latin-1 files.
func SRTToVTT(srt []byte) []byte {
	srt = bytes.TrimPrefix(srt, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(srt) {
		srt = latin1ToUTF8(srt)
	}
	text := strings.ReplaceAll(string(srt), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	var b strings.Builder
	b.WriteString("WEBVTT\n\n")
	sc := bufio.NewScanner(strings.NewReader(text))
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if strings.Contains(line, "-->") {
			line = reSRTTime.ReplaceAllString(line, "$1.$2")
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return []byte(b.String())
}

func latin1ToUTF8(b []byte) []byte {
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return []byte(string(r))
}

// ReadAsVTT returns a sidecar as WebVTT.
func ReadAsVTT(sc Sidecar) ([]byte, error) {
	b, err := os.ReadFile(sc.Path)
	if err != nil {
		return nil, err
	}
	if sc.Format == "vtt" {
		return b, nil
	}
	return SRTToVTT(b), nil
}

// ExtractVTT pulls an embedded text subtitle stream out of a video with
// ffmpeg, caching the result at cachePath.
func ExtractVTT(ctx context.Context, ffmpeg, video string, streamIndex int, cachePath string) ([]byte, error) {
	if b, err := os.ReadFile(cachePath); err == nil && len(b) > 0 {
		return b, nil
	}
	if ffmpeg == "" {
		return nil, fmt.Errorf("ffmpeg not found in the bin folder")
	}
	cmd := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-loglevel", "error", "-nostdin",
		"-i", video, "-map", fmt.Sprintf("0:%d", streamIndex), "-f", "webvtt", "-")
	HideWindow(cmd)
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 200 {
			msg = msg[:200]
		}
		return nil, fmt.Errorf("subtitle extraction failed: %s", msg)
	}
	if err := os.MkdirAll(filepath.Dir(cachePath), 0o755); err == nil {
		_ = os.WriteFile(cachePath, out.Bytes(), 0o644)
	}
	return out.Bytes(), nil
}

