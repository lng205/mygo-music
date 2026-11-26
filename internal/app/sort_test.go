package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

func sortTestTracks() []music.Track {
	t1 := song("1", "Track 10", "周杰伦")
	t1.Album = music.Album{ID: "a1", Name: "范特西", Released: "2001-09-14"}
	t1.Duration = 210000
	t1.AddedAt = 1000
	t1.PlayCount = 2

	t2 := song("2", "Track 2", "阿桑")
	t2.Album = music.Album{ID: "a2", Name: "受了点伤", Released: "2024-05-01"}
	t2.Duration = 260000
	t2.AddedAt = 3000

	t3 := song("3", "晴天", "周杰伦")
	t3.Album = music.Album{ID: "a3", Name: "叶惠美", Released: "2020-03-15"}
	t3.Duration = 269000
	t3.AddedAt = 2000
	t3.PlayCount = 10

	t4 := song("4", "安静", "蔡依林")
	t4.Album = music.Album{ID: "a4", Name: "城堡"}
	t4.Duration = 0
	t4.AddedAt = 0

	t5 := song("5", "Blank", "")
	t5.Album = music.Album{ID: "a5", Name: "", Released: "2010-01-01"}
	t5.Duration = 180000
	t5.AddedAt = 2500

	return []music.Track{t1, t2, t3, t4, t5}
}

func trackIDs(tracks []music.Track) []string {
	ids := make([]string, len(tracks))
	for i := range tracks {
		ids[i] = tracks[i].ID
	}
	return ids
}

// Sorting by title orders Chinese pinyin, English, and natural numbers, keeping empty values last.
func TestSortByTitlePinyinAndNumeric(t *testing.T) {
	a := newTestApp()
	tracks := []music.Track{
		song("1", "Track 10", "A"),
		song("2", "周杰伦之歌", "A"),
		song("3", "阿飞", "A"),
		song("4", "Track 2", "A"),
		song("5", "", "A"),
		song("6", "林俊杰之歌", "A"),
		song("7", "陈奕迅之歌", "A"),
	}
	key := playlistSortKey("fake", "10")
	a.setSort(key, trackSort{Field: sortTitle, Desc: false})
	got := trackIDs(a.sortedTracks(key, tracks))
	want := []string{"4", "1", "3", "7", "6", "2", "5"}
	if !slices.Equal(got, want) {
		t.Fatalf("asc title order = %v, want %v", got, want)
	}

	a.setSort(key, trackSort{Field: sortTitle, Desc: true})
	gotDesc := trackIDs(a.sortedTracks(key, tracks))
	wantDesc := []string{"2", "6", "7", "3", "1", "4", "5"}
	if !slices.Equal(gotDesc, wantDesc) {
		t.Fatalf("desc title order = %v, want %v", gotDesc, wantDesc)
	}
}

// Sorting by artist tie-breaks by album then title, while sorting by album preserves original track order.
func TestSortArtistAndAlbumTieBreakers(t *testing.T) {
	a := newTestApp()
	tracks := sortTestTracks()
	key := playlistSortKey("fake", "10")

	a.setSort(key, trackSort{Field: sortArtist, Desc: false})
	gotArtist := trackIDs(a.sortedTracks(key, tracks))
	// 阿(2) < 蔡(4) < 周(1,3: 范特西 < 叶惠美) < empty(5)
	wantArtist := []string{"2", "4", "1", "3", "5"}
	if !slices.Equal(gotArtist, wantArtist) {
		t.Fatalf("artist order = %v, want %v", gotArtist, wantArtist)
	}

	sameAlbum := []music.Track{
		{ID: "1", Name: "Zebra", Album: music.Album{Name: "Same"}},
		{ID: "2", Name: "Alpha", Album: music.Album{Name: "Same"}},
		{ID: "3", Name: "First", Album: music.Album{Name: "Before"}},
	}
	a.setSort(key, trackSort{Field: sortAlbum, Desc: false})
	gotAlbum := trackIDs(a.sortedTracks(key, sameAlbum))
	if !slices.Equal(gotAlbum, []string{"3", "1", "2"}) {
		t.Fatalf("album order = %v, want [3 1 2]", gotAlbum)
	}
}

