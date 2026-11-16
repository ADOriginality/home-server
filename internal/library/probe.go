package library

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ProbeResult is the subset of ffprobe output DriveFlix stores.
type ProbeResult struct {
	DurationS  float64         `json:"duration_s"`
	Bitrate    int64           `json:"bitrate"`
	VideoCodec string          `json:"video_codec"`
	Width      int             `json:"width"`
	Height     int             `json:"height"`
	Audio      []AudioTrack    `json:"audio"`
	Subtitles  []SubtitleTrack `json:"subtitles"`
	Raw        json.RawMessage `json:"-"`
}

type AudioTrack struct {
	Index    int    `json:"index"`
	Codec    string `json:"codec"`
	Channels int    `json:"channels"`
	Language string `json:"language,omitempty"`
	Title    string `json:"title,omitempty"`
	Default  bool   `json:"default,omitempty"`
}

type SubtitleTrack struct {
	Index    int    `json:"index"`
	Codec    string `json:"codec"`
	Language string `json:"language,omitempty"`
	Title    string `json:"title,omitempty"`
	Forced   bool   `json:"forced,omitempty"`
	Default  bool   `json:"default,omitempty"`
	// Text is false for picture based subtitles (DVD VobSub, Blu-ray PGS),
	// which browsers cannot show.
	Text bool `json:"text"`
}

// Prober runs ffprobe.
type Prober interface {
	Probe(ctx context.Context, absPath string) (*ProbeResult, error)
}

// FFprobe runs the ffprobe binary at Path.
type FFprobe struct {
	Path    string
	Timeout time.Duration
}

// ErrNoFFprobe is returned when the ffprobe binary is missing.
var ErrNoFFprobe = errors.New("ffprobe not found in the bin folder")

func (f FFprobe) Probe(ctx context.Context, absPath string) (*ProbeResult, error) {
	if f.Path == "" {
		return nil, ErrNoFFprobe
	}
	timeout := f.Timeout
	if timeout == 0 {
		timeout = 60 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, f.Path,
		"-v", "error",
		"-print_format", "json",
		"-show_format", "-show_streams",
		"--", absPath)
	hideWindow(cmd)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, ErrNoFFprobe
		}
		return nil, errors.New(cleanProbeError(stderr.String(), absPath, err))
	}
	return ParseProbe(out)
}

var reFFTag = regexp.MustCompile(`\[[^\]]*@ 0x[0-9a-f]+\]\s*`)

// cleanProbeError turns ffprobe's stderr into a short message without the
// absolute path (which includes the drive letter) or internal tags.
func cleanProbeError(stderr, absPath string, runErr error) string {
	base := absPath[strings.LastIndexAny(absPath, `/\`)+1:]
	msg := strings.ReplaceAll(stderr, absPath, base)
	msg = reFFTag.ReplaceAllString(msg, "")
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(lower, "invalid data found"), strings.Contains(lower, "moov atom not found"):
		return "not a readable video; it may be damaged or still copying"
	case strings.Contains(lower, "permission denied"):
		return "DriveFlix is not allowed to read this file"
	}
	lines := strings.FieldsFunc(msg, func(r rune) bool { return r == '\n' || r == '\r' })
	if len(lines) > 0 {
		msg = strings.TrimSpace(lines[len(lines)-1])
	} else {
		msg = runErr.Error()
	}
	if len(msg) > 200 {
		msg = msg[:200]
	}
	return "ffprobe: " + msg
}

type rawProbe struct {
	Format struct {
		Duration string `json:"duration"`
		BitRate  string `json:"bit_rate"`
	} `json:"format"`
	Streams []struct {
		Index       int               `json:"index"`
		CodecType   string            `json:"codec_type"`
		CodecName   string            `json:"codec_name"`
		Width       int               `json:"width"`
		Height      int               `json:"height"`
		Channels    int               `json:"channels"`
		Tags        map[string]string `json:"tags"`
		Disposition map[string]int    `json:"disposition"`
	} `json:"streams"`
}

// pictureSubs are subtitle codecs stored as images.
var pictureSubs = map[string]bool{
	"dvd_subtitle": true, "hdmv_pgs_subtitle": true, "dvb_subtitle": true, "xsub": true,
}

// ParseProbe decodes ffprobe's JSON output.
func ParseProbe(out []byte) (*ProbeResult, error) {
	var rp rawProbe
	if err := json.Unmarshal(out, &rp); err != nil {
		return nil, fmt.Errorf("ffprobe output: %w", err)
	}
	r := &ProbeResult{Raw: json.RawMessage(out), Audio: []AudioTrack{}, Subtitles: []SubtitleTrack{}}
	r.DurationS, _ = strconv.ParseFloat(rp.Format.Duration, 64)
	r.Bitrate, _ = strconv.ParseInt(rp.Format.BitRate, 10, 64)
	for _, s := range rp.Streams {
		lang := s.Tags["language"]
		if lang == "und" {
			lang = ""
		}
		switch s.CodecType {
		case "video":
			if r.VideoCodec != "" || s.Disposition["attached_pic"] == 1 {
				continue // keep the first real video stream, skip cover art
			}
			r.VideoCodec, r.Width, r.Height = s.CodecName, s.Width, s.Height
		case "audio":
			r.Audio = append(r.Audio, AudioTrack{
				Index: s.Index, Codec: s.CodecName, Channels: s.Channels,
				Language: lang, Title: s.Tags["title"], Default: s.Disposition["default"] == 1,
			})
		case "subtitle":
			r.Subtitles = append(r.Subtitles, SubtitleTrack{
				Index: s.Index, Codec: s.CodecName, Language: lang, Title: s.Tags["title"],
				Forced: s.Disposition["forced"] == 1, Default: s.Disposition["default"] == 1,
				Text: !pictureSubs[s.CodecName],
			})
		}
	}
	if r.VideoCodec == "" {
		return r, errors.New("no video stream found")
	}
	return r, nil
}
