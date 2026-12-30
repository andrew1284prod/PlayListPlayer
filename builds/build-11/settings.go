package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
)

type settingsCategory struct {
	TitleKey string
}

var settingsCategories = []settingsCategory{
	{"cat_general"},
	{"cat_playback"},
	{"cat_customization"},
	{"cat_optimization"},
	{"cat_other"},
}

type setRow struct {
	Key, Label, Kind, Value string
}

type settingsOption struct {
	Label  string
	Value  string
	Custom bool
}

type settingsDialog struct {
	Kind     string // select | input | confirm | info
	Key      string // setting key or action
	Title    string
	Options  []settingsOption
	Index    int
	Input    []rune
	InputLen int
	Err      string
	Message  string
	Lines    []string
}

func (a *App) settingDisplay(key, value string) string {
	switch key {
	case "audio_format":
		if s := a.t("fmt_" + value); s != "fmt_"+value {
			return s
		}
	case "accent_override":
		if s := a.t("acc_" + value); s != "acc_"+value {
			return s
		}
	case "artwork":
		if s := a.t("artwork_" + value); s != "artwork_"+value {
			return s
		}
	case "viz_style":
		if s := a.t("viz_" + value); s != "viz_"+value {
			return s
		}
	case "disc_style":
		if s := a.t("disc_" + value); s != "disc_"+value {
			return s
		}
	case "grad_style":
		if s := a.t("grad_" + value); s != "grad_"+value {
			return s
		}
	case "border_style":
		if s := a.t("border_" + value); s != "border_"+value {
			return s
		}
	case "language":
		return languageName(value)
	}
	return value
}

func (a *App) onOff(b bool) string {
	if b {
		return a.t("on")
	}
	return a.t("off")
}

func (a *App) settingValue(key string, conf *Config) string {
	unit := func(k string) string { return a.t(k) }
	switch key {
	case "language":
		return languageName(conf.Lang)
	case "volume":
		return fmt.Sprintf("%d%%", conf.Volume)
	case "notifications":
		return a.onOff(conf.AllowNotifications)
	case "shuffle":
		return a.onOff(conf.Shuffle)
	case "loop":
		return a.onOff(conf.Loop)
	case "restore_session":
		return a.onOff(conf.RestoreSession)
	case "loudnorm":
		return a.onOff(conf.Loudnorm)
	case "audio_format", "theme", "accent_override", "artwork", "viz_style",
		"disc_style", "grad_style", "border_style":
		return a.settingDisplay(key, a.settingString(key, conf))
	case "cache_streams":
		return a.onOff(conf.CacheStreams)
	case "disc_scale":
		return fmt.Sprintf("%d%%", int(math.Round(conf.DiscScale*100)))
	case "spin_period_sec":
		return trimNum(conf.SpinPeriodSec) + unit("unit_sec")
	case "wheel_seek_sec":
		return trimNum(conf.WheelSeekSec) + unit("unit_sec")
	case "panel_height":
		return fmt.Sprintf("%d%%", conf.PanelHeightPct)
	case "mini_panel_height":
		return fmt.Sprintf("%d%%", conf.MiniPanelHeightPct)
	case "waveform_smooth":
		return a.onOff(conf.WaveformSmooth)
	case "prefetch":
		return a.onOff(conf.Prefetch)
	case "parallel_downloads":
		return fmt.Sprintf("%d", conf.ParallelDownloads)
	case "cache_limit_mb":
		if conf.CacheLimitMB == 0 {
			return a.t("unlimited")
		}
		return fmt.Sprintf("%d %s", conf.CacheLimitMB, unit("unit_mb"))
	case "fps":
		if conf.FPS == 0 {
			return fmt.Sprintf("%s (%d Hz)", a.t("vsync"), int(math.Round(monitorRefreshHz())))
		}
		return fmt.Sprintf("%d", conf.FPS)
	case "power_saving":
		return a.onOff(conf.PowerSaving)
	case "audio_buffer_ms":
		return fmt.Sprintf("%d %s", conf.AudioBufferMS, unit("unit_ms"))
	case "network_timeout_sec":
		return fmt.Sprintf("%d %s", conf.NetworkTimeoutSec, unit("unit_sec"))
	case "download_retries":
		return fmt.Sprintf("%d", conf.DownloadRetries)
	}
	return ""
}

func (a *App) settingString(key string, conf *Config) string {
	switch key {
	case "language":
		return conf.Lang
	case "audio_format":
		return conf.AudioFormat
	case "theme":
		return conf.Theme
	case "accent_override":
		return conf.AccentOverride
	case "artwork":
		return conf.Artwork
	case "viz_style":
		return conf.VizStyle
	case "disc_style":
		return conf.DiscStyle
	case "grad_style":
		return conf.GradStyle
	case "border_style":
		return conf.BorderStyle
	}
	return ""
}

