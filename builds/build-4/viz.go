package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	sampleRate = 22050
	chunkSz    = 1024
	nBands     = 16
)

var bandEdges = []float64{30, 50, 80, 120, 180, 250, 350, 500, 700, 1000, 1400, 2000, 2800, 4000, 5600, 8000, 12000}

func dbLevel(power float64) float64 {
	db := 10 * math.Log10(power+1e-12)
	v := (db + 68) / 50
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func computeBands(samples []float64) []float64 {
	n := len(samples)
	out := make([]float64, nBands)
	if n == 0 {
		return out
	}
	windowed := make([]float64, n)
	for i, s := range samples {
		windowed[i] = s * (0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(maxInt(1, n-1))))
	}
	for b := 0; b < nBands; b++ {
		f := math.Sqrt(bandEdges[b] * bandEdges[b+1])
		w := 2 * math.Pi * f / sampleRate
		coeff := 2 * math.Cos(w)
		var s0, s1, s2 float64
		for _, x := range windowed {
			s0 = x + coeff*s1 - s2
			s2, s1 = s1, s0
		}
		mag2 := s1*s1 + s2*s2 - coeff*s1*s2
		if mag2 < 0 {
			mag2 = 0
		}
		mag := math.Sqrt(mag2)
		p := mag / (float64(n) * 0.5)
		out[b] = dbLevel(p * p)
	}
	return out
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

type Visualizer struct {
	mu        sync.Mutex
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
	candidates := []struct {
		argv []string
		name string
	}{}
	if p, err := exec.LookPath("parec"); err == nil {
		candidates = append(candidates, struct {
			argv []string
			name string
		}{[]string{p, "-d", "@DEFAULT_MONITOR@", "--format=s16le",
			fmt.Sprintf("--rate=%d", sampleRate), "--channels=1"}, "parec"})
	}
	if p, err := exec.LookPath("ffmpeg"); err == nil {
		candidates = append(candidates, struct {
			argv []string
			name string
		}{[]string{p, "-v", "error", "-f", "pulse", "-i", "@DEFAULT_MONITOR@",
			"-ac", "1", "-ar", strconv.Itoa(sampleRate), "-f", "s16le", "-"}, "ffmpeg/pulse"})
	}
	for _, c := range candidates {
		cmd := exec.Command(c.argv[0], c.argv[1:]...)
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			continue
		}
		cmd.Stderr = nil
		if err := cmd.Start(); err != nil {
			continue
		}
		v.proc = cmd
		v.source = c.name
		go v.capture(stdout)
		return
	}
	v.source = "demo"
}

func (v *Visualizer) capture(r io.Reader) {
	buf := make([]byte, chunkSz*2)
	for {
		select {
		case <-v.stopCh:
			return
		default:
		}
		if _, err := io.ReadFull(r, buf); err != nil {
			v.mu.Lock()
			v.source = "demo"
			v.mu.Unlock()
			return
		}
		samples := make([]float64, chunkSz)
		for i := 0; i < chunkSz; i++ {
			samples[i] = float64(int16(binary.LittleEndian.Uint16(buf[i*2:]))) / 32768.0
		}
		levels := computeBands(samples)
		v.mu.Lock()
		v.levels = levels
		v.lastFrame = time.Now()
		v.mu.Unlock()
	}
}