// Numeric dimensions put zero/missing values at the end for both ascending and descending orders.
func TestSortNumericAndPlayCounts(t *testing.T) {
	a := newTestApp()
	tracks := sortTestTracks()
	for i := range tracks {
		tracks[i].Source = "fake"
	}
	// Record 5 local plays for track 2 (source has 0; track 1 has 2; track 3 has 10).
	for range 5 {
		a.recordPlay(tracks[1])
	}
	key := playlistSortKey("fake", "10")

	a.setSort(key, trackSort{Field: sortPlays, Desc: true})
	if got := trackIDs(a.sortedTracks(key, tracks)); !slices.Equal(got, []string{"3", "2", "1", "4", "5"}) {
		t.Fatalf("plays desc = %v, want [3 2 1 4 5]", got)
	}

	a.setSort(key, trackSort{Field: sortAdded, Desc: true})
	if got := trackIDs(a.sortedTracks(key, tracks)); !slices.Equal(got, []string{"2", "5", "3", "1", "4"}) {
		t.Fatalf("added desc = %v, want [2 5 3 1 4]", got)
	}

	a.setSort(key, trackSort{Field: sortDuration, Desc: false})
	if got := trackIDs(a.sortedTracks(key, tracks)); !slices.Equal(got, []string{"5", "1", "2", "3", "4"}) {
		t.Fatalf("duration asc = %v, want [5 1 2 3 4]", got)
	}

	a.setSort(key, trackSort{Field: sortReleased, Desc: true})
	if got := trackIDs(a.sortedTracks(key, tracks)); !slices.Equal(got, []string{"2", "3", "5", "1", "4"}) {
		t.Fatalf("released desc = %v, want [2 3 5 1 4]", got)
	}
	a.setSort(key, trackSort{Field: sortReleased, Desc: false})
	if got := trackIDs(a.sortedTracks(key, tracks)); !slices.Equal(got, []string{"1", "5", "3", "2", "4"}) {
		t.Fatalf("released asc = %v, want [1 5 3 2 4]", got)
	}

	a.setSort(key, trackSort{Field: sortDefault, Desc: true})
	if got := trackIDs(a.sortedTracks(key, tracks)); !slices.Equal(got, []string{"5", "4", "3", "2", "1"}) {
		t.Fatalf("default reversed = %v, want [5 4 3 2 1]", got)
	}
}

