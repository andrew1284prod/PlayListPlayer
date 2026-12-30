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

// dlResetItemLocked puts an existing panel entry back into the active
// state, e.g. when a prefetch for a track becomes a now-playing download.
func (a *App) dlResetItemLocked(key string) {
	for _, d := range a.downloads {
		if d.Key == key && !d.Done {
			d.Cancelled = false
			d.Failed = false
			d.Percent = -1
			d.HasPct = false
			d.Retry = 0
			d.Started = time.Now()
			return
		}
	}
}

func (a *App) dlQueuedLocked(key string) bool {
	for _, j := range a.dlJobs {
		if j.Key == key {
			return true
		}
	}
	for _, st := range a.dlActiveJobs {
		if st.Key == key {
			return true
		}
	}
	return false
}

type dlActiveState struct {
	Key      string
	Kind     string
	Priority int
	Cancel   context.CancelFunc
}

func (a *App) importLegacyActiveLocked() {
	if a.dlActiveJobs == nil {
		a.dlActiveJobs = map[string]*dlActiveState{}
	}
	if a.dlActive == "" {
		return
	}
	if _, ok := a.dlActiveJobs[a.dlActive]; !ok {
		a.dlActiveJobs[a.dlActive] = &dlActiveState{
			Key: a.dlActive, Kind: a.dlActiveKind,
			Priority: a.dlActivePriority, Cancel: a.dlCancel,
		}
	}
	a.dlActive = ""
	a.dlActivePriority = -1
	a.dlActiveKind = ""
	a.dlCancel = nil
}

// enqueueDownload queues a job for the download workers. Jobs for the
// track playing now jump ahead of prefetches (queued prefetches are
// dropped and running prefetches are cancelled). A prefetch for the
// requested track is upgraded in place, and a new cache request
// supersedes older cache downloads so a stale track can never start
// playing after the user moved on.
func (a *App) enqueueDownload(job *dlJob) {
	a.dlMu.Lock()
	a.importLegacyActiveLocked()
	for i, j := range a.dlJobs {
		if j.Key == job.Key {
			if j.Priority == 1 && job.Priority == 0 {
				a.dlJobs[i] = job
				a.dlResetItemLocked(job.Key)
				a.dlCond.Broadcast()
			}
			a.dlMu.Unlock()
			return
		}
	}
	if act, ok := a.dlActiveJobs[job.Key]; ok {
		if act.Priority == 0 || job.Priority == 1 {
			a.dlMu.Unlock()
			return
		}
		if act.Cancel != nil {
			act.Cancel()
		}
	} else if job.Priority == 0 {
		for _, act := range a.dlActiveJobs {
			if act.Priority == 1 ||
				(job.Kind == "cache" && act.Priority == 0 && act.Kind == "cache") {
				if act.Cancel != nil {
					act.Cancel()
				}
			}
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
		a.dlResetItemLocked(job.Key)
	}
	a.dlJobs = append(a.dlJobs, job)
	a.dlCond.Broadcast()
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
	a.importLegacyActiveLocked()
	kept := a.dlJobs[:0]
	for _, j := range a.dlJobs {
		if j.Key == key {
			a.dlFinishLocked(key, true)
			continue
		}
		kept = append(kept, j)
	}
	a.dlJobs = kept
	if act, ok := a.dlActiveJobs[key]; ok && act.Priority == 1 && act.Cancel != nil {
		act.Cancel()
	}
}

func (a *App) dlWorker() {
	for {
		a.dlMu.Lock()
		a.importLegacyActiveLocked()
		for {
			limit := a.conf.ParallelDownloads
			if limit < 1 {
				limit = 1
			}
			if limit > 4 {
				limit = 4
			}
			if len(a.dlActiveJobs) < limit && len(a.dlJobs) > 0 {
				break
			}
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
		timeoutSec := a.conf.NetworkTimeoutSec
		if timeoutSec < 5 {
			timeoutSec = 300
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutSec)*time.Second)
		state := &dlActiveState{Key: job.Key, Kind: job.Kind, Priority: job.Priority, Cancel: cancel}
		a.dlActiveJobs[job.Key] = state
		tries := a.conf.DownloadRetries + 1
		a.dlMu.Unlock()

		if tries < 1 {
			tries = 1
		}
		path := downloadEntry(job.Entry, job.Dest, job.Template, job.Format, func(pct float64) {
			a.dlProgress(job.Key, pct)
		}, func(attempt int) {
			a.dlRetry(job.Key, attempt)
		}, ctx, tries)

		cancelled := ctx.Err() != nil
		a.dlMu.Lock()
		if cur, ok := a.dlActiveJobs[job.Key]; ok && cur == state {
			delete(a.dlActiveJobs, job.Key)
		}
		a.dlCond.Broadcast()
		a.dlMu.Unlock()
		cancel()

		if cancelled {
			// Preempted or superseded: no result to the UI loop. Keep the
			// panel item active if a replacement job for the same key is
			// already queued; only a dropped job is marked skipped.
			a.dlMu.Lock()
			if !a.dlQueuedLocked(job.Key) {
				a.dlFinishLocked(job.Key, true)
			}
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

func (a *App) dlSetTitle(key, title string) {
	a.dlMu.Lock()
	defer a.dlMu.Unlock()
	for _, d := range a.downloads {
		if d.Key == key && title != "" {
			d.Title = title
		}
	}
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
