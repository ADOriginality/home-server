package auth

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// MaxProfiles is how many people can share one sign in.
const MaxProfiles = 6

// Profile is one person watching under an account: their own progress,
// My List and, for kids, what they are allowed to see.
type Profile struct {
	ID       int64  `json:"id"`
	UserID   int64  `json:"-"`
	Name     string `json:"name"`
	Kids     bool   `json:"kids"`
	Maturity string `json:"maturity"`
	Color    int    `json:"color"`
	Locked   bool   `json:"locked"` // has a PIN
	// DailyMinutes is a kids profile's screen time limit per day; 0 = none.
	DailyMinutes int `json:"daily_minutes"`
}

var (
	ErrProfileName   = errors.New("Profile names are 1 to 20 characters.")
	ErrProfileTaken  = errors.New("There is already a profile with that name.")
	ErrProfileLimit  = errors.New("An account can have up to 6 profiles.")
	ErrLastGrownUp   = errors.New("Keep at least one grown up profile, so someone can manage the kids profiles.")
	ErrBadPIN        = errors.New("A PIN is 4 digits.")
	ErrWrongPIN      = errors.New("That PIN is not right.")
	ErrNeedPassword  = errors.New("Enter the account password to leave a kids profile.")
	ErrWrongPassword = errors.New("That password is not right.")
	ErrNotGrownUp    = errors.New("Only a grown up profile can change profiles.")
	ErrBadMaturity   = errors.New("Choose a maturity level.")
	ErrBadLimit      = errors.New("A daily limit is 0 (none) to 1440 minutes.")
)

var rePIN = regexp.MustCompile(`^[0-9]{4}$`)

var maturities = map[string]bool{"little": true, "kids": true, "older": true, "teen": true}

const profileCols = `id, user_id, name, kids, maturity, color, pin_hash IS NOT NULL, daily_minutes`

func scanProfile(r interface{ Scan(...any) error }) (Profile, error) {
	var p Profile
	err := r.Scan(&p.ID, &p.UserID, &p.Name, &p.Kids, &p.Maturity, &p.Color, &p.Locked, &p.DailyMinutes)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

// Profiles lists an account's profiles, grown ups first.
func (s *Service) Profiles(ctx context.Context, userID int64) ([]Profile, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+profileCols+` FROM profiles WHERE user_id = ? ORDER BY kids, id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Profile{}
	for rows.Next() {
		p, err := scanProfile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetProfile loads one profile.
func (s *Service) GetProfile(ctx context.Context, id int64) (Profile, error) {
	return scanProfile(s.DB.QueryRowContext(ctx, `SELECT `+profileCols+` FROM profiles WHERE id = ?`, id))
}

func cleanProfileName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" || utf8.RuneCountInString(name) > 20 {
		return "", ErrProfileName
	}
	return name, nil
}

// CreateProfile adds a profile to an account.
func (s *Service) CreateProfile(ctx context.Context, userID int64, name string, kids bool, maturity string, color int) (Profile, error) {
	name, err := cleanProfileName(name)
	if err != nil {
		return Profile{}, err
	}
	if maturity == "" {
		maturity = "kids"
	}
	if !maturities[maturity] {
		return Profile{}, ErrBadMaturity
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM profiles WHERE user_id = ?`, userID).Scan(&n); err != nil {
		return Profile{}, err
	}
	if n >= MaxProfiles {
		return Profile{}, ErrProfileLimit
	}
	if color < 0 {
		// The first color nobody on the account has yet.
		used := map[int]bool{}
		rows, err := s.DB.QueryContext(ctx, `SELECT color FROM profiles WHERE user_id = ?`, userID)
		if err == nil {
			for rows.Next() {
				var c int
				rows.Scan(&c)
				used[c] = true
			}
			rows.Close()
		}
		color = 0
		for used[color] && color < 7 {
			color++
		}
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO profiles (user_id, name, kids, maturity, color, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		userID, name, kids, maturity, color%8, ts(s.now()))
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return Profile{}, ErrProfileTaken
		}
		return Profile{}, err
	}
	id, _ := res.LastInsertId()
	return s.GetProfile(ctx, id)
}