func trimNum(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func (a *App) settingsRowsFor(conf *Config) []setRow {
	if a.settingsCat < 0 || a.settingsCat >= len(settingsCategories) {
		a.settingsCat = 0
	}
	row := func(key, labelKey, kind string) setRow {
		return setRow{Key: key, Label: a.t(labelKey), Kind: kind, Value: a.settingValue(key, conf)}
	}
	switch a.settingsCat {
	case 0:
		return []setRow{
			row("language", "language", "choice"),
			row("volume", "volume", "number"),
			row("notifications", "notifications", "bool"),
		}
	case 1:
		return []setRow{
			row("shuffle", "shuffle", "bool"),
			row("loop", "loop", "bool"),
			row("restore_session", "restore_session", "bool"),
			row("loudnorm", "loudnorm", "bool"),
			row("audio_format", "audio_format", "choice"),
			row("cache_streams", "cache_streams", "bool"),
		}
	case 2:
		return []setRow{
			row("theme", "theme", "choice"),
			row("accent_override", "accent_override", "choice"),
			row("artwork", "artwork", "choice"),
			row("viz_style", "viz_style", "choice"),
			row("disc_style", "disc_style", "choice"),
			row("disc_scale", "disc_scale", "number"),
			row("spin_period_sec", "spin", "number"),
			row("wheel_seek_sec", "wheel_seek_sec", "number"),
			row("panel_height", "panel_height", "number"),
			row("mini_panel_height", "mini_panel_height", "number"),
			row("grad_style", "grad_style", "choice"),
			row("border_style", "border_style", "choice"),
			row("waveform_smooth", "wave_smooth", "bool"),
		}
	case 3:
		return []setRow{
			row("prefetch", "prefetch", "bool"),
			row("parallel_downloads", "parallel_downloads", "number"),
			row("cache_limit_mb", "cache_limit", "number"),
			{Key: "cache_clear", Label: a.t("cache_clear"), Kind: "action", Value: "›"},
			row("fps", "fps", "number"),
			row("power_saving", "power_saving", "bool"),
			row("audio_buffer_ms", "audio_buffer", "number"),
			row("network_timeout_sec", "network_timeout", "number"),
			row("download_retries", "download_retries", "number"),
		}
	default:
		return []setRow{
			{Key: "about", Label: a.t("about"), Kind: "action", Value: "›"},
			{Key: "open_configs", Label: a.t("open_configs"), Kind: "action", Value: "↗"},
			{Key: "open_root", Label: a.t("open_root"), Kind: "action", Value: "↗"},
			{Key: "reset", Label: a.t("reset"), Kind: "action", Value: "❮"},
			{Key: "uninstall", Label: a.t("uninstall"), Kind: "action", Value: "⌫"},
		}
	}
}

func (a *App) openSettings() {
	a.screenName = "settings"
	a.hover = nil
	a.settingsDialog = nil
	a.saveAt = time.Time{}
	a.saveCount = 0
	a.saveErr = ""
	if a.settingsCat < 0 || a.settingsCat >= len(settingsCategories) {
		a.settingsCat = 0
	}
	a.settingsIndex = 0
	reloadLanguages()
	a.lang = a.conf.Lang
	a.setupTheme(a.conf.Theme)
	a.log("settings open")
}

func (a *App) closeSettings() {
	a.hover = nil
	a.settingsDialog = nil
	a.screenName = "player"
}

func (a *App) persistConfig() bool {
	err := a.conf.save()
	if err != nil {
		a.saveCount = 0
		a.saveAt = time.Now()
		a.saveErr = err.Error()
		a.log("config save failed: " + err.Error())
		a.setStatus(a.t("save_error")+": "+err.Error(), 6)
		return false
	}
	a.saveErr = ""
	now := time.Now()
	if !a.saveAt.IsZero() && now.Sub(a.saveAt) <= 2*time.Second {
		a.saveCount++
	} else {
		a.saveCount = 1
	}
	a.saveAt = now
	return true
}

func (a *App) savedIndicator() (string, bool, bool) {
	// text, visible, isError
	if a.saveErr != "" {
		return a.t("save_error") + ": " + a.saveErr, true, true
	}
	if a.saveAt.IsZero() || time.Since(a.saveAt) >= 2*time.Second {
		return "", false, false
	}
	if a.saveCount > 1 {
		return fmt.Sprintf("%s x%d", a.t("saved"), a.saveCount), true, false
	}
	return a.t("saved"), true, false
}

func (a *App) changeSetting(key, value string, conf *Config) bool {
	switch key {
	case "language":
		if !languageExists(value) || conf.Lang == value {
			return false
		}
		conf.Lang = value
		a.lang = value
	case "volume":
		n, err := strconv.Atoi(value)
		if err != nil {
			return false
		}
		n = clampInt(n, 0, 130)
		if conf.Volume == n {
			return false
		}
		conf.Volume = n
		a.applyRuntimeConf()
	case "notifications":
		b := value == "1"
		if conf.AllowNotifications == b {
			return false
		}
		conf.AllowNotifications = b
	case "shuffle":
		b := value == "1"
		if conf.Shuffle == b {
			return false
		}
		conf.Shuffle = b
	case "loop":
		b := value == "1"
		if conf.Loop == b {
			return false
		}
		conf.Loop = b
	case "restore_session":
		b := value == "1"
		if conf.RestoreSession == b {
			return false
		}
		conf.RestoreSession = b
	case "loudnorm":
		b := value == "1"
		if conf.Loudnorm == b {
			return false
		}
		conf.Loudnorm = b
	case "audio_format":
		if conf.AudioFormat == value {
			return false
		}
		conf.AudioFormat = value
	case "cache_streams":
		b := value == "1"
		if conf.CacheStreams == b {
			return false
		}
		conf.CacheStreams = b
	case "theme":
		if conf.Theme == value {
			return false
		}
		conf.Theme = value
		a.setupTheme(conf.Theme)
	case "accent_override":
		if conf.AccentOverride == value {
			return false
		}
		conf.AccentOverride = value
		a.setupThemeFor(conf.Theme, conf.AccentOverride)
	case "artwork":
		if conf.Artwork == value {
			return false
		}
		conf.Artwork = value
	case "viz_style":
		if conf.VizStyle == value {
			return false
		}
		conf.VizStyle = value
	case "disc_style":
		if conf.DiscStyle == value {
			return false
		}
		conf.DiscStyle = value
	case "grad_style":
		if conf.GradStyle == value {
			return false
		}
		conf.GradStyle = value
	case "border_style":
		if conf.BorderStyle == value {
			return false
		}
		conf.BorderStyle = value
	case "waveform_smooth":
		b := value == "1"
		if conf.WaveformSmooth == b {
			return false
		}
		conf.WaveformSmooth = b
	case "disc_scale":
		v, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return false
		}
		v = math.Round(v*100) / 100
		v = clampFloat(v, 0.6, 2.0)
		if conf.DiscScale == v {
			return false
		}
		conf.DiscScale = v
	case "spin_period_sec":
		v, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return false
		}
		v = clampFloat(v, 1, 60)
		if conf.SpinPeriodSec == v {
			return false
		}
		conf.SpinPeriodSec = v
	case "wheel_seek_sec":
		v, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return false
		}
		v = clampFloat(v, 1, 120)
		if conf.WheelSeekSec == v {
			return false
		}
		conf.WheelSeekSec = v
	case "panel_height":
		n, err := strconv.Atoi(value)
		if err != nil {
			return false
		}
		n = clampInt(n, 10, 70)
		if conf.PanelHeightPct == n {
			return false
		}
		conf.PanelHeightPct = n
	case "mini_panel_height":
		n, err := strconv.Atoi(value)
		if err != nil {
			return false
		}
		n = clampInt(n, 10, 70)
		if conf.MiniPanelHeightPct == n {
			return false
		}
		conf.MiniPanelHeightPct = n
	case "prefetch":
		b := value == "1"
		if conf.Prefetch == b {
			return false
		}
		conf.Prefetch = b
	case "parallel_downloads":
		n, err := strconv.Atoi(value)
		if err != nil {
			return false
		}
		n = clampInt(n, 1, 4)
		if conf.ParallelDownloads == n {
			return false
		}
		conf.ParallelDownloads = n
		a.dlMu.Lock()
		if a.dlCond != nil {
			a.dlCond.Broadcast()
		}
		a.dlMu.Unlock()
	case "cache_limit_mb":
		n, err := strconv.Atoi(value)
		if err != nil {
			return false
		}
		n = clampInt(n, 0, 102400)
		if conf.CacheLimitMB == n {
			return false
		}
		conf.CacheLimitMB = n
		a.enforceCacheLimit()
	case "fps":
		n, err := strconv.Atoi(value)
		if err != nil {
			return false
		}
		if n != 0 {
			n = clampInt(n, 10, 240)
		}
		if conf.FPS == n {
			return false
		}
		conf.FPS = n
	case "power_saving":
		b := value == "1"
		if conf.PowerSaving == b {
			return false
		}
		conf.PowerSaving = b
	case "audio_buffer_ms":
		n, err := strconv.Atoi(value)
		if err != nil {
			return false
		}
		n = clampInt(n, 20, 1000)
		if conf.AudioBufferMS == n {
			return false
		}
		conf.AudioBufferMS = n
	case "network_timeout_sec":
		n, err := strconv.Atoi(value)
		if err != nil {
			return false
		}
		n = clampInt(n, 5, 3600)
		if conf.NetworkTimeoutSec == n {
			return false
		}
		conf.NetworkTimeoutSec = n
	case "download_retries":
		n, err := strconv.Atoi(value)
		if err != nil {
			return false
		}
		n = clampInt(n, 0, 20)
		if conf.DownloadRetries == n {
			return false
		}
		conf.DownloadRetries = n
	default:
		return false
	}
	return true
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (a *App) applySettingChange(key, value string) {
	if !a.changeSetting(key, value, &a.conf) {
		return
	}
	a.persistConfig()
	if key == "language" {
		reloadLanguages()
		a.lang = a.conf.Lang
	}
	a.log("setting changed: " + key)
}

