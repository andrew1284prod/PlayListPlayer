package main

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const (
	BuildName = "build-11"
	Version   = "11"
	taglineGH = "https://github.com/andrew1284prod/PlayListPlayer"
)

var (
	appDir       string
	githubRawURL = taglineGH + "/raw/refs/heads/main/builds/build-11/"
)

func init() {
	exe, err := os.Executable()
	if err == nil {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		appDir = filepath.Dir(exe)
	}
}

func userHome() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return os.Getenv("HOME")
	}
	return h
}

func cacheDir() string {
	return filepath.Join(userHome(), ".cache", "playlistplayer")
}

func configPathFor(name string) string {
	xdg := os.Getenv("XDG_CONFIG_HOME")
	if xdg == "" {
		xdg = filepath.Join(userHome(), ".config")
	}
	p := filepath.Join(xdg, "playlistplayer", name)
	legacy := filepath.Join(appDir, "configs", name)
	if _, err := os.Stat(p); os.IsNotExist(err) {
		if _, err := os.Stat(legacy); err == nil {
			return legacy
		}
	}
	return p
}

func configPath() string { return configPathFor("config.json") }
func customPath() string { return configPathFor("custom.json") }
func cachePath(p string) string {
	return filepath.Join(cacheDir(), p)
}

type Config struct {
	Lang               string   `json:"lang"`
	PlaylistURL        string   `json:"playlist_url"`
	Volume             int      `json:"volume"`
	AudioFormat        string   `json:"audio_format"`
	Shuffle            bool     `json:"shuffle"`
	Loop               bool     `json:"loop"`
	Prefetch           bool     `json:"prefetch"`
	Loudnorm           bool     `json:"loudnorm"`
	AllowNotifications bool     `json:"allow_notifications"`
	CacheStreams       bool     `json:"cache_streams"`
	WaveformSmooth     bool     `json:"waveform_smooth"`
	RestoreSession     bool     `json:"restore_session"`
	Theme              string   `json:"theme"`
	VizStyle           string   `json:"viz_style"`
	Artwork            string   `json:"artwork"`
	SpinPeriodSec      float64  `json:"spin_period_sec"`
	SocketPath         string   `json:"socket_path"`
	LocalMusicDirs     []string `json:"local_music_dirs"`
	MpvExtraArgs       []string `json:"mpv_extra_args"`
	GradStyle          string   `json:"grad_style"`
	AccentOverride     string   `json:"accent_override"`
	BorderStyle        string   `json:"border_style"`
	DiscStyle          string   `json:"disc_style"`
	DiscScale          float64  `json:"disc_scale"`
	WheelSeekSec       float64  `json:"wheel_seek_sec"`
	PanelHeightPct     int      `json:"panel_height_pct"`
	MiniPanelHeightPct int      `json:"mini_panel_height_pct"`
	LinkMode           string   `json:"link_mode,omitempty"`
	ParallelDownloads  int      `json:"parallel_downloads"`
	CacheLimitMB       int      `json:"cache_limit_mb"`
	FPS                int      `json:"fps"`
	PowerSaving        bool     `json:"power_saving"`
	AudioBufferMS      int      `json:"audio_buffer_ms"`
	NetworkTimeoutSec  int      `json:"network_timeout_sec"`
	DownloadRetries    int      `json:"download_retries"`
	extra              map[string]json.RawMessage
}

var boolKeys = []string{"shuffle", "loop", "prefetch", "loudnorm",
	"allow_notifications", "cache_streams", "waveform_smooth", "restore_session"}

func sysLang() string {
	for _, env := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		v := os.Getenv(env)
		if len(v) >= 2 {
			l := v[:2]
			if languageExists(l) {
				return l
			}
		}
	}
	return "en"
}

