package library

import (
	"context"
	"testing"
)

// user makes an account with one grown up profile of the same name.
func (f *fixture) user(name string) Viewer {
	f.t.Helper()
	r, err := f.db.Exec(`INSERT INTO users (username, password_hash, role) VALUES (?, 'x', 'viewer')`, name)
	if err != nil {
		f.t.Fatal(err)
	}
	id, _ := r.LastInsertId()
	r, err = f.db.Exec(`INSERT INTO profiles (user_id, name, created_at) VALUES (?, ?, 'now')`, id, name)
	if err != nil {
		f.t.Fatal(err)
	}
	pid, _ := r.LastInsertId()
	return Viewer{Profile: pid, Account: id}
}

// testAccount is the first account a test makes.
const testAccount = 1

// kidsOf is the same viewer as a kids profile at the default level.
func kidsOf(v Viewer) Viewer {
	if v.Account == 0 {
		v.Account = testAccount
	}
	v.Kids, v.Maturity = true, "kids"
	return v
}

func (f *fixture) fileID(like string) int64 {
	f.t.Helper()
	var id int64
	if err := f.db.QueryRow(`SELECT id FROM media_files WHERE rel_path LIKE ?`, "%"+like+"%").Scan(&id); err != nil {
		f.t.Fatalf("file %s: %v", like, err)
	}
	return id
}

func libraryForBrowse(t *testing.T) *fixture {
	f := newFixture(t)
	f.write("Media/Shows/Baby Signing Time (2005)/Season 01/Baby Signing Time (2005) - S01E01 - My First Signs.mp4", "1")
	f.write("Media/Shows/Baby Signing Time (2005)/Season 01/Baby Signing Time (2005) - S01E02.mp4", "22")
	f.write("Media/Shows/Baby Signing Time (2005)/Season 02/Baby Signing Time (2005) - S02E01.mp4", "333")
	f.write("Media/Shows/Baby Signing Time (2005)/Specials/S00E01.mp4", "4444")
	f.write("Media/Movies/Up (2009)/Up (2009).mp4", "55555")
	f.write("Media/Movies/Heat (1995)/Heat (1995).mp4", "666666")
	f.scan() // fake prober: every file 60 seconds long
	f.db.Exec(`UPDATE titles SET genres = '["Family","Animation"]', cast_json = '[{"name":"Ed Asner"}]' WHERE name = 'Up'`)
	f.db.Exec(`UPDATE titles SET genres = '["Crime"]', rating = 8.3 WHERE name = 'Heat'`)
	f.db.Exec(`UPDATE titles SET genres = '["Family"]' WHERE name = 'Baby Signing Time'`)
	return f
}

func TestProgressAndNextUp(t *testing.T) {
	f := libraryForBrowse(t)
	ctx := context.Background()
	u := f.user("kid")
	ep1, ep2 := f.fileID("S01E01"), f.fileID("S01E02")

	done, err := f.s.SaveProgress(ctx, u.Profile, ep1, 20, 0)
	if err != nil || done {
		t.Fatalf("20s of 60: done=%v err=%v", done, err)
	}
	var showID int64
	f.db.QueryRow(`SELECT id FROM titles WHERE name = 'Baby Signing Time'`).Scan(&showID)
	ut, _ := f.s.GetUserTitle(ctx, u, showID)
	if ut.Play == nil || ut.Play.FileID != ep1 || ut.Play.Resume {
		t.Fatalf("under 30s should start from the top: %+v", ut.Play)
	}
	f.s.SaveProgress(ctx, u.Profile, ep1, 45, 60)
	ut, _ = f.s.GetUserTitle(ctx, u, showID)
	if !ut.Play.Resume || ut.Play.PositionS != 45 {
		t.Fatalf("resume: %+v", ut.Play)
	}
	if p := ut.Seasons[1].Episodes[0].Files[0].Progress; p == nil || p.PositionS != 45 {
		t.Fatalf("episode progress: %+v", p)
	}
	// Finishing episode 1 makes episode 2 next up.
	if done, _ := f.s.SaveProgress(ctx, u.Profile, ep1, 58, 60); !done {
		t.Fatal("58 of 60 seconds should count as watched")
	}
	ut, _ = f.s.GetUserTitle(ctx, u, showID)
	if ut.Play.FileID != ep2 || ut.Play.Resume || ut.Play.Label != "Baby Signing Time S1 E2" {
		t.Fatalf("next up: %+v", ut.Play)
	}
	if next, _ := f.s.NextFile(ctx, ep1); next != ep2 {
		t.Fatalf("NextFile = %d", next)
	}
	// Specials come after the regular seasons.
	s2 := f.fileID("S02E01")
	if next, _ := f.s.NextFile(ctx, s2); next != f.fileID("S00E01") {
		t.Fatalf("after last episode: %d", next)
	}
	cw, _ := f.s.ContinueWatching(ctx, u, 10)
	if len(cw) != 1 || cw[0].FileID != ep2 {
		t.Fatalf("continue watching: %+v", cw)
	}
	// Another user's progress is separate.
	if cw, _ := f.s.ContinueWatching(ctx, f.user("other"), 10); len(cw) != 0 {
		t.Fatalf("leaked progress: %+v", cw)
	}
	if _, err := f.s.SaveProgress(ctx, u.Profile, 99999, 1, 1); err != ErrNotFound {
		t.Fatalf("unknown file: %v", err)
	}
}