func (a *App) boolOptions(conf *Config, key string) ([]settingsOption, int) {
	cur := false
	switch key {
	case "notifications":
		cur = conf.AllowNotifications
	case "shuffle":
		cur = conf.Shuffle
	case "loop":
		cur = conf.Loop
	case "restore_session":
		cur = conf.RestoreSession
	case "loudnorm":
		cur = conf.Loudnorm
	case "cache_streams":
		cur = conf.CacheStreams
	case "waveform_smooth":
		cur = conf.WaveformSmooth
	case "prefetch":
		cur = conf.Prefetch
	case "power_saving":
		cur = conf.PowerSaving
	}
	opts := []settingsOption{
		{Label: a.t("on"), Value: "1"},
		{Label: a.t("off"), Value: "0"},
	}
	if cur {
		return opts, 0
	}
	return opts, 1
}

func (a *App) choiceOptions(conf *Config, key string) ([]settingsOption, int) {
	var vals []string
	switch key {
	case "language":
		for _, def := range availableLanguages() {
			vals = append(vals, def.Code)
		}
	case "audio_format":
		vals = []string{"orig", "flac", "opus", "m4a", "mp3", "wav"}
	case "theme":
		vals = append([]string{}, themeNames...)
		if _, _, ok := loadCustomColors(); ok {
			vals = append(vals, "legacy")
		}
	case "accent_override":
		vals = []string{"auto", "blue", "green", "pink", "orange", "purple"}
	case "artwork":
		vals = append([]string{}, artworks...)
	case "viz_style":
		vals = append([]string{}, vizStyles...)
	case "disc_style":
		vals = []string{"classic", "minimal", "rings"}
	case "grad_style":
		vals = []string{"diagonal", "vertical", "none"}
	case "border_style":
		vals = []string{"rounded", "square", "minimal"}
	}
	cur := a.settingString(key, conf)
	opts := make([]settingsOption, 0, len(vals))
	idx := 0
	for i, v := range vals {
		opts = append(opts, settingsOption{Label: a.settingDisplay(key, v), Value: v})
		if v == cur {
			idx = i
		}
	}
	return opts, idx
}

