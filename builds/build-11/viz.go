package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	vizSampleRate  = 44100
	vizChannels    = 2
	vizFramerate   = 60
	vizSamplesEach = vizSampleRate / vizFramerate // frames per visual tick, as in cava
	vizInputBufLen = 16384                        // cava FFTbassbufferSize * channels
	nBands         = 16
)

// Cava defaults: stereo, 2-cell bars with 1-cell gap, 77% noise reduction,
// 50 Hz .. 8 kHz linear scale with autosens on.
const (
	vizBarWidth   = 2
	vizBarSpacing = 1
	vizMaxBars    = 512 * 2
	vizNoiseRed   = 0.77
	vizLowCutoff  = 50
	vizHighCutoff = 8000
)

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

type Visualizer struct {
	mu        sync.Mutex
	core      *CavaCore
	coreBars  int
	pending   []float64
	levels    []float64
	demo      []float64
	source    string
	proc      *exec.Cmd
	stopCh    chan struct{}
	stopOnce  sync.Once
	lastFrame time.Time
}

func NewVisualizer() *Visualizer {
	return &Visualizer{levels: make([]float64, nBands), demo: make([]float64, nBands),
		source: "demo", stopCh: make(chan struct{})}
}

func (v *Visualizer) Start() {
	type candidate struct {
		argv []string
		name string
	}
	var candidates []candidate
	if p, err := exec.LookPath("parec"); err == nil {
		candidates = append(candidates, candidate{[]string{p,
			"-d", "@DEFAULT_MONITOR@", "--format=s16le",
			fmt.Sprintf("--rate=%d", vizSampleRate),
			fmt.Sprintf("--channels=%d", vizChannels),
			"--latency-msec=30"}, "parec"})
	}
	if p, err := exec.LookPath("ffmpeg"); err == nil {
		candidates = append(candidates, candidate{[]string{p,
			"-v", "error", "-f", "pulse", "-i", "@DEFAULT_MONITOR@",
			"-ac", strconv.Itoa(vizChannels), "-ar", strconv.Itoa(vizSampleRate),
			"-f", "s16le", "-"}, "ffmpeg/pulse"})
	}
	for _, c := range candidates {
		cmd := exec.Command(c.argv[0], c.argv[1:]...)
		cmd.Env = cleanHelperEnv()
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			continue
		}
		if err := cmd.Start(); err != nil {
			continue
		}
		v.mu.Lock()
		v.proc = cmd
		v.source = c.name
		v.lastFrame = time.Now()
		v.mu.Unlock()
		go v.capture(stdout)
		return
	}
	v.mu.Lock()
	v.source = "demo"
	v.mu.Unlock()
}

func (v *Visualizer) capture(r io.Reader) {
	buf := make([]byte, 8192)
	for {
		select {
		case <-v.stopCh:
			return
		default:
		}
		n, err := r.Read(buf)
		if n > 0 {
			// keep only whole stereo frames (4 bytes)
			n -= n % (2 * vizChannels)
			samples := make([]float64, n/2)
			for i := range samples {
				samples[i] = float64(int16(binary.LittleEndian.Uint16(buf[i*2:])))
			}
			v.mu.Lock()
			v.pending = append(v.pending, samples...)
			if max := vizInputBufLen + vizSamplesEach*vizChannels; len(v.pending) > max {
				drop := len(v.pending) - vizInputBufLen
				v.pending = append(v.pending[:0], v.pending[drop:]...)
			}
			v.lastFrame = time.Now()
			v.mu.Unlock()
		}
		if err != nil {
			v.mu.Lock()
			v.source = "demo"
			v.mu.Unlock()
			return
		}
	}
}

