package stream

import (
	"context"
	"os/exec"
	"time"
)

// Encoder is an H.264 encoder ffmpeg can use on this PC.
type Encoder struct {
	Name string `json:"name"` // ffmpeg codec name
	Kind string `json:"kind"` // nvidia, intel, amd, cpu
}

// CPUEncoder is the software fallback that works everywhere.
var CPUEncoder = Encoder{Name: "libx264", Kind: "cpu"}

var hwEncoders = []Encoder{
	{Name: "h264_nvenc", Kind: "nvidia"},
	{Name: "h264_qsv", Kind: "intel"},
	{Name: "h264_amf", Kind: "amd"},
}

// DetectEncoder tries a 1 second test encode with each GPU encoder and
// returns the first that works, else libx264. The drive moves between
// PCs, so this runs at every start.
func DetectEncoder(ctx context.Context, ffmpeg string) Encoder {
	if ffmpeg == "" {
		return CPUEncoder
	}
	for _, e := range hwEncoders {
		tctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		cmd := exec.CommandContext(tctx, ffmpeg, "-hide_banner", "-loglevel", "error", "-nostdin",
			"-f", "lavfi", "-i", "color=c=black:s=640x360:r=30:d=1", "-pix_fmt", "yuv420p",
			"-c:v", e.Name, "-f", "null", "-")
		HideWindow(cmd)
		err := cmd.Run()
		cancel()
		if err == nil {
			return e
		}
	}
	return CPUEncoder
}

// videoArgs returns encoder settings for a target bitrate (kbps). 0 means
// "original quality".
func (e Encoder) videoArgs(kbps int) []string {
	switch e.Kind {
	case "nvidia":
		a := []string{"-c:v", "h264_nvenc", "-preset", "p4", "-profile:v", "high"}
		if kbps > 0 {
			return append(a, "-b:v", itoa(kbps)+"k", "-maxrate", itoa(kbps*3/2)+"k", "-bufsize", itoa(kbps*2)+"k")
		}
		return append(a, "-rc", "vbr", "-cq", "21")
	case "intel":
		a := []string{"-c:v", "h264_qsv", "-preset", "faster", "-profile:v", "high"}
		if kbps > 0 {
			return append(a, "-b:v", itoa(kbps)+"k", "-maxrate", itoa(kbps*3/2)+"k")
		}
		return append(a, "-global_quality", "21")
	case "amd":
		a := []string{"-c:v", "h264_amf", "-quality", "speed", "-profile:v", "high"}
		if kbps > 0 {
			return append(a, "-b:v", itoa(kbps)+"k", "-maxrate", itoa(kbps*3/2)+"k")
		}
		return append(a, "-rc", "cqp", "-qp_i", "21", "-qp_p", "23")
	default:
		a := []string{"-c:v", "libx264", "-preset", "veryfast", "-profile:v", "high", "-pix_fmt", "yuv420p"}
		if kbps > 0 {
			return append(a, "-b:v", itoa(kbps)+"k", "-maxrate", itoa(kbps*3/2)+"k", "-bufsize", itoa(kbps*2)+"k")
		}
		return append(a, "-crf", "21", "-maxrate", "8000k", "-bufsize", "12000k")
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