type numberSpec struct {
	presets   []float64
	min       float64
	max       float64
	integer   bool
	zeroOK    bool
	unitKey   string
	tightUnit bool
	percent   bool
	value     func(conf *Config) float64
	set       func(conf *Config, v float64)
}

func (a *App) numberSpecFor(key string, conf *Config) numberSpec {
	switch key {
	case "volume":
		return numberSpec{presets: []float64{50, 70, 100, 130}, min: 0, max: 130, integer: true,
			value: func(c *Config) float64 { return float64(c.Volume) },
			set:   func(c *Config, v float64) { c.Volume = int(v + 0.5) }}
	case "disc_scale":
		return numberSpec{presets: []float64{0.8, 1.0, 1.2, 1.5, 2.0}, min: 0.6, max: 2.0,
			percent: true,
			value:   func(c *Config) float64 { return c.DiscScale },
			set:     func(c *Config, v float64) { c.DiscScale = v }}
	case "spin_period_sec":
		return numberSpec{presets: []float64{2, 5, 10, 20, 30}, min: 1, max: 60,
			unitKey: "unit_sec",
			value:   func(c *Config) float64 { return c.SpinPeriodSec },
			set:     func(c *Config, v float64) { c.SpinPeriodSec = v }}
	case "wheel_seek_sec":
		return numberSpec{presets: []float64{5, 10, 15, 30, 60}, min: 1, max: 120,
			unitKey: "unit_sec",
			value:   func(c *Config) float64 { return c.WheelSeekSec },
			set:     func(c *Config, v float64) { c.WheelSeekSec = v }}
	case "panel_height":
		return numberSpec{presets: []float64{20, 25, 30, 40, 50, 60}, min: 10, max: 70, integer: true,
			unitKey: "unit_pct", tightUnit: true,
			value: func(c *Config) float64 { return float64(c.PanelHeightPct) },
			set:   func(c *Config, v float64) { c.PanelHeightPct = int(v + 0.5) }}
	case "mini_panel_height":
		return numberSpec{presets: []float64{20, 30, 35, 40, 50, 60}, min: 10, max: 70, integer: true,
			unitKey: "unit_pct", tightUnit: true,
			value: func(c *Config) float64 { return float64(c.MiniPanelHeightPct) },
			set:   func(c *Config, v float64) { c.MiniPanelHeightPct = int(v + 0.5) }}
	case "parallel_downloads":
		return numberSpec{presets: []float64{1, 2, 3, 4}, min: 1, max: 4, integer: true,
			value: func(c *Config) float64 { return float64(c.ParallelDownloads) },
			set:   func(c *Config, v float64) { c.ParallelDownloads = int(v + 0.5) }}
	case "cache_limit_mb":
		return numberSpec{presets: []float64{0, 512, 1024, 2048, 4096, 8192}, min: 0, max: 102400, integer: true,
			unitKey: "unit_mb",
			value:   func(c *Config) float64 { return float64(c.CacheLimitMB) },
			set:     func(c *Config, v float64) { c.CacheLimitMB = int(v + 0.5) }}
	case "fps":
		return numberSpec{presets: []float64{30, 60, 90, 120, 144}, min: 10, max: 240, integer: true, zeroOK: true,
			value: func(c *Config) float64 { return float64(c.FPS) },
			set:   func(c *Config, v float64) { c.FPS = int(v + 0.5) }}
	case "audio_buffer_ms":
		return numberSpec{presets: []float64{50, 100, 200, 300, 500}, min: 20, max: 1000, integer: true,
			unitKey: "unit_ms",
			value:   func(c *Config) float64 { return float64(c.AudioBufferMS) },
			set:     func(c *Config, v float64) { c.AudioBufferMS = int(v + 0.5) }}
	case "network_timeout_sec":
		return numberSpec{presets: []float64{30, 60, 120, 300, 600}, min: 5, max: 3600, integer: true,
			unitKey: "unit_sec",
			value:   func(c *Config) float64 { return float64(c.NetworkTimeoutSec) },
			set:     func(c *Config, v float64) { c.NetworkTimeoutSec = int(v + 0.5) }}
	case "download_retries":
		return numberSpec{presets: []float64{0, 1, 2, 3, 5, 10}, min: 0, max: 20, integer: true,
			value: func(c *Config) float64 { return float64(c.DownloadRetries) },
			set:   func(c *Config, v float64) { c.DownloadRetries = int(v + 0.5) }}
	}
	return numberSpec{min: 0, max: 0, value: func(c *Config) float64 { return 0 }, set: func(c *Config, v float64) {}}
}

