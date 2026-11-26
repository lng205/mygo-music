package app

import (
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"mygo-music/internal/music"
)

const (
	sortDefault  = ""
	sortTitle    = "title"
	sortArtist   = "artist"
	sortAlbum    = "album"
	sortDuration = "duration"
	sortPlays    = "plays"
	sortAdded    = "added"
	sortReleased = "released"
)

type trackSort struct {
	Field string `json:"field,omitempty"`
	Desc  bool   `json:"desc,omitempty"`
}

type sortCache struct {
	key    string
	sort   trackSort
	first  *music.Track
	n      int
	gen    int
	tracks []music.Track
}

type sortOption struct {
	field       string
	label       string
	defaultDesc bool
}

var sortOptions = []sortOption{
	{sortDefault, N("Playlist Order"), false},
	{sortTitle, N("Title"), false},
	{sortArtist, N("Artist"), false},
	{sortAlbum, N("Album"), false},
	{sortDuration, N("Duration"), true},
	{sortPlays, N("Play Count"), true},
	{sortAdded, N("Date Added"), true},
	{sortReleased, N("Release Date"), true},
}

var pinyinLocale = language.MustParse("zh-u-co-pinyin")

var collatorPool = sync.Pool{
	New: func() any {
		return collate.New(pinyinLocale, collate.Loose, collate.Numeric)
	},
}

func compareSortText(a, b string) int {
	c := collatorPool.Get().(*collate.Collator)
	defer collatorPool.Put(c)
	return c.CompareString(a, b)
}

func playlistSortKey(src, id string) string {
	return src + ":" + id
}

func likedSortKey(src string) string {
	return src + ":liked"
}

func (a *app) sortOf(key string) trackSort {
	if a.settings.PlaylistSorts == nil {
		return trackSort{}
	}
	s := a.settings.PlaylistSorts[key]
	if !validSortField(s.Field) {
		return trackSort{}
	}
	return s
}

func validSortField(field string) bool {
	for _, opt := range sortOptions {
		if opt.field == field {
			return true
		}
	}
	return false
}

func defaultDescFor(field string) bool {
	for _, opt := range sortOptions {
		if opt.field == field {
			return opt.defaultDesc
		}
	}
	return false
}

func sortFieldLabel(field string) string {
	for _, opt := range sortOptions {
		if opt.field == field {
			return T(opt.label)
		}
	}
	return T("Sort")
}

func (a *app) setSort(key string, s trackSort) {
	if !validSortField(s.Field) {
		s = trackSort{}
	}
	if s == (trackSort{}) {
		if a.settings.PlaylistSorts != nil {
			delete(a.settings.PlaylistSorts, key)
			if len(a.settings.PlaylistSorts) == 0 {
				a.settings.PlaylistSorts = nil
			}
		}
	} else {
		if a.settings.PlaylistSorts == nil {
			a.settings.PlaylistSorts = map[string]trackSort{}
		}
		a.settings.PlaylistSorts[key] = s
	}
	a.sortGen++
	a.settings.save()
}

func (a *app) chooseSortField(key, field string) {
	cur := a.sortOf(key)
	if field == sortDefault {
		if cur.Field == sortDefault {
			a.setSort(key, trackSort{})
			return
		}
		a.setSort(key, trackSort{Field: sortDefault})
		return
	}
	if cur.Field == field {
		a.setSort(key, trackSort{Field: field, Desc: !cur.Desc})
		return
	}
	a.setSort(key, trackSort{Field: field, Desc: defaultDescFor(field)})
}

func (a *app) toggleOrderColumn(key string) {
	cur := a.sortOf(key)
	if cur.Field != sortDefault {
		a.setSort(key, trackSort{})
		return
	}
	a.setSort(key, trackSort{Field: sortDefault, Desc: !cur.Desc})
}

func (a *app) sortablePage() bool {
	return a.route.page == pagePlaylist || a.route.page == pageLiked
}

func (a *app) sortedTracks(key string, tracks []music.Track) []music.Track {
	s := a.sortOf(key)
	if len(tracks) == 0 || (s.Field == sortDefault && !s.Desc) {
		return tracks
	}
	c := &a.sortCache
	if c.key == key && c.sort == s && c.first == &tracks[0] && c.n == len(tracks) && c.gen == a.sortGen {
		return c.tracks
	}
	out := a.computeSortedTracks(tracks, s)
	*c = sortCache{
		key:    key,
		sort:   s,
		first:  &tracks[0],
		n:      len(tracks),
		gen:    a.sortGen,
		tracks: out,
	}
	return out
}

