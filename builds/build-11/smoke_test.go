package main

import (
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigDefaultsMaxQuality(t *testing.T) {
	conf := defaultConfig()
	if conf.AudioFormat != "orig" {
		t.Fatalf("audio format = %q, want orig", conf.AudioFormat)
	}
	if !conf.Shuffle || conf.Volume != 100 {
		t.Fatal("unexpected defaults")
	}
	if conf.FPS != 0 || conf.CacheLimitMB != 2048 {
		t.Fatalf("unexpected optimization defaults: %+v", conf)
	}
}

func TestParseDumpPlaylist(t *testing.T) {
	entries, err := parseDumpPlaylist([]byte(`[{"id":"abc12345678","title":"One","duration":61},{"id":"defgh567890","title":"Two"}]`))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Kind != "ytvideo" || entries[0].ID != "abc12345678" || entries[0].URL != "https://www.youtube.com/watch?v=abc12345678" {
		t.Fatalf("entries[0] = %+v", entries[0])
	}
	if entries[0].Duration == nil || *entries[0].Duration != 61 {
		t.Fatalf("duration = %v, want 61", entries[0].Duration)
	}
	if entries[1].Duration != nil {
		t.Fatalf("missing duration must stay nil, got %v", *entries[1].Duration)
	}
}

func TestShuffledIndices(t *testing.T) {
	ord := shuffledIndices(5, 2)
	if len(ord) != 5 || ord[0] != 2 {
		t.Fatalf("order = %v, want len 5 starting at 2", ord)
	}
	seen := map[int]bool{}
	for _, v := range ord {
		if v < 0 || v >= 5 || seen[v] {
			t.Fatalf("order = %v, not a permutation", ord)
		}
		seen[v] = true
	}
}

func TestNextContextIndexShuffleVisitsAll(t *testing.T) {
	a := &App{mode: "shuffle", contextIndex: 0}
	for i := 0; i < 4; i++ {
		a.listContext = append(a.listContext, Entry{Kind: "ytvideo", Title: "t"})
	}
	visited := []int{a.contextIndex}
	for step := 0; step < 3; step++ {
		nidx := a.nextContextIndex()
		if nidx < 0 || nidx >= 4 || nidx == a.contextIndex {
			t.Fatalf("step %d: next = %d (current %d)", step, nidx, a.contextIndex)
		}
		a.contextIndex = nidx
		visited = append(visited, nidx)
	}
	seen := map[int]bool{}
	for _, v := range visited {
		if seen[v] {
			t.Fatalf("visited %v repeats before full cycle", visited)
		}
		seen[v] = true
	}
}

func TestVerifyAudioFileRejectsGarbage(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not available")
	}
	p := filepath.Join(t.TempDir(), "fake.opus")
	if err := os.WriteFile(p, []byte("this is not audio at all, just text bytes padding it out........"), 0o644); err != nil {
		t.Fatal(err)
	}
	if verifyAudioFile(p, nil) {
		t.Fatal("garbage file must not verify")
	}
	if verifyAudioFile(filepath.Join(t.TempDir(), "missing.opus"), nil) {
		t.Fatal("missing file must not verify")
	}
}

func TestParsePercent(t *testing.T) {
	if v, ok := parsePercent([]byte("\rSome title: 42.5% of 3.3 MB (1.4 MB)   ")); !ok || v != 42.5 {
		t.Fatalf("parsePercent = %v,%v want 42.5,true", v, ok)
	}
	if _, ok := parsePercent([]byte("no progress here")); ok {
		t.Fatal("no percent in plain text")
	}
}

func TestConfigLoadSaveRoundtrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	cfgDir := filepath.Join(dir, "playlistplayer")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	seed := `{"playlist_url":"https://example.invalid/x","prefetch":true,"volume":42,"custom_key":"keepme"}`
	if err := os.WriteFile(filepath.Join(cfgDir, "config.json"), []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}
	conf := loadConfig()
	if !conf.Prefetch {
		t.Fatal("existing prefetch=true must be preserved on load")
	}
	if conf.Volume != 42 {
		t.Fatalf("volume = %d, want 42", conf.Volume)
	}
	conf.Volume = 55
	if err := conf.save(); err != nil {
		t.Fatal(err)
	}
	again := loadConfig()
	if again.Volume != 55 {
		t.Fatalf("after save volume = %d, want 55", again.Volume)
	}
	data, _ := os.ReadFile(filepath.Join(cfgDir, "config.json"))
	if !strings.Contains(string(data), "custom_key") {
		t.Fatal("unknown config key was not preserved on save")
	}
}