func (a *App) specDisplay(spec numberSpec, v float64) string {
	if spec.percent {
		return fmt.Sprintf("%d%%", int(math.Round(v*100)))
	}
	if spec.integer {
		s := strconv.FormatInt(int64(math.Round(v)), 10)
		if spec.unitKey == "unit_mb" && v == 0 {
			return a.t("unlimited")
		}
		if spec.unitKey != "" {
			if spec.tightUnit {
				return s + a.t(spec.unitKey)
			}
			return s + " " + a.t(spec.unitKey)
		}
		return s
	}
	s := trimNum(v)
	if spec.unitKey != "" {
		if spec.tightUnit {
			return s + a.t(spec.unitKey)
		}
		return s + " " + a.t(spec.unitKey)
	}
	return s
}

func (a *App) specInput(spec numberSpec, v float64) string {
	if spec.percent {
		return strconv.FormatInt(int64(math.Round(v*100)), 10)
	}
	if spec.integer {
		return strconv.FormatInt(int64(math.Round(v)), 10)
	}
	return trimNum(v)
}

func parseNumberInput(s string, spec numberSpec) (float64, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(s, "%")
	if s == "" {
		return 0, errors.New("empty")
	}
	v, err := strconv.ParseFloat(strings.ReplaceAll(s, ",", "."), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, errors.New("bad number")
	}
	if spec.percent {
		v /= 100
	}
	if spec.integer && math.Abs(v-math.Round(v)) > 0.0001 {
		return 0, errors.New("not integer")
	}
	if spec.integer {
		v = math.Round(v)
	}
	if spec.zeroOK && v == 0 {
		return 0, nil
	}
	if v < spec.min-0.0001 || v > spec.max+0.0001 {
		return 0, errors.New("out of range")
	}
	if spec.percent {
		v = math.Round(v*100) / 100
	}
	return v, nil
}

func (a *App) numberOptions(conf *Config, key string) ([]settingsOption, int) {
	spec := a.numberSpecFor(key, conf)
	cur := spec.value(conf)
	opts := make([]settingsOption, 0, len(spec.presets)+2)
	idx := len(spec.presets)
	if key == "fps" {
		opts = append(opts, settingsOption{Label: a.settingValue("fps", &Config{FPS: 0}), Value: "0"})
		if cur == 0 {
			idx = 0
		}
	}
	for _, p := range spec.presets {
		opts = append(opts, settingsOption{Label: a.specDisplay(spec, p), Value: strconv.FormatFloat(p, 'f', -1, 64)})
		if math.Abs(p-cur) < 0.0001 {
			idx = len(opts) - 1
		}
	}
	opts = append(opts, settingsOption{Label: a.t("custom"), Value: "__custom__", Custom: true})
	return opts, idx
}

