package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/adoriginality/home-server/internal/db"
)

// Roles.
const (
	RoleAdmin  = "admin"
	RoleViewer = "viewer"
)

// Brute force settings from docs/LAUNCH.md "Security".
const (
	LockThreshold   = 5                // failures within LockWindow lock the account
	LockWindow      = 15 * time.Minute //
	LockBase        = 15 * time.Minute // first lockout; doubles each repeat
	LockMax         = 24 * time.Hour
	BreakerFailures = 50 // failed logins per hour across all accounts
	BreakerPause    = time.Hour
	SessionTTL      = 30 * 24 * time.Hour // "remember this device"
	ShortSessionTTL = 12 * time.Hour      // otherwise
)

// User is an account without its password hash.
type User struct {
	ID          int64  `json:"id"`
	Username    string `json:"username"`
	Role        string `json:"role"`
	CanDownload bool   `json:"can_download"`
	Kids        bool   `json:"kids"`
	Disabled    bool   `json:"disabled"`
	CreatedAt   string `json:"created_at"`
	LockedUntil string `json:"locked_until,omitempty"`
}

// IsAdmin reports whether u has the admin role.
func (u User) IsAdmin() bool { return u.Role == RoleAdmin }

var (
	ErrInvalidCredentials = errors.New("Wrong username or password.")
	ErrNoSession          = errors.New("Please sign in.")
	ErrAdminKids          = errors.New("The admin account cannot be a kids account.")
	ErrSetupDone          = errors.New("Setup has already been completed.")
	ErrUsernameTaken      = errors.New("That username is already taken.")
	ErrBadUsername        = errors.New("Usernames are 2 to 32 letters, numbers, dots, dashes or underscores.")
	ErrNotFound           = errors.New("User not found.")
	ErrLastAdmin          = errors.New("The admin account cannot be turned off.")
)

// LockedError means the account is temporarily locked.
type LockedError struct{ Until time.Time }

func (e *LockedError) Error() string {
	return "Too many failed attempts. This account is locked until " + e.Until.Local().Format("3:04 PM") + "."
}

// RateLimitedError means this address must wait before trying again.
type RateLimitedError struct{ RetryAfter time.Duration }

func (e *RateLimitedError) Error() string {
	return fmt.Sprintf("Too many attempts from this device. Wait %d seconds and try again.", int(e.RetryAfter.Seconds())+1)
}

// DisabledError means logins are paused by the global circuit breaker.
type DisabledError struct{ Until time.Time }

func (e *DisabledError) Error() string {
	return "Sign in is paused after many failed attempts. Try again after " + e.Until.Local().Format("3:04 PM") + "."
}

// Service implements accounts and sessions on top of the database.
type Service struct {
	DB      *db.DB
	Log     *slog.Logger
	AuditTo io.Writer // data/logs/auth.log
	Now     func() time.Time

	limiter *ipLimiter
	mu      sync.Mutex
	breaker time.Time // logins disabled until
	auditMu sync.Mutex
	// loginMu makes sign ins take turns, so wrong passwords sent at the
	// same moment are each counted toward the lockout.
	loginMu sync.Mutex
	guard   guard // PIN and in app password tries
}

// NewService returns a Service with the default limits.
func NewService(d *db.DB, log *slog.Logger, audit io.Writer) *Service {
	return &Service{DB: d, Log: log, AuditTo: audit, Now: time.Now, limiter: newIPLimiter(5, time.Minute)}
}

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

func ts(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func parseTS(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}

var reUsername = regexp.MustCompile(`^[A-Za-z0-9._-]{2,32}$`)

// SetupNeeded reports whether no account exists yet.
func (s *Service) SetupNeeded(ctx context.Context) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	return n == 0, err
}

// Setup creates the first (admin) account. It fails once any user exists.
func (s *Service) Setup(ctx context.Context, username, password string) (User, error) {
	need, err := s.SetupNeeded(ctx)
	if err != nil {
		return User{}, err
	}
	if !need {
		return User{}, ErrSetupDone
	}
	return s.CreateUser(ctx, username, password, RoleAdmin, true)
}

