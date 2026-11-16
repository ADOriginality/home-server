package auth

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/adoriginality/home-server/internal/db"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }

const goodPW = "correct-giraffe-lamp-42"

func newSvc(t *testing.T) (*Service, *clock, *bytes.Buffer) {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if _, err := d.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	c := &clock{t: time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)}
	var audit bytes.Buffer
	s := NewService(d, slog.New(slog.NewTextHandler(io.Discard, nil)), &audit)
	s.Now = c.now
	return s, c, &audit
}

func login(s *Service, user, pw, ip string) (string, error) {
	tok, _, err := s.Login(context.Background(), LoginRequest{Username: user, Password: pw, IP: ip})
	return tok, err
}

func TestHashRoundTrip(t *testing.T) {
	h, err := HashPassword(goodPW)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("PHC string %q", h)
	}
	if !VerifyPassword(h, goodPW) || VerifyPassword(h, goodPW+"x") || VerifyPassword(h, "") {
		t.Fatal("verify mismatch")
	}
	h2, _ := HashPassword(goodPW)
	if h == h2 {
		t.Fatal("salt not random")
	}
	for _, bad := range []string{"", "$argon2i$v=19$m=1,t=1,p=1$a$b", "$argon2id$v=19$m=999999999,t=2,p=1$YQ$YQ", "garbage"} {
		if VerifyPassword(bad, goodPW) {
			t.Errorf("accepted malformed hash %q", bad)
		}
	}
}

