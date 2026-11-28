package player

import (
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"mygo-music/internal/music"
)

func orderedIDs(p *Player) []string {
	order, _ := p.PlayOrder()
	q := p.Queue()
	out := make([]string, len(order))
	for i, idx := range order {
		out[i] = q[idx].ID
	}
	return out
}

func tracksOf(ids ...string) []music.Track {
	out := make([]music.Track, len(ids))
	for i, id := range ids {
		out[i] = music.Track{ID: id, Source: "s", Name: id}
	}
	return out
}

func assertBijection(t *testing.T, p *Player) {
	t.Helper()
	order, at := p.PlayOrder()
	q := p.Queue()
	if len(order) != len(q) {
		t.Fatalf("len(order)=%d != len(queue)=%d", len(order), len(q))
	}
	if len(q) > 0 && (at < 0 || at >= len(order)) {
		t.Fatalf("invalid at=%d for len=%d", at, len(order))
	}
	seen := make([]bool, len(q))
	for _, idx := range order {
		if idx < 0 || idx >= len(q) || seen[idx] {
			t.Fatalf("invalid order %v for queue len %d", order, len(q))
		}
		seen[idx] = true
	}
}

func TestPlayNextEmptyStartsPlayback(t *testing.T) {
	p, ch, _, _ := servedQueue(t)
	if !p.PlayNext(music.Track{ID: "a", Source: "s"}) {
		t.Fatal("PlayNext on empty queue returned false")
	}
	settle(t, ch, p)
	if p.Current() == nil || p.Current().ID != "a" || !p.Playing() {
		t.Fatalf("cur=%v playing=%v", p.Current(), p.Playing())
	}
	assertBijection(t, p)
}

func TestPlayNextBurstWindowAndDeduplication(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	p := New(func(func()) {})
	p.now = func() time.Time { return now }
	p.Cue(tracksOf("1", "2", "3"))

	// Within 2 minutes: rapid PlayNext picks queue in FIFO order right after 1.
	if p.PlayNext(music.Track{ID: "1", Source: "s"}) {
		t.Fatal("PlayNext should return false for currently playing track")
	}
	if !p.PlayNext(music.Track{ID: "A", Source: "s"}) {
		t.Fatal("expected PlayNext(A) to succeed")
	}
	now = now.Add(30 * time.Second)
	if !p.PlayNext(music.Track{ID: "B", Source: "s"}) {
		t.Fatal("expected PlayNext(B) to succeed")
	}
	now = now.Add(90 * time.Second) // <= 2m since last PlayNext
	if !p.PlayNext(music.Track{ID: "C", Source: "s"}) {
		t.Fatal("expected PlayNext(C) to succeed")
	}
	if got := orderedIDs(p); !slices.Equal(got, []string{"1", "A", "B", "C", "2", "3"}) {
		t.Fatalf("after burst: %v", got)
	}

	// Moving an already-queued track within the burst window moves it to the end of the burst without duplicating.
	now = now.Add(10 * time.Second)
	if !p.PlayNext(music.Track{ID: "3", Source: "s"}) {
		t.Fatal("expected PlayNext(3) to move existing track")
	}
	if !p.PlayNext(music.Track{ID: "A", Source: "s"}) {
		t.Fatal("expected PlayNext(A) to move within burst")
	}
	if got := orderedIDs(p); !slices.Equal(got, []string{"1", "B", "C", "3", "A", "2"}) {
		t.Fatalf("after moving within burst: %v", got)
	}

	// Advancing past the 2-minute window resets the burst so D jumps to the front.
	now = now.Add(PlayNextWindow + time.Second)
	if !p.PlayNext(music.Track{ID: "D", Source: "s"}) {
		t.Fatal("expected PlayNext(D) to succeed")
	}
	now = now.Add(5 * time.Second)
	if !p.PlayNext(music.Track{ID: "E", Source: "s"}) {
		t.Fatal("expected PlayNext(E) to follow D")
	}
	if got := orderedIDs(p); !slices.Equal(got, []string{"1", "D", "E", "B", "C", "3", "A", "2"}) {
		t.Fatalf("after window expiry: %v", got)
	}
	assertBijection(t, p)
}

func TestPlayNextBurstAdvancesAndHistoryMove(t *testing.T) {
	var nowUnix atomic.Int64
	nowUnix.Store(time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC).UnixNano())
	p, ch, _, q := servedQueue(t, "1", "2", "3")
	p.now = func() time.Time { return time.Unix(0, nowUnix.Load()).UTC() }
	p.PlayQueue(q, 0)
	settle(t, ch, p)

	p.PlayNext(music.Track{ID: "A", Source: "s"})
	p.PlayNext(music.Track{ID: "B", Source: "s"})
	// Next() moves playback to A: burst should shrink by 1 so C follows B.
	p.Next()
	settle(t, ch, p)
	if p.Current().ID != "A" {
		t.Fatalf("current=%s, want A", p.Current().ID)
	}
	nowUnix.Add(int64(10 * time.Second))
	p.PlayNext(music.Track{ID: "C", Source: "s"})
	if got := orderedIDs(p); !slices.Equal(got, []string{"1", "A", "B", "C", "2", "3"}) {
		t.Fatalf("after Next() + PlayNext(C): %v", got)
	}

	// Moving history track "1" to PlayNext decrements at properly.
	p.PlayNext(music.Track{ID: "1", Source: "s"})
	_, at := p.PlayOrder()
	if got := orderedIDs(p); !slices.Equal(got, []string{"A", "B", "C", "1", "2", "3"}) || at != 0 {
		t.Fatalf("after history PlayNext(1): order=%v at=%d", got, at)
	}
	assertBijection(t, p)

	// ToggleShuffle clears burst and keeps bijection.
	p.ToggleShuffle()
	if p.nextBurst != 0 || !p.nextBurstAt.IsZero() {
		t.Fatalf("ToggleShuffle did not reset burst: %d %v", p.nextBurst, p.nextBurstAt)
	}
	assertBijection(t, p)
}

