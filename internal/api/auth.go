package api

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/adoriginality/home-server/internal/auth"
	"github.com/adoriginality/home-server/internal/remote"
)

// SessionCookie is the name of the login cookie.
const SessionCookie = "df_session"

type ctxKey int

const (
	userKey ctxKey = iota
	tokenKey
)

// CurrentUser returns the signed in user, if any.
func CurrentUser(ctx context.Context) (auth.User, bool) {
	u, ok := ctx.Value(userKey).(auth.User)
	return u, ok
}

func sessionToken(ctx context.Context) string {
	s, _ := ctx.Value(tokenKey).(string)
	return s
}

// authenticate loads the session user (if any) into the request context.
func (d Deps) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(SessionCookie); err == nil && c.Value != "" {
			if u, err := d.Auth.SessionUser(r.Context(), c.Value); err == nil {
				ctx := context.WithValue(r.Context(), userKey, u)
				ctx = context.WithValue(ctx, tokenKey, c.Value)
				r = r.WithContext(ctx)
			} else if errors.Is(err, auth.ErrNoSession) {
				// Only a session that is really gone clears the cookie; a
				// passing database error must not sign everyone out.
				clearSessionCookie(w, r)
			}
		}
		next.ServeHTTP(w, r)
	})
}

func requireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := CurrentUser(r.Context()); !ok {
			WriteError(w, http.StatusUnauthorized, "unauthorized", "please sign in")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (d Deps) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, ok := CurrentUser(r.Context())
		if !ok {
			WriteError(w, http.StatusUnauthorized, "unauthorized", "please sign in")
			return
		}
		if !u.IsAdmin() {
			WriteError(w, http.StatusForbidden, "forbidden", "only the admin can do that")
			return
		}
		// A kids profile on the admin's account is still a kid.
		if p, ok := d.Auth.SessionProfile(r.Context(), sessionToken(r.Context())); ok && p.Kids {
			WriteError(w, http.StatusForbidden, "forbidden", "only the admin can do that")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// viaPublic reports a request that came over the public internet address.
func viaPublic(r *http.Request) bool {
	info, ok := remote.Info(r.Context())
	return ok && info.Public
}

func isLocal(r *http.Request) bool {
	if info, ok := remote.Info(r.Context()); ok && info.Public {
		return false // internet visitors via Funnel are never "this PC"
	}
	ip := net.ParseIP(clientIP(r))
	return ip != nil && ip.IsLoopback()
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, tok string, remember bool) {
	c := &http.Cookie{
		Name:     SessionCookie,
		Value:    tok,
		Path:     "/",
		HttpOnly: true,
		// Secure on HTTPS (remote access). Plain HTTP is only used on this
		// computer or, if turned on, the home network.
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteStrictMode,
	}
	if remember {
		c.MaxAge = int(auth.SessionTTL.Seconds())
	}
	http.SetCookie(w, c)
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: SessionCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(v); err != nil {
		WriteError(w, http.StatusBadRequest, "bad_request", "invalid request body")
		return false
	}
	return true
}

type statusResponse struct {
	SetupNeeded bool       `json:"setup_needed"`
	SetupHere   bool       `json:"setup_allowed_here"`
	User        *auth.User `json:"user"`
	LoginPaused string     `json:"login_paused_until,omitempty"`
	// AdminHere is false on the public internet address, where admin
	// changes are blocked; the UI hides them there.
	AdminHere bool `json:"admin_here"`
	// Profile is who this device is watching as; nil means the app shows
	// "Who's watching?" first.
	Profile *auth.Profile `json:"profile"`
}

// authStatus tells the UI whether to show setup, login or the app.
func (d Deps) authStatus(w http.ResponseWriter, r *http.Request) {
	need, err := d.Auth.SetupNeeded(r.Context())
	if err != nil {
		d.internalError(w, r, err)
		return
	}
	resp := statusResponse{SetupNeeded: need, SetupHere: need && isLocal(r), AdminHere: !viaPublic(r)}
	if u, ok := CurrentUser(r.Context()); ok {
		resp.User = &u
		tok := sessionToken(r.Context())
		p, ok := d.Auth.SessionProfile(r.Context(), tok)
		if !ok {
			// One unlocked profile: no need to ask.
			if list, err := d.Auth.Profiles(r.Context(), u.ID); err == nil && len(list) == 1 && !list[0].Locked {
				p, err = d.Auth.SelectProfile(r.Context(), tok, u, list[0].ID, "", "")
				ok = err == nil
			}
		}
		if ok {
			resp.Profile = &p
		}
	}
	if until := d.Auth.BreakerUntil(); !until.IsZero() {
		resp.LoginPaused = until.UTC().Format(time.RFC3339)
	}
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, resp)
}

type credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Remember bool   `json:"remember"`
}

// setup creates the admin account. Only allowed from this computer, and
// only while no account exists, so nobody else can claim the server.
func (d Deps) setup(w http.ResponseWriter, r *http.Request) {
	if !isLocal(r) {
		WriteError(w, http.StatusForbidden, "forbidden", "finish setup on the computer running DriveFlix")
		return
	}
	var c credentials
	if !decode(w, r, &c) {
		return
	}
	if _, err := d.Auth.Setup(r.Context(), c.Username, c.Password); err != nil {
		writeAuthError(w, err)
		return
	}
	d.doLogin(w, r, c)
}

func (d Deps) login(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if !decode(w, r, &c) {
		return
	}
	d.doLogin(w, r, c)
}

