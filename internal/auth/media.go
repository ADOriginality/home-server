package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// MediaTokenTTL is how long a signed stream or download link works.
const MediaTokenTTL = 6 * time.Hour

// ErrBadMediaToken is returned for expired, tampered or foreign tokens.
var ErrBadMediaToken = errors.New("this link has expired; reopen it from DriveFlix")

// Signer creates and checks short lived signed media URLs, so <video> tags
// and download links work without exposing the session cookie, and a copied
// link stops working after a few hours.
type Signer struct {
	key []byte
	Now func() time.Time
}

// LoadOrCreateKey reads the HMAC key from file, creating a random one the
// first time. The key lives in config/ on the drive.
func LoadOrCreateKey(file string) ([]byte, error) {
	if b, err := os.ReadFile(file); err == nil {
		key, err := hex.DecodeString(strings.TrimSpace(string(b)))
		if err == nil && len(key) >= 32 {
			return key, nil
		}
		return nil, fmt.Errorf("%s is not a valid key; delete it to create a new one", file)
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if err := os.WriteFile(file, []byte(hex.EncodeToString(key)+"\n"), 0o600); err != nil {
		return nil, err
	}
	return key, nil
}

// NewSigner returns a signer using key.
func NewSigner(key []byte) *Signer { return &Signer{key: key, Now: time.Now} }

func (s *Signer) mac(userID int64, scope string, exp int64) string {
	m := hmac.New(sha256.New, s.key)
	fmt.Fprintf(m, "%d|%s|%d", userID, scope, exp)
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil)[:20])
}

// Sign returns a token binding userID to scope (for example "stream:42").
func (s *Signer) Sign(userID int64, scope string) string {
	exp := s.Now().Add(MediaTokenTTL).Unix()
	return fmt.Sprintf("%d.%d.%s", userID, exp, s.mac(userID, scope, exp))
}

// Verify checks a token for scope and returns the user it was issued to.
func (s *Signer) Verify(token, scope string) (int64, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return 0, ErrBadMediaToken
	}
	uid, err1 := strconv.ParseInt(parts[0], 10, 64)
	exp, err2 := strconv.ParseInt(parts[1], 10, 64)
	if err1 != nil || err2 != nil {
		return 0, ErrBadMediaToken
	}
	if !hmac.Equal([]byte(parts[2]), []byte(s.mac(uid, scope, exp))) {
		return 0, ErrBadMediaToken
	}
	if s.Now().Unix() >= exp {
		return 0, ErrBadMediaToken
	}
	return uid, nil
}
