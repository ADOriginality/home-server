package stream

import (
	"path"
	"strings"
)

// Mode is how a file reaches the browser.
type Mode string

const (
	// Direct: the stored file is sent as is (HTTP range requests). No CPU.
	Direct Mode = "direct"
	// Remux: video copied, audio converted to AAC, wrapped as HLS. Cheap.
	Remux Mode = "remux"
	// Transcode: video and audio re-encoded to H.264/AAC HLS.
	Transcode Mode = "transcode"
)

// Caps is what the client says it can play, e.g. from
// ?caps=h264,hevc,aac,ac3,hls.
type Caps map[string]bool

// DefaultCaps is assumed when the client sends nothing: every browser in
// docs/LAUNCH.md plays H.264 + AAC/MP3 in MP4.
var DefaultCaps = Caps{"h264": true, "aac": true, "mp3": true}

// ParseCaps reads a comma separated list.
func ParseCaps(s string) Caps {
	if strings.TrimSpace(s) == "" {
		return DefaultCaps
	}
	c := Caps{}
	for _, p := range strings.Split(strings.ToLower(s), ",") {
		if p = strings.TrimSpace(p); p != "" {
			c[p] = true
		}
	}
	return c
}

// File is the probe data the decision needs.
type File struct {
	RelPath     string
	VideoCodec  string
	AudioCodecs []string
}

// Decision is the result of Decide.
type Decision struct {
	Mode   Mode   `json:"mode"`
	Reason string `json:"reason"`
}

var directContainers = map[string]bool{".mp4": true, ".m4v": true, ".mov": true}

var videoCap = map[string]string{"h264": "h264", "hevc": "hevc", "vp9": "vp9", "av1": "av1", "vp8": "vp8"}

var audioCap = map[string]string{"aac": "aac", "mp3": "mp3", "opus": "opus", "ac3": "ac3", "eac3": "eac3", "flac": "flac"}

// Decide picks the cheapest way to play f on a client with caps.
func Decide(f File, caps Caps) Decision {
	ext := strings.ToLower(path.Ext(f.RelPath))
	vcap, knownVideo := videoCap[f.VideoCodec]
	videoOK := knownVideo && caps[vcap]
	audioOK := len(f.AudioCodecs) == 0 || caps[audioCap[f.AudioCodecs[0]]]
	if ext == ".webm" {
		videoOK = videoOK || f.VideoCodec == "vp8" || f.VideoCodec == "vp9"
		audioOK = audioOK || (len(f.AudioCodecs) > 0 && (f.AudioCodecs[0] == "opus" || f.AudioCodecs[0] == "vorbis"))
	}
	container := directContainers[ext] || ext == ".webm"

	switch {
	case container && videoOK && audioOK:
		return Decision{Direct, "plays as is"}
	case videoOK && (!audioOK || !container):
		reason := "audio needs converting"
		if audioOK {
			reason = "container needs repackaging"
		}
		return Decision{Remux, reason}
	default:
		codec := f.VideoCodec
		if codec == "" {
			codec = "unknown"
		}
		return Decision{Transcode, codec + " video needs converting for this device"}
	}
}

// ContentType returns the MIME type for direct play.
func ContentType(rel string) string {
	switch strings.ToLower(path.Ext(rel)) {
	case ".mp4", ".m4v":
		return "video/mp4"
	case ".mov":
		return "video/quicktime"
	case ".webm":
		return "video/webm"
	case ".mkv":
		return "video/x-matroska"
	case ".avi":
		return "video/x-msvideo"
	case ".ts", ".m2ts", ".mts":
		return "video/mp2t"
	default:
		return "application/octet-stream"
	}
}
