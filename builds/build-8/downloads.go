package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// dlItem is one download shown in the side downloads panel.
type dlItem struct {
	Key       string
	Title     string
	Kind      string // "track" | "playlist"
	Percent   float64
	HasPct    bool
	Retry     int
	Started   time.Time
	Finished  time.Time
	Done      bool
	Failed    bool
	Cancelled bool
	Path      string
}

// dlJob is one queued download. Priority 0 = the track that plays now
// (or an explicit save), priority 1 = background prefetch.
type dlJob struct {
	Kind     string // cache | prefetch | save
	Key      string
	Entry    Entry
	Dest     string
	Template string
	Format   string
	Ctx      []Entry
	Idx      int
	Priority int
}

func (a *App) dlRetry(key string, attempt int) {
	a.dlMu.Lock()
	defer a.dlMu.Unlock()
	for _, d := range a.downloads {
		if d.Key == key && !d.Done {
			d.Retry = attempt
			d.Percent = -1
			d.HasPct = false
			return
		}
	}
}

// enqueueDownload queues a job for the single download worker. Jobs for
// the track playing now jump ahead of prefetches (queued prefetches are
// dropped when a now-playing job arrives), and a running prefetch is
// cancelled so the current track gets the bandwidth first.
func (a *App) enqueueDownload(job *dlJob) {
	a.dlMu.Lock()
	for _, j := range a.dlJobs {
		if j.Key == job.Key {
			a.dlMu.Unlock()
			return
		}
	}
	if job.Key == a.dlActive && a.dlActivePriority == 1 && job.Priority == 0 {
		if a.dlCancel != nil {
			a.dlCancel()
		}
	}
	if job.Priority == 0 {
		kept := a.dlJobs[:0]
		for _, j := range a.dlJobs {
			if j.Priority == 1 && j.Key != job.Key {
				a.dlFinishLocked(j.Key, true)
				continue
			}
			kept = append(kept, j)
		}
		a.dlJobs = kept
	}
	a.dlJobs = append(a.dlJobs, job)
	a.dlCond.Signal()
	a.dlMu.Unlock()
}

func (a *App) dlFinishLocked(key string, cancelled bool) {
	for _, d := range a.downloads {
		if d.Key == key && !d.Done {
			d.Done = true
			d.Cancelled = cancelled
			d.Finished = time.Now()
			return
		}
	}
}

// dlCancelKey drops queued jobs for key and cancels a running prefetch
// of it. Used when a track is removed from the queue.
func (a *App) dlCancelKey(key string) {
	a.dlMu.Lock()
	defer a.dlMu.Unlock()
	kept := a.dlJobs[:0]
	for _, j := range a.dlJobs {
		if j.Key == key {
			a.dlFinishLocked(key, true)
			continue
		}
		kept = append(kept, j)
	}
	a.dlJobs = kept
	if key == a.dlActive && a.dlActivePriority == 1 && a.dlCancel != nil {
		a.dlCancel()
	}
}

func (a *App) dlWorker() {
	for {
		a.dlMu.Lock()
		for len(a.dlJobs) == 0 {
			a.dlCond.Wait()
		}
		pick := 0
		for i, j := range a.dlJobs {
			if j.Priority == 0 {
				pick = i
				break
			}
		}
		job := a.dlJobs[pick]
		a.dlJobs = append(a.dlJobs[:pick], a.dlJobs[pick+1:]...)
		ctx, cancel := context.WithCancel(context.Background())
		a.dlActive = job.Key
		a.dlActivePriority = job.Priority
		a.dlCancel = cancel
		a.dlMu.Unlock()

		path := downloadEntry(job.Entry, job.Dest, job.Template, job.Format, func(pct float64) {
			a.dlProgress(job.Key, pct)
		}, func(attempt int) {
			a.dlRetry(job.Key, attempt)
		}, ctx)

		cancelled := ctx.Err() != nil
		a.dlMu.Lock()
		a.dlActive = ""
		a.dlActivePriority = -1
		a.dlCancel = nil
		a.dlMu.Unlock()
		cancel()

		if path == "" && cancelled {
			// preempted by a higher-priority download: no result to the UI loop
			a.dlMu.Lock()
			a.dlFinishLocked(job.Key, true)
			a.dlMu.Unlock()
			continue
		}
		a.dlCh <- dlResult{Kind: job.Kind, Key: job.Key, Entry: job.Entry, Path: path, Ctx: job.Ctx, Idx: job.Idx}
	}
}

// verifyAudioFile checks a downloaded file really is a playable,
// complete audio file: non-empty, ffprobe can read a positive duration,
// and (when the expected duration is known) it is not truncated short.
func verifyAudioFile(path string, expected *float64) bool {
	st, err := os.Stat(path)
	if err != nil || st.Size() == 0 {
		return false
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		return true // size-only check when ffprobe is unavailable
	}
	fc := exec.Command("ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", path)
	fc.Env = cleanHelperEnv()
	out, err := fc.Output()
	if err != nil {
		return false
	}
	dur, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil || dur <= 0 {
		return false
	}
	if expected != nil && *expected > 10 && dur < 0.85**expected {
		return false
	}
	return true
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
	cmd.Env = cleanHelperEnv()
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