// Frame advances the cava core by one visual frame (60 fps, 735 stereo frames
// per tick like cava's high-framerate path) and returns:
//   - bar heights in eighths of a cell, laid out like cava's stereo output
//   - nBands normalized levels for the artwork sphere
//   - capture source name (or "demo" when synthesizing)
//
// totalBars is the full number of bars including both stereo halves.
func (v *Visualizer) Frame(totalBars, rows int, playing bool) ([]int, []float64, string) {
	if totalBars < 2 {
		totalBars = 2
	}
	if totalBars%2 != 0 {
		totalBars--
	}
	if rows < 1 {
		rows = 1
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.source != "demo" && time.Since(v.lastFrame) < 2*time.Second {
		if v.core == nil || v.coreBars != totalBars {
			v.core = NewCavaCore(totalBars/2, vizSampleRate, vizChannels, 1,
				vizNoiseRed, vizLowCutoff, vizHighCutoff, cavaScalingLinear)
			v.coreBars = totalBars
		}
		samples := 0
		if n := len(v.pending); n > 0 {
			samples = vizSamplesEach * vizChannels
			if samples > n {
				samples = n
			} else if n > vizInputBufLen+samples {
				samples = n - vizInputBufLen
			}
		}
		out := v.core.Execute(v.pending[:samples])
		v.pending = append(v.pending[:0], v.pending[samples:]...)
		bars := v.core.ScaleBars(rows, 1.0, true)
		v.levels = levelsFromCore(v.core, out)
		return bars, append([]float64{}, v.levels...), v.source
	}
	levels := v.demoLevels(playing)
	bars := demoBars(levels, totalBars, rows)
	return bars, levels, "demo"
}

func levelsFromCore(core *CavaCore, out []float64) []float64 {
	levels := make([]float64, nBands)
	half := core.bars
	for i := 0; i < nBands; i++ {
		idx := 0
		if nBands > 1 && half > 1 {
			idx = i * (half - 1) / (nBands - 1)
		}
		if core.channels == 2 {
			levels[i] = (clamp01(out[idx]*core.sensMul) + clamp01(out[idx+half]*core.sensMul)) / 2
		} else {
			levels[i] = clamp01(out[idx] * core.sensMul)
		}
	}
	return levels
}

func (v *Visualizer) demoLevels(playing bool) []float64 {
	if !playing {
		for i := range v.demo {
			v.demo[i] *= 0.85
		}
		return append([]float64{}, v.demo...)
	}
	now := time.Now()
	t := now.Sub(time.Unix(0, 0)).Seconds()
	beat := math.Exp(-math.Mod(t, 0.5) / 0.09)
	out := make([]float64, nBands)
	for i := 0; i < nBands; i++ {
		target := 0.22 + 0.18*math.Pow(math.Sin(t*2.1+float64(i)*0.65), 2) +
			0.35*beat*math.Exp(-float64(i)/9.0) + 0.12*math.Sin(t*7.3+float64(i)*1.7)
		if target < 0.03 {
			target = 0.03
		}
		if target > 1 {
			target = 1
		}
		v.demo[i] += (target - v.demo[i]) * 0.35
		out[i] = v.demo[i]
	}
	return out
}

// demoBars lays synthetic levels out with cava's stereo mirroring (bass in
// the center, highs at the edges) and shows idle bar heads when silent.
func demoBars(levels []float64, totalBars, rows int) []int {
	bars := make([]int, totalBars)
	half := totalBars / 2
	for n := 0; n < totalBars; n++ {
		pos := n - half
		if n < half {
			pos = half - 1 - n
		}
		posf := 0.0
		if half > 1 {
			posf = float64(pos) / float64(half-1) * float64(nBands-1)
		}
		lo := int(posf)
		hi := minInt(lo+1, nBands-1)
		frac := posf - float64(lo)
		lvl := levels[lo]*(1-frac) + levels[hi]*frac
		h := int(lvl * float64(rows) * 8)
		if h < 1 {
			h = 1
		}
		bars[n] = h
	}
	return bars
}

func (v *Visualizer) Stop() {
	v.stopOnce.Do(func() { close(v.stopCh) })
	v.mu.Lock()
	proc := v.proc
	v.mu.Unlock()
	if proc != nil && proc.Process != nil {
		_ = proc.Process.Signal(syscall.SIGTERM)
		done := make(chan error, 1)
		go func() { done <- proc.Wait() }()
		select {
		case <-done:
		case <-time.After(1500 * time.Millisecond):
			_ = proc.Process.Kill()
			<-done
		}
	}
}

// ---------- waveform ----------

const waveformBins = 1024

func finalizeEnvelope(raw []float64, smooth bool) []float64 {
	if len(raw) == 0 {
		return []float64{}
	}
	src := append([]float64{}, raw...)
	if smooth && len(src) > 2 {
		sm := make([]float64, len(src))
		weights := []struct {
			j int
			w float64
		}{{-1, 0.15}, {0, 0.70}, {1, 0.15}}
		for i := range src {
			var total, wsum float64
			for _, w := range weights {
				idx := i + w.j
				if idx >= 0 && idx < len(src) {
					total += src[idx] * w.w
					wsum += w.w
				}
			}
			if wsum > 0 {
				sm[i] = total / wsum
			} else {
				sm[i] = src[i]
			}
		}
		src = sm
	}
	peak := 0.0001
	for _, v := range src {
		if !math.IsNaN(v) && !math.IsInf(v, 0) && v > peak {
			peak = v
		}
	}
	out := make([]float64, len(src))
	for i, v := range src {
		nv := 0.0
		if !math.IsNaN(v) && !math.IsInf(v, 0) {
			nv = v / peak
		}
		if nv < 0 {
			nv = 0
		}
		if nv > 1 {
			nv = 1
		}
		out[i] = math.Pow(nv, 2.5)
	}
	return out
}

func resampleWaveform(raw []float64, width int, smooth bool) []int {
	env := finalizeEnvelope(raw, smooth)
	out := make([]int, maxInt(0, width))
	if width <= 0 || len(env) == 0 {
		return out
	}
	ratio := float64(len(env)) / float64(width)
	for i := 0; i < width; i++ {
		lo := int(float64(i) * ratio)
		hi := int(float64(i+1) * ratio)
		if lo > len(env) {
			lo = len(env)
		}
		if hi < lo+1 {
			hi = lo + 1
		}
		if hi > len(env) {
			hi = len(env)
		}
		peak := 0.0
		for j := lo; j < hi; j++ {
			if env[j] > peak {
				peak = env[j]
			}
		}
		if peak < 0.08 {
			peak = 0
		}
		out[i] = int(math.Round(peak * 5))
	}
	return out
}

func waveformCachePath(path string) string {
	st, err := os.Stat(path)
	var key string
	if err == nil {
		key = fmt.Sprintf("%s|%d|%d", path, st.ModTime().UnixNano(), st.Size())
	} else {
		key = path
	}
	return filepath.Join(cacheDir(), "waveform", shaStr(key)+".json")
}

func computeWaveformRaw(path string) []float64 {
	cache := waveformCachePath(path)
	if data, err := os.ReadFile(cache); err == nil {
		var parsed struct {
			Raw []float64 `json:"raw"`
		}
		if json.Unmarshal(data, &parsed) == nil && len(parsed.Raw) > 0 {
			return parsed.Raw
		}
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return nil
	}
	cmd := exec.Command("ffmpeg", "-v", "error", "-i", path, "-ac", "1", "-ar", "8000", "-f", "s16le", "-")
	cmd.Env = cleanHelperEnv()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil
	}
	if err := cmd.Start(); err != nil {
		return nil
	}
	data, _ := io.ReadAll(io.LimitReader(stdout, 64*1024*1024))
	_ = cmd.Wait()
	n := len(data) / 2
	if n == 0 {
		return nil
	}
	samples := make([]int16, n)
	for i := 0; i < n; i++ {
		samples[i] = int16(binary.LittleEndian.Uint16(data[i*2:]))
	}
	raw := make([]float64, waveformBins)
	per := maxInt(1, n/waveformBins)
	for b := 0; b < waveformBins; b++ {
		lo := b * per
		hi := lo + per
		if lo >= n {
			raw[b] = 0
			continue
		}
		if hi > n {
			hi = n
		}
		var sum float64
		for _, s := range samples[lo:hi] {
			v := float64(s) / 32768.0
			sum += v * v
		}
		raw[b] = math.Sqrt(sum / float64(hi-lo))
	}
	if out, err := json.Marshal(map[string]interface{}{"raw": raw}); err == nil {
		_ = os.MkdirAll(filepath.Dir(cache), 0o755)
		tmp := cache + ".tmp"
		if os.WriteFile(tmp, out, 0o644) == nil {
			_ = os.Rename(tmp, cache)
		}
	}
	return raw
}