type sortEntry struct {
	track    music.Track
	index    int
	title    string
	artist   string
	album    string
	released string
	plays    int
}

func (a *app) computeSortedTracks(tracks []music.Track, s trackSort) []music.Track {
	if s.Field == sortDefault {
		if !s.Desc {
			return tracks
		}
		out := slices.Clone(tracks)
		slices.Reverse(out)
		return out
	}

	entries := make([]sortEntry, len(tracks))
	for i := range tracks {
		tr := tracks[i]
		entries[i] = sortEntry{
			track:    tr,
			index:    i,
			title:    strings.TrimSpace(tr.Name),
			artist:   strings.TrimSpace(tr.ArtistNames()),
			album:    strings.TrimSpace(tr.Album.Name),
			released: strings.TrimSpace(tr.Album.Released),
			plays:    a.playCountOf(&tr),
		}
	}

	cmpText := func(x, y string, desc bool) int {
		if x == "" && y == "" {
			return 0
		}
		if x == "" {
			return 1
		}
		if y == "" {
			return -1
		}
		d := compareSortText(x, y)
		if desc {
			return -d
		}
		return d
	}

	cmpInt64 := func(x, y int64, desc bool) int {
		if x <= 0 && y <= 0 {
			return 0
		}
		if x <= 0 {
			return 1
		}
		if y <= 0 {
			return -1
		}
		if x < y {
			if desc {
				return 1
			}
			return -1
		}
		if x > y {
			if desc {
				return -1
			}
			return 1
		}
		return 0
	}

	slices.SortStableFunc(entries, func(x, y sortEntry) int {
		var d int
		switch s.Field {
		case sortTitle:
			d = cmpText(x.title, y.title, s.Desc)
		case sortArtist:
			d = cmpText(x.artist, y.artist, s.Desc)
			if d == 0 {
				d = cmpText(x.album, y.album, false)
			}
			if d == 0 {
				d = cmpText(x.title, y.title, false)
			}
		case sortAlbum:
			d = cmpText(x.album, y.album, s.Desc)
		case sortDuration:
			d = cmpInt64(x.track.Duration, y.track.Duration, s.Desc)
		case sortPlays:
			d = cmpInt64(int64(x.plays), int64(y.plays), s.Desc)
		case sortAdded:
			d = cmpInt64(x.track.AddedAt, y.track.AddedAt, s.Desc)
		case sortReleased:
			if x.released == "" && y.released == "" {
				d = 0
			} else if x.released == "" {
				d = 1
			} else if y.released == "" {
				d = -1
			} else {
				d = strings.Compare(x.released, y.released)
				if s.Desc {
					d = -d
				}
			}
			if d == 0 {
				d = cmpText(x.album, y.album, false)
			}
		}
		if d != 0 {
			return d
		}
		return x.index - y.index
	})

	out := make([]music.Track, len(entries))
	for i := range entries {
		out[i] = entries[i].track
	}
	return out
}

func tracksHaveAdded(tracks []music.Track) bool {
	for i := range tracks {
		if tracks[i].AddedAt > 0 {
			return true
		}
	}
	return false
}

func tracksHaveReleased(tracks []music.Track) bool {
	for i := range tracks {
		if strings.TrimSpace(tracks[i].Album.Released) != "" {
			return true
		}
	}
	return false
}

func sortButtonLabel(s trackSort) string {
	if s.Field == sortDefault {
		if s.Desc {
			return T("Reversed")
		}
		return T("Sort")
	}
	arrow := "↑"
	if s.Desc {
		arrow = "↓"
	}
	return sortFieldLabel(s.Field) + " " + arrow
}

func (a *app) currentSortField() string {
	switch a.route.page {
	case pagePlaylist:
		return a.sortOf(playlistSortKey(a.route.src, a.route.id)).Field
	case pageLiked:
		return a.sortOf(likedSortKey(a.route.src)).Field
	default:
		return ""
	}
}

func (a *app) sortRowMeta(tr *music.Track, field string) (string, bool) {
	switch field {
	case sortPlays:
		n := a.playCountOf(tr)
		switch {
		case n <= 0:
			return "—", true
		case n == 1:
			return T("1 play"), true
		default:
			return Tf("%d plays", n), true
		}
	case sortAdded:
		if tr.AddedAt <= 0 {
			return "—", true
		}
		return time.UnixMilli(tr.AddedAt).Format("2006-01-02"), true
	case sortReleased:
		rel := strings.TrimSpace(tr.Album.Released)
		if rel == "" {
			return "—", true
		}
		return rel, true
	default:
		return "", false
	}
}
