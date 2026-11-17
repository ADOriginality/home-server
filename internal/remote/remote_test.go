package remote

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"tailscale.com/ipn"
)

func TestPublicHandlerHidesAdminAndSetup(t *testing.T) {
	var seen string
	h := PublicHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.RemoteAddr
		w.WriteHeader(200)
	}))
	for p, want := range map[string]int{"/api/v1/admin/users": 403, "/api/v1/admin": 403, "/api/v1/admin/titles/3/kids": 403, "/api/v1/auth/setup": 404} {
		rec := httptest.NewRecorder()
		seen = ""
		h.ServeHTTP(rec, httptest.NewRequest("POST", p, nil))
		if rec.Code != want || seen != "" {
			t.Errorf("%s reachable from the internet: %d", p, rec.Code)
		}
		if want == 403 && !strings.Contains(rec.Body.String(), "admin_not_here") {
			t.Errorf("%s: no explanation: %s", p, rec.Body)
		}
	}
	for _, p := range []string{"/", "/api/v1/auth/login", "/api/v1/titles", "/title/3"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", p, nil)
		req.RemoteAddr = "127.0.0.1:1234" // what a relayed connection might look like
		h.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Errorf("%s: %d", p, rec.Code)
		}
		if seen == "127.0.0.1:1234" {
			t.Fatal("relayed request kept a loopback address")
		}
		if rec.Header().Get("Strict-Transport-Security") == "" {
			t.Error("missing HSTS")
		}
	}
}

type fakeConn struct{ net.Conn }

func TestConnInfoFindsFunnelSource(t *testing.T) {
	src := netip.MustParseAddrPort("203.0.113.7:51000")
	fc := &ipn.FunnelConn{Conn: fakeConn{}, Src: src}
	for name, c := range map[string]net.Conn{"plain": fc, "tls": tls.Server(fc, &tls.Config{})} {
		ctx := WithConnInfo(context.Background(), c, true)
		info, ok := Info(ctx)
		if !ok || !info.Public || info.Src != "203.0.113.7:51000" {
			t.Errorf("%s: %+v", name, info)
		}
	}
	h := PublicHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.RemoteAddr != "203.0.113.7:51000" {
			t.Errorf("RemoteAddr %q", r.RemoteAddr)
		}
	}))
	req := httptest.NewRequest("GET", "/", nil).WithContext(WithConnInfo(context.Background(), fc, true))
	h.ServeHTTP(httptest.NewRecorder(), req)
}

func TestStatusBeforeStart(t *testing.T) {
	s := &Service{Hostname: "driveflix"}
	st := s.Status()
	if st.State != "off" || st.Hostname != "driveflix" || st.Enabled {
		t.Fatalf("%+v", st)
	}
	s.Stop(context.Background()) // safe when never started
}

type flakyCerts struct{ fails int }

func (f *flakyCerts) CertPair(context.Context, string) ([]byte, []byte, error) {
	if f.fails > 0 {
		f.fails--
		return nil, nil, errors.New("acme: try again")
	}
	return []byte("cert"), []byte("key"), nil
}

func TestPrefetchCertReportsProgress(t *testing.T) {
	s := &Service{Hostname: "driveflix"}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// Success on the first try.
	s.prefetchCert(ctx, &flakyCerts{}, "driveflix.x.ts.net")
	if st := s.Status(); !st.CertReady || st.CertError != "" {
		t.Fatalf("%+v", st)
	}
	// A failure is reported, and cancelling stops the retries.
	s2 := &Service{}
	done := make(chan struct{})
	go func() { s2.prefetchCert(ctx, &flakyCerts{fails: 100}, "h"); close(done) }()
	deadline := time.Now().Add(2 * time.Second)
	for s2.Status().CertError == "" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if s2.Status().CertError == "" || s2.Status().CertReady {
		t.Fatalf("%+v", s2.Status())
	}
	cancel()
	<-done
}