// ---------- entries / probe ----------

type Entry struct {
	Kind     string   `json:"kind"`
	Path     string   `json:"path"`
	URL      string   `json:"url"`
	Title    string   `json:"title"`
	Artist   string   `json:"artist"`
	Duration *float64 `json:"duration"`
	Size     *int64   `json:"size"`
	Codec    string   `json:"format"`
	Year     string   `json:"year"`
	Album    string   `json:"album"`
	Bitrate  string   `json:"bitrate"`
	ID       string   `json:"id"`
}

func makeEntry(kind, path, title, artist string, duration *float64) Entry {
	return Entry{Kind: kind, Path: path, URL: path, Title: title, Artist: artist, Duration: duration}
}

var audioExts = map[string]bool{".mp3": true, ".flac": true, ".ogg": true, ".opus": true,
	".m4a": true, ".aac": true, ".wav": true, ".webm": true}

func scanMusicDirs(dirs []string) []Entry {
	entries := []Entry{}
	seen := map[string]bool{}
	for _, d := range dirs {
		base := expandUser(d)
		var files []string
		if st, err := os.Stat(base); err == nil && !st.IsDir() {
			files = []string{base}
		} else if err == nil {
			_ = filepath.Walk(base, func(p string, info os.FileInfo, err error) error {
				if err == nil && !info.IsDir() && audioExts[strings.ToLower(filepath.Ext(p))] {
					files = append(files, p)
				}
				return nil
			})
		}
		sortPaths(files)
		for _, path := range files {
			if !audioExts[strings.ToLower(filepath.Ext(path))] {
				continue
			}
			real, err := filepath.EvalSymlinks(path)
			if err != nil {
				real = path
			}
			if seen[real] {
				continue
			}
			seen[real] = true
			stem := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
			entries = append(entries, makeEntry("local", path, stem, "", nil))
		}
	}
	sort.Slice(entries, func(i, j int) bool { return strings.ToLower(entries[i].Path) < strings.ToLower(entries[j].Path) })
	return entries
}

