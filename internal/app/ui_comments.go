package app

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/i18n"
	"mygo-music/internal/music"
)

// commentState is the comments of the song or episode Now Playing shows,
// loaded a page at a time as they scroll, for a source that has them.
type commentState struct {
	track   string // whose comments they are: its source and ID
	lib     *library
	id      string // its ID
	list    []music.Comment
	total   int
	more    bool
	loaded  bool
	loading bool
	err     string
	scroll  ui.ScrollState
	draft   string // what the listener is writing
	posting bool
}

// commentsFor makes the comments those of tr, loading their first page
// once it changed: Now Playing does it as it shows, for the count on the
// pane's tab.
func (a *app) commentsFor(tr *music.Track) *commentState {
	cs := &a.comments
	if key := tr.Source + "\x00" + tr.ID; cs.track != key {
		*cs = commentState{track: key, lib: a.trackLib(tr), id: tr.ID}
		if cs.lib.can("comments") {
			a.loadComments()
		}
	}
	return cs
}

// loadComments loads the next page of track comments.
func (a *app) loadComments() {
	a.loadCommentsInto(&a.comments, func(lib *library, id string, offset int) (*music.CommentPage, error) {
		return lib.src.Comments(id, offset)
	}, nil)
}

func (a *app) loadCommentsInto(cs *commentState, fetch func(*library, string, int) (*music.CommentPage, error), onLoaded func(*library, string, int)) {
	if cs.loading || cs.lib == nil {
		return
	}
	lib, track, id, offset := cs.lib, cs.track, cs.id, len(cs.list)
	cs.loading, cs.err = true, ""
	go func() {
		page, err := answered(fetch(lib, id, offset))
		a.post(func() {
			if cs.track != track {
				return
			}
			cs.loading = false
			if err != nil {
				cs.err = a.problem(lib, err, T("Couldn't load the comments"))
				return
			}
			cs.loaded = true
			// New comments shift the pages: those already shown come again.
			seen := make(map[string]bool, len(cs.list))
			for _, cm := range cs.list {
				seen[cm.ID] = true
			}
			for _, cm := range page.Comments {
				if !seen[cm.ID] {
					cs.list = append(cs.list, cm)
				}
			}
			cs.total, cs.more = page.Total, page.More && len(page.Comments) > 0
			if cs.total < len(cs.list) {
				cs.total = len(cs.list)
			}
			if onLoaded != nil {
				onLoaded(lib, id, cs.total)
			}
		})
	}()
}

// playlistCommentsFor keeps comment state for playlist id, loading the first page
// when switching to a playlist on the comments tab.
func (a *app) playlistCommentsFor(lib *library, id string) *commentState {
	cs := &a.plComments
	if key := lib.id + "\x00" + id; cs.track != key {
		*cs = commentState{track: key, lib: lib, id: id}
		if lib.can("playlistComments") {
			a.loadPlaylistComments()
		}
	}
	return cs
}

func (a *app) loadPlaylistComments() {
	a.loadCommentsInto(&a.plComments, func(lib *library, id string, offset int) (*music.CommentPage, error) {
		pc, ok := lib.src.(music.PlaylistCommenter)
		if !ok {
			return nil, music.ErrUnsupported
		}
		return pc.PlaylistComments(id, offset)
	}, func(lib *library, id string, total int) {
		if pl := lib.playlists[id]; pl != nil && total > 0 {
			pl.CommentCount = total
		}
	})
}

// topComments are the comments most liked, for the quiet parts of a song.
func (cs *commentState) topComments() []*music.Comment {
	var top []*music.Comment
	for i := range cs.list {
		if cs.list[i].Likes > 0 {
			top = append(top, &cs.list[i])
		}
	}
	slices.SortStableFunc(top, func(x, y *music.Comment) int { return y.Likes - x.Likes })
	return top[:min(len(top), 10)]
}

// commentCount is the count the comments' tab shows: the last song's
// while the next one's loads, so that it rolls from one to the other.
func (a *app) commentCount() int {
	switch cs := &a.comments; {
	case cs.loaded:
		return cs.total
	case cs.err != "":
		return 0
	}
	return a.tabCount.n
}

// rollState is a count as it rolls from one value to another.
type rollState struct {
	n    int
	up   bool       // whether it went up, last it changed
	exit *ui.Motion // where the characters shown go as it changes
}

