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
	BuildName = "build-9-experimental"
	Version   = "9.0.0-exp"
	taglineGH = "https://github.com/andrew1284prod/PlayListPlayer"
)

var (
	appDir       string
	githubRawURL = taglineGH + "/raw/refs/heads/main/builds/build-9-experimental/"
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
	extra              map[string]json.RawMessage
}

var boolKeys = []string{"shuffle", "loop", "prefetch", "loudnorm",
	"allow_notifications", "cache_streams", "waveform_smooth", "restore_session"}

func sysLang() string {
	for _, env := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		v := os.Getenv(env)
		if len(v) >= 2 {
			l := v[:2]
			if l == "ru" || l == "en" {
				return l
			}
		}
	}
	return "en"
}

func defaultConfig() Config {
	return Config{
		Lang: "en", Volume: 70, AudioFormat: "opus",
		Shuffle: true, Loop: true, Loudnorm: true, AllowNotifications: true,
		WaveformSmooth: true, RestoreSession: true,
		Theme: "catppuccin", VizStyle: "cava", Artwork: "disc",
		SpinPeriodSec: 5.0, LocalMusicDirs: []string{"~/Music"}, MpvExtraArgs: []string{},
		GradStyle: "diagonal", AccentOverride: "auto", BorderStyle: "rounded",
		DiscStyle: "classic", DiscScale: 1.0, WheelSeekSec: 10,
		extra: map[string]json.RawMessage{},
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
	if conf.Lang != "ru" && conf.Lang != "en" {
		conf.Lang = sysLang()
	}
	if conf.Volume < 0 {
		conf.Volume = 0
	}
	if conf.Volume > 130 {
		conf.Volume = 130
	}
	if !contains([]string{"opus", "orig", "mp3", "m4a", "flac", "wav"}, conf.AudioFormat) {
		conf.AudioFormat = "opus"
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
	if len(conf.LocalMusicDirs) == 0 {
		conf.LocalMusicDirs = []string{"~/Music"}
	}
	if conf.MpvExtraArgs == nil {
		conf.MpvExtraArgs = []string{}
	}
	return conf
}

func (c *Config) save() error {
	path := configPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	structData, _ := json.Marshal(c)
	var merged map[string]json.RawMessage
	_ = json.Unmarshal(structData, &merged)
	for k, v := range c.extra {
		if _, exists := merged[k]; !exists {
			merged[k] = v
		}
	}
	out, err := json.MarshalIndent(merged, "", "    ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, out, 0o644)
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

// ---------- strings ----------

var stringsTable = map[string]map[string]string{
	"ru": {
		"now_playing": "Сейчас играет", "paused": "Пауза", "loading": "Загрузка",
		"engine": "Движок", "viz": "Визуалайзер", "volume": "Громкость",
		"playlist": "Плейлист", "track": "Трек", "artist": "Артист", "album": "Альбом",
		"hints":    "p пауза  n/b след/пред  ←/→ ±5s  ↑/↓ очередь  Enter играть  s настройки  t лог  ? справка  q выход",
		"settings": "Настройки (build-7)", "back": "Назад к плееру",
		"url": "Ссылка плейлиста (YouTube или файл)", "audio_format": "Формат скачивания (в tmp)",
		"shuffle": "Случайный порядок", "loop": "Повтор плейлиста",
		"prefetch": "Качать следующий трек заранее",
		"loudnorm": "Нормализация звука", "notifications": "Уведомления",
		"theme": "Тема оформления", "viz_style": "Стиль визуалайзера", "spin": "Скорость вращения диска",
		"language": "Язык", "reset": "Сбросить настройки по умолчанию",
		"uninstall": "Удалить plp с этого ПК", "uninstall_confirm": "Нажми Enter ещё раз — удалить plp (программу, команды, ярлык). Конфиг/кеш останутся.",
		"uninstall_done": "plp удалён. Можно закрыть терминал.", "uninstall_err": "Ошибка удаления",
		"saved": "Сохранено", "url_saved": "Ссылка сохранена", "edit_hint": "Enter подтвердить, Esc отмена",
		"title": "PlaylistPlayer — build-7", "too_small": "Терминал слишком мал (минимум 90x32)",
		"on": "вкл", "off": "выкл", "retrying": "Ошибка отрезка, повтор со свежей ссылкой",
		"state_play": "Играет", "state_pause": "Пауза", "state_load": "Загрузка",
		"apply_restart": "Применится после рестарта движка",
		"queue":         "ОЧЕРЕДЬ", "queue_empty": "ОЧЕРЕДЬ ПУСТА",
		"volume_bar": "VOLUME BAR", "meta_name": "Name", "meta_artist": "Artist", "meta_year": "year",
		"meta_album": "album", "meta_type": "type", "meta_format": "format", "meta_size": "file size",
		"meta_location": "location", "meta_bitrate": "bitrate",
		"log_title": "CONSOLE LOG", "mode_word": "режим", "artwork_word": "арт", "quit_hint": "выход",
		"hover_exit": "выход (клик)", "hover_settings": "настройки", "hover_prev": "предыдущий трек", "hover_play": "играть/пауза",
		"hover_next": "следующий трек", "hover_disc": "диск: drag — перемотка, клик — пауза, колесо — ±10s, ПКМ — режим",
		"hover_wave": "прогресс: клик/драг — перемотка, колесо — ±10s", "hover_queue": "очередь: клик — выбор, даблклик — играть, ПКМ — убрать", "hover_volume": "громкость: клик/драг/колесо",
		"grad_style": "Градиент фона", "accent_override": "Акцент (поверх темы)", "border_style": "Стиль рамок",
		"disc_style": "Стиль диска", "disc_scale": "Размер диска",
		"wheel_seek_sec":  "Прокрутка колесом мыши (сек за тик)",
		"settings_btn":    "настройки",
		"cache_streams":   "Использовать скачанное из tmp повторно",
		"downloads_title": "Загрузки", "downloading_nothing": "ничего не качается",
		"download_failed": "Скачивание не удалось", "playlist_failed": "Не удалось развернуть плейлист",
		"download_skipped": "пропущено", "dl_retry": "попытка %d",
		"artwork": "Артворк слева", "wave_smooth": "Waveform smooth", "restore_session": "Восстанавливать сессию",
		"settings_save": "s — сохранить и выйти, Esc — отмена",
		"downloading":   "Качаю...", "saved_to": "Сохранено в", "already_local": "Уже локальный файл",
	},
	"en": {
		"now_playing": "Now playing", "paused": "Paused", "loading": "Loading",
		"engine": "Engine", "viz": "Visualizer", "volume": "Volume",
		"playlist": "Playlist", "track": "Track", "artist": "Artist", "album": "Album",
		"hints":    "p pause  n/b next/prev  L/R ±5s  U/D queue  Enter play  s settings  t log  ? help  q quit",
		"settings": "Settings (build-7)", "back": "Back to player",
		"url": "Playlist URL (YouTube or file)", "audio_format": "Download format (to tmp)",
		"shuffle": "Shuffle", "loop": "Loop playlist",
		"prefetch": "Prefetch next track",
		"loudnorm": "Loudness normalization", "notifications": "Notifications",
		"theme": "Color theme", "viz_style": "Visualizer style", "spin": "Record spin speed",
		"language": "Language", "reset": "Reset defaults",
		"uninstall": "Uninstall plp from this PC", "uninstall_confirm": "Press Enter again to uninstall plp (app, commands, desktop entry). Config/cache will be kept.",
		"uninstall_done": "plp uninstalled. You can close the terminal.", "uninstall_err": "Uninstall error",
		"saved": "Saved", "url_saved": "URL saved", "edit_hint": "Enter confirm, Esc cancel",
		"title": "PlaylistPlayer — build-7", "too_small": "Terminal too small (min 90x32)",
		"on": "on", "off": "off", "retrying": "Segment error, retrying with a fresh stream",
		"state_play": "Playing", "state_pause": "Paused", "state_load": "Loading",
		"apply_restart": "Applies after engine restart",
		"queue":         "QUEUE", "queue_empty": "QUEUE IS EMPTY",
		"volume_bar": "VOLUME BAR", "meta_name": "Name", "meta_artist": "Artist", "meta_year": "year",
		"meta_album": "album", "meta_type": "type", "meta_format": "format", "meta_size": "file size",
		"meta_location": "location", "meta_bitrate": "bitrate",
		"log_title": "CONSOLE LOG", "mode_word": "mode", "artwork_word": "art", "quit_hint": "quit",
		"hover_exit": "quit (click)", "hover_settings": "settings", "hover_prev": "previous track", "hover_play": "play/pause",
		"hover_next": "next track", "hover_disc": "disc: drag — scrub, click — pause, wheel — ±10s, right-click — mode",
		"hover_wave": "progress: click/drag — seek, wheel — ±10s", "hover_queue": "queue: click — select, double-click — play, right-click — remove", "hover_volume": "volume: click/drag/wheel",
		"grad_style": "Background gradient", "accent_override": "Accent override", "border_style": "Border style",
		"disc_style": "Disc style", "disc_scale": "Disc size",
		"wheel_seek_sec":  "Mouse wheel seek (sec per tick)",
		"settings_btn":    "settings",
		"cache_streams":   "Reuse tmp downloads",
		"downloads_title": "DOWNLOADS", "downloading_nothing": "nothing downloading",
		"download_failed": "Download failed", "playlist_failed": "Failed to expand playlist",
		"download_skipped": "skipped", "dl_retry": "attempt %d",
		"artwork": "Left artwork", "wave_smooth": "Waveform smooth", "restore_session": "Restore session",
		"settings_save": "s — save & exit, Esc — cancel",
		"downloading":   "Downloading...", "saved_to": "Saved to", "already_local": "Already a local file",
	},
}

func tr(lang, key string) string {
	if m, ok := stringsTable[lang]; ok {
		if v, ok := m[key]; ok {
			return v
		}
	}
	if v, ok := stringsTable["en"][key]; ok {
		return v
	}
	return key
}