// CreateUser adds an account after checking the username and password.
func (s *Service) CreateUser(ctx context.Context, username, password, role string, canDownload bool) (User, error) {
	username = strings.TrimSpace(username)
	if !reUsername.MatchString(username) {
		return User{}, ErrBadUsername
	}
	if role != RoleAdmin && role != RoleViewer {
		return User{}, fmt.Errorf("role must be %s or %s", RoleAdmin, RoleViewer)
	}
	if err := CheckPassword(username, password); err != nil {
		return User{}, err
	}
	hash, err := HashPassword(password)
	if err != nil {
		return User{}, err
	}
	now := ts(s.now())
	res, err := s.DB.ExecContext(ctx, `INSERT INTO users (username, password_hash, role, can_download, created_at, password_changed_at)
		VALUES (?, ?, ?, ?, ?, ?)`, username, hash, role, canDownload, now, now)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return User{}, ErrUsernameTaken
		}
		return User{}, err
	}
	id, _ := res.LastInsertId()
	// Every account starts with one grown up profile named after it.
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO profiles (user_id, name, color, created_at) VALUES (?, ?, ?, ?)`,
		id, username, id%8, now); err != nil {
		return User{}, err
	}
	return s.GetUser(ctx, id)
}

const userCols = `id, username, role, can_download, kids, disabled, created_at, COALESCE(locked_until, '')`

func scanUser(r interface{ Scan(...any) error }) (User, error) {
	var u User
	err := r.Scan(&u.ID, &u.Username, &u.Role, &u.CanDownload, &u.Kids, &u.Disabled, &u.CreatedAt, &u.LockedUntil)
	return u, err
}

// GetUser loads one account.
func (s *Service) GetUser(ctx context.Context, id int64) (User, error) {
	u, err := scanUser(s.DB.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return u, ErrNotFound
	}
	if u.LockedUntil != "" && !parseTS(u.LockedUntil).After(s.now()) {
		u.LockedUntil = ""
	}
	return u, err
}

// ListUsers returns all accounts, admin first.
func (s *Service) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+userCols+` FROM users ORDER BY role = 'admin' DESC, username`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		if u.LockedUntil != "" && !parseTS(u.LockedUntil).After(s.now()) {
			u.LockedUntil = ""
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// LoginRequest carries what the login form sends plus where it came from.
type LoginRequest struct {
	Username  string
	Password  string
	Remember  bool
	IP        string
	UserAgent string
	// Local is true for requests from this computer; they skip the global
	// circuit breaker so the owner can always get in at the PC itself.
	Local bool
}

// Login checks credentials and returns a new session token.
func (s *Service) Login(ctx context.Context, req LoginRequest) (string, User, error) {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	now := s.now()
	username := strings.TrimSpace(req.Username)

	if !req.Local {
		s.mu.Lock()
		until := s.breaker
		s.mu.Unlock()
		if now.Before(until) {
			return "", User{}, &DisabledError{Until: until}
		}
	}
	if wait := s.limiter.take(req.IP, now); wait > 0 {
		s.audit(ctx, username, req, false, "rate limited")
		return "", User{}, &RateLimitedError{RetryAfter: wait}
	}

	var (
		id                       int64
		hash, role               string
		disabled                 bool
		failed, level            int
		firstFailed, lockedUntil sql.NullString
	)
	err := s.DB.QueryRowContext(ctx, `SELECT id, password_hash, role, disabled, failed_logins, first_failed_at,
		locked_until, lock_level FROM users WHERE username = ?`, username).
		Scan(&id, &hash, &role, &disabled, &failed, &firstFailed, &lockedUntil, &level)
	if errors.Is(err, sql.ErrNoRows) {
		VerifyPassword(dummyHash, req.Password) // same work as a real check
		s.fail(ctx, username, req, "unknown user")
		return "", User{}, ErrInvalidCredentials
	}
	if err != nil {
		return "", User{}, err
	}
	if lockedUntil.Valid {
		if until := parseTS(lockedUntil.String); now.Before(until) {
			VerifyPassword(dummyHash, req.Password)
			s.audit(ctx, username, req, false, "account locked")
			return "", User{}, &LockedError{Until: until}
		}
	}
	if !VerifyPassword(hash, req.Password) {
		lockErr := s.recordFailure(ctx, id, failed, firstFailed, level, now)
		s.fail(ctx, username, req, "wrong password")
		if lockErr != nil {
			return "", User{}, lockErr
		}
		return "", User{}, ErrInvalidCredentials
	}
	if disabled {
		// Checked after the password so a guesser cannot probe which
		// accounts are disabled.
		s.audit(ctx, username, req, false, "account disabled")
		return "", User{}, ErrInvalidCredentials
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE users SET failed_logins = 0, first_failed_at = NULL,
		locked_until = NULL, lock_level = 0 WHERE id = ?`, id); err != nil {
		return "", User{}, err
	}
	token, err := s.newSession(ctx, id, req, now)
	if err != nil {
		return "", User{}, err
	}
	s.limiter.refund(req.IP) // only failed attempts count against the limit
	s.audit(ctx, username, req, true, "")
	u, err := s.GetUser(ctx, id)
	return token, u, err
}

