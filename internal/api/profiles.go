package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/adoriginality/home-server/internal/auth"
	"github.com/adoriginality/home-server/internal/library"
)

const viewerKey ctxKey = 100

// CurrentViewer returns the profile a request is watching as.
func CurrentViewer(ctx context.Context) library.Viewer {
	v, _ := ctx.Value(viewerKey).(library.Viewer)
	return v
}

func viewerOf(u auth.User, p auth.Profile) library.Viewer {
	return library.Viewer{Profile: p.ID, Account: u.ID, Kids: p.Kids, Maturity: p.Maturity, DailyMinutes: p.DailyMinutes}
}

// requireProfile makes sure the device has picked who is watching. An
// account with a single unlocked profile picks it automatically; otherwise
// the app is told to show "Who's watching?".
func (d Deps) requireProfile(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, _ := CurrentUser(r.Context())
		tok := sessionToken(r.Context())
		p, ok := d.Auth.SessionProfile(r.Context(), tok)
		if !ok {
			list, err := d.Auth.Profiles(r.Context(), u.ID)
			if err == nil && len(list) == 1 && !list[0].Locked {
				p, err = d.Auth.SelectProfile(r.Context(), tok, u, list[0].ID, "", "")
				ok = err == nil
			}
		}
		if !ok {
			WriteError(w, http.StatusConflict, "choose_profile", "choose who is watching")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), viewerKey, viewerOf(u, p))))
	})
}

type profilesOut struct {
	Profiles  []auth.Profile `json:"profiles"`
	Current   *auth.Profile  `json:"current"`
	CanManage bool           `json:"can_manage"`
	// TodayMinutes is what each profile watched today (shown to grown ups).
	TodayMinutes map[int64]int `json:"today_minutes,omitempty"`
}

func (d Deps) profilesState(r *http.Request) (profilesOut, error) {
	u, _ := CurrentUser(r.Context())
	tok := sessionToken(r.Context())
	list, err := d.Auth.Profiles(r.Context(), u.ID)
	if err != nil {
		return profilesOut{}, err
	}
	out := profilesOut{Profiles: list, CanManage: d.Auth.CanManageProfiles(r.Context(), tok)}
	if p, ok := d.Auth.SessionProfile(r.Context(), tok); ok {
		out.Current = &p
	}
	if out.CanManage && d.Library != nil {
		out.TodayMinutes = map[int64]int{}
		for _, p := range list {
			out.TodayMinutes[p.ID] = int(d.Library.ScreenTimeToday(r.Context(), p.ID, time.Now()) / 60)
		}
	}
	return out, nil
}

func (d Deps) listProfiles(w http.ResponseWriter, r *http.Request) {
	out, err := d.profilesState(r)
	if err != nil {
		d.internalError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, out)
}

func writeProfileError(w http.ResponseWriter, err error) {
	var tooMany *auth.TooManyTriesError
	switch {
	case errors.Is(err, auth.ErrNotFound):
		WriteError(w, http.StatusNotFound, "not_found", "no such profile")
	case errors.As(err, &tooMany):
		w.Header().Set("Retry-After", strconv.Itoa(int(time.Until(tooMany.Until).Seconds())+1))
		WriteError(w, http.StatusTooManyRequests, "too_many_tries", err.Error())
	case errors.Is(err, auth.ErrWrongPIN):
		WriteError(w, http.StatusForbidden, "wrong_pin", err.Error())
	case errors.Is(err, auth.ErrNeedPassword):
		WriteError(w, http.StatusForbidden, "need_password", err.Error())
	case errors.Is(err, auth.ErrWrongPassword):
		WriteError(w, http.StatusForbidden, "wrong_password", err.Error())
	case errors.Is(err, auth.ErrNotGrownUp):
		WriteError(w, http.StatusForbidden, "not_grown_up", err.Error())
	case errors.Is(err, auth.ErrProfileName), errors.Is(err, auth.ErrProfileLimit), errors.Is(err, auth.ErrLastGrownUp),
		errors.Is(err, auth.ErrBadPIN), errors.Is(err, auth.ErrBadMaturity), errors.Is(err, auth.ErrProfileTaken),
		errors.Is(err, auth.ErrBadLimit):
		WriteError(w, http.StatusBadRequest, "invalid", err.Error())
	default:
		WriteError(w, http.StatusInternalServerError, "internal", "Something went wrong on the server. Try again.")
	}
}

// canManage stops a kids profile from changing profiles.
func (d Deps) canManage(w http.ResponseWriter, r *http.Request) bool {
	if !d.Auth.CanManageProfiles(r.Context(), sessionToken(r.Context())) {
		writeProfileError(w, auth.ErrNotGrownUp)
		return false
	}
	return true
}

func (d Deps) createProfile(w http.ResponseWriter, r *http.Request) {
	if !d.canManage(w, r) {
		return
	}
	var body struct {
		Name     string `json:"name"`
		Kids     bool   `json:"kids"`
		Maturity string `json:"maturity"`
		Color    *int   `json:"color"`
	}
	if !decode(w, r, &body) {
		return
	}
	color := -1
	if body.Color != nil {
		color = *body.Color
	}
	u, _ := CurrentUser(r.Context())
	if _, err := d.Auth.CreateProfile(r.Context(), u.ID, body.Name, body.Kids, body.Maturity, color); err != nil {
		writeProfileError(w, err)
		return
	}
	d.listProfiles(w, r)
}

