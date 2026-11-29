package api

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/adoriginality/home-server/internal/auth"
	"github.com/adoriginality/home-server/internal/config"
	"github.com/adoriginality/home-server/internal/library"
	"github.com/adoriginality/home-server/internal/remote"
	"github.com/adoriginality/home-server/internal/stream"
)

func idParam(r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
	return id, err == nil && id > 0
}

func (d Deps) home(w http.ResponseWriter, r *http.Request) {
	h, err := d.Library.HomeScreen(r.Context(), CurrentViewer(r.Context()))
	if err != nil {
		d.internalError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, h)
}

func (d Deps) browse(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	bq := library.BrowseQuery{Kind: q.Get("kind"), Genre: q.Get("genre"), Q: q.Get("q"),
		Sort: q.Get("sort"), Watched: q.Get("watched")}
	if bq.Kind != "" && bq.Kind != "movie" && bq.Kind != "show" && bq.Kind != "video" {
		WriteError(w, http.StatusBadRequest, "bad_request", "kind must be movie, show or video")
		return
	}
	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	bq.Limit = 60
	if n, _ := strconv.Atoi(q.Get("limit")); n > 0 && n <= 200 {
		bq.Limit = n
	}
	bq.Offset = (page - 1) * bq.Limit
	list, total, err := d.Library.Browse(r.Context(), CurrentViewer(r.Context()), bq)
	if err != nil {
		d.internalError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"titles": list, "total": total, "page": page, "page_size": bq.Limit})
}

func (d Deps) genres(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	if kind != "" && kind != "movie" && kind != "show" && kind != "video" {
		WriteError(w, http.StatusBadRequest, "bad_request", "kind must be movie, show or video")
		return
	}
	g, err := d.Library.Genres(r.Context(), CurrentViewer(r.Context()), kind)
	if err != nil {
		d.internalError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"genres": g})
}

func (d Deps) userTitle(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		WriteError(w, http.StatusBadRequest, "bad_request", "invalid title id")
		return
	}
	u, _ := CurrentUser(r.Context())
	t, err := d.Library.GetUserTitle(r.Context(), CurrentViewer(r.Context()), id)
	if errors.Is(err, library.ErrNotFound) {
		WriteError(w, http.StatusNotFound, "not_found", "no such title")
		return
	}
	if err != nil {
		d.internalError(w, r, err)
		return
	}
	if !u.IsAdmin() {
		hidePaths(&t.TitleDetail)
	}
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, t)
}

// hidePaths keeps viewers from seeing the drive's folder layout.
func hidePaths(t *library.TitleDetail) {
	for i := range t.Files {
		t.Files[i].RelPath = path.Base(t.Files[i].RelPath)
	}
	for si := range t.Seasons {
		for ei := range t.Seasons[si].Episodes {
			for fi := range t.Seasons[si].Episodes[ei].Files {
				f := &t.Seasons[si].Episodes[ei].Files[fi]
				f.RelPath = path.Base(f.RelPath)
			}
		}
	}
}

type subtitleOut struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Language string `json:"language,omitempty"`
	Forced   bool   `json:"forced,omitempty"`
	URL      string `json:"url"`
}

type playbackOut struct {
	File        library.PlayFile `json:"file"`
	Label       string           `json:"label"`
	Mode        stream.Mode      `json:"mode"`
	Reason      string           `json:"reason"`
	URL         string           `json:"url,omitempty"`
	MimeType    string           `json:"mime_type,omitempty"`
	ResumeS     float64          `json:"resume_s"`
	Subtitles   []subtitleOut    `json:"subtitles"`
	Next        *nextOut         `json:"next"`
	CanDownload bool             `json:"can_download"`
	// SaverURL plays the data saver copy (480p, about 450 MB an hour)
	// when one is ready.
	SaverURL string `json:"saver_url,omitempty"`
	// MB per hour of each version, for the quality menu.
	OriginalMBh int `json:"original_mb_per_hour,omitempty"`
	SaverMBh    int `json:"saver_mb_per_hour,omitempty"`
	// AtHome is true on this PC or the home network, where data does not
	// matter; away (Tailscale or the internet) the player saves data.
	AtHome bool `json:"at_home"`
	// SaverOnly means full quality is turned off away from home.
	SaverOnly bool `json:"saver_only,omitempty"`
	// TimeLeftS is a kids profile's remaining screen time today, when it
	// has a daily limit.
	TimeLeftS *int `json:"time_left_s,omitempty"`
	// PictureSubtitles counts DVD style image subtitles that browsers
	// cannot show (convert them to .srt to use them).
	PictureSubtitles int `json:"picture_subtitles,omitempty"`
}

