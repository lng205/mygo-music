package app

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"

	"mygo-music/internal/music"
)

func playCountsPath() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "play-counts.json"), nil
}

// loadPlayCounts reads persisted per-track play counts, ignoring missing or invalid files.
func (a *app) loadPlayCounts() {
	path, err := playCountsPath()
	if err != nil {
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var counts map[string]map[string]int
	if json.Unmarshal(b, &counts) == nil && counts != nil {
		a.playCounts = counts
	}
}

// savePlayCounts persists play counts atomically.
func (a *app) savePlayCounts() {
	if a.playCounts == nil {
		return
	}
	path, err := playCountsPath()
	if err != nil {
		return
	}
	b, err := json.Marshal(a.playCounts)
	if err != nil {
		return
	}
	if os.MkdirAll(filepath.Dir(path), 0o700) != nil {
		return
	}
	if os.WriteFile(path+".part", b, 0o600) == nil {
		_ = os.Rename(path+".part", path)
	}
}

// recordPlay increments the local play count for tr without disturbing the active page's sort order.
func (a *app) recordPlay(tr music.Track) {
	if tr.ID == "" {
		return
	}
	if a.playCounts == nil {
		a.playCounts = map[string]map[string]int{}
	}
	byTrack := a.playCounts[tr.Source]
	if byTrack == nil {
		byTrack = map[string]int{}
		a.playCounts[tr.Source] = byTrack
	}
	byTrack[tr.ID]++
	a.savePlayCounts()
}

// playCountOf returns the combined source-reported and local play counts.
func (a *app) playCountOf(tr *music.Track) int {
	if tr == nil {
		return 0
	}
	local := 0
	if a.playCounts != nil {
		local = a.playCounts[tr.Source][tr.ID]
	}
	return tr.PlayCount + local
}