// Choosing a sort from the playlist header reorders tracks, flips direction on re-select, and plays in sorted order.
func TestPlaylistHeaderSortUIAndQueue(t *testing.T) {
	a := editTestApp()
	a.playlists["10"] = &music.Playlist{
		ID:   "10",
		Name: "通勤",
		Mine: true,
		Tracks: []music.Track{
			song("1", "一张相片", "林宥嘉"),
			song("2", "宝船", "DOUDOU"),
			song("3", "晴天", "周杰伦"),
		},
	}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	if err := tt.Click("Sort"); err != nil {
		t.Fatalf("open sort menu: %v", err)
	}
	menu := tt.Menu()
	if slices.Contains(menu, "Date Added") || slices.Contains(menu, "Release Date") {
		t.Fatalf("unexpected optional sort items without track metadata: %v", menu)
	}
	if err := tt.ChooseMenuItem("Title"); err != nil {
		t.Fatalf("choose Title: %v (menu=%v)", err, menu)
	}
	tt.Frame()

	// Title ascending (pinyin + Latin): 宝船(2) -> 晴天(3) -> 一张相片(1).
	if err := tt.Click("Play"); err != nil {
		t.Fatalf("click Play: %v", err)
	}
	tt.Frame()
	if got := trackIDs(a.pl.Queue()); !slices.Equal(got, []string{"2", "3", "1"}) {
		t.Fatalf("queue after Title asc = %v, want [2 3 1]", got)
	}

	// Re-selecting Title flips it to descending.
	if err := tt.Click("Sort: Title ↑"); err != nil {
		t.Fatalf("open active sort menu: %v", err)
	}
	if err := tt.ChooseMenuItem("Title"); err != nil {
		t.Fatalf("re-choose Title: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Play"); err != nil {
		t.Fatalf("click Play after desc: %v", err)
	}
	tt.Frame()
	if got := trackIDs(a.pl.Queue()); !slices.Equal(got, []string{"1", "3", "2"}) {
		t.Fatalf("queue after Title desc = %v, want [1 3 2]", got)
	}

	// Switching back to Playlist Order restores original order.
	if err := tt.Click("Sort: Title ↓"); err != nil {
		t.Fatalf("open desc sort menu: %v", err)
	}
	if err := tt.ChooseMenuItem("Playlist Order"); err != nil {
		t.Fatalf("choose Playlist Order: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Play"); err != nil {
		t.Fatalf("click Play after default: %v", err)
	}
	tt.Frame()
	if got := trackIDs(a.pl.Queue()); !slices.Equal(got, []string{"1", "2", "3"}) {
		t.Fatalf("queue after Default = %v, want [1 2 3]", got)
	}
}

// Choosing a non-default sort on Liked Songs loads remaining pages and exposes Date Added / Release Date when present.
func TestLikedSortLoadsRemainingPagesAndOptionalItems(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	lib := a.library
	t1 := song("1", "后来的歌", "歌手B")
	t1.AddedAt = 100
	t1.Album.Released = "2022-01-01"
	t2 := song("2", "先前的歌", "歌手A")
	t2.AddedAt = 200
	t2.Album.Released = "2024-06-01"
	lib.likedList = []music.Track{t1}
	lib.likedPaged = paged{loaded: true, more: true}
	lib.liked = map[string]bool{"1": true}
	fake(a).liked = func(offset int) (*music.Page, error) {
		if offset == 1 {
			return &music.Page{Tracks: []music.Track{t2}, More: false}, nil
		}
		return &music.Page{}, nil
	}
	a.route = route{page: pageLiked, src: "fake"}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	if err := tt.Click("Sort"); err != nil {
		t.Fatalf("open liked sort menu: %v", err)
	}
	menu := tt.Menu()
	if !slices.Contains(menu, "Date Added") || !slices.Contains(menu, "Release Date") {
		t.Fatalf("missing optional sort items when metadata present: %v", menu)
	}
	if err := tt.ChooseMenuItem("Date Added"); err != nil {
		t.Fatalf("choose Date Added: %v", err)
	}
	tt.Frame()

	until(t, ch, func() bool { return !lib.likedPaged.more && len(lib.likedList) == 2 })
	tt.Frame()

	if err := tt.Click("Play"); err != nil {
		t.Fatalf("click Play on liked: %v", err)
	}
	tt.Frame()
	if got := trackIDs(a.pl.Queue()); !slices.Equal(got, []string{"2", "1"}) {
		t.Fatalf("liked queue after Date Added desc = %v, want [2 1]", got)
	}
	if got := a.sortOf(likedSortKey("fake")); got != (trackSort{Field: sortAdded, Desc: true}) {
		t.Fatalf("persisted liked sort = %+v, want added desc", got)
	}
}

// Recording a play updates the displayed count without reordering the open list, and re-entering re-sorts it.
func TestPlayCountSortStaysStableWhilePlaying(t *testing.T) {
	a := editTestApp()
	t1 := song("1", "第一首", "歌手A")
	t1.Source = "fake"
	t1.PlayCount = 3
	t2 := song("2", "第二首", "歌手B")
	t2.Source = "fake"
	t2.PlayCount = 1
	a.playlists["10"] = &music.Playlist{
		ID:     "10",
		Name:   "通勤",
		Mine:   true,
		Tracks: []music.Track{t1, t2},
	}
	key := playlistSortKey("fake", "10")
	a.setSort(key, trackSort{Field: sortPlays, Desc: true})

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if _, ok := tt.Find("3 plays"); !ok {
		t.Fatal("expected initial 3 plays label in sorted row")
	}
	if _, ok := tt.Find("1 play"); !ok {
		t.Fatal("expected initial 1 play label in sorted row")
	}

	// Increment track 2 past track 1 while staying on the playlist page (1 source + 4 local = 5 plays).
	for range 4 {
		a.recordPlay(t2)
	}
	tt.Frame()
	if _, ok := tt.Find("5 plays"); !ok {
		t.Fatal("expected updated 5 plays label in row")
	}
	// Clicking Play on the still-open page preserves the cached order [1, 2].
	if err := tt.Click("Play"); err != nil {
		t.Fatalf("click Play: %v", err)
	}
	tt.Frame()
	if got := trackIDs(a.pl.Queue()); !slices.Equal(got, []string{"1", "2"}) {
		t.Fatalf("queue jumped while page was open: got %v, want [1 2]", got)
	}

	// Leaving and returning re-sorts with the updated play count [2, 1].
	a.show(route{page: pageHome, src: "fake"})
	a.show(route{page: pagePlaylist, src: "fake", id: "10"})
	tt.Frame()
	if err := tt.Click("Play"); err != nil {
		t.Fatalf("click Play after re-enter: %v", err)
	}
	tt.Frame()
	if got := trackIDs(a.pl.Queue()); !slices.Equal(got, []string{"2", "1"}) {
		t.Fatalf("queue after re-entering playlist = %v, want [2 1]", got)
	}
}

// Clicking table column headers sorts by that column, flips direction on re-click, and restores Playlist Order via #.
func TestPlaylistColumnHeaderClickSorting(t *testing.T) {
	a := editTestApp()
	t1 := song("1", "一张相片", "林宥嘉")
	t1.Album = music.Album{Name: "美妙生活"}
	t1.Duration = 240000
	t2 := song("2", "宝船", "DOUDOU")
	t2.Album = music.Album{Name: "耳朵"}
	t2.Duration = 300000
	t3 := song("3", "晴天", "周杰伦")
	t3.Album = music.Album{Name: "叶惠美"}
	t3.Duration = 180000
	a.playlists["10"] = &music.Playlist{
		ID:     "10",
		Name:   "通勤",
		Mine:   true,
		Tracks: []music.Track{t1, t2, t3},
	}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	// Click Title header -> asc: 宝船(2), 晴天(3), 一张相片(1).
	if err := tt.Click("Sort by Title"); err != nil {
		t.Fatalf("click Title column: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Play"); err != nil {
		t.Fatalf("click Play: %v", err)
	}
	tt.Frame()
	if got := trackIDs(a.pl.Queue()); !slices.Equal(got, []string{"2", "3", "1"}) {
		t.Fatalf("queue after Title column = %v, want [2 3 1]", got)
	}

	// Click Artist header -> asc: DOUDOU(2), 林宥嘉(1), 周杰伦(3).
	if err := tt.Click("Sort by Artist"); err != nil {
		t.Fatalf("click Artist column: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Play"); err != nil {
		t.Fatalf("click Play after Artist: %v", err)
	}
	tt.Frame()
	if got := trackIDs(a.pl.Queue()); !slices.Equal(got, []string{"2", "1", "3"}) {
		t.Fatalf("queue after Artist column = %v, want [2 1 3]", got)
	}

	// Click Album header -> asc: 耳朵(2), 美妙生活(1), 叶惠美(3).
	if err := tt.Click("Sort by Album"); err != nil {
		t.Fatalf("click Album column: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Play"); err != nil {
		t.Fatalf("click Play after Album: %v", err)
	}
	tt.Frame()
	if got := trackIDs(a.pl.Queue()); !slices.Equal(got, []string{"2", "1", "3"}) {
		t.Fatalf("queue after Album column = %v, want [2 1 3]", got)
	}

	// Click Duration header -> desc (smart default): 300s(2), 240s(1), 180s(3); second click flips asc: 3, 1, 2.
	if err := tt.Click("Sort by Duration"); err != nil {
		t.Fatalf("click Duration column: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Sort by Duration"); err != nil {
		t.Fatalf("re-click Duration column: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Play"); err != nil {
		t.Fatalf("click Play after Duration asc: %v", err)
	}
	tt.Frame()
	if got := trackIDs(a.pl.Queue()); !slices.Equal(got, []string{"3", "1", "2"}) {
		t.Fatalf("queue after Duration asc = %v, want [3 1 2]", got)
	}

	// Click # header -> restores Playlist Order [1 2 3], second click reverses [3 2 1].
	if err := tt.Click("Playlist Order"); err != nil {
		t.Fatalf("click # column: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Play"); err != nil {
		t.Fatalf("click Play after # restore: %v", err)
	}
	tt.Frame()
	if got := trackIDs(a.pl.Queue()); !slices.Equal(got, []string{"1", "2", "3"}) {
		t.Fatalf("queue after # restore = %v, want [1 2 3]", got)
	}
	if err := tt.Click("Playlist Order"); err != nil {
		t.Fatalf("re-click # column to reverse: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Play"); err != nil {
		t.Fatalf("click Play after # reverse: %v", err)
	}
	tt.Frame()
	if got := trackIDs(a.pl.Queue()); !slices.Equal(got, []string{"3", "2", "1"}) {
		t.Fatalf("queue after # reverse = %v, want [3 2 1]", got)
	}
}