func (v *Visualizer) GetLevels(playing bool) ([]float64, string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.source != "demo" && time.Since(v.lastFrame) < 2*time.Second {
		out := make([]float64, nBands)
		copy(out, v.levels)
		return out, v.source
	}
	if !playing {
		for i := range v.demo {
			v.demo[i] *= 0.85
		}
		return append([]float64{}, v.demo...), "demo"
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
	return out, "demo"
}

func (v *Visualizer) Stop() {
	v.stopOnce.Do(func() { close(v.stopCh) })
	if v.proc != nil && v.proc.Process != nil {
		_ = v.proc.Process.Signal(syscall.SIGTERM)
		done := make(chan error, 1)
		go func() { done <- v.proc.Wait() }()
		select {
		case <-done:
		case <-time.After(1500 * time.Millisecond):
			_ = v.proc.Process.Kill()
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
		out, err := exec.Command("ffprobe", "-v", "error", "-show_entries",
			"format=duration,size,bit_rate:format_tags=title,artist,album,date:stream=codec_name,codec_type",
			"-of", "json", entry.Path).Output()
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
			if !filepath.IsAbs(full) {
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

func downloadEntry(entry Entry, destDir, template string) string {
	if _, err := exec.LookPath("yt-dlp"); err != nil {
		return ""
	}
	url := entry.URL
	if url == "" {
		url = entry.Path
	}
	tmpl := template
	if tmpl == "" {
		tmpl = filepath.Join(destDir, "%(title)s.%(ext)s")
	}
	before := map[string]bool{}
	if ents, err := os.ReadDir(destDir); err == nil {
		for _, e := range ents {
			before[e.Name()] = true
		}
	}
	cmd := exec.Command("yt-dlp", "-x", "--audio-format", "opus", "-o", tmpl, url)
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Run(); err != nil {
		// yt-dlp may still have produced a file; fall through to scan
	}
	ents, err := os.ReadDir(destDir)
	if err != nil {
		return ""
	}
	for _, e := range ents {
		if !before[e.Name()] && audioExts[strings.ToLower(filepath.Ext(e.Name()))] {
			return filepath.Join(destDir, e.Name())
		}
	}
	return ""
}

// ---------- lyrics ----------

type LyricLine struct {
	Time float64
	Text string
}

func parseLRC(text string) []LyricLine {
	var lines []LyricLine
	for _, m := range lrcRe.FindAllStringSubmatch(text, -1) {
		mins, _ := strconv.Atoi(m[1])
		sec, _ := strconv.ParseFloat(m[2], 64)
		lines = append(lines, LyricLine{Time: float64(mins)*60 + sec, Text: strings.TrimSpace(m[3])})
	}
	sort.Slice(lines, func(i, j int) bool { return lines[i].Time < lines[j].Time })
	return lines
}

func lyricIndex(lines []LyricLine, pos float64) int {
	idx := -1
	for i, l := range lines {
		if l.Time <= pos {
			idx = i
		} else {
			break
		}
	}
	return idx
}

// lyricSweep returns 0..1 progress through line idx (for karaoke highlight).
func lyricSweep(lines []LyricLine, idx int, pos float64) float64 {
	if idx < 0 || idx >= len(lines) {
		return 0
	}
	start := lines[idx].Time
	end := start + 4.0
	if idx+1 < len(lines) {
		end = lines[idx+1].Time
	} else if idx > 0 {
		end = start + (start - lines[idx-1].Time)
	}
	if end <= start {
		return 1
	}
	f := (pos - start) / (end - start)
	if f < 0 {
		return 0
	}
	if f > 1 {
		return 1
	}
	return f
}

func cleanTitle(title string) string {
	t := regexpSub(`\s*-\s*Topic\s*$`, "", title)
	for i := 0; i < 3; i++ {
		t2 := regexpSub(`\s*[\(\[][^)\]]*[\)\]]\s*$`, "", t)
		t2 = strings.TrimSpace(t2)
		if t2 == t {
			break
		}
		t = t2
	}
	t = regexpSub(`(?i)\s+(lyrics?|official\s+(audio|video|music)|audio|visualizer)\s*$`, "", t)
	t = strings.TrimSpace(t)
	if t == "" {
		return title
	}
	return t
}

func fetchLyrics(title, artist string, duration float64) string {
	params := url.Values{}
	params.Set("track_name", cleanTitle(title))
	if artist != "" {
		params.Set("artist_name", regexpSub(`\s*-\s*Topic\s*$`, "", artist))
	}
	if duration > 0 {
		params.Set("duration", strconv.Itoa(int(duration)))
	}
	client := &http.Client{Timeout: 10 * time.Second}
	get := func(endpoint string, p url.Values) (string, bool) {
		req, err := http.NewRequest("GET", endpoint+"?"+p.Encode(), nil)
		if err != nil {
			return "", false
		}
		req.Header.Set("User-Agent", "PlaylistPlayer/4.0")
		resp, err := client.Do(req)
		if err != nil {
			return "", false
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return string(body), true
	}
	if body, ok := get("https://lrclib.net/api/get", params); ok {
		var m map[string]interface{}
		if json.Unmarshal([]byte(body), &m) == nil {
			if s, _ := m["syncedLyrics"].(string); s != "" {
				return s
			}
		}
	}
	if body, ok := get("https://lrclib.net/api/search", params); ok {
		var arr []map[string]interface{}
		if json.Unmarshal([]byte(body), &arr) == nil {
			for _, hit := range arr {
				if s, _ := hit["syncedLyrics"].(string); s != "" {
					return s
				}
			}
		}
	}
	return ""
}

func lyricsKeyFor(entry Entry) string {
	return fmt.Sprintf("%s|%s|%s", entry.Kind, entry.Path, entry.Title)
}

func lyricsForEntry(entry Entry) []LyricLine {
	key := lyricsKeyFor(entry)
	cache := filepath.Join(cacheDir(), "lrc", shaStr(key)+".lrc")
	var text string
	if entry.Path != "" {
		if _, err := os.Stat(entry.Path); err == nil {
			sidecar := strings.TrimSuffix(entry.Path, filepath.Ext(entry.Path)) + ".lrc"
			if b, err := os.ReadFile(sidecar); err == nil {
				text = string(b)
			}
		}
	}
	if text == "" {
		if b, err := os.ReadFile(cache); err == nil {
			text = string(b)
		}
	}
	if text == "" {
		dur := 0.0
		if entry.Duration != nil {
			dur = *entry.Duration
		}
		text = fetchLyrics(entry.Title, entry.Artist, dur)
		if text != "" {
			_ = os.MkdirAll(filepath.Dir(cache), 0o755)
			_ = os.WriteFile(cache, []byte(text), 0o644)
		}
	}
	if text == "" {
		return nil
	}
	return parseLRC(text)
}

var lrcRe = regexp.MustCompile(`\[(\d+):(\d+(?:\.\d+)?)\]\s*(.*)`)

func regexpSub(pattern, repl, s string) string {
	return regexp.MustCompile(pattern).ReplaceAllString(s, repl)
}
