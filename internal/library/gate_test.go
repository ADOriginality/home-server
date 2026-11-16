package library

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// findTool locates ffmpeg/ffprobe for tests: DRIVEFLIX_TEST_FFMPEG_DIR
// (set in CI to the bundled build), else PATH. The app itself only ever uses
// bin/ on the drive.
func findTool(t *testing.T, name string) string {
	t.Helper()
	exe := name
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if dir := os.Getenv("DRIVEFLIX_TEST_FFMPEG_DIR"); dir != "" {
		p := filepath.Join(dir, exe)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	p, err := exec.LookPath(name)
	if err != nil {
		t.Skipf("%s not available; set DRIVEFLIX_TEST_FFMPEG_DIR to run this test", name)
	}
	return p
}

// makeSamples generates small test videos once per test:
// a house format MP4 (H.264/AAC with a text subtitle) and a DVD style MKV
// (MPEG-2 video, AC3 5.1 audio), like a raw MakeMKV rip.
func makeSamples(t *testing.T, ffmpeg string) (mp4, mkv string) {
	t.Helper()
	dir := t.TempDir()
	srt := filepath.Join(dir, "subs.srt")
	os.WriteFile(srt, []byte("1\n00:00:00,000 --> 00:00:01,000\nHello\n"), 0o644)
	mp4 = filepath.Join(dir, "house.mp4")
	mkv = filepath.Join(dir, "dvd.mkv")
	run := func(args ...string) {
		cmd := exec.Command(ffmpeg, append([]string{"-hide_banner", "-loglevel", "error", "-y"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("ffmpeg %v: %v\n%s", args, err, out)
		}
	}
	run("-f", "lavfi", "-i", "testsrc=size=320x240:rate=24:duration=2",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=2",
		"-i", srt,
		"-map", "0", "-map", "1", "-map", "2",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-c:s", "mov_text", "-metadata:s:s:0", "language=eng",
		"-movflags", "+faststart", mp4)
	run("-f", "lavfi", "-i", "testsrc=size=720x480:rate=30000/1001:duration=2",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=2",
		"-map", "0", "-map", "1",
		"-c:v", "mpeg2video", "-c:a", "ac3", "-ac", "6", mkv)
	return mp4, mkv
}

func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(dst), 0o755)
	in, err := os.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		t.Fatal(err)
	}
}

func TestFFprobeReadsRealFiles(t *testing.T) {
	ffmpeg := findTool(t, "ffmpeg")
	p := FFprobe{Path: findTool(t, "ffprobe")}
	mp4, mkv := makeSamples(t, ffmpeg)

	r, err := p.Probe(context.Background(), mp4)
	if err != nil {
		t.Fatal(err)
	}
	if r.VideoCodec != "h264" || r.Width != 320 || r.Height != 240 || r.DurationS < 1.5 {
		t.Fatalf("mp4 probe %+v", r)
	}
	if len(r.Audio) != 1 || r.Audio[0].Codec != "aac" {
		t.Fatalf("mp4 audio %+v", r.Audio)
	}
	if len(r.Subtitles) != 1 || !r.Subtitles[0].Text || r.Subtitles[0].Language != "eng" {
		t.Fatalf("mp4 subs %+v", r.Subtitles)
	}

	r, err = p.Probe(context.Background(), mkv)
	if err != nil {
		t.Fatal(err)
	}
	if r.VideoCodec != "mpeg2video" || r.Width != 720 || r.Height != 480 {
		t.Fatalf("mkv probe %+v", r)
	}
	if len(r.Audio) != 1 || r.Audio[0].Codec != "ac3" || r.Audio[0].Channels != 6 {
		t.Fatalf("mkv audio %+v", r.Audio)
	}

	notVideo := filepath.Join(t.TempDir(), "fake.mp4")
	os.WriteFile(notVideo, []byte("not a video at all"), 0o644)
	if _, err := p.Probe(context.Background(), notVideo); err == nil {
		t.Fatal("expected error for a fake file")
	}
	if _, err := (FFprobe{}).Probe(context.Background(), mp4); err != ErrNoFFprobe {
		t.Fatalf("missing ffprobe: %v", err)
	}
}