func sortPaths(s []string) { sort.Strings(s) }

type ffprobeData struct {
	Format struct {
		Duration string            `json:"duration"`
		Size     string            `json:"size"`
		BitRate  string            `json:"bit_rate"`
		Tags     map[string]string `json:"tags"`
	} `json:"format"`
	Streams []struct {
		CodecName string `json:"codec_name"`
		CodecType string `json:"codec_type"`
	} `json:"streams"`
}

func probeCachePath(entry *Entry) string {
	st, err := os.Stat(entry.Path)
	if err != nil {
		return ""
	}
	key := fmt.Sprintf("%s|%d|%d", entry.Path, st.ModTime().UnixNano(), st.Size())
	return filepath.Join(cacheDir(), "probe", shaStr(key)+".json")
}

func probeEntry(entry *Entry) {
	if entry.Kind != "local" {
		return
	}
	cache := probeCachePath(entry)
	var data ffprobeData
	have := false
	if cache != "" {
		if raw, err := os.ReadFile(cache); err == nil {
			if json.Unmarshal(raw, &data) == nil {
				have = true
			}
		}
	}
	if !have {
		if _, err := exec.LookPath("ffprobe"); err != nil {
			return
		}
		pc := exec.Command("ffprobe", "-v", "error", "-show_entries",
			"format=duration,size,bit_rate:format_tags=title,artist,album,date:stream=codec_name,codec_type",
			"-of", "json", entry.Path)
		pc.Env = cleanHelperEnv()
		out, err := pc.Output()
		if err != nil || json.Unmarshal(out, &data) != nil {
			return
		}
		if cache != "" {
			_ = os.MkdirAll(filepath.Dir(cache), 0o755)
			_ = os.WriteFile(cache, out, 0o644)
		}
	}
	tags := map[string]string{}
	for k, v := range data.Format.Tags {
		tags[strings.ToLower(k)] = v
	}
	if f, err := strconv.ParseFloat(data.Format.Duration, 64); err == nil {
		entry.Duration = &f
	}
	if n, err := strconv.ParseInt(data.Format.Size, 10, 64); err == nil {
		entry.Size = &n
	}
	entry.Bitrate = data.Format.BitRate
	for _, s := range data.Streams {
		if s.CodecType == "audio" {
			entry.Codec = strings.ToUpper(s.CodecName)
			break
		}
	}
	if tags["title"] != "" {
		entry.Title = tags["title"]
	}
	if tags["artist"] != "" {
		entry.Artist = tags["artist"]
	}
	entry.Album = tags["album"]
	if len(tags["date"]) >= 4 {
		entry.Year = tags["date"][:4]
	}
}

func parseM3U(path string) []Entry {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	entries := []Entry{}
	title := ""
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#EXTINF") {
			parts := strings.SplitN(line, ",", 2)
			if len(parts) == 2 {
				title = strings.TrimSpace(parts[1])
			}
		} else if line != "" && !strings.HasPrefix(line, "#") {
			full := line
			if !filepath.IsAbs(full) && !strings.HasPrefix(full, "http://") && !strings.HasPrefix(full, "https://") {
				full = filepath.Join(filepath.Dir(path), line)
			}
			kind, val := detectKind(full)
			if kind != "local" && kind != "ytvideo" && kind != "ytplaylist" {
				kind = "local"
				val = full
			}
			t := title
			if t == "" {
				t = strings.TrimSuffix(filepath.Base(full), filepath.Ext(full))
			}
			entries = append(entries, makeEntry(kind, val, t, "", nil))
			title = ""
		}
	}
	return entries
}