func TestPasswordPolicy(t *testing.T) {
	bad := map[string]string{
		"short":    "abc12345",
		"common":   "password1234",
		"has user": "anthony-is-great",
		"one char": "aaaaaaaaaaaaaaaa",
		"too long": strings.Repeat("ab", 200),
	}
	for name, pw := range bad {
		if err := CheckPassword("anthony", pw); !errors.Is(err, ErrWeakPassword) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := CheckPassword("anthony", goodPW); err != nil {
		t.Fatal(err)
	}
}

func TestSetupOnlyOnce(t *testing.T) {
	s, _, _ := newSvc(t)
	ctx := context.Background()
	if need, _ := s.SetupNeeded(ctx); !need {
		t.Fatal("setup should be needed on an empty database")
	}
	u, err := s.Setup(ctx, "anthony", goodPW)
	if err != nil || u.Role != RoleAdmin {
		t.Fatalf("%+v %v", u, err)
	}
	if _, err := s.Setup(ctx, "intruder", goodPW+"!"); !errors.Is(err, ErrSetupDone) {
		t.Fatalf("second setup: %v", err)
	}
}

func TestLoginAndSession(t *testing.T) {
	s, c, audit := newSvc(t)
	ctx := context.Background()
	s.Setup(ctx, "anthony", goodPW)
	tok, err := login(s, "Anthony", goodPW, "1.1.1.1") // usernames ignore case
	if err != nil {
		t.Fatal(err)
	}
	u, err := s.SessionUser(ctx, tok)
	if err != nil || u.Username != "anthony" {
		t.Fatalf("%+v %v", u, err)
	}
	// Token is stored hashed.
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM sessions WHERE token_hash = ?`, tok).Scan(&n)
	if n != 0 {
		t.Fatal("raw session token stored in the database")
	}
	if !strings.Contains(audit.String(), `"success":true`) {
		t.Fatalf("audit log: %s", audit)
	}
	// Short session expires after 12 hours without use.
	c.advance(ShortSessionTTL + time.Minute)
	if _, err := s.SessionUser(ctx, tok); !errors.Is(err, ErrNoSession) {
		t.Fatalf("expired session accepted: %v", err)
	}
}

func TestSlidingRememberedSession(t *testing.T) {
	s, c, _ := newSvc(t)
	ctx := context.Background()
	s.Setup(ctx, "anthony", goodPW)
	tok, _, err := s.Login(ctx, LoginRequest{Username: "anthony", Password: goodPW, Remember: true, IP: "1.1.1.1"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ { // used every 20 days: stays alive past 30 days
		c.advance(20 * 24 * time.Hour)
		if _, err := s.SessionUser(ctx, tok); err != nil {
			t.Fatalf("day %d: %v", (i+1)*20, err)
		}
	}
	c.advance(SessionTTL + time.Minute)
	if _, err := s.SessionUser(ctx, tok); err == nil {
		t.Fatal("idle remembered session did not expire")
	}
	if err := s.Logout(ctx, tok); err != nil {
		t.Fatal(err)
	}
}

func TestWrongUserAndWrongPasswordLookAlike(t *testing.T) {
	s, _, _ := newSvc(t)
	ctx := context.Background()
	s.Setup(ctx, "anthony", goodPW)
	_, err1 := login(s, "nobody", goodPW, "1.1.1.1")
	_, err2 := login(s, "anthony", "wrong-password-123", "2.2.2.2")
	if err1 == nil || err1.Error() != err2.Error() {
		t.Fatalf("errors differ: %v / %v", err1, err2)
	}
	start := time.Now()
	login(s, "nobody2", goodPW, "3.3.3.3")
	unknown := time.Since(start)
	start = time.Now()
	login(s, "anthony", "wrong-password-456", "4.4.4.4")
	wrong := time.Since(start)
	if unknown < wrong/4 {
		t.Fatalf("unknown user answered much faster (%v vs %v)", unknown, wrong)
	}
}

func TestLockoutDoublesAndCaps(t *testing.T) {
	s, c, _ := newSvc(t)
	ctx := context.Background()
	s.Setup(ctx, "anthony", goodPW)
	fail := func(n int) error {
		var err error
		for i := 0; i < n; i++ {
			// distinct IPs so the per IP limiter does not interfere
			_, err = login(s, "anthony", "nope-nope-nope", "10.0.0."+string(rune('a'+i)))
		}
		return err
	}
	// 4 failures: not locked. 5th: locked for 15 minutes.
	if err := fail(4); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatal(err)
	}
	var le *LockedError
	if err := fail(1); !errors.As(err, &le) || le.Until.Sub(c.t) != 15*time.Minute {
		t.Fatalf("first lock: %v", err)
	}
	// Even the right password is refused while locked.
	if _, err := login(s, "anthony", goodPW, "9.9.9.9"); !errors.As(err, &le) {
		t.Fatalf("locked account accepted correct password: %v", err)
	}
	c.advance(16 * time.Minute)
	if err := fail(5); !errors.As(err, &le) || le.Until.Sub(c.t) != 30*time.Minute {
		t.Fatalf("second lock should double to 30m: %v", err)
	}
	for i := 0; i < 10; i++ {
		c.advance(25 * time.Hour)
		fail(5)
	}
	u, _ := s.GetUser(ctx, 1)
	if got := parseTS(u.LockedUntil).Sub(c.t); got != LockMax {
		t.Fatalf("lock not capped at 24h: %v", got)
	}
	// Success after the lock ends resets the doubling.
	c.advance(LockMax + time.Minute)
	if _, err := login(s, "anthony", goodPW, "8.8.8.8"); err != nil {
		t.Fatal(err)
	}
	if err := fail(5); !errors.As(err, &le) || le.Until.Sub(c.t) != 15*time.Minute {
		t.Fatalf("lock level not reset after success: %v", err)
	}
}

func TestFailuresOutsideWindowDoNotLock(t *testing.T) {
	s, c, _ := newSvc(t)
	s.Setup(context.Background(), "anthony", goodPW)
	for i := 0; i < 8; i++ {
		_, err := login(s, "anthony", "nope-nope-nope", "10.1.0."+string(rune('a'+i)))
		var le *LockedError
		if errors.As(err, &le) {
			t.Fatalf("locked after spaced failures (attempt %d)", i+1)
		}
		c.advance(4 * time.Minute) // 4 failures per 16 minutes
		if i%4 == 3 {
			c.advance(10 * time.Minute)
		}
	}
}

func TestSuccessfulLoginsDoNotUseUpRateLimit(t *testing.T) {
	s, _, _ := newSvc(t)
	s.Setup(context.Background(), "anthony", goodPW)
	for i := 0; i < 10; i++ {
		if _, err := login(s, "anthony", goodPW, "5.5.5.6"); err != nil {
			t.Fatalf("login %d: %v", i, err)
		}
	}
	// Then 5 wrong passwords from the same device lock the account.
	var err error
	for i := 0; i < 5; i++ {
		_, err = login(s, "anthony", "nope-nope-nope", "5.5.5.6")
	}
	var le *LockedError
	if !errors.As(err, &le) {
		t.Fatalf("5th wrong password: %v", err)
	}
}

func TestPerIPRateLimit(t *testing.T) {
	s, c, _ := newSvc(t)
	s.Setup(context.Background(), "anthony", goodPW)
	for i := 0; i < 5; i++ {
		login(s, "ghost", "x-x-x-x-x-x-x", "5.5.5.5")
	}
	var rl *RateLimitedError
	if _, err := login(s, "anthony", goodPW, "5.5.5.5"); !errors.As(err, &rl) {
		t.Fatalf("6th attempt in a minute allowed: %v", err)
	}
	// Another address is unaffected.
	if _, err := login(s, "anthony", goodPW, "6.6.6.6"); err != nil {
		t.Fatal(err)
	}
	c.advance(13 * time.Second) // one token refills every 12s
	if _, err := login(s, "anthony", goodPW, "5.5.5.5"); err != nil {
		t.Fatalf("after refill: %v", err)
	}
}

func TestGlobalCircuitBreaker(t *testing.T) {
	s, c, _ := newSvc(t)
	ctx := context.Background()
	s.Setup(ctx, "anthony", goodPW)
	for i := 0; i < BreakerFailures+1; i++ {
		login(s, "guess"+string(rune('a'+i%26)), "x-x-x-x-x-x-x", "7.7."+string(rune('a'+i/26))+"."+string(rune('a'+i%26)))
	}
	var de *DisabledError
	if _, err := login(s, "anthony", goodPW, "1.2.3.4"); !errors.As(err, &de) {
		t.Fatalf("breaker did not trip: %v", err)
	}
	if s.BreakerUntil().IsZero() {
		t.Fatal("BreakerUntil not set")
	}
	// The owner at the PC can still sign in.
	if _, _, err := s.Login(ctx, LoginRequest{Username: "anthony", Password: goodPW, IP: "127.0.0.1", Local: true}); err != nil {
		t.Fatalf("local login blocked by breaker: %v", err)
	}
	c.advance(BreakerPause + time.Minute)
	if _, err := login(s, "anthony", goodPW, "1.2.3.5"); err != nil {
		t.Fatalf("after pause: %v", err)
	}
}

func TestAdminUserManagement(t *testing.T) {
	s, _, _ := newSvc(t)
	ctx := context.Background()
	admin, _ := s.Setup(ctx, "anthony", goodPW)
	v, err := s.CreateUser(ctx, "family", "popcorn-movie-night-7", RoleViewer, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateUser(ctx, "FAMILY", goodPW, RoleViewer, true); !errors.Is(err, ErrUsernameTaken) {
		t.Fatalf("duplicate: %v", err)
	}
	if _, err := s.CreateUser(ctx, "bad name!", goodPW, RoleViewer, true); !errors.Is(err, ErrBadUsername) {
		t.Fatalf("bad name: %v", err)
	}
	tok, err := login(s, "family", "popcorn-movie-night-7", "1.1.1.1")
	if err != nil {
		t.Fatal(err)
	}
	// Disabling signs the viewer out and blocks new logins.
	yes := true
	if _, err := s.UpdateUser(ctx, v.ID, UserPatch{Disabled: &yes}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SessionUser(ctx, tok); err == nil {
		t.Fatal("disabled user's session still valid")
	}
	if _, err := login(s, "family", "popcorn-movie-night-7", "1.1.1.2"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("disabled login: %v", err)
	}
	// Admin cannot be disabled.
	if _, err := s.UpdateUser(ctx, admin.ID, UserPatch{Disabled: &yes}); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("admin disable: %v", err)
	}
	// Reset password and rename.
	no := false
	newPW, newName := "brand-new-popcorn-pw", "kids"
	if _, err := s.UpdateUser(ctx, v.ID, UserPatch{Disabled: &no, Password: &newPW, Username: &newName, CanDownload: &no}); err != nil {
		t.Fatal(err)
	}
	if _, err := login(s, "kids", newPW, "1.1.1.3"); err != nil {
		t.Fatal(err)
	}
	u, _ := s.GetUser(ctx, v.ID)
	if u.CanDownload {
		t.Fatal("can_download not updated")
	}
	users, _ := s.ListUsers(ctx)
	if len(users) != 2 || users[0].Role != RoleAdmin {
		t.Fatalf("users %+v", users)
	}
}

func TestChangeOwnPasswordSignsOutOthers(t *testing.T) {
	s, _, _ := newSvc(t)
	ctx := context.Background()
	u, _ := s.Setup(ctx, "anthony", goodPW)
	keep, _ := login(s, "anthony", goodPW, "1.1.1.1")
	other, _ := login(s, "anthony", goodPW, "1.1.1.2")
	if err := s.ChangePassword(ctx, u.ID, "wrong-current-pw", "another-good-pass-9", keep); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong current: %v", err)
	}
	if err := s.ChangePassword(ctx, u.ID, goodPW, "another-good-pass-9", keep); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SessionUser(ctx, keep); err != nil {
		t.Fatal("current session should survive")
	}
	if _, err := s.SessionUser(ctx, other); err == nil {
		t.Fatal("other session should be signed out")
	}
}

func TestMediaTokens(t *testing.T) {
	key, err := LoadOrCreateKey(filepath.Join(t.TempDir(), "media.key"))
	if err != nil {
		t.Fatal(err)
	}
	c := &clock{t: time.Unix(1_800_000_000, 0)}
	sg := NewSigner(key)
	sg.Now = c.now
	tok := sg.Sign(7, "stream:42")
	if uid, err := sg.Verify(tok, "stream:42"); err != nil || uid != 7 {
		t.Fatalf("%d %v", uid, err)
	}
	if _, err := sg.Verify(tok, "stream:43"); err == nil {
		t.Fatal("token valid for another file")
	}
	if _, err := sg.Verify(strings.Replace(tok, "7.", "8.", 1), "stream:42"); err == nil {
		t.Fatal("token valid for another user")
	}
	c.advance(MediaTokenTTL + time.Second)
	if _, err := sg.Verify(tok, "stream:42"); err == nil {
		t.Fatal("expired token accepted")
	}
	other := NewSigner([]byte(strings.Repeat("k", 32)))
	other.Now = c.now
	if _, err := sg.Verify(other.Sign(7, "stream:42"), "stream:42"); err == nil {
		t.Fatal("token from another key accepted")
	}
}