// TestPhase1Gate is the gate from docs/LAUNCH.md: a folder of 20 sample
// files is scanned correctly in under 10 seconds.
func TestPhase1Gate(t *testing.T) {
	ffmpeg := findTool(t, "ffmpeg")
	ffprobe := findTool(t, "ffprobe")
	mp4, mkv := makeSamples(t, ffmpeg)

	f := newFixture(t)
	f.s.Prober = FFprobe{Path: ffprobe}

	movies := []string{
		"The Matrix (1999)/The Matrix (1999).mp4",
		"Heat (1995) [tmdbid-949]/Heat (1995).mp4",
		"Up (2009)/Up (2009).mkv",
		"Spirited Away (2001)/Spirited Away (2001).mp4",
		"Kill Bill (2003)/Kill Bill (2003) - part1.mp4",
		"Kill Bill (2003)/Kill Bill (2003) - part2.mp4",
		"The Matrix (1999)/extras/Making Of.mp4",
		"Loose Movie (2010).mkv",
	}
	shows := []string{
		"Baby Signing Time (2005)/Season 01/Baby Signing Time (2005) - S01E01.mkv",
		"Baby Signing Time (2005)/Season 01/Baby Signing Time (2005) - S01E02.mkv",
		"Baby Signing Time (2005)/Season 01/Baby Signing Time (2005) - S01E03.mkv",
		"Baby Signing Time (2005)/Season 01/Baby Signing Time (2005) - S01E04.mkv",
		"The Office (2005)/Season 01/The Office (2005) - S01E01.mp4",
		"The Office (2005)/Season 01/The Office (2005) - S01E02 - Diversity Day.mp4",
		"The Office (2005)/Season 02/The Office (2005) - S02E01-E02.mp4",
		"The Office (2005)/Season 02/3x07.mp4",
		"The Office (2005)/Specials/The Office - S00E01.mp4",
		"Planet Earth (2006)/Season 01/Planet Earth - S01E01.mkv",
		"Planet Earth (2006)/Season 01/Planet Earth - S01E02.mkv",
		"Planet Earth (2006)/Season 01/title_t00.mkv", // unplaced: no episode number
	}
	for _, m := range movies {
		src := mp4
		if filepath.Ext(m) == ".mkv" {
			src = mkv
		}
		copyFile(t, src, filepath.Join(f.paths.Media, "Movies", filepath.FromSlash(m)))
	}
	for _, s := range shows {
		src := mp4
		if filepath.Ext(s) == ".mkv" {
			src = mkv
		}
		copyFile(t, src, filepath.Join(f.paths.Media, "Shows", filepath.FromSlash(s)))
	}
	if total := len(movies) + len(shows); total != 20 {
		t.Fatalf("fixture has %d files, want 20", total)
	}

	start := time.Now()
	r, err := f.s.Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	elapsed := time.Since(start)
	t.Logf("scanned 20 files in %v: %+v", elapsed, r)
	if elapsed > 10*time.Second {
		t.Fatalf("scan took %v, gate is 10s", elapsed)
	}

	want := Result{Found: 20, Added: 20, Probed: 20, Unplaced: 1, Movies: 6, Shows: 3, Episodes: 11}
	if r.Found != want.Found || r.Added != want.Added || r.Probed != want.Probed || r.ProbeErrors != 0 ||
		r.Unplaced != want.Unplaced || r.Movies != want.Movies || r.Shows != want.Shows || r.Episodes != want.Episodes {
		t.Fatalf("got %+v\nwant %+v", r, want)
	}

	checks := []struct {
		q    string
		want int
	}{
		{`SELECT COUNT(*) FROM media_files WHERE video_codec = 'h264' AND audio_codecs LIKE '%aac%'`, 11},
		{`SELECT COUNT(*) FROM media_files WHERE video_codec = 'mpeg2video' AND audio_codecs LIKE '%ac3%'`, 9},
		{`SELECT COUNT(*) FROM media_files WHERE duration_s > 1.5`, 20},
		{`SELECT COUNT(*) FROM media_files WHERE part = 2`, 1},
		{`SELECT COUNT(*) FROM seasons s JOIN titles t ON t.id = s.title_id WHERE t.name = 'The Office'`, 4},
		{`SELECT COUNT(*) FROM titles WHERE name = 'Kill Bill'`, 1},
	}
	for _, c := range checks {
		if got := f.count(c.q); got != c.want {
			t.Errorf("%s = %d, want %d", c.q, got, c.want)
		}
	}

	// Rescan of an unchanged library touches no files.
	r2, err := f.s.Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if r2.Unchanged != 20 || r2.Probed != 0 {
		t.Fatalf("rescan %+v", r2)
	}
}

func TestThumbnailsFromVideo(t *testing.T) {
	ffmpeg := findTool(t, "ffmpeg")
	mp4, _ := makeSamples(t, ffmpeg)
	f := newFixture(t)
	f.s.Prober = FFprobe{Path: findTool(t, "ffprobe")}
	copyFile(t, mp4, filepath.Join(f.paths.Media, "Shows", "Kids Show (2005)", "Season 01", "Kids Show - S01E01.mp4"))
	os.WriteFile(filepath.Join(f.paths.Media, "Movies", "Broken (2000).mp4"), []byte("junk"), 0o644)
	if _, err := f.s.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	th := &Thumbnailer{S: f.s, FFmpeg: ffmpeg}
	made, err := th.Run(context.Background())
	if err != nil || made != 1 {
		t.Fatalf("made %d err %v", made, err)
	}
	var rel string
	f.db.QueryRow(`SELECT thumb_path FROM media_files WHERE rel_path LIKE '%S01E01%'`).Scan(&rel)
	abs, _ := f.paths.Abs(rel)
	b, err := os.ReadFile(abs)
	if err != nil || len(b) < 500 || b[0] != 0xFF || b[1] != 0xD8 {
		t.Fatalf("thumbnail is not a JPEG: %d bytes, %v", len(b), err)
	}
	// The unreadable file is skipped (no video codec), and nothing is redone.
	if made, _ := th.Run(context.Background()); made != 0 {
		t.Fatalf("second run made %d", made)
	}
	list, _ := f.s.ListTitles(context.Background(), "show")
	if len(list) != 1 || list[0].ThumbURL == "" {
		t.Fatalf("title has no thumb_url: %+v", list)
	}
	d, _ := f.s.GetTitle(context.Background(), list[0].ID)
	if d.Seasons[0].Episodes[0].Files[0].ThumbURL == "" {
		t.Fatal("episode file has no thumb_url")
	}
	// A changed file gets a new thumbnail.
	os.Chtimes(filepath.Join(f.paths.Media, "Shows", "Kids Show (2005)", "Season 01", "Kids Show - S01E01.mp4"), time.Now(), time.Now().Add(time.Hour))
	f.s.Scan(context.Background())
	if made, _ := th.Run(context.Background()); made != 1 {
		t.Fatalf("changed file not re-thumbnailed: %d", made)
	}
}