// rollLine is how far a character rolls, about a line of the tab's text.
const rollLine = 16

// rollCount shows n as text, each character in a slot of its own, as
// the wheels of a counter: one that changes rolls out as the next rolls
// in, upward as n grows and downward as it shrinks, the others staying.
func rollCount(c *ui.Context, st *rollState, n int, text string, fg ui.Color) {
	if n != st.n {
		st.up = n > st.n
		dir := float32(1)
		if !st.up {
			dir = -1
		}
		if st.exit != nil {
			// The characters shown leave from this frame on, which first
			// knows the way.
			st.exit.Y = -dir * rollLine
		}
		st.n, st.exit = n, &ui.Motion{}
	}
	dir := float32(1)
	if !st.up {
		dir = -1
	}
	chars := []rune(text)
	// Clipped to its line, a character leaves out of sight.
	ui.Row(c).ClipY().Children(func() {
		for i, ch := range chars {
			// Slots go by their place from the right, as the wheels of a
			// counter do: the units are always the last.
			k := len(chars) - 1 - i
			roll := ui.Animation{Spring: ui.SpringOptions{Duration: 420 * time.Millisecond, Bounce: 0.15}, Delay: time.Duration(k) * 30 * time.Millisecond}
			slot := ui.Box(c.Key(k)).Transition(ui.ElementTransition{
				Animation: &roll, Size: true,
				Enter: &ui.Motion{Y: dir * rollLine, Collapse: true},
				Exit:  &ui.Motion{Collapse: true},
			})
			slot.Children(func() {
				ui.Text(c.Key(ch), string(ch)).FontSize(13).FontWeight(600).FontFeatures("tnum").TextColor(fg).
					Transition(ui.ElementTransition{Animation: &roll, Colors: true, Enter: &ui.Motion{Y: dir * rollLine}, Exit: st.exit})
			})
		}
	})
}

// count formats a count shortly, as people read it in the listener's language.
func count(n int) string { return i18n.Count(n) }

type commentPalette struct {
	text         ui.Color
	author       ui.Color
	muted        ui.Color
	time         ui.Color
	iconMuted    ui.Color
	like         ui.Color
	likeHover    ui.Color
	pillBg       ui.Color
	pillFg       ui.Color
	subtlePillBg ui.Color
	subtlePillFg ui.Color
	emptyFg      ui.Color
	footFg       ui.Color
	avatarBg     ui.Color
	accent       ui.Color
}

func npCommentPalette(accent ui.Color) commentPalette {
	return commentPalette{
		text:         white.Alpha(0.92),
		author:       white.Alpha(0.6),
		muted:        white.Alpha(0.5),
		time:         white.Alpha(0.38),
		iconMuted:    white.Alpha(0.3),
		like:         white.Alpha(0.42),
		likeHover:    white.Alpha(0.75),
		pillBg:       white.Alpha(0.14),
		pillFg:       white,
		subtlePillBg: white.Alpha(0.1),
		subtlePillFg: white.Alpha(0.7),
		emptyFg:      white.Alpha(0.45),
		footFg:       white.Alpha(0.35),
		avatarBg:     white.Alpha(0.1),
		accent:       accent,
	}
}

func pageCommentPalette(p palette) commentPalette {
	return commentPalette{
		text:         p.text,
		author:       p.muted,
		muted:        p.muted,
		time:         p.faint,
		iconMuted:    p.faint,
		like:         p.muted,
		likeHover:    p.text,
		pillBg:       p.accent,
		pillFg:       p.onAccent,
		subtlePillBg: p.hover.Over(p.bg),
		subtlePillFg: p.text,
		emptyFg:      p.muted,
		footFg:       p.faint,
		avatarBg:     p.hover,
		accent:       p.accent,
	}
}

