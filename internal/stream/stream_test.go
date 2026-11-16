package stream

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDecide(t *testing.T) {
	cases := []struct {
		f    File
		caps string
		want Mode
	}{
		{File{"Media/Movies/A/A.mp4", "h264", []string{"aac"}}, "", Direct},
		{File{"Media/Movies/A/A.m4v", "h264", []string{"aac", "ac3"}}, "", Direct},
		{File{"Media/Movies/A/A.mp4", "h264", nil}, "", Direct},
		{File{"Media/Movies/A/A.mp4", "h264", []string{"ac3"}}, "", Remux},
		{File{"Media/Movies/A/A.mp4", "h264", []string{"ac3"}}, "h264,aac,ac3", Direct},
		{File{"Media/Movies/A/A.mkv", "h264", []string{"aac"}}, "", Remux},
		{File{"Media/Movies/A/A.mkv", "mpeg2video", []string{"ac3"}}, "", Transcode},
		{File{"Media/Movies/A/A.mp4", "hevc", []string{"aac"}}, "", Transcode},
		{File{"Media/Movies/A/A.mp4", "hevc", []string{"aac"}}, "h264,hevc,aac", Direct},
		{File{"Media/Movies/A/A.avi", "mpeg4", []string{"mp3"}}, "", Transcode},
		{File{"Media/Movies/A/A.webm", "vp9", []string{"opus"}}, "", Direct},
	}
	for _, c := range cases {
		if got := Decide(c.f, ParseCaps(c.caps)); got.Mode != c.want {
			t.Errorf("%s %s %v caps=%q: got %s (%s), want %s", c.f.RelPath, c.f.VideoCodec, c.f.AudioCodecs, c.caps, got.Mode, got.Reason, c.want)
		}
	}
}

func TestSRTToVTT(t *testing.T) {
	srt := "\xef\xbb\xbf1\r\n00:00:01,500 --> 00:00:03,000\r\nHello, world\r\n\r\n2\r\n00:01:02,003 --> 00:01:04,000\r\nBye\r\n"
	got := string(SRTToVTT([]byte(srt)))
	want := "WEBVTT\n\n1\n00:00:01.500 --> 00:00:03.000\nHello, world\n\n2\n00:01:02.003 --> 00:01:04.000\nBye\n"
	if got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	latin := []byte("1\n00:00:01,000 --> 00:00:02,000\nCaf\xe9\n")
	if !strings.Contains(string(SRTToVTT(latin)), "Café") {
		t.Fatal("latin-1 not converted")
	}
}

func TestFindSidecars(t *testing.T) {
	dir := t.TempDir()
	video := filepath.Join(dir, "Up (2009).mp4")
	for _, n := range []string{"Up (2009).mp4", "Up (2009).srt", "Up (2009).en.srt", "Up (2009).es.forced.srt",
		"Up (2009).eng.sdh.vtt", "Up (2009) - Extras.srt", "Other.srt", "Up (2009).nfo"} {
		os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o644)
	}
	got := FindSidecars(video)
	if len(got) != 4 {
		t.Fatalf("got %+v", got)
	}
	byName := map[string]Sidecar{}
	for _, s := range got {
		byName[filepath.Base(s.Path)] = s
	}
	if s := byName["Up (2009).es.forced.srt"]; s.Language != "es" || !s.Forced || s.Format != "srt" {
		t.Fatalf("forced spanish: %+v", s)
	}
	if s := byName["Up (2009).eng.sdh.vtt"]; s.Language != "eng" || s.Format != "vtt" {
		t.Fatalf("english vtt: %+v", s)
	}
	if s := byName["Up (2009).srt"]; s.Language != "" {
		t.Fatalf("plain: %+v", s)
	}
	if LanguageName("eng") != "English" || LanguageName("") != "Unknown" || LanguageName("xx") != "XX" {
		t.Fatal("language names")
	}
}
