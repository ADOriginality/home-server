package api

import (
	"context"
	"errors"
	"net/http"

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
	return library.Viewer{Profile: p.ID, Account: u.ID, Kids: p.Kids, Maturity: p.Maturity}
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
	return out, nil
}

func (d Deps) listProfiles(w http.ResponseWriter, r *http.Request) {
	out, err := d.profilesState(r)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, out)
}

func writeProfileError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, auth.ErrNotFound):
		WriteError(w, http.StatusNotFound, "not_found", "no such profile")
	case errors.Is(err, auth.ErrWrongPIN):
		WriteError(w, http.StatusForbidden, "wrong_pin", err.Error())
	case errors.Is(err, auth.ErrNeedPassword):
		WriteError(w, http.StatusForbidden, "need_password", err.Error())
	case errors.Is(err, auth.ErrWrongPassword):
		WriteError(w, http.StatusForbidden, "wrong_password", err.Error())
	case errors.Is(err, auth.ErrNotGrownUp):
		WriteError(w, http.StatusForbidden, "not_grown_up", err.Error())
	case errors.Is(err, auth.ErrProfileName), errors.Is(err, auth.ErrProfileLimit), errors.Is(err, auth.ErrLastGrownUp),
		errors.Is(err, auth.ErrBadPIN), errors.Is(err, auth.ErrBadMaturity), errors.Is(err, auth.ErrProfileTaken):
		WriteError(w, http.StatusBadRequest, "invalid", err.Error())
	default:
		WriteError(w, http.StatusInternalServerError, "internal", err.Error())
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