// commentsPane lists the comments of tr, which load on as they scroll into
// view, under a place to write one, if the source takes them.
func (a *app) commentsPane(c *ui.Context, tr *music.Track) {
	cs := a.commentsFor(tr)
	cp := npCommentPalette(a.pal.accent)
	if cs.lib.can("postComment") {
		a.commentBoxIn(c, cs, cp, [4]float32{0, 8, 8, 0}, func() { a.postComment(cs) })
	}
	if len(cs.list) == 0 {
		if cs.loading || !cs.loaded && cs.err == "" {
			ui.Column(c).Grow(1).Padding(4, 8, 0, 0).Gap(2).Children(func() {
				s := npShimmer(c)
				s.text(c, 13, 1.3).Width(56).Margin(18, 12, 6, 12)
				commentSkeleton(c, s, 6)
			})
			return
		}
		ui.Column(c).Grow(1).Center().Gap(14).Children(func() {
			switch {
			case cs.err != "":
				ui.Text(c, cs.err).FontSize(15).TextColor(cp.muted)
				if pillButton(c.Key("retry"), iconComment, T("Retry"), cp.pillBg, cp.pillFg).Clicked() {
					a.loadComments()
				}
			default:
				ui.Icon(c, iconComment).Size(40, 40).TextColor(cp.iconMuted)
				ui.Text(c, T("No comments yet")).FontSize(17).FontWeight(600).TextColor(cp.emptyFg)
			}
		})
		return
	}
	scroll := ui.Scroll(c.Key("comments")).Grow(1).TrackScroll(&cs.scroll).Padding(4, 8, 48, 0)
	var end ui.Rect
	scroll.Children(func() {
		end = a.commentFeedList(c, cs, cp, npShimmer(c), true, func() { a.loadComments() }, func(id string) { a.toggleCommentLike(id) })
	})
	// The next page, once the foot is within a screen of coming into view.
	if box := scroll.Bounds(); cs.more && !cs.loading && cs.err == "" && end.W > 0 && end.Y < box.Y+box.H*2 {
		a.loadComments()
	}
}

func (a *app) playlistCommentsView(c *ui.Context, pl *music.Playlist, tracks []music.Track) {
	top, bottom := a.insets(c)
	a.underTop, a.underBottom = true, true
	cs := a.playlistCommentsFor(a.library, pl.ID)
	p := a.pal
	cp := pageCommentPalette(p)
	scroll := ui.Scroll(c.Key(a.route)).Grow(1).TrackScroll(&a.pageScroll).
		Padding(top+pageGap, pagePad-12, bottom+32, pagePad-12).ScrollbarInsets(top, 0, bottom, 0)
	var end ui.Rect
	scroll.Children(func() {
		a.startMark(c)
		ui.Column(c).Children(func() {
			a.playlistHeader(c, pl, tracks, true)
			a.playlistSectionBar(c, pl, true)
			ui.Column(c).MaxWidth(820).Children(func() {
				if cs.lib.can("postPlaylistComment") {
					a.playlistCommentBox(c, cs, p)
				}
				switch {
				case len(cs.list) == 0 && (cs.loading || !cs.loaded && cs.err == ""):
					commentSkeleton(c, a.pageShimmer(c), 6)
				case len(cs.list) == 0 && cs.err != "":
					ui.Column(c).Center().Padding(48, 0, 48, 0).Gap(14).Children(func() {
						ui.Text(c, cs.err).FontSize(15).TextColor(cp.muted)
						if pillButton(c.Key("retry"), iconComment, T("Retry"), cp.subtlePillBg, cp.subtlePillFg).Clicked() {
							a.loadPlaylistComments()
						}
					})
				case len(cs.list) == 0:
					ui.Column(c).Center().Padding(48, 0, 48, 0).Gap(12).Children(func() {
						ui.Icon(c, iconComment).Size(36, 36).TextColor(cp.iconMuted)
						ui.Text(c, T("No comments yet")).FontSize(16).FontWeight(600).TextColor(cp.emptyFg)
					})
				default:
					end = a.playlistCommentFeedList(c, cs, p, cp)
				}
			})
		})
		a.endMark(c)
	})
	if box := scroll.Bounds(); cs.more && !cs.loading && cs.err == "" && end.W > 0 && end.Y < box.Y+box.H*2 {
		a.loadPlaylistComments()
	}
}