func (a *App) activateSettingsRow(row setRow) {
	conf := &a.conf
	switch row.Kind {
	case "action":
		switch row.Key {
		case "about":
			lines := []string{
				fmt.Sprintf("PlaylistPlayer (%s)", BuildName),
				"",
				a.t("about_desc"),
				a.t("about_ai"),
				a.t("about_github"),
				a.t("about_license"),
				"",
				"config: " + configPath(),
			}
			a.settingsDialog = &settingsDialog{Kind: "info", Key: "about", Title: a.t("about"), Lines: lines}
		case "open_configs", "open_root":
			target := appDir
			if row.Key == "open_configs" {
				target = filepath.Dir(configPath())
			}
			if err := openFolder(target); err != nil {
				a.setStatus(a.t("open_failed")+": "+err.Error(), 6)
				a.log("open folder failed: " + err.Error())
				return
			}
			a.log("opened folder: " + target)
		case "reset", "uninstall", "cache_clear":
			title := a.t(row.Key)
			msg := ""
			switch row.Key {
			case "reset":
				title = a.t("reset")
				msg = a.t("reset_confirm")
			case "cache_clear":
				title = a.t("cache_clear")
				msg = a.t("cache_clear_confirm")
			case "uninstall":
				msg = a.t("uninstall_confirm")
			}
			a.settingsDialog = &settingsDialog{
				Kind: "confirm", Key: row.Key, Title: title, Message: msg,
				Options: []settingsOption{
					{Label: a.t("cancel"), Value: "cancel"},
					{Label: a.t("confirm"), Value: "confirm"},
				},
				Index: 0,
			}
		}
	case "bool":
		opts, idx := a.boolOptions(conf, row.Key)
		a.settingsDialog = &settingsDialog{Kind: "select", Key: row.Key, Title: row.Label, Options: opts, Index: idx}
	case "choice":
		if row.Key == "language" {
			reloadLanguages()
		}
		opts, idx := a.choiceOptions(conf, row.Key)
		a.settingsDialog = &settingsDialog{Kind: "select", Key: row.Key, Title: row.Label, Options: opts, Index: idx}
	case "number":
		opts, idx := a.numberOptions(conf, row.Key)
		a.settingsDialog = &settingsDialog{Kind: "select", Key: row.Key, Title: row.Label, Options: opts, Index: idx}
	}
}

func (a *App) dialogApplyOption(opt settingsOption) {
	d := a.settingsDialog
	if d == nil {
		return
	}
	if d.Kind == "confirm" {
		key := d.Key
		a.settingsDialog = nil
		if opt.Value == "confirm" {
			switch key {
			case "reset":
				a.resetSettingsDefaults()
			case "uninstall":
				a.doUninstall()
			case "cache_clear":
				a.clearCacheAction()
			}
		}
		return
	}
	if d.Kind == "info" {
		a.settingsDialog = nil
		return
	}
	if d.Kind == "select" {
		if opt.Custom {
			d.Kind = "input"
			d.Input = nil
			d.InputLen = 0
			d.Err = ""
			return
		}
		key := d.Key
		val := opt.Value
		a.settingsDialog = nil
		a.applySettingChange(key, val)
		return
	}
}

func (a *App) dialogConfirmInput() {
	d := a.settingsDialog
	if d == nil || d.Kind != "input" {
		return
	}
	spec := a.numberSpecFor(d.Key, &a.conf)
	v, err := parseNumberInput(string(d.Input), spec)
	if err != nil {
		d.Err = fmt.Sprintf("%s (%s–%s)", a.t("invalid_value"),
			a.specInput(spec, spec.min), a.specInput(spec, spec.max))
		return
	}
	// convert parsed value into canonical config string, including percent handling
	var canonical string
	if spec.percent {
		canonical = strconv.FormatFloat(v, 'f', -1, 64)
	} else if spec.integer {
		canonical = strconv.FormatInt(int64(math.Round(v)), 10)
	} else {
		canonical = strconv.FormatFloat(v, 'f', -1, 64)
	}
	key := d.Key
	a.settingsDialog = nil
	a.applySettingChange(key, canonical)
}

func (a *App) resetSettingsDefaults() {
	keepURL := a.conf.PlaylistURL
	keepMode := a.conf.LinkMode
	keepLang := a.conf.Lang
	keepExtra := a.conf.extra
	d := defaultConfig()
	d.Lang = keepLang
	d.PlaylistURL = keepURL
	d.LinkMode = keepMode
	d.extra = keepExtra
	a.conf = d
	a.lang = d.Lang
	a.setupTheme(d.Theme)
	a.applyRuntimeConf()
	a.persistConfig()
	a.setStatus(a.t("saved"), 3)
	a.log("settings reset to defaults")
}

func (a *App) clearCacheAction() {
	keep := ""
	if a.current != nil && a.current.Kind == "local" {
		keep = filepath.Clean(a.current.Path)
	}
	if err := clearAppCache(keep); err != nil {
		a.setStatus(a.t("cache_clear_failed")+": "+err.Error(), 6)
		a.log("cache clear failed: " + err.Error())
		return
	}
	a.setStatus(a.t("cache_cleared"), 4)
	a.log("cache cleared")
}