func (d Deps) updateProfile(w http.ResponseWriter, r *http.Request) {
	if !d.canManage(w, r) {
		return
	}
	id, ok := idParam(r, "id")
	if !ok {
		WriteError(w, http.StatusBadRequest, "bad_request", "invalid profile id")
		return
	}
	var p auth.ProfilePatch
	if !decode(w, r, &p) {
		return
	}
	u, _ := CurrentUser(r.Context())
	if _, err := d.Auth.UpdateProfile(r.Context(), u.ID, id, p); err != nil {
		writeProfileError(w, err)
		return
	}
	d.listProfiles(w, r)
}

func (d Deps) deleteProfile(w http.ResponseWriter, r *http.Request) {
	if !d.canManage(w, r) {
		return
	}
	id, ok := idParam(r, "id")
	if !ok {
		WriteError(w, http.StatusBadRequest, "bad_request", "invalid profile id")
		return
	}
	u, _ := CurrentUser(r.Context())
	if err := d.Auth.DeleteProfile(r.Context(), u.ID, id); err != nil {
		writeProfileError(w, err)
		return
	}
	d.listProfiles(w, r)
}

func (d Deps) selectProfile(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		WriteError(w, http.StatusBadRequest, "bad_request", "invalid profile id")
		return
	}
	var body struct {
		PIN      string `json:"pin"`
		Password string `json:"password"`
	}
	if !decode(w, r, &body) {
		return
	}
	u, _ := CurrentUser(r.Context())
	if _, err := d.Auth.SelectProfile(r.Context(), sessionToken(r.Context()), u, id, body.PIN, body.Password); err != nil {
		writeProfileError(w, err)
		return
	}
	d.listProfiles(w, r)
}

// ownProfile loads a profile of the signed in account for a grown up.
func (d Deps) ownProfile(w http.ResponseWriter, r *http.Request) (auth.Profile, bool) {
	if !d.canManage(w, r) {
		return auth.Profile{}, false
	}
	id, ok := idParam(r, "id")
	u, _ := CurrentUser(r.Context())
	p, err := d.Auth.GetProfile(r.Context(), id)
	if !ok || err != nil || p.UserID != u.ID {
		WriteError(w, http.StatusNotFound, "not_found", "no such profile")
		return auth.Profile{}, false
	}
	return p, true
}

// profileHistory shows a grown up what a profile on the account watched.
func (d Deps) profileHistory(w http.ResponseWriter, r *http.Request) {
	p, ok := d.ownProfile(w, r)
	if !ok {
		return
	}
	// A grown up's locked profile keeps its history to itself.
	if cur, ok := d.Auth.SessionProfile(r.Context(), sessionToken(r.Context())); p.Locked && (!ok || cur.ID != p.ID) {
		WriteError(w, http.StatusForbidden, "locked", "That profile is locked with a PIN. Switch to it to see its history.")
		return
	}
	list, err := d.Library.History(r.Context(), p.ID, 100)
	if err != nil {
		d.internalError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, map[string]any{
		"history":       list,
		"today_minutes": int(d.Library.ScreenTimeToday(r.Context(), p.ID, time.Now()) / 60),
	})
}

// resetScreenTime gives a profile a fresh allowance for today.
func (d Deps) resetScreenTime(w http.ResponseWriter, r *http.Request) {
	p, ok := d.ownProfile(w, r)
	if !ok {
		return
	}
	if err := d.Library.ResetScreenTime(r.Context(), p.ID, time.Now()); err != nil {
		d.internalError(w, r, err)
		return
	}
	d.listProfiles(w, r)
}

// timeLeft returns the seconds of screen time a viewer has left today, and
// whether a limit applies at all.
func (d Deps) timeLeft(r *http.Request, v library.Viewer) (float64, bool) {
	if !v.Kids || v.DailyMinutes <= 0 {
		return 0, false
	}
	left := float64(v.DailyMinutes*60) - d.Library.ScreenTimeToday(r.Context(), v.Profile, time.Now())
	if left < 0 {
		left = 0
	}
	return left, true
}

// timeUp answers a request from a kids profile that has used up today's
// screen time. It reports whether it did.
func (d Deps) timeUp(w http.ResponseWriter, r *http.Request, v library.Viewer) bool {
	if left, limited := d.timeLeft(r, v); limited && left <= 0 {
		WriteError(w, http.StatusForbidden, "time_up", "That is all the screen time for today.")
		return true
	}
	return false
}

func (d Deps) listDevices(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r.Context())
	list, err := d.Auth.Devices(r.Context(), u.ID, sessionToken(r.Context()))
	if err != nil {
		d.internalError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, map[string]any{"devices": list})
}

func (d Deps) signOutDevice(w http.ResponseWriter, r *http.Request) {
	if !d.canManage(w, r) {
		return
	}
	u, _ := CurrentUser(r.Context())
	if err := d.Auth.SignOutDevice(r.Context(), u.ID, chi.URLParam(r, "id")); err != nil {
		writeProfileError(w, err)
		return
	}
	d.listDevices(w, r)
}