func TestAddToQueueMoveRemoveClearAndRestore(t *testing.T) {
	p := New(func(func()) {})
	p.Cue(tracksOf("1", "2", "3", "4"))

	// Jump at=1 ("2") by slicing/simulating via AddToQueue / MoveToNext / MoveInQueue / Remove.
	p.at = 1
	p.track = &p.queue[1]

	// Already upcoming/playing returns false.
	if p.AddToQueue(music.Track{ID: "2", Source: "s"}) {
		t.Fatal("AddToQueue accepted current track")
	}
	if p.AddToQueue(music.Track{ID: "4", Source: "s"}) {
		t.Fatal("AddToQueue accepted upcoming track")
	}
	// History track moves to the end.
	if !p.AddToQueue(music.Track{ID: "1", Source: "s"}) {
		t.Fatal("AddToQueue failed for history track")
	}
	_, at := p.PlayOrder()
	if got := orderedIDs(p); !slices.Equal(got, []string{"2", "3", "4", "1"}) || at != 0 {
		t.Fatalf("after AddToQueue(1): %v at=%d", got, at)
	}
	if !p.AddToQueue(music.Track{ID: "5", Source: "s"}) {
		t.Fatal("AddToQueue failed for new track")
	}
	if got := orderedIDs(p); !slices.Equal(got, []string{"2", "3", "4", "1", "5"}) {
		t.Fatalf("after AddToQueue(5): %v", got)
	}

	// MoveInQueue down and up.
	if p.MoveInQueue(1, 0) {
		t.Fatal("MoveInQueue allowed moving onto current")
	}
	if !p.MoveInQueue(1, 3) {
		t.Fatal("MoveInQueue down failed")
	}
	if got := orderedIDs(p); !slices.Equal(got, []string{"2", "4", "1", "3", "5"}) {
		t.Fatalf("after MoveInQueue(1,3): %v", got)
	}
	if !p.MoveToNext(4) {
		t.Fatal("MoveToNext(4) failed")
	}
	if got := orderedIDs(p); !slices.Equal(got, []string{"2", "5", "4", "1", "3"}) {
		t.Fatalf("after MoveToNext(4): %v", got)
	}

	// Remove middle and validate compaction + Session Restore round-trip.
	if p.RemoveFromQueue(0) {
		t.Fatal("RemoveFromQueue allowed removing current track")
	}
	if !p.RemoveFromQueue(2) {
		t.Fatal("RemoveFromQueue(2) failed")
	}
	if got := orderedIDs(p); !slices.Equal(got, []string{"2", "5", "1", "3"}) {
		t.Fatalf("after RemoveFromQueue(2): %v", got)
	}
	assertBijection(t, p)

	sess, ok := p.Session()
	if !ok {
		t.Fatal("Session returned false")
	}
	restored := New(func(func()) {})
	restored.Restore(sess)
	if !slices.Equal(orderedIDs(restored), []string{"2", "5", "1", "3"}) {
		t.Fatalf("Restore gave %v", orderedIDs(restored))
	}

	// ClearUpNext clears tracks after current and stops any radio.
	p.radio = "r"
	if n := p.ClearUpNext(); n != 3 {
		t.Fatalf("ClearUpNext=%d, want 3", n)
	}
	if got := orderedIDs(p); !slices.Equal(got, []string{"2"}) || p.Radio() != "" {
		t.Fatalf("after ClearUpNext: %v radio=%q", got, p.Radio())
	}
	assertBijection(t, p)
}

func TestPlayNextAndClearUpNextUpdateAhead(t *testing.T) {
	p, ch, src, q := servedQueue(t, "a", "b")
	p.PlayQueue(q, 0)
	settle(t, ch, p)
	eventually(t, "initial ahead b", func() bool { return src.count(src.fetched, "/b") == 1 })

	if !p.PlayNext(music.Track{ID: "c", Source: "s"}) {
		t.Fatal("PlayNext(c) failed")
	}
	eventually(t, "updated ahead c", func() bool { return src.count(src.fetched, "/c") == 1 })

	if p.ClearUpNext() != 2 {
		t.Fatal("expected ClearUpNext to clear 2 tracks")
	}
	if p.ahead != nil {
		t.Fatalf("expected nil ahead after ClearUpNext, got %+v", p.ahead)
	}
}
