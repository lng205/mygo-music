package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/i18n"
)

type queueStyle struct {
	text         ui.Color
	muted        ui.Color
	faint        ui.Color
	accent       ui.Color
	rowHover     ui.Color
	rowActive    ui.Color
	hairline     ui.Color
	iconMuted    ui.Color
	inNowPlaying bool
}

// queueView renders the playback queue split into history, the currently
// playing track, and Playing Next, shared by the drawer and Now Playing.
func (a *app) queueView(c *ui.Context, list *ui.ListState, lastAt *int, st queueStyle) {
	pl := a.pl
	order, at := pl.PlayOrder()
	queue := pl.Queue()
	if len(order) == 0 || at < 0 {
		ui.Column(c).Grow(1).Center().Children(func() {
			ui.Text(c, T("Nothing in the queue")).FontSize(13).TextColor(st.muted)
		})
		return
	}

	upcoming := max(0, len(order)-at-1)
	if at != *lastAt {
		if *lastAt < 0 {
			list.ScrollTo(at, ui.Start)
		} else {
			list.ScrollIntoView(at + 1)
		}
		*lastAt = at
	}

	total := len(order) + 1
	if upcoming > 0 {
		total++
	}
	list.Key = func(row int) any {
		switch {
		case row < at:
			return order[row]
		case row == at:
			return "hdr-now"
		case row == at+1:
			return order[at]
		case row == at+2 && upcoming > 0:
			return "hdr-next"
		default:
			return order[row-2]
		}
	}

	padX, padTop, padBottom := float32(8), float32(6), float32(12)
	if st.inNowPlaying {
		padX, padTop, padBottom = 0, 8, 40
	}

	ui.List(c.Key("queue"), list, total, func(row int) {
		switch {
		case row == at:
			a.queueSectionHeader(c.Key("hdr-now"), T("Now Playing"), 0, false, st)
			return
		case upcoming > 0 && row == at+2:
			a.queueSectionHeader(c.Key("hdr-next"), T("Playing Next"), upcoming, st.inNowPlaying, st)
			return
		}

		orderPos := row
		if row > at {
			orderPos = row - 1
			if upcoming > 0 && row > at+2 {
				orderPos = row - 2
			}
		}

		i := order[orderPos]
		tr := &queue[i]
		playing := orderPos == at
		history := orderPos < at

		rowEl := ui.ButtonBase(c.Key(i)).Height(56).PaddingX(10).Gap(12).Radius(10).AlignItems(ui.Center).FocusRing(false).Label(tr.Name).
			ContextMenu(a.queueSongItems(orderPos, tr))
		hovered := rowEl.Hovered()
		switch {
		case playing:
			rowEl.Background(st.rowActive)
		case hovered:
			rowEl.Background(st.rowHover)
		}
		if tr.Unavailable {
			rowEl.Opacity(0.4)
		} else if history {
			rowEl.Opacity(0.62)
		}

		rowEl.Children(func() {
			a.cover(c, tr.Album.ImageURL, 96, 40, 7)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				titleColor := st.text
				if playing && !st.inNowPlaying {
					titleColor = st.accent
				}
				ui.Text(c, tr.Name).FontSize(13.5).FontWeight(600).TextColor(titleColor).SingleLine()
				a.artistLinks(c, tr, st.muted, st.text).FontSize(12).SingleLine()
			})
			if hovered && !playing {
				ui.Row(c).Gap(2).AlignItems(ui.Center).Shrink(0).Children(func() {
					if !tr.Unavailable && orderPos != at+1 {
						nextBtn := iconButton(c.Key("next"), iconMoveTop, 14, st.iconMuted, T("Play Next")).Tooltip(T("Play Next"))
						if nextBtn.Clicked() {
							if a.pl.MoveToNext(orderPos) {
								a.toast = T("Moved to play next")
							}
						}
					}
					rmBtn := iconButton(c.Key("remove"), iconX, 14, st.iconMuted, T("Remove from Queue")).Tooltip(T("Remove from Queue"))
					if rmBtn.Clicked() {
						a.pl.RemoveFromQueue(orderPos)
					}
				})
			} else {
				ui.Text(c, clock(tr.Length())).FontSize(12).FontFeatures("tnum").TextColor(st.faint)
			}
		})
		if rowEl.Clicked() && !tr.Unavailable && !playing {
			pl.Jump(i)
		}
	}).Grow(1).Padding(padTop, padX, padBottom, padX).Gap(2)
}