func TestNormalizeURL(t *testing.T) {
	got := normalizeURL("https://youtu.be/x?list=PLabc-123_X")
	want := "https://www.youtube.com/playlist?list=PLabc-123_X"
	if got != want {
		t.Fatalf("%s != %s", got, want)
	}
}

func TestDetectKind(t *testing.T) {
	cases := map[string]string{
		"https://www.youtube.com/playlist?list=PLx": "ytplaylist",
		"https://www.youtube.com/watch?v=abc":       "ytvideo",
		"/tmp":                                      "dir",
		"/tmp/x.m3u":                                "m3u",
		"/tmp/x.wav":                                "local",
	}
	for in, want := range cases {
		if got, _ := detectKind(in); got != want {
			t.Errorf("detectKind(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestCavaCoreSine(t *testing.T) {
	const bars = 26
	core := NewCavaCore(bars, vizSampleRate, vizChannels, 1, vizNoiseRed, vizLowCutoff, vizHighCutoff, cavaScalingLinear)
	in := make([]float64, vizSamplesEach*vizChannels)
	for tick := 0; tick < 120; tick++ {
		for f := 0; f < vizSamplesEach; f++ {
			s := 0.8 * 32768 * math.Sin(2*math.Pi*440*float64(tick*vizSamplesEach+f)/vizSampleRate)
			in[2*f] = s
			in[2*f+1] = s
		}
		core.Execute(in)
	}
	peak := 0
	for i := 1; i < bars; i++ {
		if core.out[i] > core.out[peak] {
			peak = i
		}
	}
	if core.out[peak] < 0.2 {
		t.Fatalf("440 Hz peak too weak: bar %d = %.3f", peak, core.out[peak])
	}
	if core.cutFreq[peak] > 440 || core.cutFreq[peak+1] < 440 {
		t.Fatalf("peak bar %d covers %.0f..%.0f Hz, want 440 Hz inside", peak, core.cutFreq[peak], core.cutFreq[peak+1])
	}
	// stereo mirror layout: left half reversed with bass at center, right half forward
	barsOut := core.ScaleBars(9, 1.0, true)
	if len(barsOut) != bars*2 {
		t.Fatalf("scaled bars = %d, want %d", len(barsOut), bars*2)
	}
	leftIdx, rightIdx := bars-1-peak, bars+peak
	if leftIdx >= bars || barsOut[leftIdx] < 1 || barsOut[rightIdx] < 1 {
		t.Fatalf("440 Hz bars not mirrored at %d/%d: %v", leftIdx, rightIdx, barsOut)
	}
	if barsOut[leftIdx] != barsOut[rightIdx] {
		t.Fatalf("equal channels differ: %d vs %d", barsOut[leftIdx], barsOut[rightIdx])
	}
}

func TestCavaBarLayout(t *testing.T) {
	for _, w := range []int{90, 120, 156, 157, 200} {
		n, rem := cavaBarLayout(w)
		if n%2 != 0 || n < 2 {
			t.Fatalf("width %d: bad bar count %d", w, n)
		}
		if rem < 0 || rem+n*(vizBarWidth+vizBarSpacing)-vizBarSpacing > w {
			t.Fatalf("width %d: bars %d rem %d do not fit", w, n, rem)
		}
	}
}

func TestWaveformFinalizeResample(t *testing.T) {
	raw := make([]float64, 100)
	for i := 50; i < 100; i++ {
		raw[i] = 1.0
	}
	levels := resampleWaveform(raw, 10, false)
	if levels[0] != 0 {
		t.Fatalf("first level = %d, want 0", levels[0])
	}
	if levels[9] != 5 {
		t.Fatalf("last level = %d, want 5", levels[9])
	}
}

func TestDiscRotationAndSphere(t *testing.T) {
	a := renderDisc(36, 18, 0, "classic")
	b := renderDisc(36, 18, 1.1, "classic")
	if len(a) != 18 {
		t.Fatalf("disc rows = %d, want 18", len(a))
	}
	if artEqual(a, b) {
		t.Fatal("disc frames at different angles are identical")
	}
	s := renderSphere(30, 14, []float64{0.7, 0.5, 0.3, 0.2}, 0.4)
	nonEmpty := false
	for _, row := range s {
		for _, c := range row {
			if c.Ch != ' ' {
				nonEmpty = true
			}
		}
	}
	if !nonEmpty {
		t.Fatal("sphere is empty")
	}
}

func artEqual(a, b [][]ArtCell) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if len(a[i]) != len(b[i]) {
			return false
		}
		for j := range a[i] {
			if a[i][j] != b[i][j] {
				return false
			}
		}
	}
	return true
}

func TestVolumeBarClamp(t *testing.T) {
	// regression: volume >100 (up to 130) used to panic with negative Repeat
	for _, vol := range []int{-10, 0, 50, 100, 130, 200} {
		s := volumeBarStr("VOLUME BAR", vol)
		if !strings.Contains(s, "VOLUME BAR [") {
			t.Fatalf("vol=%d: bad bar %q", vol, s)
		}
	}
	s := volumeBarStr("VOLUME BAR", 130)
	if strings.Count(s, "█") != 16 || strings.Contains(s, "▒") {
		t.Fatalf("vol=130 should clamp to 16 blocks, got %q", s)
	}
}

func TestDiscLabelCircle(t *testing.T) {
	// center label is circular now (no square patch): inside r<0.34 everywhere
	for _, p := range [][2]float64{{0.1, 0}, {0, 0.2}, {-0.2, 0.1}, {0.15, -0.15}} {
		z := discZone(p[0], p[1])
		if z != zoneLabel && z != zoneMarker {
			t.Fatalf("discZone%v = %d, want label/marker", p, z)
		}
	}
	if z := discZone(0.5, 0.5); z == zoneLabel {
		t.Fatal("point at r=0.71 must not be label")
	}
}

func TestSnapshotRoundtrip(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	conf := defaultConfig()
	app := NewApp(conf, "", false)
	app.queue = []Entry{makeEntry("local", "/tmp/a.wav", "a", "", nil)}
	app.mode = "loop"
	app.saveSnapshot()
	// consumed-once restore into a fresh app
	app2 := NewApp(defaultConfig(), "", false)
	if len(app2.queue) != 1 || app2.queue[0].Path != "/tmp/a.wav" {
		t.Fatalf("restored queue = %+v", app2.queue)
	}
	if app2.mode != "loop" {
		t.Fatalf("restored mode = %s", app2.mode)
	}
	if _, err := os.Stat(app2.snapshotPath()); !os.IsNotExist(err) {
		t.Fatal("snapshot should be consumed (deleted) after restore")
	}
	if app.logFile != nil {
		_ = app.logFile.Close()
	}
	if app2.logFile != nil {
		_ = app2.logFile.Close()
	}
}

func TestClassifyLink(t *testing.T) {
	cases := map[string]string{
		"https://www.youtube.com/playlist?list=PLabc":       "playlist",
		"https://youtu.be/abc123":                           "video",
		"https://www.youtube.com/watch?v=abc123&list=PLabc": "video_playlist",
		"/tmp":       "dir",
		"/tmp/x.m3u": "m3u",
		"/tmp/x.wav": "local",
		"not a link": "unknown",
	}
	for in, want := range cases {
		if got := classifyLink(in).Kind; got != want {
			t.Errorf("classifyLink(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestResolveLinkModes(t *testing.T) {
	raw := "https://www.youtube.com/watch?v=abc123&list=PLabc"
	target, kind, single := resolveLink(raw, "playlist")
	if kind != "ytplaylist" || single || !strings.Contains(target, "list=PLabc") {
		t.Fatalf("playlist resolve = %q %q %v", target, kind, single)
	}
	target, kind, single = resolveLink(raw, "video")
	if kind != "ytvideo" || !single || !strings.HasSuffix(target, "watch?v=abc123") {
		t.Fatalf("video resolve = %q %q %v", target, kind, single)
	}
}
