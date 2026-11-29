package library

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

func kidsLibrary(t *testing.T) *fixture {
	f := newFixture(t)
	f.write("Media/Movies/Beauty and the Beast (1991)/Beauty and the Beast (1991).mp4", "g")
	f.write("Media/Movies/Heat (1995)/Heat (1995).mp4", "r")
	f.write("Media/Movies/Home Movie (2020)/Home Movie (2020).mp4", "unrated")
	f.write("Media/Shows/Baby Signing Time (2005)/Season 01/S01E01.mp4", "tvy")
	f.write("Media/Videos/Kids/Ms Rachel/002 - Shapes [abcdefghijk].mp4", "2")
	f.write("Media/Videos/Kids/Ms Rachel/001 - Colors [abcdefghijl].mp4", "1")
	f.write("Media/Videos/Kids/Ms Rachel/001 - Colors [abcdefghijl].description", "Learn colors with Ms Rachel.")
	f.write("Media/Videos/Woodworking/Dovetails.mp4", "adult video")
	f.write("Media/Videos/Loose Clip.mp4", "loose")
	f.s.Videos = "Media/Videos"
	f.scan()
	f.db.Exec(`UPDATE titles SET certification = 'G' WHERE name = 'Beauty and the Beast'`)
	f.db.Exec(`UPDATE titles SET certification = 'R' WHERE name = 'Heat'`)
	f.db.Exec(`UPDATE titles SET certification = 'TV-Y' WHERE name = 'Baby Signing Time'`)
	return f
}

func names(list []TitleListItem) []string {
	var out []string
	for _, t := range list {
		out = append(out, t.Name)
	}
	return out
}

func TestKidsSeeOnlyKidSafeTitles(t *testing.T) {
	f := kidsLibrary(t)
	ctx := context.Background()
	u := f.user("daughter")
	kids, _, err := f.s.Browse(ctx, kidsOf(u), BrowseQuery{})
	if err != nil {
		t.Fatal(err)
	}
	got := names(kids)
	want := []string{"Baby Signing Time", "Beauty and the Beast", "Ms Rachel"}
	if len(got) != len(want) {
		t.Fatalf("kids see %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("kids see %v, want %v", got, want)
		}
	}
	all, _, _ := f.s.Browse(ctx, u, BrowseQuery{})
	if len(all) != 7 {
		t.Fatalf("adults see %v", names(all))
	}

	// Admin overrides beat the rating either way.
	var heat, bab int64
	f.db.QueryRow(`SELECT id FROM titles WHERE name = 'Heat'`).Scan(&heat)
	f.db.QueryRow(`SELECT id FROM titles WHERE name = 'Beauty and the Beast'`).Scan(&bab)
	f.s.SetKidsRule(ctx, testAccount, heat, "allow")
	f.s.SetKidsRule(ctx, testAccount, bab, "deny")
	kids, _, _ = f.s.Browse(ctx, kidsOf(u), BrowseQuery{})
	if g := names(kids); len(g) != 3 || g[1] != "Heat" {
		t.Fatalf("after overrides kids see %v", g)
	}
	if _, err := f.s.GetUserTitle(ctx, kidsOf(u), bab); err != ErrNotFound {
		t.Fatalf("denied title visible to kids: %v", err)
	}
	if _, err := f.s.GetUserTitle(ctx, u, bab); err != nil {
		t.Fatalf("adults lost the title: %v", err)
	}
	f.s.SetKidsRule(ctx, testAccount, bab, "")
	if _, err := f.s.GetUserTitle(ctx, kidsOf(u), bab); err != nil {
		t.Fatalf("clearing the override should fall back to G rating: %v", err)
	}
	if err := f.s.SetKidsRule(ctx, testAccount, bab, "maybe"); err == nil {
		t.Fatal("bad override accepted")
	}

	// Files follow their title.
	var heatFile, rachelFile int64
	f.db.QueryRow(`SELECT id FROM media_files WHERE rel_path LIKE '%Dovetails%'`).Scan(&heatFile)
	f.db.QueryRow(`SELECT id FROM media_files WHERE rel_path LIKE '%Colors%'`).Scan(&rachelFile)
	if ok, _ := f.s.KidSafeFile(ctx, kidsOf(Viewer{Account: testAccount}), heatFile); ok {
		t.Fatal("adult video playable by kids")
	}
	if ok, _ := f.s.KidSafeFile(ctx, kidsOf(Viewer{Account: testAccount}), rachelFile); !ok {
		t.Fatal("kids video blocked")
	}

	home, _ := f.s.HomeScreen(ctx, kidsOf(u))
	for _, r := range home.Rows {
		for _, title := range r.Titles {
			switch title.Name {
			case "Home Movie", "Woodworking", "Other Videos":
				t.Fatalf("home row %s shows %s to kids", r.ID, title.Name)
			}
		}
	}
	if home.Rows[0].ID != "videos:Ms Rachel" || home.Rows[0].Title != "Ms Rachel" {
		t.Fatalf("kids home should start with video categories, got %s", home.Rows[0].ID)
	}
}

