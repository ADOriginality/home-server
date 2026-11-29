package library

import (
	"context"
	"strconv"
	"strings"
)

// Viewer is who is watching: a profile under an account. Kids profiles
// only see titles their account's rules allow.
type Viewer struct {
	Profile  int64  // watch progress and My List belong to the profile
	Account  int64  // kids rules for titles belong to the account
	Kids     bool   // a kids profile
	Maturity string // for kids profiles: little, kids, older or teen
	// DailyMinutes is a kids profile's screen time limit (0 = none).
	DailyMinutes int
}

// Maturity levels for kids profiles, from youngest up. Each includes the
// ratings of the levels before it.
var Maturities = []string{"little", "kids", "older", "teen"}

var maturityRatings = map[string][]string{
	"little": {"G", "TV-Y"},
	"kids":   {"G", "TV-Y", "TV-Y7", "TV-G"},
	"older":  {"G", "TV-Y", "TV-Y7", "TV-G", "PG", "TV-PG"},
	"teen":   {"G", "TV-Y", "TV-Y7", "TV-G", "PG", "TV-PG", "PG-13", "TV-14"},
}

// ValidMaturity reports a known maturity level.
func ValidMaturity(m string) bool {
	_, ok := maturityRatings[m]
	return ok
}

// RatingsFor lists the ratings a maturity level allows.
func RatingsFor(m string) []string {
	if r, ok := maturityRatings[m]; ok {
		return r
	}
	return maturityRatings["kids"]
}

// kidSafeExpr is a SQL expression (titles aliased t) that is true when a
// kids profile of the account at the given level may see the title: the
// account's "always allow" wins, its "always hide" blocks, otherwise
// collections in Media/Videos/Kids and titles rated for the level.
// Everything unrated stays hidden. Only numbers and fixed rating names go
// into the text, so it is safe to build without parameters.
func kidSafeExpr(account int64, maturity string) string {
	var quoted []string
	for _, r := range RatingsFor(maturity) {
		quoted = append(quoted, "'"+r+"'")
	}
	return `(CASE (SELECT k.rule FROM kids_titles k WHERE k.user_id = ` + strconv.FormatInt(account, 10) + ` AND k.title_id = t.id)
		WHEN 'allow' THEN 1 WHEN 'deny' THEN 0
		ELSE (t.kids_folder = 1 OR COALESCE(t.certification, '') IN (` + strings.Join(quoted, ", ") + `)) END)`
}

// filter is the SQL condition for titles this viewer may see.
func (v Viewer) filter() string {
	if !v.Kids {
		return "1"
	}
	return kidSafeExpr(v.Account, v.Maturity)
}

// kidsView is how the account's kids profiles see things, for the
// "Kids profiles can watch" note grown ups get on a title: the most
// grown up kids profile on the account (or the default level).
func (s *Scanner) kidsView(ctx context.Context, v Viewer) Viewer {
	if v.Kids {
		return v
	}
	k := Viewer{Account: v.Account, Kids: true, Maturity: "kids"}
	rows, err := s.DB.QueryContext(ctx, `SELECT maturity FROM profiles WHERE user_id = ? AND kids = 1`, v.Account)
	if err != nil {
		return k
	}
	defer rows.Close()
	best := -1
	for rows.Next() {
		var m string
		rows.Scan(&m)
		for i, x := range Maturities {
			if x == m && i > best {
				best, k.Maturity = i, m
			}
		}
	}
	return k
}

// KidsRule returns the account's rule for a title ("allow", "deny" or "")
// and whether its kids profiles can see it.
func (s *Scanner) KidsRule(ctx context.Context, v Viewer, titleID int64) (rule string, allowed bool, err error) {
	k := s.kidsView(ctx, v)
	err = s.DB.QueryRowContext(ctx, `SELECT COALESCE((SELECT rule FROM kids_titles WHERE user_id = ? AND title_id = t.id), ''),
		`+kidSafeExpr(k.Account, k.Maturity)+` FROM titles t WHERE t.id = ?`, v.Account, titleID).Scan(&rule, &allowed)
	return rule, allowed, err
}

// SetKidsRule sets an account's "always allow" or "always hide" for a
// title; "" goes back to the rating.
func (s *Scanner) SetKidsRule(ctx context.Context, account, titleID int64, rule string) error {
	if rule != "" && rule != "allow" && rule != "deny" {
		return errBadRule
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM titles WHERE id = ?`, titleID).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	if rule == "" {
		_, err := s.DB.ExecContext(ctx, `DELETE FROM kids_titles WHERE user_id = ? AND title_id = ?`, account, titleID)
		return err
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO kids_titles (user_id, title_id, rule) VALUES (?, ?, ?)
		ON CONFLICT (user_id, title_id) DO UPDATE SET rule = excluded.rule`, account, titleID, rule)
	return err
}

// KidSafeImage reports whether a viewer may see an image (a title's poster
// or backdrop, an episode's still, a file's frame grab). Always true for
// grown up profiles.
func (s *Scanner) KidSafeImage(ctx context.Context, v Viewer, kind string, id int64) bool {
	if !v.Kids {
		return true
	}
	var q string
	switch kind {
	case "poster", "backdrop":
		q = `SELECT ` + v.filter() + ` FROM titles t WHERE t.id = ?`
	case "still":
		q = `SELECT ` + v.filter() + ` FROM episodes e JOIN seasons se ON se.id = e.season_id
			JOIN titles t ON t.id = se.title_id WHERE e.id = ?`
	case "thumb":
		q = `SELECT ` + v.filter() + ` FROM media_files m JOIN titles t ON t.id = m.title_id WHERE m.id = ?`
	default:
		return false
	}
	var ok bool
	return s.DB.QueryRowContext(ctx, q, id).Scan(&ok) == nil && ok
}