// ProfilePatch changes a profile; nil fields stay. PIN "" removes the lock.
type ProfilePatch struct {
	Name     *string `json:"name"`
	Kids     *bool   `json:"kids"`
	Maturity *string `json:"maturity"`
	Color    *int    `json:"color"`
	PIN      *string `json:"pin"`
	// DailyMinutes sets a kids profile's daily screen time (0 = no limit).
	DailyMinutes *int `json:"daily_minutes"`
}

// UpdateProfile edits one of an account's profiles.
func (s *Service) UpdateProfile(ctx context.Context, userID, id int64, p ProfilePatch) (Profile, error) {
	cur, err := s.GetProfile(ctx, id)
	if err != nil || cur.UserID != userID {
		return Profile{}, ErrNotFound
	}
	if p.Name != nil {
		name, err := cleanProfileName(*p.Name)
		if err != nil {
			return cur, err
		}
		if _, err := s.DB.ExecContext(ctx, `UPDATE profiles SET name = ? WHERE id = ?`, name, id); err != nil {
			if strings.Contains(err.Error(), "UNIQUE") {
				return cur, ErrProfileTaken
			}
			return cur, err
		}
	}
	if p.Kids != nil && *p.Kids != cur.Kids {
		if *p.Kids {
			if err := s.keepGrownUp(ctx, userID, id); err != nil {
				return cur, err
			}
		}
		// Kids profiles never keep a PIN: grown ups lock their own.
		if _, err := s.DB.ExecContext(ctx, `UPDATE profiles SET kids = ?, pin_hash = CASE WHEN ? THEN NULL ELSE pin_hash END WHERE id = ?`,
			*p.Kids, *p.Kids, id); err != nil {
			return cur, err
		}
	}
	if p.Maturity != nil {
		if !maturities[*p.Maturity] {
			return cur, ErrBadMaturity
		}
		if _, err := s.DB.ExecContext(ctx, `UPDATE profiles SET maturity = ? WHERE id = ?`, *p.Maturity, id); err != nil {
			return cur, err
		}
	}
	if p.Color != nil {
		if _, err := s.DB.ExecContext(ctx, `UPDATE profiles SET color = ? WHERE id = ?`, ((*p.Color%8)+8)%8, id); err != nil {
			return cur, err
		}
	}
	if p.DailyMinutes != nil {
		if *p.DailyMinutes < 0 || *p.DailyMinutes > 24*60 {
			return cur, ErrBadLimit
		}
		if _, err := s.DB.ExecContext(ctx, `UPDATE profiles SET daily_minutes = ? WHERE id = ?`, *p.DailyMinutes, id); err != nil {
			return cur, err
		}
	}
	if p.PIN != nil {
		var hash any
		if *p.PIN != "" {
			if !rePIN.MatchString(*p.PIN) {
				return cur, ErrBadPIN
			}
			h, err := HashPassword(*p.PIN)
			if err != nil {
				return cur, err
			}
			hash = h
		}
		if _, err := s.DB.ExecContext(ctx, `UPDATE profiles SET pin_hash = ? WHERE id = ? AND kids = 0`, hash, id); err != nil {
			return cur, err
		}
	}
	return s.GetProfile(ctx, id)
}