// recordFailure counts a wrong password and locks the account when the
// threshold is reached, doubling the lock each time (capped at 24 hours).
func (s *Service) recordFailure(ctx context.Context, id int64, failed int, firstFailed sql.NullString, level int, now time.Time) error {
	if !firstFailed.Valid || now.Sub(parseTS(firstFailed.String)) > LockWindow {
		failed, firstFailed = 0, sql.NullString{String: ts(now), Valid: true}
	}
	failed++
	if failed >= LockThreshold {
		d := LockBase << level
		if d > LockMax || d <= 0 {
			d = LockMax
		}
		until := now.Add(d)
		_, err := s.DB.ExecContext(ctx, `UPDATE users SET failed_logins = 0, first_failed_at = NULL,
			locked_until = ?, lock_level = lock_level + 1 WHERE id = ?`, ts(until), id)
		if err != nil {
			return err
		}
		s.Log.Warn("account locked after failed logins", "user_id", id, "until", ts(until))
		return &LockedError{Until: until}
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE users SET failed_logins = ?, first_failed_at = ? WHERE id = ?`,
		failed, firstFailed.String, id)
	return err
}

func (s *Service) fail(ctx context.Context, username string, req LoginRequest, reason string) {
	s.audit(ctx, username, req, false, reason)
	var n int
	since := ts(s.now().Add(-time.Hour))
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM login_attempts WHERE success = 0
		AND reason IN ('unknown user', 'wrong password') AND created_at >= ?`, since).Scan(&n); err == nil && n > BreakerFailures {
		s.mu.Lock()
		if s.now().After(s.breaker) {
			s.breaker = s.now().Add(BreakerPause)
			s.Log.Warn("sign in paused: too many failed logins in the last hour", "failures", n, "until", ts(s.breaker))
		}
		s.mu.Unlock()
	}
}

// BreakerUntil returns when the global login pause ends (zero if none).
func (s *Service) BreakerUntil() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.now().After(s.breaker) {
		return time.Time{}
	}
	return s.breaker
}

// ResetBreaker lifts the global login pause (admin action).
func (s *Service) ResetBreaker() {
	s.mu.Lock()
	s.breaker = time.Time{}
	s.mu.Unlock()
}

func (s *Service) audit(ctx context.Context, username string, req LoginRequest, ok bool, reason string) {
	now := ts(s.now())
	ua := req.UserAgent
	if len(ua) > 300 {
		ua = ua[:300]
	}
	if len(username) > 64 {
		username = username[:64]
	}
	_, _ = s.DB.ExecContext(ctx, `INSERT INTO login_attempts (username, ip, user_agent, success, reason, created_at)
		VALUES (?, ?, ?, ?, NULLIF(?, ''), ?)`, username, req.IP, ua, ok, reason, now)
	if s.AuditTo != nil {
		line, _ := json.Marshal(map[string]any{"time": now, "username": username, "ip": req.IP,
			"user_agent": ua, "success": ok, "reason": reason})
		s.auditMu.Lock()
		s.AuditTo.Write(append(line, '\n'))
		s.auditMu.Unlock()
	}
}

// Attempt is one row of the login audit log.
type Attempt struct {
	Username  string `json:"username"`
	IP        string `json:"ip"`
	UserAgent string `json:"user_agent"`
	Success   bool   `json:"success"`
	Reason    string `json:"reason,omitempty"`
	CreatedAt string `json:"created_at"`
}

