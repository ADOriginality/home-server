package api

import (
	"bytes"
	"context"
	"io"
	"math/rand"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReadAheadMatchesFile(t *testing.T) {
	data := make([]byte, 3*readAheadSize+12345)
	rand.New(rand.NewSource(1)).Read(data)
	p := filepath.Join(t.TempDir(), "v.mp4")
	os.WriteFile(p, data, 0o644)
	f, _ := os.Open(p)
	defer f.Close()
	ra := newReadAhead(f, int64(len(data)))
	defer ra.release()

	// Sequential read of everything.
	got, err := io.ReadAll(ra)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("sequential read differs: %v", err)
	}
	// Random seeks and reads, like a player jumping around.
	rng := rand.New(rand.NewSource(2))
	for i := 0; i < 300; i++ {
		off := rng.Int63n(int64(len(data)))
		n := rng.Intn(200_000) + 1
		if rng.Intn(3) == 0 { // short hop forward from the current spot
			cur, _ := ra.Seek(0, io.SeekCurrent)
			off = cur + int64(rng.Intn(5000))
			if off >= int64(len(data)) {
				off = 0
			}
		}
		if _, err := ra.Seek(off, io.SeekStart); err != nil {
			t.Fatal(err)
		}
		buf := make([]byte, n)
		m, _ := io.ReadFull(ra, buf)
		end := off + int64(m)
		if !bytes.Equal(buf[:m], data[off:end]) {
			t.Fatalf("read at %d len %d differs", off, n)
		}
	}
	if end, _ := ra.Seek(0, io.SeekEnd); end != int64(len(data)) {
		t.Fatalf("size %d", end)
	}
	if _, err := ra.Seek(-1, io.SeekStart); err == nil {
		t.Fatal("negative seek accepted")
	}
}

func TestPaceRate(t *testing.T) {
	// A 1.5 GB two hour movie: about 208 KB a second of video.
	rate, burst := paceRate(1_500_000_000, 7200)
	if rate < 600_000 || rate > 650_000 {
		t.Fatalf("rate %v", rate)
	}
	if burst < 2_400_000 || burst > 2_600_000 {
		t.Fatalf("burst %v", burst)
	}
	// A tiny data saver file still gets a usable floor.
	if rate, _ := paceRate(50_000_000, 3600); rate != paceMinBytes {
		t.Fatalf("floor %v", rate)
	}
	if rate, _ := paceRate(1000, 0); rate != 0 {
		t.Fatal("unknown length should not be paced")
	}
}

func TestPacedWriterHoldsTheRate(t *testing.T) {
	rec := httptest.NewRecorder()
	clock := time.Unix(0, 0)
	slept := time.Duration(0)
	p := newPacedWriter(rec, context.Background(), 100_000, 200_000) // 100 KB/s, 200 KB head start
	p.now = func() time.Time { return clock }
	p.last = clock
	p.sleep = func(d time.Duration) { slept += d; clock = clock.Add(d) }
	data := make([]byte, 1_200_000)
	n, err := p.Write(data)
	if err != nil || n != len(data) || rec.Body.Len() != len(data) {
		t.Fatalf("wrote %d %v", n, err)
	}
	// 200 KB free, then 1000 KB at 100 KB/s: about ten seconds.
	if slept < 9*time.Second || slept > 11*time.Second {
		t.Fatalf("slept %v, want about 10s", slept)
	}
	// A viewer who leaves stops the sending.
	ctx, cancel := context.WithCancel(context.Background())
	p2 := newPacedWriter(httptest.NewRecorder(), ctx, 1000, 0)
	p2.sleep = func(time.Duration) { cancel() }
	if _, err := p2.Write(make([]byte, 5000)); err == nil {
		t.Fatal("kept sending after the viewer left")
	}
}

func TestStreamCacheExpiresAndClears(t *testing.T) {
	c := newStreamCache()
	now := time.Now()
	c.put("k", streamGrant{abs: "/x", at: now})
	if _, ok := c.get("k", now.Add(5*time.Second)); !ok {
		t.Fatal("fresh grant missing")
	}
	if _, ok := c.get("k", now.Add(streamGrantTTL+time.Second)); ok {
		t.Fatal("old grant still used")
	}
	c.put("k", streamGrant{abs: "/x", at: now})
	c.Clear()
	if _, ok := c.get("k", now); ok {
		t.Fatal("grant survived Clear")
	}
	var none *streamCache
	none.put("k", streamGrant{})
	if _, ok := none.get("k", now); ok {
		t.Fatal("nil cache returned a grant")
	}
}