func (a *app) playlistCommentBox(c *ui.Context, cs *commentState, p palette) {
	field := ui.Row(c.Key("comment-box")).Height(42).Radius(12).AlignItems(ui.Center).Padding(0, 6, 0, 14).Gap(8).Margin(4, 0, 16, 0)
	if c.Focused(a.plCommentBox) {
		field.Background(p.bg).Shadow(0, 0, 0, 3, p.accent.Alpha(0.22)).Border(1, p.accent)
	} else {
		field.Background(p.hover).Border(1, p.hairline)
	}
	field.Children(func() {
		in := ui.TextInputBase(c.Key("draft"), &cs.draft).Bind(&a.plCommentBox).Grow(1).MinWidth(0).
			Placeholder(T("Write a comment…")).Label(T("Write a comment…")).FontSize(13.5)
		canSend := strings.TrimSpace(cs.draft) != "" && !cs.posting
		bg, fg := p.hover, p.faint
		if canSend {
			bg, fg = p.accent, p.onAccent
		}
		send := ui.ButtonBase(c.Key("send")).Height(30).PaddingX(14).Radius(8).Center().Label(T("Post")).TextColor(fg)
		if canSend && send.Hovered() {
			bg = bg.Mix(ui.RGB(255, 255, 255), 0.12)
		}
		send.Background(bg).Disabled(!canSend)
		send.Children(func() {
			ui.Text(c, T("Post")).FontSize(13).FontWeight(600).SingleLine()
		})
		if canSend && (send.Clicked() || in.Submitted()) {
			a.postPlaylistComment(cs)
		}
	})
}

func (a *app) playlistCommentFeedList(c *ui.Context, cs *commentState, p palette, cp commentPalette) ui.Rect {
	now := c.Now()
	canLike := cs.lib.can("likePlaylistComment")
	var end ui.Rect
	ui.Column(c).Children(func() {
		for i := range cs.list {
			a.playlistCommentRow(c.Key(cs.list[i].ID), &cs.list[i], now, p, cp, canLike)
			if i+1 < len(cs.list) {
				ui.Box(c.Key("sep:" + cs.list[i].ID)).Height(1).Margin(0, 4, 0, 52).Background(p.hairline)
			}
		}
		if cs.loading {
			commentSkeleton(c.Key("more"), a.pageShimmer(c), 2)
		}
		a.commentFeedFoot(c, cs, cp, func() { a.loadPlaylistComments() })
		end = ui.Box(c.Key("end")).Height(0).Bounds()
	})
	return end
}

func (a *app) playlistCommentRow(c *ui.Context, cm *music.Comment, now time.Time, p palette, cp commentPalette, canLike bool) {
	ui.Row(c).Padding(16, 4).Gap(12).AlignItems(ui.Start).Children(func() {
		a.avatar(c, cm.AvatarURL, 36, cp.avatarBg)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(5).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Grow(1).Shrink(1).MinWidth(0).AlignItems(ui.Center).Children(func() {
					ui.Text(c, cm.Author).FontSize(13).FontWeight(600).TextColor(p.text).SingleLine().Shrink(1).MinWidth(0)
					if cm.Time > 0 {
						ui.Text(c, " · "+i18n.Ago(time.UnixMilli(cm.Time), now)).FontSize(12).TextColor(p.faint).SingleLine()
					}
				})
				a.playlistCommentLike(c.Key("like"), cm, p, cp, canLike)
			})
			ui.Text(c, cm.Text).FontSize(14).LineHeight(1.6).TextColor(cp.text)
		})
	})
}

func (a *app) playlistCommentLike(c *ui.Context, cm *music.Comment, p palette, cp commentPalette, can bool) {
	if !can && cm.Likes == 0 {
		return
	}
	label, fg, bg := T("Like"), cp.like, ui.Transparent
	if cm.Liked {
		label, fg = T("Unlike"), cp.accent
	}
	b := ui.ButtonBase(c).Gap(5).Padding(4, 8).Margin(-4, -4).Radius(999).AlignItems(ui.Center).FocusRing(false).Label(label).Disabled(!can)
	if b.Hovered() && can {
		bg = p.hover
		if !cm.Liked {
			fg = cp.likeHover
		}
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond})).
		TextColor(b.AnimateColor("fg", fg, ui.Animation{Duration: 120 * time.Millisecond}))
	b.Children(func() {
		icon := iconThumb
		if cm.Liked {
			icon = iconThumbFill
		}
		ui.Icon(c, icon).Size(13, 13)
		if cm.Likes > 0 {
			ui.Text(c, count(cm.Likes)).FontSize(12).FontFeatures("tnum")
		}
	})
	if b.Clicked() {
		a.togglePlaylistCommentLike(cm.ID)
	}
}