// RecentAttempts returns the newest login attempts.
func (s *Service) RecentAttempts(ctx context.Context, limit int) ([]Attempt, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT username, ip, COALESCE(user_agent, ''), success,
		COALESCE(reason, ''), created_at FROM login_attempts ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Attempt{}
	for rows.Next() {
		var a Attempt
		if err := rows.Scan(&a.Username, &a.IP, &a.UserAgent, &a.Success, &a.Reason, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func hashToken(tok string) string {
	sum := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(sum[:])
}

func (s *Service) newSession(ctx context.Context, userID int64, req LoginRequest, now time.Time) (string, error) {
	b := make([]byte, 32) // 256 bits
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	tok := base64.RawURLEncoding.EncodeToString(b)
	ttl := ShortSessionTTL
	if req.Remember {
		ttl = SessionTTL
	}
	ua := req.UserAgent
	if len(ua) > 300 {
		ua = ua[:300]
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO sessions (token_hash, user_id, created_at, last_seen_at, expires_at,
		remember, ip, user_agent) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		hashToken(tok), userID, ts(now), ts(now), ts(now.Add(ttl)), req.Remember, req.IP, ua)
	return tok, err
}

// SessionUser returns the user for a session token, extending the session
// (sliding expiry) at most once a minute.
func (s *Service) SessionUser(ctx context.Context, tok string) (User, error) {
	if tok == "" || len(tok) > 100 {
		return User{}, ErrNoSession
	}
	h := hashToken(tok)
	var (
		userID             int64
		lastSeen, expires  string
		remember, disabled bool
	)
	err := s.DB.QueryRowContext(ctx, `SELECT s.user_id, s.last_seen_at, s.expires_at, s.remember, u.disabled
		FROM sessions s JOIN users u ON u.id = s.user_id WHERE s.token_hash = ?`, h).
		Scan(&userID, &lastSeen, &expires, &remember, &disabled)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNoSession
	}
	if err != nil {
		return User{}, err
	}
	now := s.now()
	if disabled || !now.Before(parseTS(expires)) {
		_, _ = s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, h)
		return User{}, ErrNoSession
	}
	if now.Sub(parseTS(lastSeen)) > time.Minute {
		ttl := ShortSessionTTL
		if remember {
			ttl = SessionTTL
		}
		_, _ = s.DB.ExecContext(ctx, `UPDATE sessions SET last_seen_at = ?, expires_at = ? WHERE token_hash = ?`,
			ts(now), ts(now.Add(ttl)), h)
	}
	return s.GetUser(ctx, userID)
}

// Logout ends one session.
func (s *Service) Logout(ctx context.Context, tok string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hashToken(tok))
	return err
}

// RevokeSessions signs a user out everywhere, except keepToken if given.
func (s *Service) RevokeSessions(ctx context.Context, userID int64, keepToken string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND token_hash != ?`,
		userID, hashToken(keepToken))
	return err
}

// RevokeAll signs everyone out.
func (s *Service) RevokeAll(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessions`)
	return err
}

// ChangePassword lets a user change their own password; other sessions are
// signed out.
func (s *Service) ChangePassword(ctx context.Context, userID int64, current, next, keepToken string) error {
	var hash, username string
	if err := s.DB.QueryRowContext(ctx, `SELECT password_hash, username FROM users WHERE id = ?`, userID).
		Scan(&hash, &username); err != nil {
		return err
	}
	key := fmt.Sprintf("pw:%d", userID)
	if err := s.guard.begin(key, s.now()); err != nil {
		return err
	}
	if !VerifyPassword(hash, current) {
		return ErrInvalidCredentials
	}
	s.guard.ok(key)
	if err := s.setPassword(ctx, userID, username, next); err != nil {
		return err
	}
	return s.RevokeSessions(ctx, userID, keepToken)
}

