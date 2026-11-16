package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/adoriginality/home-server/internal/remote"
)

func send(h http.Handler, method, target, remote, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	var req *http.Request
	if body != "" {
		req = httptest.NewRequest(method, target, strings.NewReader(body))
	} else {
		req = httptest.NewRequest(method, target, nil)
	}
	req.RemoteAddr = remote
	req.Header.Set("X-Requested-With", "test")
	if cookie != nil {
		req.AddCookie(cookie)
	} else {
		req.Header.Set("Cookie", "none=1") // stop the test wrapper adding the admin cookie
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestEverythingButLoginNeedsSession(t *testing.T) {
	h, _, _ := newLibraryAPI(t)
	for _, path := range []string{"/titles", "/titles/1", "/images/poster/1", "/auth/me", "/admin/users", "/admin/library", "/admin/jobs", "/admin/auth-log"} {
		if rec := send(h, "GET", path, "192.168.1.9:5000", "", nil); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s without session: %d", path, rec.Code)
		}
	}
	for _, path := range []string{"/health", "/auth/status"} {
		if rec := send(h, "GET", path, "192.168.1.9:5000", "", nil); rec.Code != 200 {
			t.Errorf("%s should be public: %d", path, rec.Code)
		}
	}
}

func TestViewerBlockedFromAdmin(t *testing.T) {
	h, _, _ := newLibraryAPI(t)
	rec := send(h, "POST", "/admin/users", local, `{"username":"family","password":"popcorn-movie-night-7"}`, nil)
	// No cookie: unauthorized. With admin cookie (test wrapper): created.
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous create: %d", rec.Code)
	}
	rec = do(h, "POST", "/admin/users", local, map[string]string{"X-Requested-With": "x"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty body: %d", rec.Code)
	}
	req := httptest.NewRequest("POST", "/admin/users", strings.NewReader(`{"username":"family","password":"popcorn-movie-night-7"}`))
	req.RemoteAddr = local
	req.Header.Set("X-Requested-With", "x")
	rw := httptest.NewRecorder()
	h.ServeHTTP(rw, req)
	if rw.Code != http.StatusCreated {
		t.Fatalf("admin create viewer: %d %s", rw.Code, rw.Body)
	}
	viewer := signIn(t, h, "family", "popcorn-movie-night-7")
	for _, path := range []string{"/admin/users", "/admin/library", "/admin/auth-log", "/admin/jobs"} {
		if rec := send(h, "GET", path, local, "", viewer); rec.Code != http.StatusForbidden {
			t.Errorf("viewer GET %s: %d", path, rec.Code)
		}
	}
	if rec := send(h, "POST", "/admin/scan", local, "", viewer); rec.Code != http.StatusForbidden {
		t.Errorf("viewer scan: %d", rec.Code)
	}
	if rec := send(h, "GET", "/titles", local, "", viewer); rec.Code != 200 {
		t.Errorf("viewer titles: %d", rec.Code)
	}
}

func TestSetupOnlyFromThisComputerAndOnce(t *testing.T) {
	h, _, _ := newLibraryAPI(t) // admin already exists
	if rec := send(h, "POST", "/auth/setup", local, `{"username":"x2","password":"another-good-pass-9"}`, nil); rec.Code != http.StatusConflict {
		t.Fatalf("setup after admin exists: %d", rec.Code)
	}
	if rec := send(h, "POST", "/auth/setup", "192.168.1.9:1", `{"username":"x2","password":"another-good-pass-9"}`, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("remote setup: %d", rec.Code)
	}
}

func TestLoginCookieFlagsAndLogout(t *testing.T) {
	h, _, _ := newLibraryAPI(t)
	rec := send(h, "POST", "/auth/login", "192.168.1.9:1", `{"username":"anthony","password":"`+adminPW+`","remember":true}`, nil)
	if rec.Code != 200 {
		t.Fatalf("login: %d %s", rec.Code, rec.Body)
	}
	var c *http.Cookie
	for _, x := range rec.Result().Cookies() {
		if x.Name == SessionCookie {
			c = x
		}
	}
	if c == nil || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.MaxAge != 30*24*3600 {
		t.Fatalf("cookie %+v", c)
	}
	if rec := send(h, "GET", "/auth/me", "192.168.1.9:1", "", c); rec.Code != 200 {
		t.Fatalf("me: %d", rec.Code)
	}
	if rec := send(h, "POST", "/auth/logout", "192.168.1.9:1", "", c); rec.Code != http.StatusNoContent {
		t.Fatalf("logout: %d", rec.Code)
	}
	if rec := send(h, "GET", "/auth/me", "192.168.1.9:1", "", c); rec.Code != http.StatusUnauthorized {
		t.Fatalf("session still valid after logout: %d", rec.Code)
	}
}

func TestLoginErrorsOverHTTP(t *testing.T) {
	h, _, _ := newLibraryAPI(t)
	bad := `{"username":"anthony","password":"wrong-wrong-wrong"}`
	var last *httptest.ResponseRecorder
	for i := 0; i < 5; i++ {
		last = send(h, "POST", "/auth/login", "10.0.0."+string(rune('1'+i))+":1", bad, nil)
	}
	if last.Code != http.StatusLocked {
		t.Fatalf("5th failure: %d %s", last.Code, last.Body)
	}
	var body struct{ Error struct{ Code, Until string } }
	json.Unmarshal(last.Body.Bytes(), &body)
	if body.Error.Code != "locked" || body.Error.Until == "" {
		t.Fatalf("lock body %s", last.Body)
	}
	// Same address, many tries: rate limited with Retry-After.
	for i := 0; i < 6; i++ {
		last = send(h, "POST", "/auth/login", "10.9.9.9:1", `{"username":"nobody","password":"x-x-x-x-x-x"}`, nil)
	}
	if last.Code != http.StatusTooManyRequests || last.Header().Get("Retry-After") == "" {
		t.Fatalf("rate limit: %d", last.Code)
	}
}

func TestStateChangesNeedXHR(t *testing.T) {
	h, _, _ := newLibraryAPI(t)
	req := httptest.NewRequest("POST", "/auth/login", strings.NewReader(`{"username":"anthony","password":"`+adminPW+`"}`))
	req.RemoteAddr = local
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross site style POST accepted: %d", rec.Code)
	}
}

func TestFunnelVisitorIsNeverLocal(t *testing.T) {
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "127.0.0.1:5"
	if !isLocal(req) {
		t.Fatal("loopback should be local")
	}
	ctx := remote.WithConnInfo(req.Context(), nil, true)
	if isLocal(req.WithContext(ctx)) {
		t.Fatal("a Funnel request must never count as this PC")
	}
}
