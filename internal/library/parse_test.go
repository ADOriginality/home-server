package library

import (
	"errors"
	"testing"
)

func TestParseMovie(t *testing.T) {
	cases := []struct {
		rel   string
		name  string
		year  int
		tmdb  int
		key   string
		part  int
		extra bool
	}{
		{"The Matrix (1999)/The Matrix (1999).mp4", "The Matrix", 1999, 0, "The Matrix (1999)", 0, false},
		{"The Matrix (1999) [tmdbid-603]/The Matrix (1999).mp4", "The Matrix", 1999, 603, "The Matrix (1999) [tmdbid-603]", 0, false},
		{"The Matrix (1999) {tmdb-603}/movie.mkv", "The Matrix", 1999, 603, "The Matrix (1999) {tmdb-603}", 0, false},
		{"The Matrix (1999) [imdbid-tt0133093]/x.mp4", "The Matrix", 1999, 0, "The Matrix (1999) [imdbid-tt0133093]", 0, false},
		{"Heat (1995)/Heat.mkv", "Heat", 1995, 0, "Heat (1995)", 0, false},
		{"Heat/Heat (1995).mkv", "Heat", 1995, 0, "Heat", 0, false},
		{"Alien (1979)/Alien (1979) - Director's Cut.mp4", "Alien", 1979, 0, "Alien (1979)", 0, false},
		{"Loose Movie (2004).mp4", "Loose Movie", 2004, 0, "Loose Movie (2004).mp4", 0, false},
		{"Loose Movie Without Year.mkv", "Loose Movie Without Year", 0, 0, "Loose Movie Without Year.mkv", 0, false},
		{"The.Dark.Knight.2008.1080p.BluRay.x264.mkv", "The Dark Knight", 2008, 0, "The.Dark.Knight.2008.1080p.BluRay.x264.mkv", 0, false},
		{"Spirited_Away_2001_DVDRip.avi", "Spirited Away", 2001, 0, "Spirited_Away_2001_DVDRip.avi", 0, false},
		{"2001 A Space Odyssey (1968)/2001 A Space Odyssey (1968).mp4", "2001 A Space Odyssey", 1968, 0, "2001 A Space Odyssey (1968)", 0, false},
		{"2012 (2009)/2012 (2009).mp4", "2012", 2009, 0, "2012 (2009)", 0, false},
		{"1917 (2019)/1917.mp4", "1917", 2019, 0, "1917 (2019)", 0, false},
		{"Blade Runner 2049 (2017)/Blade Runner 2049 (2017).mp4", "Blade Runner 2049", 2017, 0, "Blade Runner 2049 (2017)", 0, false},
		{"Kill Bill (2003)/Kill Bill (2003) - part1.mp4", "Kill Bill", 2003, 0, "Kill Bill (2003)", 1, false},
		{"Kill Bill (2003)/Kill Bill (2003) - cd2.mp4", "Kill Bill", 2003, 0, "Kill Bill (2003)", 2, false},
		{"Lord of the Rings (2001)/Lord of the Rings (2001) disc 2.mkv", "Lord of the Rings", 2001, 0, "Lord of the Rings (2001)", 2, false},
		{"The Matrix (1999)/extras/Making Of.mp4", "The Matrix", 1999, 0, "The Matrix (1999)", 0, true},
		{"The Matrix (1999)/Behind The Scenes/clip.mp4", "The Matrix", 1999, 0, "The Matrix (1999)", 0, true},
		{"The Matrix (1999)/The Matrix (1999)-trailer.mp4", "The Matrix", 1999, 0, "The Matrix (1999)", 0, true},
		{"Up (2009)/Up (2009).m4v", "Up", 2009, 0, "Up (2009)", 0, false},
		{"Amélie (2001)/Amélie (2001).mkv", "Amélie", 2001, 0, "Amélie (2001)", 0, false},
		{"Baby Signing Time Vol 1 (2005)/Baby Signing Time Vol 1 (2005).mp4", "Baby Signing Time Vol 1", 2005, 0, "Baby Signing Time Vol 1 (2005)", 0, false},
		{`Windows (2020)\Windows (2020).mp4`, "Windows", 2020, 0, "Windows (2020)", 0, false},
		{"Nested (2010)/Disc 1/title_t00.mkv", "Nested", 2010, 0, "Nested (2010)", 0, false},
	}
	for _, c := range cases {
		m, err := ParseMovie(c.rel)
		if err != nil {
			t.Errorf("%q: %v", c.rel, err)
			continue
		}
		if m.Name != c.name || m.Year != c.year || m.TMDBID != c.tmdb || m.Key != c.key || m.Part != c.part || m.Extra != c.extra {
			t.Errorf("%q:\n got  name=%q year=%d tmdb=%d key=%q part=%d extra=%v\n want name=%q year=%d tmdb=%d key=%q part=%d extra=%v",
				c.rel, m.Name, m.Year, m.TMDBID, m.Key, m.Part, m.Extra,
				c.name, c.year, c.tmdb, c.key, c.part, c.extra)
		}
	}
}

