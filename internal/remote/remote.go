// Package remote publishes DriveFlix to the internet with an embedded
// Tailscale node (tsnet) and Tailscale Funnel: viewers open
// https://<hostname>.<tailnet>.ts.net in any browser with no app, no router
// changes and nothing installed on the PC. Its state lives in
// data/tailscale on the drive, so the address follows the drive.
//
// Two listeners:
//   - Funnel (public internet, HTTPS on 443): the player only. Admin pages
//     and first run setup are not reachable there.
//   - Tailnet (your own Tailscale devices, HTTP on port 80 inside the
//     encrypted tailnet): everything, including admin.
package remote

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"tailscale.com/ipn"
	"tailscale.com/tsnet"
)

// Status is shown on the admin dashboard.
type Status struct {
	Enabled    bool   `json:"enabled"`
	State      string `json:"state"` // off, starting, needs_login, running, error
	Hostname   string `json:"hostname"`
	PublicURL  string `json:"public_url,omitempty"`
	TailnetURL string `json:"tailnet_url,omitempty"`
	LoginURL   string `json:"login_url,omitempty"`
	Error      string `json:"error,omitempty"`
	FunnelOK   bool   `json:"funnel_ok"`
	// CertReady is true once the HTTPS certificate for the public address
	// has been issued; until then phones may show a secure connection error.
	CertReady bool   `json:"cert_ready"`
	CertError string `json:"cert_error,omitempty"`
}

// Service runs the embedded Tailscale node.
type Service struct {
	Dir      string // data/tailscale
	Hostname string
	AuthKey  string
	Log      *slog.Logger
	// Public serves internet (Funnel) visitors; Full serves tailnet devices.
	Public http.Handler
	Full   http.Handler

	mu      sync.Mutex
	status  Status
	srv     *tsnet.Server
	servers []*http.Server
	cancel  context.CancelFunc
}

// Status returns a snapshot of the current state.
func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.status
	if st.State == "" {
		st.State = "off"
	}
	st.Hostname = s.Hostname
	return st
}

func (s *Service) set(fn func(*Status)) {
	s.mu.Lock()
	fn(&s.status)
	s.mu.Unlock()
}

