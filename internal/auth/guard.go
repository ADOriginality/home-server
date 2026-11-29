package auth

import (
	"fmt"
	"sync"
	"time"
)

// Guessing limits for profile PINs and for the account password when it
// is asked for inside the app (leaving a kids profile, changing the
// password). Five wrong tries lock that door for five minutes, doubling
// up to an hour. Tries are counted before they are checked, so sending
// many at once does not get around it.
const (
	guardTries = 5
	guardBase  = 5 * time.Minute
	guardMax   = time.Hour
)

// TooManyTriesError says when another try is allowed.
type TooManyTriesError struct{ Until time.Time }

func (e *TooManyTriesError) Error() string {
	mins := int(time.Until(e.Until).Minutes()) + 1
	if mins < 1 {
		mins = 1
	}
	return fmt.Sprintf("Too many wrong tries. Try again in %d minutes.", mins)
}

type guardState struct {
	fails int
	level int
	until time.Time
}

type guard struct {
	mu sync.Mutex
	m  map[string]*guardState
}

// begin counts a try. It refuses while the door is locked.
func (g *guard) begin(key string, now time.Time) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.m == nil {
		g.m = map[string]*guardState{}
	}
	st := g.m[key]
	if st == nil {
		st = &guardState{}
		g.m[key] = st
	}
	if now.Before(st.until) {
		return &TooManyTriesError{Until: st.until}
	}
	st.fails++
	if st.fails > guardTries {
		d := guardBase << st.level
		if d > guardMax || d <= 0 {
			d = guardMax
		}
		st.until, st.fails = now.Add(d), 0
		st.level++
		return &TooManyTriesError{Until: st.until}
	}
	return nil
}

// ok forgets the tries after a right answer.
func (g *guard) ok(key string) {
	g.mu.Lock()
	delete(g.m, key)
	g.mu.Unlock()
}
