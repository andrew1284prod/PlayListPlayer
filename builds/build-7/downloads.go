package main

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"time"
)

// dlItem is one download shown in the side downloads panel.
type dlItem struct {
	Key      string
	Title    string
	Kind     string // "track" | "playlist"
	Percent  float64
	HasPct   bool
	Started  time.Time
	Finished time.Time
	Done     bool
	Failed   bool
	Path     string
}

type expandResult struct {
	URL     string
	Entries []Entry
	Err     error
}

func (a *App) dlStart(key, title, kind string) {
	a.dlMu.Lock()
	defer a.dlMu.Unlock()
	for _, d := range a.downloads {
		if d.Key == key && !d.Done {
			return
		}
	}
	a.downloads = append(a.downloads, &dlItem{
		Key: key, Title: title, Kind: kind, Percent: -1, Started: time.Now(),
	})
}

func (a *App) dlProgress(key string, pct float64) {
	a.dlMu.Lock()
	defer a.dlMu.Unlock()
	for _, d := range a.downloads {
		if d.Key == key && !d.Done {
			d.Percent = pct
			d.HasPct = true
			return
		}
	}
}

func (a *App) dlFinish(key string, ok bool, path string) {
	a.dlMu.Lock()
	defer a.dlMu.Unlock()
	for _, d := range a.downloads {
		if d.Key == key && !d.Done {
			d.Done = true
			d.Failed = !ok
			d.Path = path
			d.Finished = time.Now()
			if ok {
				d.Percent = 100
				d.HasPct = true
			}
			return
		}
	}
}

func (a *App) dlIsActive(key string) bool {
	a.dlMu.Lock()
	defer a.dlMu.Unlock()
	for _, d := range a.downloads {
		if d.Key == key && !d.Done {
			return true
		}
	}
	return false
}

// dlSnapshot returns copies of the items worth showing: active ones first,
// then ones finished in the last few seconds.
func (a *App) dlSnapshot() []dlItem {
	a.dlMu.Lock()
	defer a.dlMu.Unlock()
	now := time.Now()
	out := []dlItem{}
	for _, d := range a.downloads {
		if !d.Done {
			out = append(out, *d)
		}
	}
	for _, d := range a.downloads {
		if d.Done && now.Sub(d.Finished) < 8*time.Second {
			out = append(out, *d)
		}
	}
	// prune long-finished items so the list cannot grow without bound
	kept := a.downloads[:0]
	for _, d := range a.downloads {
		if !d.Done || now.Sub(d.Finished) < 30*time.Second {
			kept = append(kept, d)
		}
	}
	a.downloads = kept
	return out
}

// tmpDir is where YouTube tracks are downloaded before playback:
// download the file first, then play the ready local file.
func tmpDir() string {
	return filepath.Join(cacheDir(), "tmp")
}

// cleanWatchURL reduces any YouTube entry URL to a plain watch URL, so a
// playlist parameter never turns a single-track download into a whole
// playlist download.
func cleanWatchURL(e Entry) string {
	if id := entryVideoID(e); id != "" {
		return "https://www.youtube.com/watch?v=" + id
	}
	return e.URL
}

type playlistDumpEntry struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Duration int    `json:"duration"`
}

func parseDumpPlaylist(data []byte) ([]Entry, error) {
	var raw []playlistDumpEntry
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	entries := []Entry{}
	for _, r := range raw {
		if r.ID == "" {
			continue
		}
		url := "https://www.youtube.com/watch?v=" + r.ID
		e := Entry{Kind: "ytvideo", Path: url, URL: url, Title: r.Title, ID: r.ID}
		if r.Duration > 0 {
			d := float64(r.Duration)
			e.Duration = &d
		}
		entries = append(entries, e)
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("empty playlist")
	}
	return entries, nil
}

// expandPlaylist asks ytdlp-go for the playlist entries as JSON.
func expandPlaylist(url string) ([]Entry, error) {
	bin, err := exec.LookPath("ytdlp-go")
	if err != nil {
		return nil, fmt.Errorf("ytdlp-go not found")
	}
	cmd := exec.Command(bin, "--dump-playlist", url)
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	return parseDumpPlaylist(out)
}

var pctRe = regexp.MustCompile(`([0-9]+(?:\.[0-9]+)?)%`)

// parsePercent extracts the last percentage in a progress-output tail.
func parsePercent(tail []byte) (float64, bool) {
	matches := pctRe.FindAllSubmatch(tail, -1)
	if len(matches) == 0 {
		return 0, false
	}
	v, err := strconv.ParseFloat(string(matches[len(matches)-1][1]), 64)
	if err != nil {
		return 0, false
	}
	return v, true
}