func TestParseEpisode(t *testing.T) {
	cases := []struct {
		rel     string
		show    string
		year    int
		season  int
		episode int
		end     int
		title   string
		extra   bool
	}{
		{"The Office (2005)/Season 02/The Office (2005) - S02E01.mp4", "The Office", 2005, 2, 1, 1, "", false},
		{"The Office (2005)/Season 2/The Office - S02E03 - The Dundies.mkv", "The Office", 2005, 2, 3, 3, "The Dundies", false},
		{"The Office (2005)/Season 02/s02e04.mkv", "The Office", 2005, 2, 4, 4, "", false},
		{"The Office (2005)/Season 01/The Office (2005) - S01E01-E02.mp4", "The Office", 2005, 1, 1, 2, "", false},
		{"The Office (2005)/Season 01/The Office (2005) - S01E01E02.mp4", "The Office", 2005, 1, 1, 2, "", false},
		{"The Office (2005)/Season 01/The Office (2005) - S01E05-06.mp4", "The Office", 2005, 1, 5, 6, "", false},
		{"The Office (2005)/Season 03/3x07 - Branch Wars.avi", "The Office", 2005, 3, 7, 7, "Branch Wars", false},
		{"The Office (2005)/Season 03/03x08-09.avi", "The Office", 2005, 3, 8, 9, "", false},
		{"The Office (2005)/Season 04/Episode 5.mp4", "The Office", 2005, 4, 5, 5, "", false},
		{"The Office (2005)/Season 04/Ep.06 - Launch Party.mp4", "The Office", 2005, 4, 6, 6, "Launch Party", false},
		{"The Office (2005)/Season 04/07 - Money.mp4", "The Office", 2005, 4, 7, 7, "Money", false},
		{"The Office (2005)/Specials/The Office - S00E01 - Webisode.mp4", "The Office", 2005, 0, 1, 1, "Webisode", false},
		{"The Office (2005)/Specials/Episode 2.mp4", "The Office", 2005, 0, 2, 2, "", false},
		{"The Office (2005)/Season 00/S00E03.mp4", "The Office", 2005, 0, 3, 3, "", false},
		{"The Office (2005)/S05/S05E01.mp4", "The Office", 2005, 5, 1, 1, "", false},
		{"The Office (2005)/Series 6/S06E02.mp4", "The Office", 2005, 6, 2, 2, "", false},
		{"The Office (2005)/The Office S07E03.mkv", "The Office", 2005, 7, 3, 3, "", false},
		{"The Office (2005)/The.Office.S08E04.Dinner.Party.720p.HDTV.x264.mkv", "The Office", 2005, 8, 4, 4, "Dinner Party", false},
		{"The Office (2005) [tmdbid-2316]/Season 01/S01E01.mp4", "The Office", 2005, 1, 1, 1, "", false},
		{"Doctor Who (2005)/Season 01/Doctor Who (2005) - S01E01 - Rose.mp4", "Doctor Who", 2005, 1, 1, 1, "Rose", false},
		{"Planet Earth/Season 01/Planet Earth - S01E11.mkv", "Planet Earth", 0, 1, 11, 11, "", false},
		{"Long Show (1990)/Season 12/Long Show - S12E123.mp4", "Long Show", 1990, 12, 123, 123, "", false},
		{"Baby Signing Time (2005)/Season 01/Baby Signing Time (2005) - S01E01.mp4", "Baby Signing Time", 2005, 1, 1, 1, "", false},
		{"Baby Signing Time (2005)/Season 01/Baby Signing Time (2005) - S01E02 - Lets Go Out.mp4", "Baby Signing Time", 2005, 1, 2, 2, "Lets Go Out", false},
		{"Baby Signing Time (2005)/Season 1/E03.mkv", "Baby Signing Time", 2005, 1, 3, 3, "", false},
		{`Windows Show (2010)\Season 01\Windows Show - S01E02.mp4`, "Windows Show", 2010, 1, 2, 2, "", false},
		{"The Office (2005)/Season 02/extras/Bloopers.mp4", "The Office", 2005, 0, 0, 0, "", true},
		{"The Office (2005)/Season 01/S01E01-trailer.mp4", "The Office", 2005, 1, 1, 1, "", true},
	}
	for _, c := range cases {
		e, err := ParseEpisode(c.rel)
		if err != nil {
			t.Errorf("%q: %v", c.rel, err)
			continue
		}
		if e.Show.Name != c.show || e.Show.Year != c.year || e.Season != c.season || e.Episode != c.episode ||
			e.EpisodeEnd != c.end || e.EpisodeName != c.title || e.Extra != c.extra {
			t.Errorf("%q:\n got  show=%q year=%d S%dE%d-%d title=%q extra=%v\n want show=%q year=%d S%dE%d-%d title=%q extra=%v",
				c.rel, e.Show.Name, e.Show.Year, e.Season, e.Episode, e.EpisodeEnd, e.EpisodeName, e.Extra,
				c.show, c.year, c.season, c.episode, c.end, c.title, c.extra)
		}
	}
}