func (a *app) queueSectionHeader(c *ui.Context, title string, count int, withClear bool, st queueStyle) {
	h := float32(28)
	topMargin := float32(0)
	if count > 0 {
		h, topMargin = 32, 8
	}
	ui.Row(c).Height(h).Margin(topMargin, 0, 0, 0).PaddingX(10).Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Text(c, title).FontSize(11.5).FontWeight(600).TextColor(st.faint)
		if count > 0 {
			ui.Text(c, fmt.Sprintf("%d", count)).FontSize(11.5).FontFeatures("tnum").TextColor(st.faint)
		}
		ui.Box(c).Grow(1)
		if withClear && a.clearQueueButton(c, st.muted, st.text, st.rowHover).Clicked() {
			if a.pl.ClearUpNext() > 0 {
				a.toast = T("Cleared up next")
			}
		}
	})
}

func (a *app) clearQueueButton(c *ui.Context, muted, text, hover ui.Color) ui.Element {
	b := ui.ButtonBase(c.Key("clear-queue")).Height(24).PaddingX(8).Radius(6).Center().FocusRing(false).Label(T("Clear Up Next"))
	fg := muted
	bg := ui.Transparent
	if b.Hovered() {
		fg = text
		bg = hover
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond})).TextColor(fg)
	b.Children(func() {
		ui.Text(c, T("Clear Up Next")).FontSize(12).FontWeight(500).SingleLine()
	})
	return b
}

// queueDrawer slides over the right edge of the main window so the listener
// can inspect and edit the queue without leaving the current page.
func (a *app) queueDrawer(c *ui.Context) {
	if !a.queueOpen {
		a.drawerQueueAt = -1
		return
	}
	p := a.pal
	w, _ := c.Size()
	drawerW := min(float32(340), max(float32(260), w-sidebarWidth-24))
	topOffset := float32(0)
	if c.TitleBar().Right > 0 {
		topOffset = topBar(c)
	}
	bg := p.bg
	if p.dark {
		bg = p.sidebar
	}

	order, at := a.pl.PlayOrder()
	upcoming := 0
	if at >= 0 && at+1 < len(order) {
		upcoming = len(order) - at - 1
	}

	drawer := ui.Column(c.Key("queue-drawer")).Absolute().Top(topOffset).Right(0).Bottom(playerBarHeight).Width(drawerW).
		Background(bg).Shadow(-12, 0, 32, -8, p.cardShade).
		Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: &ui.Motion{X: 28, Opacity: 0}})
	drawer.Children(func() {
		ui.Box(c).Absolute().Top(0).Bottom(0).Left(0).Width(1).Background(p.hairline)
		ui.Row(c).Padding(14, 12, 12, 16).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("Queue")).FontSize(16).FontWeight(700).TextColor(p.text)
			if len(order) > 0 {
				ui.Text(c, i18n.Songs(len(order))).FontSize(12.5).FontFeatures("tnum").TextColor(p.muted)
			}
			ui.Box(c).Grow(1)
			if upcoming > 0 && a.clearQueueButton(c, p.muted, p.text, p.hover).Clicked() {
				if a.pl.ClearUpNext() > 0 {
					a.toast = T("Cleared up next")
				}
			}
			if iconButton(c.Key("close-queue"), iconX, 15, p.muted, T("Close")).Clicked() {
				a.queueOpen = false
			}
		})
		ui.Box(c).Height(1).Background(p.hairline)
		a.queueView(c, &a.drawerQueueList, &a.drawerQueueAt, queueStyle{
			text:      p.text,
			muted:     p.muted,
			faint:     p.faint,
			accent:    p.accent,
			rowHover:  p.hover,
			rowActive: p.accent.Alpha(0.11),
			hairline:  p.hairline,
			iconMuted: p.muted,
		})
	})
}