func (s *Service) setPassword(ctx context.Context, userID int64, username, pw string) error {
	if err := CheckPassword(username, pw); err != nil {
		return err
	}
	h, err := HashPassword(pw)
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE users SET password_hash = ?, password_changed_at = ?, failed_logins = 0,
		first_failed_at = NULL, locked_until = NULL, lock_level = 0 WHERE id = ?`, h, ts(s.now()), userID)
	return err
}

// UserPatch is an admin edit; nil fields are left alone.
type UserPatch struct {
	Username    *string `json:"username"`
	Password    *string `json:"password"`
	Disabled    *bool   `json:"disabled"`
	CanDownload *bool   `json:"can_download"`
	Kids        *bool   `json:"kids"`
	Unlock      bool    `json:"unlock"`
}

// UpdateUser applies an admin edit. The admin account cannot be disabled.
func (s *Service) UpdateUser(ctx context.Context, id int64, p UserPatch) (User, error) {
	u, err := s.GetUser(ctx, id)
	if err != nil {
		return u, err
	}
	if p.Username != nil {
		name := strings.TrimSpace(*p.Username)
		if !reUsername.MatchString(name) {
			return u, ErrBadUsername
		}
		if _, err := s.DB.ExecContext(ctx, `UPDATE users SET username = ? WHERE id = ?`, name, id); err != nil {
			if strings.Contains(err.Error(), "UNIQUE") {
				return u, ErrUsernameTaken
			}
			return u, err
		}
		u.Username = name
	}
	if p.Password != nil {
		if err := s.setPassword(ctx, id, u.Username, *p.Password); err != nil {
			return u, err
		}
		if err := s.RevokeSessions(ctx, id, ""); err != nil {
			return u, err
		}
	}
	if p.Disabled != nil {
		if *p.Disabled && u.IsAdmin() {
			return u, ErrLastAdmin
		}
		if _, err := s.DB.ExecContext(ctx, `UPDATE users SET disabled = ? WHERE id = ?`, *p.Disabled, id); err != nil {
			return u, err
		}
		if *p.Disabled {
			_ = s.RevokeSessions(ctx, id, "")
		}
	}
	if p.CanDownload != nil {
		if _, err := s.DB.ExecContext(ctx, `UPDATE users SET can_download = ? WHERE id = ?`, *p.CanDownload, id); err != nil {
			return u, err
		}
	}
	if p.Kids != nil {
		if *p.Kids && u.IsAdmin() {
			return u, ErrAdminKids
		}
		if _, err := s.DB.ExecContext(ctx, `UPDATE users SET kids = ? WHERE id = ?`, *p.Kids, id); err != nil {
			return u, err
		}
	}
	if p.Unlock {
		if _, err := s.DB.ExecContext(ctx, `UPDATE users SET locked_until = NULL, failed_logins = 0,
			first_failed_at = NULL, lock_level = 0 WHERE id = ?`, id); err != nil {
			return u, err
		}
	}
	return s.GetUser(ctx, id)
}

// ipLimiter is a per address token bucket: `burst` attempts, refilled
// evenly over `per`.
type ipLimiter struct {
	mu      sync.Mutex
	burst   float64
	rate    float64 // tokens per second
	buckets map[string]*bucket
}

type bucket struct {
	tokens float64
	last   time.Time
}

func newIPLimiter(burst int, per time.Duration) *ipLimiter {
	return &ipLimiter{burst: float64(burst), rate: float64(burst) / per.Seconds(), buckets: map[string]*bucket{}}
}

// take spends one token for ip, returning how long to wait if none is left.
func (l *ipLimiter) take(ip string, now time.Time) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.buckets) > 10000 {
		for k, b := range l.buckets {
			if now.Sub(b.last) > time.Hour {
				delete(l.buckets, k)
			}
		}
	}
	b, ok := l.buckets[ip]
	if !ok {
		b = &bucket{tokens: l.burst, last: now}
		l.buckets[ip] = b
	}
	b.tokens += now.Sub(b.last).Seconds() * l.rate
	if b.tokens > l.burst {
		b.tokens = l.burst
	}
	b.last = now
	if b.tokens < 1 {
		return time.Duration((1 - b.tokens) / l.rate * float64(time.Second))
	}
	b.tokens--
	return 0
}

// refund gives back the token spent by a successful attempt.
func (l *ipLimiter) refund(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if b, ok := l.buckets[ip]; ok && b.tokens+1 <= l.burst {
		b.tokens++
	}
}
