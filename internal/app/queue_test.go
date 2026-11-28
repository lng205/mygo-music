package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

func queueIDs(a *app) []string {
	order, _ := a.pl.PlayOrder()
	q := a.pl.Queue()
	out := make([]string, len(order))
	for i, idx := range order {
		out[i] = q[idx].ID
	}
	return out
}

func TestSongMenuPlayNextAndAddToQueue(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{
		song("1", "Playing Song", "Artist A"),
		song("2", "Queue Second", "Artist B"),
	})
	a.playlists["42"] = &music.Playlist{
		ID:   "42",
		Name: "My Mix",
		Tracks: []music.Track{
			song("1", "Playing Song", "Artist A"),
			song("3", "Pick One", "Artist C"),
			song("4", "Pick Two", "Artist D"),
			song("5", "Pick Tail", "Artist E"),
		},
	}
	a.route = route{page: pagePlaylist, src: "fake", id: "42"}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	// Currently playing song does not offer Play Next or Add to Queue.
	if err := tt.RightClick("Playing Song"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Play Next"); err == nil {
		t.Error("offered Play Next on the currently playing track")
	}
	tt.CloseMenu()

	// Add two tracks to Play Next in rapid succession -> queued in FIFO order.
	if err := tt.RightClick("Pick One"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Play Next"); err != nil {
		t.Fatalf("%v; menu %q", err, tt.Menu())
	}
	tt.Frame()
	if !tt.HasText("Playing next") {
		t.Errorf("missing Playing next toast; texts=%q", tt.Texts())
	}

	if err := tt.RightClick("Pick Two"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Play Next"); err != nil {
		t.Fatalf("%v; menu %q", err, tt.Menu())
	}
	tt.Frame()

	if err := tt.RightClick("Pick Tail"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Add to Queue"); err != nil {
		t.Fatalf("%v; menu %q", err, tt.Menu())
	}
	tt.Frame()
	if !tt.HasText("Added to queue") {
		t.Errorf("missing Added to queue toast; texts=%q", tt.Texts())
	}

	if got := queueIDs(a); !slices.Equal(got, []string{"1", "3", "4", "2", "5"}) {
		t.Fatalf("queue order=%v, want [1 3 4 2 5]", got)
	}
}

func TestQueueDrawerManageAndClear(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{
		song("1", "First Song", "Artist A"),
		song("2", "Second Song", "Artist B"),
		song("3", "Third Song", "Artist C"),
	})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	if err := tt.Click("Queue"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.queueOpen || a.nowPlaying {
		t.Fatalf("queueOpen=%v nowPlaying=%v", a.queueOpen, a.nowPlaying)
	}
	if !tt.HasText("Playing Next") {
		t.Fatal("drawer did not show Playing Next section")
	}

	// Move Third Song up to Play Next via row context menu in the drawer.
	if err := tt.RightClick("Third Song"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Move Up"); err != nil {
		t.Fatalf("%v; menu %q", err, tt.Menu())
	}
	tt.Frame()
	if got := queueIDs(a); !slices.Equal(got, []string{"1", "3", "2"}) {
		t.Fatalf("after Move Up: %v", got)
	}

	// Remove Second Song via row context menu.
	if err := tt.RightClick("Second Song"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Remove from Queue"); err != nil {
		t.Fatalf("%v; menu %q", err, tt.Menu())
	}
	tt.Frame()
	if got := queueIDs(a); !slices.Equal(got, []string{"1", "3"}) {
		t.Fatalf("after Remove from Queue: %v", got)
	}

	// Clear Up Next leaves only the playing track.
	if err := tt.Click("Clear Up Next"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Cleared up next") {
		t.Errorf("missing Cleared up next toast; texts=%q", tt.Texts())
	}
	if got := queueIDs(a); !slices.Equal(got, []string{"1"}) {
		t.Fatalf("after Clear Up Next: %v", got)
	}

	// Escape closes the drawer.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.queueOpen {
		t.Fatal("Escape did not close the queue drawer")
	}
}

func TestQueueDrawerHoverActions(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{
		song("1", "Track One", "Artist A"),
		song("2", "Track Two", "Artist B"),
		song("3", "Track Three", "Artist C"),
	})
	a.queueOpen = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	// Hover Track Three and click the inline Play Next action without jumping playback.
	r, ok := tt.Find("Track Three")
	if !ok {
		t.Fatal("Track Three not found in drawer")
	}
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	if err := tt.Click("Play Next"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.pl.Current().ID != "1" {
		t.Fatalf("clicking hover Play Next jumped playback to %s", a.pl.Current().ID)
	}
	if got := queueIDs(a); !slices.Equal(got, []string{"1", "3", "2"}) {
		t.Fatalf("after hover Play Next: %v", got)
	}

	// Hover Track Two and click the inline Remove from Queue action.
	r2, ok := tt.Find("Track Two")
	if !ok {
		t.Fatal("Track Two not found in drawer")
	}
	tt.Move(r2.X+r2.W/2, r2.Y+r2.H/2)
	tt.Frame()
	if err := tt.Click("Remove from Queue"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := queueIDs(a); !slices.Equal(got, []string{"1", "3"}) {
		t.Fatalf("after hover Remove: %v", got)
	}
}
