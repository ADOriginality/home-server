package api

import (
	"context"
	"io"
	"net/http"
	"os"
	"sync"
	"time"
)

// Several people watching at once is mostly a job for the drive and the
// home upload link, so streaming is tuned for those:
//
//   - readAhead reads the drive in big chunks. Six viewers then mean a few
//     large reads a second instead of hundreds of small ones, which keeps a
//     spinning USB drive from seeking back and forth between files.
//   - pacedWriter sends video to viewers away from home only a few times
//     faster than it plays, after a head start. One person cannot fill the
//     whole upload link, and closing a video early wastes little data.
//   - streamCache remembers for a few seconds that a signed link was checked,
//     so the many small requests a player makes do not each ask the database.

const readAheadSize = 1 << 20 // 1 MB

// readAhead is an io.ReadSeeker over a file with a large read buffer.
type readAhead struct {
	f    *os.File
	buf  []byte
	r, n int   // unread bytes are buf[r:n]
	pos  int64 // file offset of buf[r]
	size int64
}

var readAheadPool = sync.Pool{New: func() any { b := make([]byte, readAheadSize); return &b }}

func newReadAhead(f *os.File, size int64) *readAhead {
	return &readAhead{f: f, buf: *(readAheadPool.Get().(*[]byte)), size: size}
}

func (b *readAhead) release() {
	buf := b.buf
	b.buf = nil
	readAheadPool.Put(&buf)
}

func (b *readAhead) Read(p []byte) (int, error) {
	if b.r == b.n {
		n, err := b.f.ReadAt(b.buf, b.pos)
		if n == 0 {
			if err == nil {
				err = io.EOF
			}
			return 0, err
		}
		b.r, b.n = 0, n
	}
	c := copy(p, b.buf[b.r:b.n])
	b.r += c
	b.pos += int64(c)
	return c, nil
}

func (b *readAhead) Seek(offset int64, whence int) (int64, error) {
	var abs int64
	switch whence {
	case io.SeekStart:
		abs = offset
	case io.SeekCurrent:
		abs = b.pos + offset
	case io.SeekEnd:
		abs = b.size + offset
	default:
		return 0, os.ErrInvalid
	}
	if abs < 0 {
		return 0, os.ErrInvalid
	}
	// A short hop forward stays inside what is already in memory.
	if d := abs - b.pos; d >= 0 && d <= int64(b.n-b.r) {
		b.r += int(d)
	} else {
		b.r, b.n = 0, 0
	}
	b.pos = abs
	return abs, nil
}

// Pacing for viewers away from home.
const (
	paceFactor   = 3.0      // times faster than the video plays
	paceBurstS   = 12.0     // seconds of video sent at full speed first
	paceMinBytes = 250_000  // never slower than 2 Mbit/s
	paceChunk    = 64 << 10 // most bytes written between pauses
)

// paceRate returns the bytes per second to send a file of this size and
// length to a remote viewer, and the head start in bytes. 0 means do not
// pace (length unknown).
func paceRate(size int64, durationS float64) (rate, burst float64) {
	if size <= 0 || durationS <= 1 {
		return 0, 0
	}
	perSecond := float64(size) / durationS
	rate = perSecond * paceFactor
	if rate < paceMinBytes {
		rate = paceMinBytes
	}
	burst = perSecond * paceBurstS
	if burst < 2*paceMinBytes {
		burst = 2 * paceMinBytes
	}
	return rate, burst
}

// pacedWriter is a token bucket in front of a response.
type pacedWriter struct {
	http.ResponseWriter
	ctx    context.Context
	rate   float64 // bytes per second
	burst  float64 // most tokens that can be saved up
	tokens float64
	last   time.Time
	sleep  func(time.Duration) // for tests
	now    func() time.Time
}

func newPacedWriter(w http.ResponseWriter, ctx context.Context, rate, burst float64) *pacedWriter {
	return &pacedWriter{ResponseWriter: w, ctx: ctx, rate: rate, burst: burst, tokens: burst,
		last: time.Now(), sleep: time.Sleep, now: time.Now}
}

func (p *pacedWriter) Write(b []byte) (int, error) {
	written := 0
	for len(b) > 0 {
		if err := p.ctx.Err(); err != nil {
			return written, err
		}
		chunk := b
		if len(chunk) > paceChunk {
			chunk = chunk[:paceChunk]
		}
		now := p.now()
		p.tokens += now.Sub(p.last).Seconds() * p.rate
		if p.tokens > p.burst {
			p.tokens = p.burst
		}
		p.last = now
		if need := float64(len(chunk)) - p.tokens; need > 0 {
			p.sleep(time.Duration(need / p.rate * float64(time.Second)))
			continue
		}
		n, err := p.ResponseWriter.Write(chunk)
		p.tokens -= float64(n)
		written += n
		if err != nil {
			return written, err
		}
		b = b[n:]
	}
	return written, nil
}

// Unwrap lets http.ResponseController reach the real writer.
func (p *pacedWriter) Unwrap() http.ResponseWriter { return p.ResponseWriter }

// streamGrant is a checked stream link: which file to send and how.
type streamGrant struct {
	abs         string
	contentType string
	size        int64
	durationS   float64
	at          time.Time
}

const streamGrantTTL = 20 * time.Second

// streamCache holds recent grants. Anything that changes who may watch
// what clears it; a grant is never kept for a profile with a time limit.
type streamCache struct {
	mu sync.Mutex
	m  map[string]streamGrant
}

func newStreamCache() *streamCache { return &streamCache{m: map[string]streamGrant{}} }

func (c *streamCache) get(key string, now time.Time) (streamGrant, bool) {
	if c == nil {
		return streamGrant{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	g, ok := c.m[key]
	if ok && now.Sub(g.at) > streamGrantTTL {
		delete(c.m, key)
		return streamGrant{}, false
	}
	return g, ok
}

func (c *streamCache) put(key string, g streamGrant) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if len(c.m) > 500 { // a handful of viewers never gets here
		c.m = map[string]streamGrant{}
	}
	c.m[key] = g
	c.mu.Unlock()
}

func (c *streamCache) drop(key string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	delete(c.m, key)
	c.mu.Unlock()
}

// Clear forgets every grant.
func (c *streamCache) Clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.m = map[string]streamGrant{}
	c.mu.Unlock()
}