func TestParseEpisodeErrors(t *testing.T) {
	if _, err := ParseEpisode("Loose Episode S01E01.mp4"); !errors.Is(err, ErrLooseShowFile) {
		t.Errorf("loose file: %v", err)
	}
	for _, rel := range []string{
		"The Office (2005)/random video.mp4",
		"The Office (2005)/Season 01/title_t00.mkv",
		"The Office (2005)/Season 01/Pilot.mkv",
	} {
		if _, err := ParseEpisode(rel); !errors.Is(err, ErrNoEpisode) {
			t.Errorf("%q: got %v, want ErrNoEpisode", rel, err)
		}
	}
}

func TestParseNameKeepsWordsThatLookLikeTags(t *testing.T) {
	// Words such as "Dvd" or "Scene" should only be dropped as trailing junk,
	// not when they are the start of the name.
	if got := ParseName("DVD Collection (2000)").Name; got != "DVD Collection" {
		t.Errorf("got %q", got)
	}
}

func TestSortName(t *testing.T) {
	cases := map[string]string{
		"The Matrix": "matrix", "A Bug's Life": "bug's life", "An American Tail": "american tail",
		"Up": "up", "The": "the", "Theodore": "theodore",
	}
	for in, want := range cases {
		if got := SortName(in); got != want {
			t.Errorf("SortName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIsVideo(t *testing.T) {
	for _, f := range []string{"a.mp4", "B.MKV", "c.m4v", "d.avi", "e.VOB"} {
		if !IsVideo(f) {
			t.Errorf("%s should be video", f)
		}
	}
	for _, f := range []string{"README.txt", "poster.jpg", "movie.srt", "movie.nfo", "noext"} {
		if IsVideo(f) {
			t.Errorf("%s should not be video", f)
		}
	}
}