func TestMarkWatchedAndFilters(t *testing.T) {
	f := libraryForBrowse(t)
	ctx := context.Background()
	u := f.user("kid")
	var upID int64
	f.db.QueryRow(`SELECT id FROM titles WHERE name = 'Up'`).Scan(&upID)
	if err := f.s.SetWatched(ctx, u.Profile, upID, 0, true); err != nil {
		t.Fatal(err)
	}
	ut, _ := f.s.GetUserTitle(ctx, u, upID)
	if !ut.Watched {
		t.Fatal("Up should be watched")
	}
	watched, n, _ := f.s.Browse(ctx, u, BrowseQuery{Watched: "watched"})
	if n != 1 || watched[0].Name != "Up" {
		t.Fatalf("watched filter: %v", watched)
	}
	_, n, _ = f.s.Browse(ctx, u, BrowseQuery{Watched: "unwatched"})
	if n != 2 {
		t.Fatalf("unwatched count %d", n)
	}
	f.s.SetWatched(ctx, u.Profile, upID, 0, false)
	if ut, _ := f.s.GetUserTitle(ctx, u, upID); ut.Watched {
		t.Fatal("unmark failed")
	}
}

func TestBrowseSearchAndSort(t *testing.T) {
	f := libraryForBrowse(t)
	ctx := context.Background()
	u := f.user("kid")
	check := func(q BrowseQuery, want ...string) {
		t.Helper()
		list, total, err := f.s.Browse(ctx, u, q)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, x := range list {
			got = append(got, x.Name)
		}
		if total != len(want) || len(got) != len(want) {
			t.Fatalf("%+v: got %v (total %d), want %v", q, got, total, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%+v: got %v, want %v", q, got, want)
			}
		}
	}
	check(BrowseQuery{}, "Baby Signing Time", "Heat", "Up")
	check(BrowseQuery{Kind: "movie"}, "Heat", "Up")
	check(BrowseQuery{Genre: "Family"}, "Baby Signing Time", "Up")
	check(BrowseQuery{Q: "asner"}, "Up")                      // cast
	check(BrowseQuery{Q: "first signs"}, "Baby Signing Time") // episode name
	check(BrowseQuery{Q: "100%"})                             // LIKE wildcards are escaped
	check(BrowseQuery{Sort: "rating"}, "Heat", "Baby Signing Time", "Up")
	genres, _ := f.s.Genres(ctx, Viewer{}, "")
	if len(genres) != 3 || genres[0] != "Family" {
		t.Fatalf("genres %v", genres)
	}
	home, err := f.s.HomeScreen(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, r := range home.Rows {
		ids = append(ids, r.ID)
	}
	if len(ids) < 3 || ids[0] != "shows" || ids[1] != "movies" || ids[2] != "genre:Family" {
		t.Fatalf("rows %v", ids)
	}
}

func TestMP4PreferredOverMKV(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.write("Media/Shows/Baby Signing Time (2005)/Season 01/Baby Signing Time (2005) - S01E01.mkv", "rip")
	f.write("Media/Shows/Baby Signing Time (2005)/Season 01/Baby Signing Time (2005) - S01E01.mp4", "converted")
	f.write("Media/Shows/Baby Signing Time (2005)/Season 01/Baby Signing Time (2005) - S01E02.mp4", "two")
	f.write("Media/Movies/Up (2009)/Up (2009).mkv", "rip")
	f.write("Media/Movies/Up (2009)/Up (2009).mp4", "converted")
	f.scan()
	u := f.user("kid")
	mp4 := f.fileID("S01E01.mp4")
	var showID, upID int64
	f.db.QueryRow(`SELECT id FROM titles WHERE name = 'Baby Signing Time'`).Scan(&showID)
	f.db.QueryRow(`SELECT id FROM titles WHERE name = 'Up'`).Scan(&upID)

	ut, _ := f.s.GetUserTitle(ctx, u, showID)
	if ut.Play.FileID != mp4 {
		t.Fatalf("play target %d, want the MP4 %d", ut.Play.FileID, mp4)
	}
	if got := ut.Seasons[0].Episodes[0].Files[0].ID; got != mp4 {
		t.Fatalf("episode's first file %d, want the MP4", got)
	}
	// Next after episode 1 is episode 2, not the other copy of episode 1.
	if next, _ := f.s.NextFile(ctx, mp4); next != f.fileID("S01E02.mp4") {
		t.Fatalf("next = %d", next)
	}
	up, _ := f.s.GetUserTitle(ctx, u, upID)
	if up.Play.FileID != f.fileID("Up (2009).mp4") {
		t.Fatal("movie should play the MP4")
	}
}
