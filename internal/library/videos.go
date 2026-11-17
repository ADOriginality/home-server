package library

import (
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// KindVideo is a clip in the Videos section (YouTube downloads, home
// videos): no TMDB lookup, each folder is a collection.
const KindVideo Kind = "video"

// KidsFolder is the folder under Media/Videos whose collections are shown
// to kids accounts even though they have no rating.
const KidsFolder = "Kids"

// VideoInfo is where a file in Media/Videos belongs.
type VideoInfo struct {
	CollectionKey  string // relative to the Videos folder, e.g. "Kids/Math/Counting"
	CollectionName string
	// Category is the top folder (after Kids), e.g. "Science". Collections
	// are grouped by it on the Videos page.
	Category string
	Kids     bool
	Title    string
}

// yt-dlp appends the video id in brackets: "Colors and Shapes [dQw4w9WgXcQ]".
var reYouTubeID = regexp.MustCompile(`\s*\[[A-Za-z0-9_-]{11}\]$`)

// ParseVideo maps a path relative to Media/Videos to its category and
// collection. The first folder is the category; the folder inside it is
// the collection (loose videos in a category form a collection of their
// own). Deeper folders belong to their collection.
//
//	Science/Space/Mars.mp4             -> category Science, collection "Space"
//	Science/Volcanoes.mp4              -> category Science, collection "Science"
//	Kids/Math/Counting/One.mp4         -> category Math, collection "Counting", kid-safe
//	Kids/Math/One.mp4                  -> category Math, collection "Math", kid-safe
//	Kids/Colors.mp4                    -> collection "Kids Videos", kid-safe
//	Colors.mp4                         -> collection "Other Videos"
func ParseVideo(rel string) VideoInfo {
	parts := splitRel(rel)
	var v VideoInfo
	if len(parts) == 0 {
		return v
	}
	file := parts[len(parts)-1]
	v.Title = cleanVideoTitle(stem(file))
	dirs := parts[:len(parts)-1]
	prefix := ""
	if len(dirs) > 0 && strings.EqualFold(dirs[0], KidsFolder) {
		v.Kids = true
		prefix = KidsFolder
		dirs = dirs[1:]
		if len(dirs) == 0 {
			v.CollectionKey, v.CollectionName = KidsFolder, "Kids Videos"
			return v
		}
	}
	if len(dirs) == 0 {
		v.CollectionKey, v.CollectionName = "", "Other Videos"
		return v
	}
	v.Category = dirs[0]
	if len(dirs) == 1 {
		v.CollectionKey, v.CollectionName = path.Join(prefix, dirs[0]), dirs[0]
		return v
	}
	v.CollectionKey, v.CollectionName = path.Join(prefix, dirs[0], dirs[1]), dirs[1]
	return v
}

func cleanVideoTitle(s string) string {
	s = reYouTubeID.ReplaceAllString(s, "")
	if !strings.Contains(s, " ") {
		s = strings.NewReplacer("_", " ", ".", " ").Replace(s)
	}
	s = strings.TrimSpace(reSpaces.ReplaceAllString(s, " "))
	if s == "" {
		return "Video"
	}
	return s
}

// videoSidecar reads the title and description yt-dlp can save next to a
// video (--write-info-json, --write-description).
func videoSidecar(abs string) (title, description string) {
	base := strings.TrimSuffix(abs, filepath.Ext(abs))
	if b, err := os.ReadFile(base + ".info.json"); err == nil && len(b) < 8<<20 {
		var info struct {
			Title       string `json:"title"`
			Description string `json:"description"`
		}
		if json.Unmarshal(b, &info) == nil {
			title, description = strings.TrimSpace(info.Title), strings.TrimSpace(info.Description)
		}
	}
	if description == "" {
		if b, err := os.ReadFile(base + ".description"); err == nil && len(b) < 1<<20 {
			description = strings.TrimSpace(string(b))
		}
	}
	if len(description) > 2000 {
		description = description[:2000] + "..."
	}
	return title, description
}

// sidecarImage returns a thumbnail saved next to a video (yt-dlp
// --write-thumbnail): same name with .jpg, .jpeg, .png or .webp.
func sidecarImage(abs string) string {
	base := strings.TrimSuffix(abs, filepath.Ext(abs))
	for _, ext := range []string{".jpg", ".jpeg", ".png", ".webp", ".JPG", ".PNG", ".WEBP"} {
		if fi, err := os.Stat(base + ext); err == nil && !fi.IsDir() && fi.Size() > 0 {
			return base + ext
		}
	}
	return ""
}

// naturalLess compares names the way people count: numbers inside them
// are compared by value, so "Day 2" sorts before "Day 10". Case is
// ignored.
func naturalLess(a, b string) bool {
	ra, rb := []rune(strings.ToLower(a)), []rune(strings.ToLower(b))
	i, j := 0, 0
	for i < len(ra) && j < len(rb) {
		if unicode.IsDigit(ra[i]) && unicode.IsDigit(rb[j]) {
			si, sj := i, j
			for i < len(ra) && unicode.IsDigit(ra[i]) {
				i++
			}
			for j < len(rb) && unicode.IsDigit(rb[j]) {
				j++
			}
			na := strings.TrimLeft(string(ra[si:i]), "0")
			nb := strings.TrimLeft(string(rb[sj:j]), "0")
			if len(na) != len(nb) {
				return len(na) < len(nb)
			}
			if na != nb {
				return na < nb
			}
			continue
		}
		if ra[i] != rb[j] {
			return ra[i] < rb[j]
		}
		i++
		j++
	}
	return len(ra)-i < len(rb)-j
}

var tailSeps = []string{" _ ", " | ", " - ", ": "}

// videoTails finds, for each collection of three or more videos, a series
// name every file name ends with, such as "BREATH - A 30 Day Yoga Journey"
// in "Day 1 - Invite _ BREATH - A 30 Day Yoga Journey".
func videoTails(found []foundFile) map[string]string {
	byColl := map[string][]string{}
	for _, f := range found {
		if f.kind == KindVideo {
			v := ParseVideo(f.inLib)
			byColl[v.CollectionKey] = append(byColl[v.CollectionKey], v.Title)
		}
	}
	out := map[string]string{}
	for k, titles := range byColl {
		if len(titles) < 3 {
			continue
		}
		sort.Strings(titles)
		common := titles[0]
		for _, t := range titles[1:] {
			n := 0
			for n < len(common) && n < len(t) && common[len(common)-1-n] == t[len(t)-1-n] {
				n++
			}
			common = common[len(common)-n:]
		}
		// Cut at the first separator so only whole words are dropped.
		best := -1
		for _, sep := range tailSeps[:2] {
			if i := strings.Index(common, sep); i >= 0 && (best < 0 || i < best) {
				best = i + len(sep)
			}
		}
		if best < 0 {
			continue
		}
		tail := strings.TrimSpace(common[best:])
		if len([]rune(tail)) >= 6 {
			out[k] = tail
		}
	}
	return out
}

// trimTail drops a shared series name from the end of a video's name.
func trimTail(name, tail string) string {
	if tail == "" {
		return name
	}
	for _, sep := range tailSeps {
		if rest, ok := strings.CutSuffix(name, sep+tail); ok && strings.TrimSpace(rest) != "" {
			return strings.TrimSpace(rest)
		}
	}
	return name
}