func defaultConfig() Config {
	return Config{
		Lang: "en", Volume: 100, AudioFormat: "orig",
		Shuffle: true, Loop: true, Prefetch: true, Loudnorm: true,
		AllowNotifications: true, WaveformSmooth: true, RestoreSession: true,
		Theme: "catppuccin", VizStyle: "cava", Artwork: "disc",
		SpinPeriodSec: 5.0, LocalMusicDirs: []string{"~/Music"}, MpvExtraArgs: []string{},
		GradStyle: "diagonal", AccentOverride: "auto", BorderStyle: "rounded",
		DiscStyle: "classic", DiscScale: 1.0, WheelSeekSec: 10,
		PanelHeightPct: 30, MiniPanelHeightPct: 35,
		ParallelDownloads: 2, CacheLimitMB: 2048, FPS: 0,
		PowerSaving: false, AudioBufferMS: 100, NetworkTimeoutSec: 300,
		DownloadRetries: 5,
		extra:           map[string]json.RawMessage{},
	}
}

var themeNames = []string{"catppuccin", "matrix", "amber", "crimson", "ocean", "mono"}

var accentOverrides = map[string][2]string{
	"blue":   {"#89b4fa", "#f38ba8"},
	"green":  {"#00e676", "#00b0ff"},
	"pink":   {"#ff7eb6", "#ffd54f"},
	"orange": {"#ffb300", "#ff7043"},
	"purple": {"#b388ff", "#ff80ab"},
}
var vizStyles = []string{"cava", "off"}
var artworks = []string{"disc", "sphere"}

var hexRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func loadCustomColors() (string, string, bool) {
	data, err := os.ReadFile(customPath())
	if err != nil {
		return "", "", false
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(data, &m) != nil {
		return "", "", false
	}
	get := func(k string) string {
		var s string
		if raw, ok := m[k]; ok {
			_ = json.Unmarshal(raw, &s)
		}
		return s
	}
	c1, c2 := get("color1"), get("color2")
	if hexRe.MatchString(c1) && hexRe.MatchString(c2) {
		return c1, c2, true
	}
	return "", "", false
}

func loadConfig() Config {
	conf := defaultConfig()
	conf.Lang = sysLang()
	path := configPath()
	raw, err := os.ReadFile(path)
	if err != nil {
		return conf
	}
	var extra map[string]json.RawMessage
	_ = json.Unmarshal(raw, &extra)
	if extra == nil {
		extra = map[string]json.RawMessage{}
	}
	conf.extra = extra
	_ = json.Unmarshal(raw, &conf)
	// normalize (same rules as build-3 python)
	if !languageExists(conf.Lang) {
		conf.Lang = sysLang()
	}
	if conf.Volume < 0 {
		conf.Volume = 0
	}
	if conf.Volume > 130 {
		conf.Volume = 130
	}
	if !contains([]string{"orig", "opus", "mp3", "m4a", "flac", "wav"}, conf.AudioFormat) {
		conf.AudioFormat = "orig"
	}
	themes := append([]string{}, themeNames...)
	if _, _, ok := loadCustomColors(); ok {
		themes = append(themes, "legacy")
	}
	if !contains(themes, conf.Theme) {
		conf.Theme = "catppuccin"
	}
	if conf.VizStyle == "spectrum" || conf.VizStyle == "bars" || conf.VizStyle == "segments" {
		conf.VizStyle = "cava"
	}
	if !contains(vizStyles, conf.VizStyle) {
		conf.VizStyle = "cava"
	}
	if !contains(artworks, conf.Artwork) {
		conf.Artwork = "disc"
	}
	if !contains([]string{"diagonal", "vertical", "none"}, conf.GradStyle) {
		conf.GradStyle = "diagonal"
	}
	if !contains([]string{"auto", "blue", "green", "pink", "orange", "purple"}, conf.AccentOverride) {
		conf.AccentOverride = "auto"
	}
	if !contains([]string{"rounded", "square", "minimal"}, conf.BorderStyle) {
		conf.BorderStyle = "rounded"
	}
	if !contains([]string{"classic", "minimal", "rings"}, conf.DiscStyle) {
		conf.DiscStyle = "classic"
	}
	if conf.DiscScale == 0 {
		conf.DiscScale = 1.0
	}
	if conf.DiscScale < 0.6 {
		conf.DiscScale = 0.6
	}
	if conf.DiscScale > 2.0 {
		conf.DiscScale = 2.0
	}
	if conf.SpinPeriodSec <= 0 {
		conf.SpinPeriodSec = 5.0
	}
	if conf.SpinPeriodSec < 1 {
		conf.SpinPeriodSec = 1
	}
	if conf.SpinPeriodSec > 60 {
		conf.SpinPeriodSec = 60
	}
	if conf.WheelSeekSec <= 0 {
		conf.WheelSeekSec = 10
	}
	if conf.WheelSeekSec > 120 {
		conf.WheelSeekSec = 120
	}
	if conf.PanelHeightPct < 10 || conf.PanelHeightPct > 70 {
		conf.PanelHeightPct = 30
	}
	if conf.MiniPanelHeightPct < 10 || conf.MiniPanelHeightPct > 70 {
		conf.MiniPanelHeightPct = 35
	}
	if len(conf.LocalMusicDirs) == 0 {
		conf.LocalMusicDirs = []string{"~/Music"}
	}
	if conf.MpvExtraArgs == nil {
		conf.MpvExtraArgs = []string{}
	}
	if conf.LinkMode != "video" && conf.LinkMode != "playlist" {
		conf.LinkMode = ""
	}
	if conf.ParallelDownloads < 1 {
		conf.ParallelDownloads = 1
	}
	if conf.ParallelDownloads > 4 {
		conf.ParallelDownloads = 4
	}
	if conf.CacheLimitMB < 0 {
		conf.CacheLimitMB = 0
	}
	if conf.CacheLimitMB > 102400 {
		conf.CacheLimitMB = 102400
	}
	if conf.FPS != 0 {
		if conf.FPS < 10 {
			conf.FPS = 60
		}
		if conf.FPS > 240 {
			conf.FPS = 240
		}
	}
	if conf.AudioBufferMS < 20 {
		conf.AudioBufferMS = 100
	}
	if conf.AudioBufferMS > 1000 {
		conf.AudioBufferMS = 1000
	}
	if conf.NetworkTimeoutSec < 5 {
		conf.NetworkTimeoutSec = 300
	}
	if conf.NetworkTimeoutSec > 3600 {
		conf.NetworkTimeoutSec = 3600
	}
	if conf.DownloadRetries < 0 {
		conf.DownloadRetries = 0
	}
	if conf.DownloadRetries > 20 {
		conf.DownloadRetries = 20
	}
	return conf
}

func (c *Config) save() error {
	path := configPath()
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	structData, err := json.Marshal(c)
	if err != nil {
		return err
	}
	var merged map[string]json.RawMessage
	if err := json.Unmarshal(structData, &merged); err != nil {
		return err
	}
	for k, v := range c.extra {
		if _, exists := merged[k]; !exists {
			merged[k] = v
		}
	}
	out, err := json.MarshalIndent(merged, "", "    ")
	if err != nil {
		return err
	}
	out = append(out, '\n')
	tmp, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(out); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	return nil
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func socketPathFor(conf *Config) string {
	if v := os.Getenv("PLP_SOCKET_PATH"); v != "" {
		return v
	}
	if conf.SocketPath != "" {
		return conf.SocketPath
	}
	user := ""
	for _, r := range currentUsername() {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '.' || r == '-' {
			user += string(r)
		} else {
			user += "_"
		}
	}
	return "/tmp/mpv-socket-" + user
}

func currentUsername() string {
	if u := os.Getenv("USER"); u != "" {
		return u
	}
	return "user"
}

var listParamRe = regexp.MustCompile(`list=([A-Za-z0-9_-]+)`)

func normalizeURL(text string) string {
	if m := listParamRe.FindStringSubmatch(text); m != nil {
		return "https://www.youtube.com/playlist?list=" + m[1]
	}
	return strings.TrimSpace(text)
}

func detectKind(url string) (string, string) {
	u := strings.TrimSpace(url)
	if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
		if strings.Contains(u, "list=") && !strings.Contains(u, "watch?v=") {
			return "ytplaylist", u
		}
		return "ytvideo", u
	}
	expanded := expandUser(u)
	if st, err := os.Stat(expanded); err == nil && st.IsDir() {
		return "dir", expanded
	}
	if strings.HasSuffix(strings.ToLower(u), ".m3u") {
		return "m3u", u
	}
	return "local", u
}

func expandUser(p string) string {
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(userHome(), p[2:])
	}
	if p == "~" {
		return userHome()
	}
	return p
}