// keepGrownUp refuses to remove (or make kids) the last grown up profile.
func (s *Service) keepGrownUp(ctx context.Context, userID, id int64) error {
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM profiles WHERE user_id = ? AND kids = 0 AND id != ?`, userID, id).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return ErrLastGrownUp
	}
	return nil
}

// DeleteProfile removes a profile with its progress and My List.
func (s *Service) DeleteProfile(ctx context.Context, userID, id int64) error {
	cur, err := s.GetProfile(ctx, id)
	if err != nil || cur.UserID != userID {
		return ErrNotFound
	}
	if !cur.Kids {
		if err := s.keepGrownUp(ctx, userID, id); err != nil {
			return err
		}
	}
	_, err = s.DB.ExecContext(ctx, `DELETE FROM profiles WHERE id = ?`, id)
	return err
}

// SessionProfile returns the profile a signed in device is watching as.
func (s *Service) SessionProfile(ctx context.Context, tok string) (Profile, bool) {
	var id sql.NullInt64
	if err := s.DB.QueryRowContext(ctx, `SELECT profile_id FROM sessions WHERE token_hash = ?`, hashToken(tok)).Scan(&id); err != nil || !id.Valid {
		return Profile{}, false
	}
	p, err := s.GetProfile(ctx, id.Int64)
	return p, err == nil
}

// SelectProfile switches a signed in device to a profile. A locked
// profile needs its PIN. Leaving a kids profile for a grown up one needs
// the account password, so kids cannot wander into grown up profiles.
func (s *Service) SelectProfile(ctx context.Context, tok string, u User, profileID int64, pin, password string) (Profile, error) {
	target, err := s.GetProfile(ctx, profileID)
	if err != nil || target.UserID != u.ID {
		return Profile{}, ErrNotFound
	}
	cur, hasCur := s.SessionProfile(ctx, tok)
	switch {
	case target.Locked && cur.ID != target.ID:
		var h string
		if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(pin_hash, '') FROM profiles WHERE id = ?`, target.ID).Scan(&h); err != nil {
			return Profile{}, err
		}
		if pin == "" {
			return Profile{}, ErrWrongPIN
		}
		if !VerifyPassword(h, pin) {
			time.Sleep(400 * time.Millisecond) // slow down guessing
			return Profile{}, ErrWrongPIN
		}
	case hasCur && cur.Kids && !target.Kids:
		if password == "" {
			return Profile{}, ErrNeedPassword
		}
		var h string
		if err := s.DB.QueryRowContext(ctx, `SELECT password_hash FROM users WHERE id = ?`, u.ID).Scan(&h); err != nil {
			return Profile{}, err
		}
		if !VerifyPassword(h, password) {
			time.Sleep(400 * time.Millisecond)
			return Profile{}, ErrWrongPassword
		}
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE sessions SET profile_id = ? WHERE token_hash = ?`, target.ID, hashToken(tok)); err != nil {
		return Profile{}, err
	}
	return target, nil
}

// CanManageProfiles reports whether this device may add, change or remove
// profiles: when it is watching as a grown up, or has just signed in and
// not picked anyone yet.
func (s *Service) CanManageProfiles(ctx context.Context, tok string) bool {
	cur, ok := s.SessionProfile(ctx, tok)
	return !ok || !cur.Kids
}

// Device is one place an account is signed in.
type Device struct {
	ID        string `json:"id"` // short, safe to show
	Profile   string `json:"profile,omitempty"`
	IP        string `json:"ip,omitempty"`
	UserAgent string `json:"user_agent,omitempty"`
	CreatedAt string `json:"created_at"`
	LastSeen  string `json:"last_seen_at"`
	Current   bool   `json:"current"`
}

// Devices lists where an account is signed in, most recent first.
func (s *Service) Devices(ctx context.Context, userID int64, currentTok string) ([]Device, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT s.token_hash, COALESCE(p.name, ''), COALESCE(s.ip, ''), COALESCE(s.user_agent, ''),
			s.created_at, s.last_seen_at
		FROM sessions s LEFT JOIN profiles p ON p.id = s.profile_id
		WHERE s.user_id = ? AND s.expires_at > ? ORDER BY s.last_seen_at DESC`, userID, ts(s.now()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cur := hashToken(currentTok)
	out := []Device{}
	for rows.Next() {
		var d Device
		var h string
		if err := rows.Scan(&h, &d.Profile, &d.IP, &d.UserAgent, &d.CreatedAt, &d.LastSeen); err != nil {
			return nil, err
		}
		d.ID, d.Current = deviceID(h), h == cur
		out = append(out, d)
	}
	return out, rows.Err()
}

// deviceID is a short name for a session that does not reveal its token.
func deviceID(tokenHash string) string {
	if len(tokenHash) > 12 {
		return tokenHash[:12]
	}
	return tokenHash
}

// SignOutDevice ends one of an account's sessions by its device id.
func (s *Service) SignOutDevice(ctx context.Context, userID int64, id string) error {
	if len(id) != 12 {
		return ErrNotFound
	}
	res, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND substr(token_hash, 1, 12) = ?`, userID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
