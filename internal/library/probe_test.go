package library

import (
	"errors"
	"strings"
	"testing"
)

func TestCleanProbeError(t *testing.T) {
	abs := `E:\DriveFlix\Media\Movies\Broken (2001).mp4`
	got := cleanProbeError("[mov,mp4,m4a,3gp,3g2,mj2 @ 0x55a12c2276c0] moov atom not found\n"+abs+": Invalid data found when processing input\n", abs, errors.New("exit status 1"))
	if got != "not a readable video; it may be damaged or still copying" {
		t.Errorf("got %q", got)
	}
	got = cleanProbeError("[matroska @ 0x1] something odd\n"+abs+": Unknown error occurred\n", abs, errors.New("exit status 1"))
	if strings.Contains(got, `E:\`) || strings.Contains(got, "@ 0x") || !strings.Contains(got, "Broken (2001).mp4") {
		t.Errorf("got %q", got)
	}
	if got := cleanProbeError("", abs, errors.New("exit status 1")); got != "ffprobe: exit status 1" {
		t.Errorf("got %q", got)
	}
}

func TestParseProbeSkipsCoverArtAndFlagsPictureSubs(t *testing.T) {
	out := []byte(`{"format":{"duration":"5400.5","bit_rate":"4000000"},"streams":[
		{"index":0,"codec_type":"video","codec_name":"mjpeg","disposition":{"attached_pic":1}},
		{"index":1,"codec_type":"video","codec_name":"mpeg2video","width":720,"height":480},
		{"index":2,"codec_type":"audio","codec_name":"ac3","channels":6,"tags":{"language":"eng"},"disposition":{"default":1}},
		{"index":3,"codec_type":"subtitle","codec_name":"dvd_subtitle","tags":{"language":"und"}},
		{"index":4,"codec_type":"subtitle","codec_name":"subrip","tags":{"language":"spa"},"disposition":{"forced":1}}]}`)
	r, err := ParseProbe(out)
	if err != nil {
		t.Fatal(err)
	}
	if r.VideoCodec != "mpeg2video" || r.Width != 720 || r.DurationS != 5400.5 || r.Bitrate != 4000000 {
		t.Fatalf("%+v", r)
	}
	if len(r.Audio) != 1 || r.Audio[0].Language != "eng" || !r.Audio[0].Default {
		t.Fatalf("audio %+v", r.Audio)
	}
	if len(r.Subtitles) != 2 || r.Subtitles[0].Text || r.Subtitles[0].Language != "" || !r.Subtitles[1].Text || !r.Subtitles[1].Forced {
		t.Fatalf("subs %+v", r.Subtitles)
	}
	if _, err := ParseProbe([]byte(`{"streams":[{"codec_type":"audio","codec_name":"aac"}]}`)); err == nil {
		t.Fatal("audio-only file should report no video stream")
	}
}
