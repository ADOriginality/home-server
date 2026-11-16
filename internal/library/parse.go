// Package library scans Media/Movies and Media/Shows, parses file names
// using the Jellyfin/Plex naming convention (leniently), probes files with
// ffprobe and keeps the titles/seasons/episodes/media_files tables in sync.
package library

import (
	"errors"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// VideoExts are the file extensions the scanner indexes.
var VideoExts = map[string]bool{
	".mp4": true, ".m4v": true, ".mkv": true, ".avi": true, ".mov": true,
	".webm": true, ".ts": true, ".m2ts": true, ".mts": true, ".wmv": true,
	".mpg": true, ".mpeg": true, ".vob": true, ".ogv": true, ".flv": true,
}

// IsVideo reports whether name has a video extension.
func IsVideo(name string) bool {
	return VideoExts[strings.ToLower(path.Ext(name))]
}

// extraDirs are folder names (lowercase) whose contents are bonus material.
var extraDirs = map[string]bool{
	"extras": true, "extra": true, "featurettes": true, "behind the scenes": true,
	"deleted scenes": true, "interviews": true, "scenes": true, "shorts": true,
	"trailers": true, "other": true, "bonus": true, "special features": true, "clips": true,
}

var extraSuffix = regexp.MustCompile(`(?i)[-_ .](trailer|sample|featurette|behindthescenes|deleted|interview|scene|short|extra|other)$`)

// NameInfo is a title name with optional year and TMDB id.
type NameInfo struct {
	Name   string
	Year   int
	TMDBID int
}

// Movie is the parse result for a file under the Movies folder.
type Movie struct {
	NameInfo
	// Key identifies the title: the first folder under Movies, or the file
	// path itself for loose files. Relative to the Movies folder.
	Key   string
	Part  int // 1, 2... for multi-part movies (cd1, part2); 0 when single
	Extra bool
}

// Episode is the parse result for a file under the Shows folder.
type Episode struct {
	Show        NameInfo
	Key         string // show folder, relative to the Shows folder
	Season      int    // 0 = specials
	Episode     int
	EpisodeEnd  int // last episode for multi-episode files, else == Episode
	EpisodeName string
	Extra       bool
}

// ErrNoEpisode means a file under Shows has no recognizable episode number.
var ErrNoEpisode = errors.New("no season/episode number found in the file name (expected something like S01E01)")

// ErrLooseShowFile means a file sits directly in Shows/ with no show folder.
var ErrLooseShowFile = errors.New("episodes must be inside a show folder, e.g. Shows/Show (Year)/Season 01/")

var (
	reIDTag     = regexp.MustCompile(`(?i)[\[{(]\s*(tmdbid|tmdb)\s*[-=: ]\s*(\d+)\s*[\]})]`)
	reOtherTag  = regexp.MustCompile(`(?i)[\[{(]\s*(imdbid|imdb|tvdbid|tvdb)\s*[-=: ]\s*[a-z0-9]+\s*[\]})]`)
	reParenYear = regexp.MustCompile(`\(((?:19|20)\d{2})\)`)
	reBareYear  = regexp.MustCompile(`(?:^|[\s.\-_\[(])((?:19|20)\d{2})(?:$|[\s.\-_\])])`)
	reJunk      = regexp.MustCompile(`(?i)\b(480p|576p|720p|1080p|2160p|4k|uhd|bluray|blu-ray|brrip|bdrip|dvdrip|dvd|webrip|web-dl|hdtv|x264|x265|h264|h265|hevc|xvid|aac|ac3|dts|remux|proper|repack)\b`)
	reSpaces    = regexp.MustCompile(`\s+`)
	rePart      = regexp.MustCompile(`(?i)[\s\-_.]+(?:cd|dvd|part|pt|disc|disk)[\s\-_.]?(\d{1,2})$`)
)

// ParseName extracts the display name, year and TMDB id from a folder or
// file stem such as "The Matrix (1999) [tmdbid-603]" or
// "The.Matrix.1999.1080p.BluRay".
func ParseName(s string) NameInfo {
	var ni NameInfo
	if m := reIDTag.FindStringSubmatch(s); m != nil {
		ni.TMDBID, _ = strconv.Atoi(m[2])
	}
	s = reIDTag.ReplaceAllString(s, " ")
	s = reOtherTag.ReplaceAllString(s, " ")

	// Scene style names use dots or underscores instead of spaces.
	if !strings.Contains(s, " ") {
		s = strings.NewReplacer(".", " ", "_", " ").Replace(s)
	}

	if loc := reParenYear.FindStringSubmatchIndex(s); loc != nil {
		ni.Year, _ = strconv.Atoi(s[loc[2]:loc[3]])
		s = s[:loc[0]]
	} else if locs := reBareYear.FindAllStringSubmatchIndex(s, -1); len(locs) > 0 {
		// Use the last plausible year that is not the whole name, so
		// "2001 A Space Odyssey 1968" keeps "2001" in the title.
		for i := len(locs) - 1; i >= 0; i-- {
			loc := locs[i]
			if strings.TrimSpace(s[:loc[2]]) == "" {
				continue
			}
			ni.Year, _ = strconv.Atoi(s[loc[2]:loc[3]])
			s = s[:loc[2]]
			break
		}
	}
	if loc := reJunk.FindStringIndex(s); loc != nil && loc[0] > 0 {
		s = s[:loc[0]]
	}
	s = strings.Trim(reSpaces.ReplaceAllString(s, " "), " -_.[](){}")
	ni.Name = s
	return ni
}

// SortName lowercases and drops a leading article for A to Z ordering.
func SortName(name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	for _, a := range []string{"the ", "a ", "an "} {
		if strings.HasPrefix(n, a) && len(n) > len(a) {
			return strings.TrimSpace(n[len(a):])
		}
	}
	return n
}

func stem(file string) string {
	return strings.TrimSuffix(file, path.Ext(file))
}

func isExtraDir(name string) bool {
	return extraDirs[strings.ToLower(strings.TrimSpace(name))]
}

// ParseMovie parses a path relative to the Movies folder, using forward
// slashes, e.g. "The Matrix (1999)/The Matrix (1999).mp4".
func ParseMovie(rel string) (Movie, error) {
	parts := splitRel(rel)
	if len(parts) == 0 {
		return Movie{}, errors.New("empty path")
	}
	file := parts[len(parts)-1]
	st := stem(file)
	var m Movie

	if len(parts) > 2 {
		for _, dir := range parts[1 : len(parts)-1] {
			if isExtraDir(dir) {
				m.Extra = true
			}
		}
	}
	if extraSuffix.MatchString(st) {
		m.Extra = true
	}
	if loc := rePart.FindStringSubmatchIndex(st); loc != nil {
		m.Part, _ = strconv.Atoi(st[loc[2]:loc[3]])
		st = st[:loc[0]]
	}

	if len(parts) == 1 {
		// Loose file directly in Movies/.
		m.Key = rel
		m.NameInfo = ParseName(st)
	} else {
		m.Key = parts[0]
		m.NameInfo = ParseName(parts[0])
		fromFile := ParseName(st)
		if m.Year == 0 {
			m.Year = fromFile.Year
		}
		if m.TMDBID == 0 {
			m.TMDBID = fromFile.TMDBID
		}
		if m.Name == "" {
			m.Name = fromFile.Name
		}
	}
	if m.Name == "" {
		return m, errors.New("could not work out a movie name")
	}
	return m, nil
}

var (
	// S01E02, s1e2, S01E01-E03, S01E01E02, S01E01-03, S01.E02
	reSxE = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])s(\d{1,3})[\s._-]?e(\d{1,4})(?:(?:[\s._-]*-[\s._-]*e?|e)(\d{1,4}))?(?:[^0-9]|$)`)
	// 1x02, 01x02-03
	reNxN = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(\d{1,2})x(\d{2,3})(?:-(?:\d{1,2}x)?(\d{2,3}))?(?:[^0-9]|$)`)
	// Episode 2, Ep 2, Ep.02, E02 (season comes from the folder)
	reEpOnly = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(?:episode|ep|e)[\s._-]*(\d{1,4})(?:[^0-9]|$)`)
	// Season 1, Season 01, S01, Series 2
	reSeasonDir = regexp.MustCompile(`(?i)^(?:season|series|s)[\s._-]*(\d{1,3})(?:\D.*)?$`)
	reSpecials  = regexp.MustCompile(`(?i)^(specials?|season[\s._-]*0+)$`)
	reLeadNum   = regexp.MustCompile(`^(\d{1,3})(?:[\s._-]|$)`)
)

// ParseEpisode parses a path relative to the Shows folder, e.g.
// "The Office (2005)/Season 02/The Office (2005) - S02E01.mp4".
func ParseEpisode(rel string) (Episode, error) {
	parts := splitRel(rel)
	var ep Episode
	if len(parts) < 2 {
		return ep, ErrLooseShowFile
	}
	ep.Key = parts[0]
	ep.Show = ParseName(parts[0])
	file := parts[len(parts)-1]
	st := stem(file)

	seasonFromDir := -1
	for _, dir := range parts[1 : len(parts)-1] {
		switch {
		case isExtraDir(dir):
			ep.Extra = true
		case reSpecials.MatchString(dir):
			seasonFromDir = 0
		default:
			if m := reSeasonDir.FindStringSubmatch(dir); m != nil {
				seasonFromDir, _ = strconv.Atoi(m[1])
			}
		}
	}
	if loc := extraSuffix.FindStringIndex(st); loc != nil {
		ep.Extra = true
		st = st[:loc[0]]
	}

	end := -1 // index just after the episode number(s)
	setEnd := func(m []int, groups ...int) {
		for _, g := range groups {
			if m[g] > end {
				end = m[g]
			}
		}
	}
	if m := reSxE.FindStringSubmatchIndex(st); m != nil {
		ep.Season = atoi(st, m[2], m[3])
		ep.Episode = atoi(st, m[4], m[5])
		ep.EpisodeEnd = atoi(st, m[6], m[7])
		setEnd(m, 5, 7)
	} else if m := reNxN.FindStringSubmatchIndex(st); m != nil {
		ep.Season = atoi(st, m[2], m[3])
		ep.Episode = atoi(st, m[4], m[5])
		ep.EpisodeEnd = atoi(st, m[6], m[7])
		setEnd(m, 5, 7)
	} else if m := reEpOnly.FindStringSubmatchIndex(st); m != nil {
		ep.Season = seasonOr(seasonFromDir, 1)
		ep.Episode = atoi(st, m[2], m[3])
		setEnd(m, 3)
	} else if seasonFromDir >= 0 {
		// Inside a season folder, "01 - Pilot.mkv" means episode 1.
		if m := reLeadNum.FindStringSubmatchIndex(st); m != nil {
			ep.Season = seasonFromDir
			ep.Episode = atoi(st, m[2], m[3])
			setEnd(m, 3)
		}
	}
	if end < 0 {
		if ep.Extra {
			return ep, nil
		}
		return ep, ErrNoEpisode
	}
	if seasonFromDir == 0 {
		ep.Season = 0
	}
	if ep.EpisodeEnd < ep.Episode {
		ep.EpisodeEnd = ep.Episode
	}
	ep.EpisodeName = episodeName(st[end:])
	return ep, nil
}

func episodeName(rest string) string {
	rest = strings.TrimLeft(rest, " -_.")
	if rest == "" {
		return ""
	}
	if !strings.Contains(rest, " ") {
		rest = strings.NewReplacer(".", " ", "_", " ").Replace(rest)
	}
	if loc := reJunk.FindStringIndex(rest); loc != nil {
		rest = rest[:loc[0]]
	}
	return strings.Trim(reSpaces.ReplaceAllString(rest, " "), " -_.[](){}")
}

func seasonOr(s, def int) int {
	if s >= 0 {
		return s
	}
	return def
}

func atoi(s string, a, b int) int {
	if a < 0 || b < 0 {
		return 0
	}
	n, _ := strconv.Atoi(s[a:b])
	return n
}

func splitRel(rel string) []string {
	rel = strings.Trim(strings.ReplaceAll(rel, `\`, "/"), "/")
	if rel == "" {
		return nil
	}
	var out []string
	for _, p := range strings.Split(rel, "/") {
		if p != "" && p != "." {
			out = append(out, p)
		}
	}
	return out
}