func TestVideosCollections(t *testing.T) {
	f := kidsLibrary(t)
	ctx := context.Background()
	u := f.user("me")
	vids, _, _ := f.s.Browse(ctx, u, BrowseQuery{Kind: "video"})
	if g := names(vids); len(g) != 3 {
		t.Fatalf("videos %v", g)
	}
	shows, _, _ := f.s.Browse(ctx, u, BrowseQuery{Kind: "show"})
	if g := names(shows); len(g) != 1 || g[0] != "Baby Signing Time" {
		t.Fatalf("Shows should not include video collections: %v", g)
	}
	var id int64
	f.db.QueryRow(`SELECT id FROM titles WHERE name = 'Ms Rachel'`).Scan(&id)
	d, err := f.s.GetTitle(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	_, kidsOK, _ := f.s.KidsRule(ctx, u, id)
	if d.Section != "videos" || !kidsOK || len(d.Seasons) != 1 || len(d.Seasons[0].Episodes) != 2 {
		t.Fatalf("collection %+v", d)
	}
	e1, e2 := d.Seasons[0].Episodes[0], d.Seasons[0].Episodes[1]
	if e1.Name != "001 - Colors" || e1.Overview != "Learn colors with Ms Rachel." || e2.Name != "002 - Shapes" {
		t.Fatalf("episodes %+v / %+v", e1, e2)
	}
	pf, _ := f.s.GetPlayFile(ctx, e1.Files[0].ID)
	if pf.Label() != "Ms Rachel: 001 - Colors" {
		t.Fatalf("label %q", pf.Label())
	}
	// A new video that sorts first renumbers the collection without losing
	// anything.
	f.write("Media/Videos/Kids/Ms Rachel/000 - Hello.mp4", "0")
	f.scan()
	d, _ = f.s.GetTitle(ctx, id)
	if len(d.Seasons[0].Episodes) != 3 || d.Seasons[0].Episodes[0].Name != "000 - Hello" || d.Seasons[0].Episodes[2].Name != "002 - Shapes" {
		t.Fatalf("after adding: %+v", d.Seasons[0].Episodes)
	}
	os.Remove(filepath.Join(f.paths.Root, "Media/Videos/Kids/Ms Rachel/000 - Hello.mp4"))
	f.scan()
	d, _ = f.s.GetTitle(ctx, id)
	if len(d.Seasons[0].Episodes) != 2 {
		t.Fatalf("after removing: %+v", d.Seasons[0].Episodes)
	}
}

func TestMyList(t *testing.T) {
	f := kidsLibrary(t)
	ctx := context.Background()
	u := f.user("me")
	var heat, bab int64
	f.db.QueryRow(`SELECT id FROM titles WHERE name = 'Heat'`).Scan(&heat)
	f.db.QueryRow(`SELECT id FROM titles WHERE name = 'Beauty and the Beast'`).Scan(&bab)
	f.s.SetInList(ctx, u.Profile, heat, true)
	f.s.SetInList(ctx, u.Profile, bab, true)
	f.s.SetInList(ctx, u.Profile, bab, true) // twice is fine
	list, _ := f.s.MyList(ctx, u)
	if len(list) != 2 {
		t.Fatalf("list %v", names(list))
	}
	if kidsList, _ := f.s.MyList(ctx, kidsOf(u)); len(kidsList) != 1 || kidsList[0].Name != "Beauty and the Beast" {
		t.Fatalf("kids list %v", names(kidsList))
	}
	ut, _ := f.s.GetUserTitle(ctx, u, heat)
	if !ut.InList {
		t.Fatal("in_list false")
	}
	f.s.SetInList(ctx, u.Profile, heat, false)
	if list, _ := f.s.MyList(ctx, u); len(list) != 1 {
		t.Fatalf("after removing %v", names(list))
	}
	if err := f.s.SetInList(ctx, u.Profile, 99999, true); err != ErrNotFound {
		t.Fatalf("unknown title: %v", err)
	}
	if home, _ := f.s.HomeScreen(ctx, u); home.Rows[0].ID != "mylist" {
		t.Fatalf("My List row missing: %s", home.Rows[0].ID)
	}
}

func TestParseVideo(t *testing.T) {
	cases := map[string]VideoInfo{
		"Ms Rachel/Colors.mp4":                    {CollectionKey: "Ms Rachel", CollectionName: "Ms Rachel", Category: "Ms Rachel", Title: "Colors"},
		"Kids/Ms Rachel/Colors [dQw4w9WgXcQ].mp4": {CollectionKey: "Kids/Ms Rachel", CollectionName: "Ms Rachel", Category: "Ms Rachel", Kids: true, Title: "Colors"},
		"kids/Colors.mp4":                         {CollectionKey: "Kids", CollectionName: "Kids Videos", Kids: true, Title: "Colors"},
		"Loose_Clip.mp4":                          {CollectionKey: "", CollectionName: "Other Videos", Title: "Loose Clip"},
		"Science/Space/Mars.mp4":                  {CollectionKey: "Science/Space", CollectionName: "Space", Category: "Science", Title: "Mars"},
		"Science/Space/Part 2/Moons.mp4":          {CollectionKey: "Science/Space", CollectionName: "Space", Category: "Science", Title: "Moons"},
		"Kids/Math/Counting/001 - One.mp4":        {CollectionKey: "Kids/Math/Counting", CollectionName: "Counting", Category: "Math", Kids: true, Title: "001 - One"},
	}
	for in, want := range cases {
		if got := ParseVideo(in); got != want {
			t.Errorf("%q: got %+v want %+v", in, got, want)
		}
	}
}

func TestVideoCategories(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.write("Media/Videos/Science/Space/001 - Mars.mp4", "1")
	f.write("Media/Videos/Science/Space/002 - Moons.mp4", "2")
	f.write("Media/Videos/Science/Volcanoes.mp4", "3")
	f.write("Media/Videos/History/Rome/001 - Founding.mp4", "4")
	f.write("Media/Videos/Kids/Math/Counting/001 - One.mp4", "5")
	f.s.Videos = "Media/Videos"
	f.scan()
	u := f.user("me")
	cats, err := f.s.Genres(ctx, Viewer{}, "video")
	if err != nil || strings.Join(cats, ",") != "History,Math,Science" {
		t.Fatalf("categories %v %v", cats, err)
	}
	if kidsCats, _ := f.s.Genres(ctx, kidsOf(Viewer{}), "video"); strings.Join(kidsCats, ",") != "Math" {
		t.Fatalf("kids categories %v", kidsCats)
	}
	if lib, _ := f.s.Genres(ctx, Viewer{}, ""); len(lib) != 0 {
		t.Fatalf("video categories leaked into movie genres: %v", lib)
	}
	sci, _, _ := f.s.Browse(ctx, u, BrowseQuery{Kind: "video", Genre: "Science"})
	if g := names(sci); strings.Join(g, ",") != "Science,Space" {
		t.Fatalf("science %v", g)
	}
	var space int64
	f.db.QueryRow(`SELECT id FROM titles WHERE name = 'Space'`).Scan(&space)
	d, _ := f.s.GetTitle(ctx, space)
	if len(d.Genres) != 1 || d.Genres[0] != "Science" || len(d.Seasons[0].Episodes) != 2 {
		t.Fatalf("space %+v", d)
	}
}

func TestNaturalVideoOrderAndSeriesName(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	for _, d := range []string{"1 - Invite", "10 - Connect", "2 - Arrive", "30 - Begin", "3 - Anchor"} {
		f.write("Media/Videos/Yoga With Adriene/Breath/Day "+d+" _ BREATH - A 30 Day Yoga Journey.mp4", d)
	}
	f.s.Videos = "Media/Videos"
	f.scan()
	var id int64
	f.db.QueryRow(`SELECT id FROM titles WHERE name = 'Breath'`).Scan(&id)
	d, _ := f.s.GetTitle(ctx, id)
	var got []string
	for _, e := range d.Seasons[0].Episodes {
		got = append(got, e.Name)
	}
	want := "Day 1 - Invite,Day 2 - Arrive,Day 3 - Anchor,Day 10 - Connect,Day 30 - Begin"
	if strings.Join(got, ",") != want {
		t.Fatalf("got %v", got)
	}
}

func TestNaturalLess(t *testing.T) {
	in := []string{"Day 10", "day 2", "Day 1", "Day 02b", "Episode", "Day 100", "Day 9"}
	sort.Slice(in, func(i, j int) bool { return naturalLess(in[i], in[j]) })
	if strings.Join(in, ",") != "Day 1,day 2,Day 02b,Day 9,Day 10,Day 100,Episode" {
		t.Fatalf("got %v", in)
	}
}

func TestSaverCopies(t *testing.T) {
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no ffmpeg")
	}
	f := newFixture(t)
	ctx := context.Background()
	dir := filepath.Join(f.paths.Root, "Media/Movies/Big (2020)")
	os.MkdirAll(dir, 0o755)
	src := filepath.Join(dir, "Big (2020).mp4")
	cmd := exec.Command(ff, "-loglevel", "error", "-y", "-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=24:duration=4",
		"-f", "lavfi", "-i", "sine=duration=4", "-c:v", "libx264", "-preset", "ultrafast", "-crf", "5", "-c:a", "aac", "-shortest", src)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("make source: %v %s", err, b)
	}
	f.s.Prober = FFprobe{Path: strings.TrimSuffix(ff, "ffmpeg") + "ffprobe"}
	f.scan()
	var id int64
	f.db.QueryRow(`SELECT id FROM media_files`).Scan(&id)
	c := &SaverCopier{S: f.s, FFmpeg: ff}
	if _, err := c.run(ctx); err != nil {
		t.Fatal(err)
	}
	cp, ok := f.s.SaverCopy(ctx, id)
	if !ok || cp.Original || cp.Size <= 0 {
		t.Fatalf("copy %+v %v", cp, ok)
	}
	fi, _ := os.Stat(src)
	if cp.Size >= fi.Size() {
		t.Fatalf("copy %d not smaller than %d", cp.Size, fi.Size())
	}
	// Changing the source invalidates the copy.
	os.Chtimes(src, time.Now().Add(time.Hour), time.Now().Add(time.Hour))
	f.scan()
	if _, ok := f.s.SaverCopy(ctx, id); ok {
		t.Fatal("stale copy still offered")
	}
	if st := c.Status(ctx); st.Waiting != 1 {
		t.Fatalf("status %+v", st)
	}
	if err := c.DeleteAll(ctx); err != nil {
		t.Fatal(err)
	}
	if ents, _ := os.ReadDir(f.paths.Saver); len(ents) != 0 {
		t.Fatalf("files left: %v", ents)
	}
}