// downloadEntry downloads one track with ytdlp-go into a staging name
// (<name>.part.<ext>), verifies the result really is a complete audio
// file, and only then renames it to its final name. Failed or corrupt
// attempts are retried with backoff; a leftover staging file from an
// interrupted run resumes through the downloader's own .part handling
// instead of ever being mistaken for a finished download.
func downloadEntry(entry Entry, destDir, template, format string, onProgress func(float64), onRetry func(int), ctx context.Context, maxAttempts int) string {
	bin, err := exec.LookPath("ytdlp-go")
	if err != nil {
		return ""
	}
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	url := cleanWatchURL(entry)
	if format == "" {
		format = "opus"
	}
	tmpl := template
	if tmpl == "" {
		tmpl = filepath.Join(destDir, "%(title)s.%(ext)s")
	}
	stagingTmpl := stagingTemplate(tmpl)

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if ctx.Err() != nil {
			return ""
		}
		if attempt > 1 {
			if onRetry != nil {
				onRetry(attempt)
			}
			backoff := time.Duration(1<<minInt(attempt-2, 3)) * time.Second
			select {
			case <-time.After(backoff):
			case <-ctx.Done():
				return ""
			}
		}

		before := map[string]bool{}
		if ents, err := os.ReadDir(destDir); err == nil {
			for _, e := range ents {
				before[e.Name()] = true
			}
		}
		if path := downloadOnceAttempt(ctx, bin, url, stagingTmpl, format, destDir, before, onProgress); path != "" {
			if verifyAudioFile(path, entry.Duration) {
				final := finalNameForStaging(path)
				if final != path {
					_ = os.Remove(final)
					if err := os.Rename(path, final); err == nil {
						return final
					}
					return path
				}
				return path
			}
			_ = os.Remove(path)
		}
	}
	return ""
}

func stagingTemplate(tmpl string) string {
	if strings.Contains(tmpl, ".%(ext)s") {
		return strings.Replace(tmpl, ".%(ext)s", ".part.%(ext)s", 1)
	}
	if strings.Contains(tmpl, "%(ext)s") {
		return strings.Replace(tmpl, "%(ext)s", "part.%(ext)s", 1)
	}
	return tmpl + ".part"
}

func finalNameForStaging(path string) string {
	if strings.Contains(path, ".part.") {
		return strings.Replace(path, ".part.", ".", 1)
	}
	return strings.TrimSuffix(path, ".part")
}

func downloadOnceAttempt(ctx context.Context, bin, url, tmpl, format, destDir string, before map[string]bool, onProgress func(float64)) string {
	cmd := exec.CommandContext(ctx, bin, "--audio-format", format, "-o", tmpl, url)
	cmd.Env = cleanHelperEnv()
	cmd.Stdout = nil
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return ""
	}
	if err := cmd.Start(); err != nil {
		return ""
	}
	// ytdlp-go writes download progress ("...: 42.0% of ...") to stderr.
	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		buf := make([]byte, 4096)
		var tail []byte
		for {
			n, rerr := stderr.Read(buf)
			if n > 0 {
				tail = append(tail, buf[:n]...)
				if len(tail) > 8192 {
					tail = tail[len(tail)-8192:]
				}
				if onProgress != nil {
					if pct, ok := parsePercent(tail); ok {
						onProgress(pct)
					}
				}
			}
			if rerr != nil {
				return
			}
		}
	}()
	<-readerDone
	if err := cmd.Wait(); err != nil {
		// the downloader may still have produced a file; fall through to scan
	}
	ents, err := os.ReadDir(destDir)
	if err != nil {
		return ""
	}
	// Prefer staging outputs (<name>.part.<ext>) — including ones left
	// over from an interrupted run, which the downloader skips over
	// (exists-check) instead of re-downloading. The caller verifies the
	// candidate and deletes it if it turns out corrupt, then retries.
	// Only keyed templates (vid.part.<ext>) can be matched safely.
	stagingPrefix := ""
	if base := filepath.Base(tmpl); strings.Contains(base, ".part.") {
		if p := base[:strings.Index(base, ".part.")]; !strings.Contains(p, "%(") {
			stagingPrefix = p + ".part."
		}
	}
	if stagingPrefix != "" {
		for _, e := range ents {
			name := e.Name()
			if strings.HasPrefix(name, stagingPrefix) && !strings.Contains(name, ".tmp.") &&
				audioExts[strings.ToLower(filepath.Ext(name))] {
				return filepath.Join(destDir, name)
			}
		}
	}
	for _, e := range ents {
		name := e.Name()
		if before[name] || strings.HasSuffix(name, ".part") || strings.Contains(name, ".tmp.") {
			continue
		}
		if audioExts[strings.ToLower(filepath.Ext(name))] {
			return filepath.Join(destDir, name)
		}
	}
	return ""
}
