package player

import (
	"slices"
	"time"

	"mygo-music/internal/music"
)

// PlayNextWindow is how long consecutive PlayNext picks keep queuing in order
// after the current song; once it passes, the next pick goes straight to the
// front of Up Next again.
const PlayNextWindow = 2 * time.Minute

func sameQueueTrack(a, b music.Track) bool {
	return a.Source == b.Source && a.ID == b.ID
}

// currentTime returns the player's clock, or wall time if uninitialized.
func (p *Player) currentTime() time.Time {
	if p.now != nil {
		return p.now()
	}
	return time.Now()
}

// refreshAhead keeps the pre-fetched next track aligned with the updated queue.
func (p *Player) refreshAhead() {
	if p.out == nil && !p.loading {
		return
	}
	quality := music.Qualities[len(music.Qualities)/2]
	if p.Quality != nil {
		quality = p.Quality()
	}
	p.getAhead(quality)
}

// PlayNext queues t to play after the current song, or starts playing it if
// nothing is queued. Rapid picks within PlayNextWindow append in pick order;
// after the window expires, the next pick jumps to the front of Up Next.
// If t is already in the queue (except currently playing), it moves instead of
// duplicating.
func (p *Player) PlayNext(t music.Track) bool {
	if len(p.order) == 0 || p.at < 0 {
		p.PlayTrack([]music.Track{t}, 0)
		return true
	}
	if sameQueueTrack(p.queue[p.order[p.at]], t) {
		return false
	}

	now := p.currentTime()
	if p.nextBurst > 0 && !p.nextBurstAt.IsZero() {
		d := now.Sub(p.nextBurstAt)
		if d < 0 || d > PlayNextWindow {
			p.nextBurst = 0
		}
	} else {
		p.nextBurst = 0
	}

	existingPos := slices.IndexFunc(p.order, func(qIdx int) bool {
		return sameQueueTrack(p.queue[qIdx], t)
	})
	if existingPos >= 0 {
		qIdx := p.order[existingPos]
		if existingPos > p.at && existingPos <= p.at+p.nextBurst {
			p.nextBurst--
		}
		p.order = slices.Delete(p.order, existingPos, existingPos+1)
		if existingPos < p.at {
			p.at--
		}
		target := min(p.at+1+p.nextBurst, len(p.order))
		p.order = slices.Insert(p.order, target, qIdx)
	} else {
		qIdx := len(p.queue)
		p.queue = append(p.queue, t)
		target := min(p.at+1+p.nextBurst, len(p.order))
		p.order = slices.Insert(p.order, target, qIdx)
	}

	p.nextBurst++
	p.nextBurstAt = now
	p.refreshAhead()
	p.sync()
	return true
}

// AddToQueue appends t to the end of the queue, or starts playing it if nothing
// is queued. If t was already played earlier in history, it moves to the end;
// if it is already playing or queued up next, it returns false.
func (p *Player) AddToQueue(t music.Track) bool {
	if len(p.order) == 0 || p.at < 0 {
		p.PlayTrack([]music.Track{t}, 0)
		return true
	}

	existingPos := slices.IndexFunc(p.order, func(qIdx int) bool {
		return sameQueueTrack(p.queue[qIdx], t)
	})
	switch {
	case existingPos >= p.at:
		return false
	case existingPos >= 0:
		qIdx := p.order[existingPos]
		p.order = slices.Delete(p.order, existingPos, existingPos+1)
		p.at--
		p.order = append(p.order, qIdx)
	default:
		p.order = append(p.order, len(p.queue))
		p.queue = append(p.queue, t)
	}

	p.refreshAhead()
	p.sync()
	return true
}

// MoveToNext moves the queue entry at orderPos directly after the current
// track, returning false if it is invalid, current, or already next.
func (p *Player) MoveToNext(orderPos int) bool {
	if p.at < 0 || orderPos < 0 || orderPos >= len(p.order) || orderPos == p.at || orderPos == p.at+1 {
		return false
	}
	qIdx := p.order[orderPos]
	p.order = slices.Delete(p.order, orderPos, orderPos+1)
	if orderPos < p.at {
		p.at--
	}
	p.order = slices.Insert(p.order, p.at+1, qIdx)
	p.nextBurst, p.nextBurstAt = 0, time.Time{}
	p.refreshAhead()
	p.sync()
	return true
}

// MoveInQueue moves an upcoming track from order index from to order index to.
func (p *Player) MoveInQueue(from, to int) bool {
	if p.at < 0 || from <= p.at || to <= p.at || from >= len(p.order) || to >= len(p.order) || from == to {
		return false
	}
	qIdx := p.order[from]
	p.order = slices.Delete(p.order, from, from+1)
	p.order = slices.Insert(p.order, to, qIdx)
	if from <= p.at+p.nextBurst || to <= p.at+p.nextBurst {
		p.nextBurst, p.nextBurstAt = 0, time.Time{}
	}
	p.refreshAhead()
	p.sync()
	return true
}

// RemoveFromQueue removes the entry at orderPos (other than the current track)
// and keeps the remaining order a contiguous permutation of the queue.
func (p *Player) RemoveFromQueue(orderPos int) bool {
	if p.at < 0 || orderPos < 0 || orderPos >= len(p.order) || orderPos == p.at {
		return false
	}
	if orderPos > p.at && orderPos <= p.at+p.nextBurst {
		p.nextBurst--
	}
	removedQIdx := p.order[orderPos]
	p.order = slices.Delete(p.order, orderPos, orderPos+1)
	if orderPos < p.at {
		p.at--
	}
	p.queue = slices.Delete(p.queue, removedQIdx, removedQIdx+1)
	for i, qIdx := range p.order {
		if qIdx > removedQIdx {
			p.order[i] = qIdx - 1
		}
	}
	p.refreshAhead()
	p.sync()
	return true
}

// ClearUpNext drops all queued tracks after the current song (stopping any
// active radio refill) and returns how many tracks were removed.
func (p *Player) ClearUpNext() int {
	if p.at < 0 || p.at+1 >= len(p.order) {
		return 0
	}
	cleared := len(p.order) - (p.at + 1)
	if p.radio != "" || p.feed != nil {
		p.endRadio()
	}
	kept := make([]music.Track, p.at+1)
	order := make([]int, len(kept))
	for i, k := range p.order[:p.at+1] {
		kept[i] = p.queue[k]
		order[i] = i
	}
	p.queue, p.order = kept, order
	p.nextBurst, p.nextBurstAt = 0, time.Time{}
	p.dropAhead()
	p.sync()
	return cleared
}