func TestLightEnough(t *testing.T) {
	if !lightEnough(400<<20, 3600, 480) { // ~0.9 Mbps 480p
		t.Fatal("light file not recognized")
	}
	if lightEnough(3<<30, 3600, 1080) {
		t.Fatal("heavy file treated as light")
	}
}

func TestKidsMaturityAndAccountRules(t *testing.T) {
	f := kidsLibrary(t)
	ctx := context.Background()
	dad := f.user("dad")
	other := f.user("neighbor")
	f.db.Exec(`UPDATE titles SET certification = 'PG' WHERE name = 'Home Movie'`)
	little := Viewer{Profile: dad.Profile, Account: dad.Account, Kids: true, Maturity: "little"}
	older := little
	older.Maturity = "older"
	names := func(v Viewer) string {
		list, _, _ := f.s.Browse(ctx, v, BrowseQuery{Kind: "movie"})
		var out []string
		for _, t := range list {
			out = append(out, t.Name)
		}
		return strings.Join(out, ",")
	}
	if got := names(little); got != "Beauty and the Beast" {
		t.Fatalf("little sees %s", got)
	}
	if got := names(older); got != "Beauty and the Beast,Home Movie" {
		t.Fatalf("older sees %s", got)
	}
	// Rules belong to the account that sets them.
	var heat int64
	f.db.QueryRow(`SELECT id FROM titles WHERE name = 'Heat'`).Scan(&heat)
	if err := f.s.SetKidsRule(ctx, dad.Account, heat, "allow"); err != nil {
		t.Fatal(err)
	}
	if got := names(little); !strings.Contains(got, "Heat") {
		t.Fatalf("allowed title missing: %s", got)
	}
	neighborKid := Viewer{Profile: other.Profile, Account: other.Account, Kids: true, Maturity: "teen"}
	if got := names(neighborKid); strings.Contains(got, "Heat") {
		t.Fatalf("another account's rule leaked: %s", got)
	}
	rule, allowed, _ := f.s.KidsRule(ctx, dad, heat)
	if rule != "allow" || !allowed {
		t.Fatalf("rule %q %v", rule, allowed)
	}
	if err := f.s.SetKidsRule(ctx, dad.Account, heat, "bogus"); err == nil {
		t.Fatal("bad rule accepted")
	}
}