func (d Deps) doLogin(w http.ResponseWriter, r *http.Request, c credentials) {
	tok, u, err := d.Auth.Login(r.Context(), auth.LoginRequest{
		Username: c.Username, Password: c.Password, Remember: c.Remember,
		IP: clientIP(r), UserAgent: r.UserAgent(), Local: isLocal(r),
	})
	if err != nil {
		writeAuthError(w, err)
		return
	}
	setSessionCookie(w, r, tok, c.Remember)
	WriteJSON(w, http.StatusOK, map[string]any{"user": u})
}

func writeAuthError(w http.ResponseWriter, err error) {
	var (
		le *auth.LockedError
		rl *auth.RateLimitedError
		de *auth.DisabledError
		tm *auth.TooManyTriesError
	)
	switch {
	case errors.As(err, &le):
		WriteJSON(w, http.StatusLocked, map[string]any{"error": map[string]string{
			"code": "locked", "message": le.Error(), "until": le.Until.UTC().Format(time.RFC3339)}})
	case errors.As(err, &rl):
		w.Header().Set("Retry-After", strconv.Itoa(int(rl.RetryAfter.Seconds())+1))
		WriteError(w, http.StatusTooManyRequests, "rate_limited", rl.Error())
	case errors.As(err, &de):
		WriteJSON(w, http.StatusServiceUnavailable, map[string]any{"error": map[string]string{
			"code": "login_paused", "message": de.Error(), "until": de.Until.UTC().Format(time.RFC3339)}})
	case errors.As(err, &tm):
		w.Header().Set("Retry-After", strconv.Itoa(int(time.Until(tm.Until).Seconds())+1))
		WriteError(w, http.StatusTooManyRequests, "too_many_tries", tm.Error())
	case errors.Is(err, auth.ErrInvalidCredentials):
		WriteError(w, http.StatusUnauthorized, "invalid_credentials", err.Error())
	case errors.Is(err, auth.ErrWeakPassword), errors.Is(err, auth.ErrBadUsername):
		WriteError(w, http.StatusBadRequest, "invalid", err.Error())
	case errors.Is(err, auth.ErrUsernameTaken):
		WriteError(w, http.StatusConflict, "taken", err.Error())
	case errors.Is(err, auth.ErrAdminKids):
		WriteError(w, http.StatusBadRequest, "invalid", err.Error())
	case errors.Is(err, auth.ErrSetupDone):
		WriteError(w, http.StatusConflict, "setup_done", err.Error())
	case errors.Is(err, auth.ErrNotFound):
		WriteError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, auth.ErrLastAdmin):
		WriteError(w, http.StatusBadRequest, "invalid", err.Error())
	default:
		WriteError(w, http.StatusInternalServerError, "internal", "Something went wrong on the server. Try again.")
	}
}

func (d Deps) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(SessionCookie); err == nil {
		_ = d.Auth.Logout(r.Context(), c.Value)
	}
	clearSessionCookie(w, r)
	w.WriteHeader(http.StatusNoContent)
}

func (d Deps) me(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r.Context())
	WriteJSON(w, http.StatusOK, map[string]any{"user": u})
}

func (d Deps) changePassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Current string `json:"current_password"`
		New     string `json:"new_password"`
	}
	if !decode(w, r, &body) {
		return
	}
	if !d.canManage(w, r) { // not from a kids profile
		return
	}
	u, _ := CurrentUser(r.Context())
	if err := d.Auth.ChangePassword(r.Context(), u.ID, body.Current, body.New, sessionToken(r.Context())); err != nil {
		writeAuthError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (d Deps) listUsers(w http.ResponseWriter, r *http.Request) {
	users, err := d.Auth.ListUsers(r.Context())
	if err != nil {
		writeAuthError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"users": users})
}

func (d Deps) createUser(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username    string `json:"username"`
		Password    string `json:"password"`
		CanDownload *bool  `json:"can_download"`
	}
	if !decode(w, r, &body) {
		return
	}
	canDL := body.CanDownload == nil || *body.CanDownload
	u, err := d.Auth.CreateUser(r.Context(), body.Username, body.Password, auth.RoleViewer, canDL)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]any{"user": u})
}

func (d Deps) updateUser(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "bad_request", "invalid user id")
		return
	}
	var p auth.UserPatch
	if !decode(w, r, &p) {
		return
	}
	u, err := d.Auth.UpdateUser(r.Context(), id, p)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"user": u})
}

func (d Deps) revokeUserSessions(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "bad_request", "invalid user id")
		return
	}
	if err := d.Auth.RevokeSessions(r.Context(), id, sessionToken(r.Context())); err != nil {
		writeAuthError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (d Deps) revokeAll(w http.ResponseWriter, r *http.Request) {
	if err := d.Auth.RevokeAll(r.Context()); err != nil {
		writeAuthError(w, err)
		return
	}
	clearSessionCookie(w, r)
	w.WriteHeader(http.StatusNoContent)
}

func (d Deps) authLog(w http.ResponseWriter, r *http.Request) {
	a, err := d.Auth.RecentAttempts(r.Context(), 200)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	resp := map[string]any{"attempts": a}
	if until := d.Auth.BreakerUntil(); !until.IsZero() {
		resp["login_paused_until"] = until.UTC().Format(time.RFC3339)
	}
	WriteJSON(w, http.StatusOK, resp)
}

func (d Deps) resumeLogins(w http.ResponseWriter, r *http.Request) {
	d.Auth.ResetBreaker()
	w.WriteHeader(http.StatusNoContent)
}