// Start brings the node up in the background. It returns immediately;
// progress shows in Status.
func (s *Service) Start(ctx context.Context) {
	s.mu.Lock()
	if s.cancel != nil {
		s.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	s.status = Status{Enabled: true, State: "starting"}
	s.mu.Unlock()
	go s.run(ctx)
}

func (s *Service) logf(level slog.Level) func(string, ...any) {
	return func(format string, args ...any) {
		if s.Log != nil {
			s.Log.Log(context.Background(), level, "tailscale: "+strings.TrimSpace(fmt.Sprintf(format, args...)))
		}
	}
}

func (s *Service) run(ctx context.Context) {
	// Keep Tailscale's own diagnostic logs on the drive instead of
	// uploading them to Tailscale.
	os.Setenv("TS_NO_LOGS_NO_SUPPORT", "true")
	srv := &tsnet.Server{
		Dir:      s.Dir,
		Hostname: s.Hostname,
		AuthKey:  s.AuthKey,
		Logf:     s.logf(slog.LevelDebug - 4), // very chatty; only at debug-4
		UserLogf: s.logf(slog.LevelInfo),
	}
	s.mu.Lock()
	s.srv = srv
	s.mu.Unlock()

	if err := srv.Start(); err != nil {
		s.fail(err)
		return
	}
	// Wait until the node is running, reporting a login link if it needs one.
	lc, err := srv.LocalClient()
	if err != nil {
		s.fail(err)
		return
	}
	for {
		st, err := lc.Status(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			s.fail(err)
			return
		}
		if st.BackendState == ipn.Running.String() {
			break
		}
		if st.BackendState == ipn.NeedsLogin.String() || st.AuthURL != "" {
			s.set(func(x *Status) { x.State, x.LoginURL = "needs_login", st.AuthURL })
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}

	domains := srv.CertDomains()
	if len(domains) == 0 {
		s.fail(errors.New("HTTPS certificates are not enabled for your tailnet; turn on MagicDNS and HTTPS in the Tailscale admin console"))
		return
	}
	host := domains[0]
	s.set(func(x *Status) {
		x.State, x.LoginURL = "running", ""
		x.TailnetURL = "http://" + strings.SplitN(host, ".", 2)[0]
	})

	// Tailnet listener: full app including admin, for your own devices.
	if ln, err := srv.Listen("tcp", ":80"); err == nil {
		s.serve(ln, s.Full, false)
	} else {
		s.logf(slog.LevelWarn)("tailnet listener: %v", err)
	}

	// Get the HTTPS certificate now, so the first visitor does not wait
	// (or see a secure connection error) while it is issued.
	go s.prefetchCert(ctx, lc, host)

	// Public listener: Funnel on 443, internet only. If Funnel is not
	// allowed yet (tailnet policy), keep trying every minute, so fixing the
	// policy in the Tailscale console is enough.
	for {
		ln, err := srv.ListenFunnel("tcp", ":443", tsnet.FunnelOnly())
		if err == nil {
			s.serve(ln, s.Public, true)
			s.set(func(x *Status) { x.FunnelOK, x.PublicURL, x.Error = true, "https://"+host, "" })
			s.logf(slog.LevelInfo)("DriveFlix is on the internet at https://%s", host)
			return
		}
		s.set(func(x *Status) {
			x.Error = "Funnel is not allowed for this device yet: " + err.Error() +
				" In the Tailscale admin console, allow Funnel in the access controls (nodeAttrs \"funnel\"). DriveFlix tries again every minute."
		})
		s.logf(slog.LevelWarn)("funnel: %v", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
	}
}

// certFetcher is the part of the Tailscale local client used for certificates.
type certFetcher interface {
	CertPair(ctx context.Context, domain string) (certPEM, keyPEM []byte, err error)
}

// prefetchCert asks Tailscale for the site's HTTPS certificate, retrying
// until it succeeds, and reports progress in Status.
func (s *Service) prefetchCert(ctx context.Context, lc certFetcher, host string) {
	s.set(func(x *Status) { x.CertReady, x.CertError = false, "" })
	for attempt := 0; ; attempt++ {
		cctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
		_, _, err := lc.CertPair(cctx, host)
		cancel()
		if err == nil {
			s.set(func(x *Status) { x.CertReady, x.CertError = true, "" })
			s.logf(slog.LevelInfo)("HTTPS certificate ready for %s", host)
			return
		}
		if ctx.Err() != nil {
			return
		}
		s.set(func(x *Status) { x.CertError = "Could not get the HTTPS certificate yet: " + err.Error() })
		s.logf(slog.LevelWarn)("certificate for %s: %v", host, err)
		wait := time.Duration(attempt+1) * 30 * time.Second
		if wait > 5*time.Minute {
			wait = 5 * time.Minute
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

func (s *Service) fail(err error) {
	s.set(func(x *Status) { x.State, x.Error = "error", err.Error() })
	s.logf(slog.LevelError)("%v", err)
}

func (s *Service) serve(ln net.Listener, h http.Handler, public bool) {
	hs := &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 15 * time.Second,
		IdleTimeout:       120 * time.Second,
		ConnContext: func(ctx context.Context, c net.Conn) context.Context {
			return WithConnInfo(ctx, c, public)
		},
	}
	s.mu.Lock()
	s.servers = append(s.servers, hs)
	s.mu.Unlock()
	go func() {
		if err := hs.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.logf(slog.LevelWarn)("listener stopped: %v", err)
		}
	}()
}

// Stop shuts the node down.
func (s *Service) Stop(ctx context.Context) {
	s.mu.Lock()
	cancel, srv, servers := s.cancel, s.srv, s.servers
	s.cancel, s.srv, s.servers = nil, nil, nil
	s.status = Status{Enabled: s.status.Enabled, State: "off"}
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	for _, hs := range servers {
		_ = hs.Shutdown(ctx)
	}
	if srv != nil {
		_ = srv.Close()
	}
}

type connKey struct{}

// ConnInfo describes where a request came from.
type ConnInfo struct {
	// Public is true for internet visitors arriving through Funnel.
	Public bool
	// Src is the visitor's real address (Funnel relays hide it otherwise).
	Src string
}

// WithConnInfo records connection details for handlers.
func WithConnInfo(ctx context.Context, c net.Conn, public bool) context.Context {
	info := ConnInfo{Public: public}
	inner := c
	if tc, ok := c.(*tls.Conn); ok {
		inner = tc.NetConn()
	}
	if fc, ok := inner.(*ipn.FunnelConn); ok && fc.Src.IsValid() {
		info.Src = fc.Src.String()
	}
	return context.WithValue(ctx, connKey{}, info)
}

// Info returns the connection details, if the request came through this
// package's listeners.
func Info(ctx context.Context) (ConnInfo, bool) {
	i, ok := ctx.Value(connKey{}).(ConnInfo)
	return i, ok
}

// PublicHandler wraps the full app for internet visitors: admin pages and
// first run setup are hidden, and the visitor's real address replaces the
// relay's so per device limits work.
func PublicHandler(full http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if strings.HasPrefix(p, "/api/v1/admin") {
			// Say why, so the app can explain instead of showing "not found".
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"error":{"code":"admin_not_here","message":"Admin changes are turned off on the internet address for safety. Use DriveFlix on the PC, or open it through the Tailscale app on your phone."}}`))
			return
		}
		if p == "/api/v1/auth/setup" {
			http.NotFound(w, r)
			return
		}
		if info, ok := Info(r.Context()); ok && info.Src != "" {
			r.RemoteAddr = info.Src
		} else {
			// Never let a relayed request look like it came from this PC.
			r.RemoteAddr = "0.0.0.0:0"
		}
		w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		full.ServeHTTP(w, r)
	})
}