func clearAppCache(keepPath string) error {
	base := cacheDir()
	var firstErr error
	removeUnder := func(dir string, keep bool) {
		ents, err := os.ReadDir(dir)
		if err != nil {
			if !os.IsNotExist(err) && firstErr == nil {
				firstErr = err
			}
			return
		}
		for _, ent := range ents {
			full := filepath.Join(dir, ent.Name())
			if keep && filepath.Clean(full) == keepPath {
				continue
			}
			if err := os.RemoveAll(full); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	removeUnder(filepath.Join(base, "tmp"), true)
	removeUnder(filepath.Join(base, "waveform"), false)
	removeUnder(filepath.Join(base, "probe"), false)
	return firstErr
}

func (a *App) handleSettingsDialogKey(ev *tcell.EventKey) {
	d := a.settingsDialog
	if d == nil {
		return
	}
	switch d.Kind {
	case "info":
		if ev.Key() == tcell.KeyEscape || ev.Key() == tcell.KeyEnter ||
			ev.Rune() == ' ' {
			a.settingsDialog = nil
		}
	case "input":
		switch ev.Key() {
		case tcell.KeyEscape:
			a.settingsDialog = nil
		case tcell.KeyEnter:
			a.dialogConfirmInput()
		case tcell.KeyBackspace, tcell.KeyBackspace2:
			if len(d.Input) > 0 {
				d.Input = d.Input[:len(d.Input)-1]
				d.Err = ""
			}
		case tcell.KeyCtrlU:
			d.Input = nil
			d.Err = ""
		default:
			r := ev.Rune()
			if r >= 32 && r != 127 && len(d.Input) < 24 {
				if (r >= '0' && r <= '9') || r == '.' || r == ',' || r == '%' || r == '-' {
					d.Input = append(d.Input, r)
					d.Err = ""
				}
			}
		}
	case "select", "confirm":
		if len(d.Options) == 0 {
			a.settingsDialog = nil
			return
		}
		switch ev.Key() {
		case tcell.KeyEscape:
			a.settingsDialog = nil
		case tcell.KeyUp:
			d.Index = (d.Index - 1 + len(d.Options)) % len(d.Options)
		case tcell.KeyDown:
			d.Index = (d.Index + 1) % len(d.Options)
		case tcell.KeyEnter:
			a.dialogApplyOption(d.Options[d.Index])
		default:
			if ev.Rune() == ' ' {
				a.dialogApplyOption(d.Options[d.Index])
			}
		}
	}
}

func (a *App) handleSettingsKey(ev *tcell.EventKey) {
	if a.settingsDialog != nil {
		a.handleSettingsDialogKey(ev)
		return
	}
	rows := a.settingsRowsFor(&a.conf)
	if len(rows) == 0 {
		return
	}
	if a.settingsIndex >= len(rows) {
		a.settingsIndex = len(rows) - 1
	}
	if a.settingsIndex < 0 {
		a.settingsIndex = 0
	}
	curRow := rows[a.settingsIndex]
	switch ev.Key() {
	case tcell.KeyEscape:
		a.closeSettings()
	case tcell.KeyUp:
		a.settingsIndex = (a.settingsIndex - 1 + len(rows)) % len(rows)
	case tcell.KeyDown:
		a.settingsIndex = (a.settingsIndex + 1) % len(rows)
	case tcell.KeyLeft:
		a.settingsCat = (a.settingsCat - 1 + len(settingsCategories)) % len(settingsCategories)
		a.settingsIndex = 0
	case tcell.KeyRight:
		a.settingsCat = (a.settingsCat + 1) % len(settingsCategories)
		a.settingsIndex = 0
	case tcell.KeyEnter:
		a.activateSettingsRow(curRow)
	default:
		if ev.Rune() == ' ' {
			a.activateSettingsRow(curRow)
		}
	}
}

func (a *App) handleSettingsMouse(ev *tcell.EventMouse) {
	x, y := ev.Position()
	btns := ev.Buttons()
	a.hover = nil
	if a.settingsDialog != nil {
		for i, b := range a.setDialogOptionBBoxes {
			if b.contains(x, y) && i < len(a.settingsDialog.Options) {
				a.hover = &hoverTarget{Kind: "set_opt", Index: i}
				break
			}
		}
		if btns&(tcell.WheelUp|tcell.WheelDown) != 0 {
			d := a.settingsDialog
			if (d.Kind == "select" || d.Kind == "confirm") && len(d.Options) > 0 {
				if btns&tcell.WheelDown != 0 {
					d.Index = (d.Index + 1) % len(d.Options)
				} else {
					d.Index = (d.Index - 1 + len(d.Options)) % len(d.Options)
				}
			}
			return
		}
		if btns&tcell.Button1 == 0 {
			return
		}
		d := a.settingsDialog
		if d.Kind == "info" {
			a.settingsDialog = nil
			return
		}
		if d.Kind == "select" || d.Kind == "confirm" {
			for i, b := range a.setDialogOptionBBoxes {
				if b.contains(x, y) && i < len(d.Options) {
					d.Index = i
					a.dialogApplyOption(d.Options[i])
					return
				}
			}
		}
		return
	}
	for i, b := range a.setRowBBoxes {
		if b.contains(x, y) {
			a.hover = &hoverTarget{Kind: "set_row", Index: i}
			break
		}
	}
	if a.hover == nil {
		for i, b := range a.setCatBBoxes {
			if b.contains(x, y) {
				a.hover = &hoverTarget{Kind: "set_cat", Index: i}
				break
			}
		}
	}
	if btns&(tcell.WheelUp|tcell.WheelDown) != 0 {
		rows := a.settingsRowsFor(&a.conf)
		n := len(rows)
		if n == 0 {
			return
		}
		if btns&tcell.WheelDown != 0 {
			a.settingsIndex = (a.settingsIndex + 1) % n
		} else {
			a.settingsIndex = (a.settingsIndex - 1 + n) % n
		}
		return
	}
	if btns&tcell.Button1 == 0 {
		return
	}
	rows := a.settingsRowsFor(&a.conf)
	for i, b := range a.setRowBBoxes {
		if b.contains(x, y) && i < len(rows) {
			if i == a.settingsIndex {
				a.activateSettingsRow(rows[i])
			} else {
				a.settingsIndex = i
			}
			return
		}
	}
	for i, b := range a.setCatBBoxes {
		if b.contains(x, y) && i < len(settingsCategories) {
			a.settingsCat = i
			a.settingsIndex = 0
			return
		}
	}
}

func openFolder(path string) error {
	if path == "" {
		path = "."
	}
	if err := os.MkdirAll(path, 0o755); err != nil {
		return err
	}
	var lastErr error = errors.New("no folder opener found")
	for _, args := range [][]string{{"xdg-open", path}, {"gio", "open", path}} {
		bin, err := exec.LookPath(args[0])
		if err != nil {
			continue
		}
		cmd := exec.Command(bin, args[1:]...)
		if err := cmd.Start(); err != nil {
			lastErr = err
			continue
		}
		go func(c *exec.Cmd) { _ = c.Wait() }(cmd)
		return nil
	}
	return lastErr
}

func (a *App) doUninstall() {
	home, err := os.UserHomeDir()
	if err != nil {
		a.setStatus(a.t("uninstall_err")+": "+err.Error(), 6)
		return
	}
	bin := filepath.Join(home, ".local", "bin")
	share := filepath.Join(home, ".local", "share", "playlistplayer")
	desktop := filepath.Join(home, ".local", "share", "applications", "playlistplayer.desktop")
	icons := []string{
		filepath.Join(home, ".local", "share", "icons", "hicolor", "scalable", "apps", "playlistplayer.svg"),
		filepath.Join(home, ".local", "share", "icons", "hicolor", "256x256", "apps", "playlistplayer.png"),
	}
	names := []string{"plp", "plp-config", "plp-update", "playlist", "playlistconfig", "playlistupdate", "playlistupd"}
	var errs []string
	for _, name := range names {
		p := filepath.Join(bin, name)
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			errs = append(errs, name+": "+err.Error())
		}
	}
	if err := os.Remove(desktop); err != nil && !os.IsNotExist(err) {
		errs = append(errs, "desktop: "+err.Error())
	}
	for _, icon := range icons {
		if err := os.Remove(icon); err != nil && !os.IsNotExist(err) {
			errs = append(errs, "icon: "+err.Error())
		}
	}
	if err := os.RemoveAll(share); err != nil && !os.IsNotExist(err) {
		errs = append(errs, "share: "+err.Error())
	}
	if len(errs) > 0 {
		a.setStatus(a.t("uninstall_err")+": "+strings.Join(errs, "; "), 8)
		return
	}
	a.setStatus(a.t("uninstall_done"), 4)
	a.quitRequested = true
}

func (a *App) enforceCacheLimit() {
	limitMB := a.conf.CacheLimitMB
	if limitMB <= 0 {
		return
	}
	limit := int64(limitMB) << 20
	type cacheFile struct {
		path string
		size int64
		mod  time.Time
	}
	var files []cacheFile
	var total int64
	keepPath := ""
	if a.current != nil && a.current.Path != "" {
		keepPath = filepath.Clean(a.current.Path)
	}
	for _, sub := range []string{"tmp", "waveform", "probe"} {
		dir := filepath.Join(cacheDir(), sub)
		ents, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, ent := range ents {
			if ent.IsDir() {
				continue
			}
			name := ent.Name()
			if strings.Contains(name, ".part") || strings.HasSuffix(name, ".tmp") {
				continue
			}
			p := filepath.Join(dir, name)
			if filepath.Clean(p) == keepPath {
				continue
			}
			info, err := ent.Info()
			if err != nil {
				continue
			}
			files = append(files, cacheFile{p, info.Size(), info.ModTime()})
			total += info.Size()
		}
	}
	if total <= limit {
		return
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.Before(files[j].mod) })
	for _, f := range files {
		if total <= limit {
			break
		}
		if err := os.Remove(f.path); err == nil {
			total -= f.size
		}
	}
}