func (a *app) commentFeedFoot(c *ui.Context, cs *commentState, cp commentPalette, loadMore func()) {
	ui.Row(c.Key("foot")).Height(56).Center().Children(func() {
		switch {
		case cs.loading:
		case cs.err != "":
			retry := ui.ButtonBase(c.Key("retry")).Padding(6, 14).Radius(999).Background(cp.subtlePillBg).Label(T("Retry"))
			retry.Children(func() {
				ui.Text(c, T("Couldn't load. Click to try again.")).FontSize(12.5).TextColor(cp.subtlePillFg)
			})
			if retry.Clicked() {
				loadMore()
			}
		case !cs.more:
			ui.Text(c, T("That's all the comments")).FontSize(12).TextColor(cp.footFg)
		}
	})
}

func (a *app) commentFeedList(c *ui.Context, cs *commentState, cp commentPalette, s shimmer, canLike bool, loadMore func(), onLike func(string)) ui.Rect {
	now := c.Now()
	var end ui.Rect
	ui.Column(c).Gap(2).Children(func() {
		for i := range cs.list {
			a.commentRowIn(c.Key(cs.list[i].ID), &cs.list[i], now, cp, canLike, onLike)
		}
		if cs.loading {
			commentSkeleton(c.Key("more"), s, 2)
		}
		a.commentFeedFoot(c, cs, cp, loadMore)
		end = ui.Box(c.Key("end")).Height(0).Bounds()
	})
	return end
}

// commentBoxIn is where the listener writes a comment.
func (a *app) commentBoxIn(c *ui.Context, cs *commentState, cp commentPalette, margin [4]float32, submit func()) {
	ui.Row(c.Key("comment-box")).Gap(8).AlignItems(ui.Center).Margin(margin[0], margin[1], margin[2], margin[3]).Children(func() {
		in := ui.TextInput(c.Key("draft"), &cs.draft).Placeholder(T("Write a comment…")).Label(T("Write a comment…")).FontSize(13.5).Grow(1).Shrink(1).MinWidth(0)
		send := pillButton(c.Key("send"), nil, T("Post"), cp.pillBg, cp.pillFg)
		if strings.TrimSpace(cs.draft) == "" || cs.posting {
			send.Disabled(true).Opacity(0.5)
		}
		if send.Clicked() || in.Submitted() {
			submit()
		}
	})
}

// postComment posts what the listener wrote, showing it first of the comments
// once the source took it.
func (a *app) postComment(cs *commentState) {
	a.postCommentInto(cs, func(lib *library, id, text string) (*music.Comment, error) {
		return lib.src.PostComment(id, text)
	}, nil)
}

func (a *app) postPlaylistComment(cs *commentState) {
	a.postCommentInto(cs, func(lib *library, id, text string) (*music.Comment, error) {
		pc, ok := lib.src.(music.PlaylistCommenter)
		if !ok {
			return nil, music.ErrUnsupported
		}
		return pc.PostPlaylistComment(id, text)
	}, func(lib *library, id string) {
		if pl := lib.playlists[id]; pl != nil {
			pl.CommentCount = cs.total
		}
	})
}

func (a *app) postCommentInto(cs *commentState, post func(*library, string, string) (*music.Comment, error), onPosted func(*library, string)) {
	text := strings.TrimSpace(cs.draft)
	lib, track, id := cs.lib, cs.track, cs.id
	if text == "" || cs.posting || lib == nil {
		return
	}
	if lib.signedOut() {
		a.promptSignIn(lib)
		return
	}
	cs.posting = true
	go func() {
		cm, err := post(lib, id, text)
		a.post(func() {
			if cs.track != track {
				return
			}
			cs.posting = false
			if err != nil {
				a.actionFailed(lib, err, T("Couldn't post your comment. Try again later."))
				return
			}
			cs.draft = ""
			if cm != nil {
				cs.list = append([]music.Comment{*cm}, cs.list...)
				cs.total++
				if onPosted != nil {
					onPosted(lib, id)
				}
			}
		})
	}()
}