type nextOut struct {
	FileID int64  `json:"file_id"`
	Label  string `json:"label"`
}

// mediaPath resolves a media file and makes sure it is inside a library
// folder.
func (d Deps) mediaPath(rel string) (string, error) {
	clean := path.Clean(strings.ReplaceAll(rel, `\`, "/"))
	allowed := false
	for _, root := range []string{d.Library.Movies, d.Library.Shows, d.Library.Videos} {
		if root != "" && strings.HasPrefix(clean, path.Clean(root)+"/") {
			allowed = true
		}
	}
	if !allowed {
		return "", config.ErrUnsafePath
	}
	return config.SafeJoin(d.Paths.Root, clean)
}

func (d Deps) playback(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		WriteError(w, http.StatusBadRequest, "bad_request", "invalid file id")
		return
	}
	u, _ := CurrentUser(r.Context())
	v := CurrentViewer(r.Context())
	if d.kidsBlocked(r, v, id) {
		WriteError(w, http.StatusNotFound, "not_found", "no such file")
		return
	}
	if d.timeUp(w, r, v) {
		return
	}
	pf, err := d.Library.GetPlayFile(r.Context(), id)
	if errors.Is(err, library.ErrNotFound) {
		WriteError(w, http.StatusNotFound, "not_found", "no such file")
		return
	}
	if err != nil {
		d.internalError(w, r, err)
		return
	}
	dec := stream.Decide(stream.File{RelPath: pf.RelPath, VideoCodec: pf.VideoCodec, AudioCodecs: pf.AudioCodecs},
		stream.ParseCaps(r.URL.Query().Get("caps")))
	out := playbackOut{File: pf, Label: pf.Label(), Mode: dec.Mode, Reason: dec.Reason,
		Subtitles: []subtitleOut{}, CanDownload: u.CanDownload}
	out.AtHome = atHome(r)
	if pf.DurationS > 0 {
		out.OriginalMBh = int(float64(pf.Size) / pf.DurationS * 3600 / 1e6)
	}
	tok := d.Signer.Sign(v.Profile, fmt.Sprintf("stream:%d", pf.ID))
	if dec.Mode == stream.Direct {
		out.URL = fmt.Sprintf("/api/v1/stream/%d?t=%s", pf.ID, tok)
		out.MimeType = stream.ContentType(pf.RelPath)
	}
	if cp, ok := d.Library.SaverCopy(r.Context(), pf.ID); ok {
		if cp.Original {
			out.SaverURL, out.SaverMBh = out.URL, out.OriginalMBh
		} else {
			out.SaverURL = fmt.Sprintf("/api/v1/stream/%d?q=saver&t=%s", pf.ID, tok)
			if out.MimeType == "" {
				out.MimeType = "video/mp4"
			}
			if pf.DurationS > 0 {
				out.SaverMBh = int(float64(cp.Size) / pf.DurationS * 3600 / 1e6)
			}
		}
		// A file browsers cannot play directly still plays as its copy.
		if out.URL == "" && out.SaverURL != "" {
			out.Mode = stream.Direct
		}
		// The admin can keep full quality off the internet connection.
		if !out.AtHome && d.Saver != nil && d.Saver.RemoteOnly.Load() {
			out.URL, out.OriginalMBh, out.SaverOnly = out.SaverURL, out.SaverMBh, true
			if !cp.Original {
				out.MimeType = "video/mp4"
			}
		}
	}
	if prog, err := d.Library.ProgressFor(r.Context(), v.Profile); err == nil {
		if p, ok := prog[pf.ID]; ok && !p.Completed && p.PositionS > 30 {
			out.ResumeS = p.PositionS
		}
	}
	if abs, err := d.mediaPath(pf.RelPath); err == nil {
		for i, sc := range stream.FindSidecars(abs) {
			label := stream.LanguageName(sc.Language)
			if sc.Forced {
				label += " (forced)"
			}
			out.Subtitles = append(out.Subtitles, subtitleOut{ID: "x" + strconv.Itoa(i), Label: label,
				Language: sc.Language, Forced: sc.Forced, URL: fmt.Sprintf("/api/v1/subs/%d/x%d.vtt", pf.ID, i)})
		}
	}
	for _, st := range pf.Subtitles {
		if !st.Text {
			out.PictureSubtitles++
			continue
		}
		label := stream.LanguageName(st.Language)
		if st.Title != "" {
			label += " (" + st.Title + ")"
		}
		out.Subtitles = append(out.Subtitles, subtitleOut{ID: "e" + strconv.Itoa(st.Index), Label: label,
			Language: st.Language, Forced: st.Forced, URL: fmt.Sprintf("/api/v1/subs/%d/e%d.vtt", pf.ID, st.Index)})
	}
	if left, limited := d.timeLeft(r, v); limited {
		n := int(left)
		out.TimeLeftS = &n
	}
	if next, err := d.Library.NextFile(r.Context(), pf.ID); err == nil && next > 0 && !d.kidsBlocked(r, v, next) {
		if np, err := d.Library.GetPlayFile(r.Context(), next); err == nil {
			out.Next = &nextOut{FileID: next, Label: np.Label()}
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, out)
}

// kidsBlocked reports whether a kids account must not open a file. Errors
// count as blocked so a database hiccup never leaks a grown up title.
func (d Deps) kidsBlocked(r *http.Request, v library.Viewer, fileID int64) bool {
	if !v.Kids {
		return false
	}
	ok, err := d.Library.KidSafeFile(r.Context(), v, fileID)
	return err != nil || !ok
}

// verifyMediaToken checks a signed ?t= token (made for a profile) and
// that its account may still watch. Media requests carry the token
// instead of relying on the cookie.
func (d Deps) verifyMediaToken(r *http.Request, scope string) (auth.User, library.Viewer, error) {
	pid, err := d.Signer.Verify(r.URL.Query().Get("t"), scope)
	if err != nil {
		return auth.User{}, library.Viewer{}, err
	}
	p, err := d.Auth.GetProfile(r.Context(), pid)
	if err != nil {
		return auth.User{}, library.Viewer{}, auth.ErrBadMediaToken
	}
	u, err := d.Auth.GetUser(r.Context(), p.UserID)
	if err != nil || u.Disabled {
		return auth.User{}, library.Viewer{}, auth.ErrBadMediaToken
	}
	return u, viewerOf(u, p), nil
}

// streamFile serves a library file for direct play with Range support.
func (d Deps) streamFile(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		WriteError(w, http.StatusBadRequest, "bad_request", "invalid file id")
		return
	}
	// The data saver copy when asked for, and always away from home when
	// the admin has turned full quality off there.
	home := atHome(r)
	saver := r.URL.Query().Get("q") == "saver" || (d.Saver != nil && d.Saver.RemoteOnly.Load() && !home)
	key := fmt.Sprintf("%s|%d|%t", r.URL.Query().Get("t"), id, saver)
	g, cached := d.streams.get(key, time.Now())
	if !cached {
		var keep bool
		if g, keep, ok = d.grantStream(w, r, id, saver); !ok {
			return
		}
		if keep {
			d.streams.put(key, g)
		}
	}
	// Away from home, send only a few times faster than the video plays.
	var pace float64
	if !home {
		pace = g.durationS
	}
	if !d.sendFile(w, r, g.abs, g.contentType, "", pace) && cached {
		d.streams.drop(key) // the file moved: check again next time
	}
}

// grantStream does the full checks for a stream link: the signature, the
// account, kids rules and screen time. keep is false when the answer must
// not be remembered (a profile with a daily time limit).
func (d Deps) grantStream(w http.ResponseWriter, r *http.Request, id int64, saver bool) (g streamGrant, keep, ok bool) {
	_, v, err := d.verifyMediaToken(r, fmt.Sprintf("stream:%d", id))
	if err != nil {
		WriteError(w, http.StatusForbidden, "bad_token", err.Error())
		return g, false, false
	}
	if d.kidsBlocked(r, v, id) {
		WriteError(w, http.StatusNotFound, "not_found", "no such file")
		return g, false, false
	}
	// Out of screen time: the video stops loading too.
	if d.timeUp(w, r, v) {
		return g, false, false
	}
	pf, err := d.Library.GetPlayFile(r.Context(), id)
	if err != nil {
		WriteError(w, http.StatusNotFound, "not_found", "no such file")
		return g, false, false
	}
	g = streamGrant{durationS: pf.DurationS, at: time.Now()}
	if saver {
		if cp, found := d.Library.SaverCopy(r.Context(), id); found && !cp.Original {
			g.abs, g.contentType = cp.Abs, "video/mp4"
		}
	}
	if g.abs == "" {
		abs, err := d.mediaPath(pf.RelPath)
		if err != nil {
			WriteError(w, http.StatusForbidden, "forbidden", "path not allowed")
			return g, false, false
		}
		g.abs, g.contentType = abs, stream.ContentType(pf.RelPath)
	}
	_, limited := d.timeLeft(r, v)
	return g, !limited, true
}

// atHome reports whether a request comes from this PC or the home
// network rather than over Tailscale or the internet.
func atHome(r *http.Request) bool {
	if _, ok := remote.Info(r.Context()); ok {
		return false
	}
	ip := net.ParseIP(clientIP(r))
	return ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast())
}

// serveMedia sends a library file with Range support; attachment sets
// Content-Disposition for downloads.
func (d Deps) serveMedia(w http.ResponseWriter, r *http.Request, pf library.PlayFile, attachment string) {
	abs, err := d.mediaPath(pf.RelPath)
	if err != nil {
		WriteError(w, http.StatusForbidden, "forbidden", "path not allowed")
		return
	}
	d.serveFile(w, r, abs, stream.ContentType(pf.RelPath), attachment)
}

// serveFile sends a file with Range support. abs must already be checked
// to be inside Media or data.
func (d Deps) serveFile(w http.ResponseWriter, r *http.Request, abs, contentType, attachment string) {
	d.sendFile(w, r, abs, contentType, attachment, 0)
}

// sendFile is serveFile with pacing: paceDurationS > 0 sends the file only
// a few times faster than a video of that length plays. It reports whether
// the file could be opened.
func (d Deps) sendFile(w http.ResponseWriter, r *http.Request, abs, contentType, attachment string, paceDurationS float64) bool {
	f, err := os.Open(abs)
	if err != nil {
		WriteError(w, http.StatusNotFound, "not_found", "the file is missing from the drive")
		return false
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || fi.IsDir() {
		WriteError(w, http.StatusNotFound, "not_found", "the file is missing from the drive")
		return false
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "private, max-age=3600")
	if attachment != "" {
		w.Header().Set("Content-Disposition", contentDisposition(attachment))
	}
	if rate, burst := paceRate(fi.Size(), paceDurationS); rate > 0 {
		w = newPacedWriter(w, r.Context(), rate, burst)
	}
	// Big reads keep a USB drive from seeking between several viewers.
	ra := newReadAhead(f, fi.Size())
	defer ra.release()
	http.ServeContent(w, r, filepath.Base(abs), fi.ModTime(), ra)
	return true
}

// contentDisposition builds an attachment header safe for any file name.
func contentDisposition(name string) string {
	ascii := strings.Map(func(r rune) rune {
		if r < 32 || r > 126 || r == '"' || r == '\\' || r == '/' {
			return '_'
		}
		return r
	}, name)
	return fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, ascii, pathEscape(name))
}

func pathEscape(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || strings.IndexByte("-._~", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func (d Deps) subtitles(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		WriteError(w, http.StatusBadRequest, "bad_request", "invalid file id")
		return
	}
	track := strings.TrimSuffix(chi.URLParam(r, "track"), ".vtt")
	if d.kidsBlocked(r, CurrentViewer(r.Context()), id) {
		WriteError(w, http.StatusNotFound, "not_found", "no such file")
		return
	}
	pf, err := d.Library.GetPlayFile(r.Context(), id)
	if err != nil {
		WriteError(w, http.StatusNotFound, "not_found", "no such file")
		return
	}
	abs, err := d.mediaPath(pf.RelPath)
	if err != nil {
		WriteError(w, http.StatusForbidden, "forbidden", "path not allowed")
		return
	}
	var vtt []byte
	switch {
	case strings.HasPrefix(track, "x"):
		n, err := strconv.Atoi(track[1:])
		sidecars := stream.FindSidecars(abs)
		if err != nil || n < 0 || n >= len(sidecars) {
			WriteError(w, http.StatusNotFound, "not_found", "no such subtitle")
			return
		}
		vtt, err = stream.ReadAsVTT(sidecars[n])
		if err != nil {
			WriteError(w, http.StatusNotFound, "not_found", "subtitle file unreadable")
			return
		}
	case strings.HasPrefix(track, "e"):
		n, err := strconv.Atoi(track[1:])
		valid := false
		for _, st := range pf.Subtitles {
			if st.Index == n && st.Text {
				valid = true
			}
		}
		if err != nil || !valid {
			WriteError(w, http.StatusNotFound, "not_found", "no such subtitle")
			return
		}
		ffmpeg := ""
		if _, err := os.Stat(d.Paths.Tool("ffmpeg")); err == nil {
			ffmpeg = d.Paths.Tool("ffmpeg")
		}
		// Size and date in the name: a replaced video gets fresh subtitles.
		cache := filepath.Join(d.Paths.Subtitles, fmt.Sprintf("%d-%d-%d-%d.vtt", pf.ID, n, pf.Size, pf.MTime))
		vtt, err = stream.ExtractVTT(r.Context(), ffmpeg, abs, n, cache)
		if err != nil {
			d.logWarn("could not read subtitles from the video", "file", pf.RelPath, "track", n, "err", err)
			WriteError(w, http.StatusInternalServerError, "subtitle", "These subtitles could not be read from the video.")
			return
		}
	default:
		WriteError(w, http.StatusNotFound, "not_found", "no such subtitle")
		return
	}
	w.Header().Set("Content-Type", "text/vtt; charset=utf-8")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Write(vtt)
}

func (d Deps) saveProgress(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		WriteError(w, http.StatusBadRequest, "bad_request", "invalid file id")
		return
	}
	var body struct {
		PositionS float64 `json:"position_s"`
		DurationS float64 `json:"duration_s"`
	}
	if !decode(w, r, &body) {
		return
	}
	v := CurrentViewer(r.Context())
	if d.kidsBlocked(r, v, id) {
		WriteError(w, http.StatusNotFound, "not_found", "no such file")
		return
	}
	_ = d.Library.TrackWatching(r.Context(), v.Profile, time.Now())
	done, err := d.Library.SaveProgress(r.Context(), v.Profile, id, body.PositionS, body.DurationS)
	if errors.Is(err, library.ErrNotFound) {
		WriteError(w, http.StatusNotFound, "not_found", "no such file")
		return
	}
	if err != nil {
		d.internalError(w, r, err)
		return
	}
	out := map[string]any{"completed": done}
	if left, limited := d.timeLeft(r, v); limited {
		out["time_left_s"] = int(left)
	}
	WriteJSON(w, http.StatusOK, out)
}

func (d Deps) setWatched(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		WriteError(w, http.StatusBadRequest, "bad_request", "invalid title id")
		return
	}
	var body struct {
		Watched bool  `json:"watched"`
		FileID  int64 `json:"file_id"`
	}
	if !decode(w, r, &body) {
		return
	}
	v := CurrentViewer(r.Context())
	if _, err := d.Library.GetUserTitle(r.Context(), v, id); err != nil {
		WriteError(w, http.StatusNotFound, "not_found", "nothing to mark")
		return
	}
	if err := d.Library.SetWatched(r.Context(), v.Profile, id, body.FileID, body.Watched); err != nil {
		if errors.Is(err, library.ErrNotFound) {
			WriteError(w, http.StatusNotFound, "not_found", "nothing to mark")
			return
		}
		d.internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (d Deps) setInList(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		WriteError(w, http.StatusBadRequest, "bad_request", "invalid title id")
		return
	}
	v := CurrentViewer(r.Context())
	if v.Kids {
		if _, err := d.Library.GetUserTitle(r.Context(), v, id); err != nil {
			WriteError(w, http.StatusNotFound, "not_found", "no such title")
			return
		}
	}
	err := d.Library.SetInList(r.Context(), v.Profile, id, r.Method != http.MethodDelete)
	if errors.Is(err, library.ErrNotFound) {
		WriteError(w, http.StatusNotFound, "not_found", "no such title")
		return
	}
	if err != nil {
		d.internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// setKidsRule lets a grown up profile allow or hide one title for the
// kids profiles on their account, whatever its rating says.
func (d Deps) setKidsRule(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		WriteError(w, http.StatusBadRequest, "bad_request", "invalid title id")
		return
	}
	v := CurrentViewer(r.Context())
	if v.Kids {
		writeProfileError(w, auth.ErrNotGrownUp)
		return
	}
	var body struct {
		Kids string `json:"kids"`
	}
	if !decode(w, r, &body) {
		return
	}
	if body.Kids != "" && body.Kids != "allow" && body.Kids != "deny" {
		WriteError(w, http.StatusBadRequest, "bad_request", "kids must be allow, deny or empty")
		return
	}
	err := d.Library.SetKidsRule(r.Context(), v.Account, id, body.Kids)
	if errors.Is(err, library.ErrNotFound) {
		WriteError(w, http.StatusNotFound, "not_found", "no such title")
		return
	}
	if err != nil {
		d.internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (d Deps) myList(w http.ResponseWriter, r *http.Request) {
	list, err := d.Library.MyList(r.Context(), CurrentViewer(r.Context()))
	if err != nil {
		d.internalError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, map[string]any{"titles": list})
}

// clearProgress removes a title from the viewer's Continue Watching.
func (d Deps) clearProgress(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		WriteError(w, http.StatusBadRequest, "bad_request", "invalid title id")
		return
	}
	if err := d.Library.ClearProgress(r.Context(), CurrentViewer(r.Context()).Profile, id); err != nil {
		d.internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