func shaStr(s string) string {
	h := sha1.Sum([]byte(s))
	return hex.EncodeToString(h[:])
}

func fmtTime(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	total := int(sec)
	h := total / 3600
	m := (total % 3600) / 60
	s := total % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

// ---------- themes ----------

type ThemeColors struct {
	Bg, Fg, Muted, Accent, Accent2, Warn, Record, Label, Bg2, RecordLight string
}

var themes = map[string]ThemeColors{
	"catppuccin": {"#11111b", "#cdd6f4", "#7f849c", "#89b4fa", "#f38ba8", "#f9e2af", "#181825", "#313244", "", ""},
	"matrix":     {"#02120a", "#a6f4c5", "#3f7d5a", "#00e676", "#00b0ff", "#ffee58", "#03150d", "#0a3d24", "", ""},
	"amber":      {"#140d02", "#ffd98a", "#9a7b3f", "#ffb300", "#ff7043", "#ffecb3", "#1d1403", "#6d4c00", "", ""},
	"crimson":    {"#160409", "#ffc9d1", "#8d5560", "#ff2d55", "#ff9500", "#ffe082", "#1f0a12", "#5c1224", "", ""},
	"ocean":      {"#02141c", "#b3e5fc", "#527f95", "#00bcd4", "#69f0ae", "#ffea00", "#03212e", "#0b4a5e", "", ""},
	"mono":       {"#0a0a0a", "#e5e5e5", "#8a8a8a", "#ffffff", "#9e9e9e", "#e0e0e0", "#141414", "#2b2b2b", "", ""},
}

func themeColors(name string) ThemeColors {
	if name == "legacy" {
		if c1, c2, ok := loadCustomColors(); ok {
			if c1 == "" {
				c1 = "#11111b"
			}
			if c2 == "" {
				c2 = "#89b4fa"
			}
			t := ThemeColors{Bg: c1, Fg: "#e8e8e8", Muted: "#9a9ab0", Accent: "#8ab4f8",
				Accent2: c2, Warn: "#f9e2af", Record: c1, Label: c2}
			t.RecordLight = mixHex(t.Record, "#ffffff", 0.50)
			t.Bg2 = mixHex(t.Bg, t.Accent, 0.22)
			return t
		}
	}
	t, ok := themes[name]
	if !ok {
		t = themes["catppuccin"]
	}
	if t.RecordLight == "" {
		t.RecordLight = mixHex(t.Record, "#ffffff", 0.50)
	}
	if t.Bg2 == "" {
		t.Bg2 = mixHex(t.Bg, t.Accent, 0.22)
	}
	return t
}

func parseHex(h string) (int, int, int) {
	h = strings.TrimSpace(h)
	if len(h) == 7 && h[0] == '#' {
		n, err := strconv.ParseInt(h[1:], 16, 32)
		if err == nil {
			return int((n >> 16) & 0xff), int((n >> 8) & 0xff), int(n & 0xff)
		}
	}
	if len(h) == 4 && h[0] == '#' {
		r, _ := strconv.ParseInt(string(h[1])+string(h[1]), 16, 32)
		g, _ := strconv.ParseInt(string(h[2])+string(h[2]), 16, 32)
		b, _ := strconv.ParseInt(string(h[3])+string(h[3]), 16, 32)
		return int(r), int(g), int(b)
	}
	return 180, 180, 180
}

func mixHex(h1, h2 string, f float64) string {
	r1, g1, b1 := parseHex(h1)
	r2, g2, b2 := parseHex(h2)
	mix := func(a, b int) string {
		v := int(float64(a) + (float64(b)-float64(a))*f)
		return fmt.Sprintf("%02x", v)
	}
	return "#" + mix(r1, r2) + mix(g1, g2) + mix(b1, b2)
}