// commentRowIn is a comment: who wrote it, what, when, and how many liked it,
// with a thumb to like it too.
func (a *app) commentRowIn(c *ui.Context, cm *music.Comment, now time.Time, cp commentPalette, canLike bool, onLike func(string)) {
	ui.Row(c).Padding(12).Gap(12).Radius(12).AlignItems(ui.Start).Children(func() {
		a.avatar(c, cm.AvatarURL, 34, cp.avatarBg)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(6).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, cm.Author).FontSize(13).FontWeight(600).TextColor(cp.author).SingleLine().Shrink(1).MinWidth(0)
				ui.Spacer(c)
				a.commentLikeIn(c.Key("like"), cm, cp, canLike, onLike)
			})
			ui.Text(c, cm.Text).FontSize(15).LineHeight(1.55).TextColor(cp.text)
			if cm.Time > 0 {
				ui.Text(c, i18n.Ago(time.UnixMilli(cm.Time), now)).FontSize(11.5).TextColor(cp.time)
			}
		})
	})
}

// commentLikeIn is a comment's thumb, with how many liked it, which likes it
// or unlikes it, if the source lets it: in red once liked.
func (a *app) commentLikeIn(c *ui.Context, cm *music.Comment, cp commentPalette, can bool, onLike func(string)) {
	if !can && cm.Likes == 0 {
		return
	}
	label, fg := T("Like"), cp.like
	if cm.Liked {
		label, fg = T("Unlike"), cp.accent
	}
	b := ui.ButtonBase(c).Gap(4).Padding(3, 6).Margin(-3, -6).Radius(999).AlignItems(ui.Center).FocusRing(false).Label(label).Disabled(!can)
	if b.Hovered() && !cm.Liked && can {
		fg = cp.likeHover
	}
	b.TextColor(b.AnimateColor("fg", fg, ui.Animation{Duration: 120 * time.Millisecond}))
	b.Children(func() {
		icon := iconThumb
		if cm.Liked {
			icon = iconThumbFill
		}
		ui.Icon(c, icon).Size(13, 13)
		if cm.Likes > 0 {
			ui.Text(c, count(cm.Likes)).FontSize(12).FontFeatures("tnum")
		}
	})
	if b.Clicked() {
		onLike(cm.ID)
	}
}

// toggleCommentLike likes a comment, or unlikes it, at once in the app and
// then with the source, which may refuse: it goes back then. Signed out, it
// asks the listener to sign in.
func (a *app) toggleCommentLike(id string) {
	a.toggleCommentLikeIn(&a.comments, id, func(lib *library, trackID, cid string, like bool) error {
		return lib.src.LikeComment(trackID, cid, like)
	})
}

func (a *app) togglePlaylistCommentLike(id string) {
	a.toggleCommentLikeIn(&a.plComments, id, func(lib *library, plID, cid string, like bool) error {
		pc, ok := lib.src.(music.PlaylistCommenter)
		if !ok {
			return music.ErrUnsupported
		}
		return pc.LikePlaylistComment(plID, cid, like)
	})
}

func (a *app) toggleCommentLikeIn(cs *commentState, id string, likeFn func(*library, string, string, bool) error) {
	lib := cs.lib
	if lib.signedOut() {
		a.promptSignIn(lib)
		return
	}
	track, targetID, like := cs.track, cs.id, true
	if cm := cs.find(id); cm != nil {
		like = !cm.Liked
	}
	cs.setLiked(id, like)
	go func() {
		err := likeFn(lib, targetID, id, like)
		a.post(func() {
			if err != nil && cs.track == track {
				cs.setLiked(id, !like)
				a.actionFailed(lib, err, T("That didn't work. Try again later."))
			}
		})
	}()
}

// find returns the comment id, or nil.
func (cs *commentState) find(id string) *music.Comment {
	for i := range cs.list {
		if cs.list[i].ID == id {
			return &cs.list[i]
		}
	}
	return nil
}

// setLiked marks the comment id liked, or not, counting the listener in or
// out.
func (cs *commentState) setLiked(id string, like bool) {
	if cm := cs.find(id); cm != nil && cm.Liked != like {
		cm.Liked = like
		if like {
			cm.Likes++
		} else {
			cm.Likes = max(cm.Likes-1, 0)
		}
	}
}