func TestTrackWatchingAddsUpPlayTime(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	u := f.user("kid")
	t0 := time.Date(2026, 11, 29, 15, 0, 0, 0, time.Local)
	// Saves every 10 seconds while playing; a long gap is a pause.
	for _, at := range []int{0, 10, 20, 30, 600, 610} {
		if err := f.s.TrackWatching(ctx, u.Profile, t0.Add(time.Duration(at)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.s.ScreenTimeToday(ctx, u.Profile, t0); got != 40 {
		t.Fatalf("watched %v seconds, want 40", got)
	}
	// Tomorrow starts from zero.
	if got := f.s.ScreenTimeToday(ctx, u.Profile, t0.Add(24*time.Hour)); got != 0 {
		t.Fatalf("tomorrow %v", got)
	}
	f.s.ResetScreenTime(ctx, u.Profile, t0)
	if got := f.s.ScreenTimeToday(ctx, u.Profile, t0); got != 0 {
		t.Fatalf("after reset %v", got)
	}
}

// A drive hiccup must not wipe the library, watch progress or kids rules.
func TestScanKeepsEntriesWhenFolderUnreadable(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.write("Media/Movies/Up (2009)/Up (2009).mp4", "up")
	f.write("Media/Shows/Bluey (2018)/Season 01/S01E01.mp4", "b")
	f.scan()
	u := f.user("dad")
	var upFile, upTitle int64
	f.db.QueryRow(`SELECT id, title_id FROM media_files WHERE rel_path LIKE '%Up%'`).Scan(&upFile, &upTitle)
	f.s.SaveProgress(ctx, u.Profile, upFile, 30, 100)
	f.s.SetKidsRule(ctx, u.Account, upTitle, "deny")

	// The Movies folder vanishes for a moment (cable wiggle).
	movies := filepath.Join(f.paths.Root, "Media/Movies")
	os.Rename(movies, movies+".away")
	f.scan()
	var n int
	f.db.QueryRow(`SELECT COUNT(*) FROM media_files`).Scan(&n)
	if n != 2 {
		t.Fatalf("files after glitch: %d, want 2", n)
	}
	if rule, _, _ := f.s.KidsRule(ctx, u, upTitle); rule != "deny" {
		t.Fatalf("kids rule lost: %q", rule)
	}
	if p, _ := f.s.ProgressFor(ctx, u.Profile); p[upFile].PositionS != 30 {
		t.Fatalf("progress lost: %+v", p)
	}
	// Back again: nothing changed. Then a real delete is still noticed.
	os.Rename(movies+".away", movies)
	f.scan()
	os.RemoveAll(filepath.Join(movies, "Up (2009)"))
	f.scan()
	f.db.QueryRow(`SELECT COUNT(*) FROM media_files`).Scan(&n)
	if n != 1 {
		t.Fatalf("files after a real delete: %d, want 1", n)
	}
}
