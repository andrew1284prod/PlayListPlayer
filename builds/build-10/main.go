package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
)

// cleanHelperEnv returns the process environment without LD_LIBRARY_PATH.
// System helpers (ffmpeg, ffprobe, ytdlp-go's ffmpeg calls) must not pick
// up libraries from a wrapper or bundle that could shadow system ones.
func cleanHelperEnv() []string {
	env := os.Environ()
	out := env[:0]
	for _, kv := range env {
		if strings.HasPrefix(kv, "LD_LIBRARY_PATH=") {
			continue
		}
		out = append(out, kv)
	}
	return out
}

func doCheck(conf *Config) int {
	ok := true
	fmt.Printf("PlaylistPlayer %s (%s)\n", Version, BuildName)
	fmt.Printf("go: %s  tcell: ok\n", runtime.Version())
	required := map[string]bool{"ytdlp-go": true, "ffmpeg": true, "ffprobe": true}
	for _, cmdName := range []string{"ytdlp-go", "ffmpeg", "ffprobe", "parec", "notify-send", "paplay", "pacat", "pw-cat", "aplay"} {
		p, err := exec.LookPath(cmdName)
		if err != nil {
			fmt.Printf("%s: MISSING\n", cmdName)
			if required[cmdName] {
				ok = false
			}
			continue
		}
		fmt.Printf("%s: %s\n", cmdName, p)
		if cmdName == "ytdlp-go" {
			vc := exec.Command(cmdName, "--version")
			vc.Env = cleanHelperEnv()
			out, err := vc.Output()
			if err == nil && len(out) > 0 {
				line := strings.SplitN(string(out), "\n", 2)[0]
				fmt.Printf("  %s\n", line)
			}
		}
	}
	sink := firstAvailableSink()
	if sink == "" {
		fmt.Printf("audio output: MISSING (need paplay/pacat, pw-cat or aplay)\n")
		ok = false
	} else {
		fmt.Printf("audio output: ffmpeg + %s\n", sink)
	}
	fmt.Printf("config: %s\n", configPath())
	fmt.Printf("theme: %s  viz: %s  artwork: %s  prefetch=%v audio_format=%s\n",
		conf.Theme, conf.VizStyle, conf.Artwork, conf.Prefetch, conf.AudioFormat)
	if !ok {
		return 1
	}
	return 0
}

func unameArch() string {
	switch runtime.GOARCH {
	case "amd64":
		return "x86_64"
	case "arm64":
		return "aarch64"
	default:
		return runtime.GOARCH
	}
}

func isAppImageInstall() (string, bool) {
	appImage := os.Getenv("APPIMAGE")
	if appImage == "" {
		return "", false
	}
	st, err := os.Stat(appImage)
	if err != nil || st.IsDir() {
		return "", false
	}
	// Must be writable to self-update in place.
	f, err := os.OpenFile(appImage, os.O_WRONLY, 0)
	if err != nil {
		return "", false
	}
	_ = f.Close()
	return appImage, true
}

type ghAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type ghRelease struct {
	TagName string    `json:"tag_name"`
	Assets  []ghAsset `json:"assets"`
}

func fetchLatestRelease(client *http.Client) (*ghRelease, error) {
	api := "https://api.github.com/repos/andrew1284prod/PlayListPlayer/releases/latest"
	req, err := http.NewRequest(http.MethodGet, api, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "plp-updater/"+Version)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("GitHub API HTTP %d", resp.StatusCode)
	}
	var rel ghRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return nil, err
	}
	return &rel, nil
}

func pickAsset(rel *ghRelease, wantAppImage bool, goarch, uname string) string {
	if rel == nil {
		return ""
	}
	archMatch := func(name string) bool {
		lower := strings.ToLower(name)
		return strings.Contains(lower, strings.ToLower(goarch)) || strings.Contains(lower, strings.ToLower(uname))
	}
	// Prefer exact expected names first.
	preferred := []string{}
	if wantAppImage {
		preferred = []string{
			"PlaylistPlayer-Build10-" + uname + ".AppImage",
			"PlaylistPlayer-Build9-" + uname + ".AppImage",
			"PlaylistPlayer-Build8-" + uname + ".AppImage",
			"PlaylistPlayer-Build7-" + uname + ".AppImage",
			"PlaylistPlayer-Build6-" + uname + ".AppImage",
			"PlaylistPlayer-" + uname + ".AppImage",
			"plp-linux-" + goarch + ".AppImage",
			"plp-" + goarch + ".AppImage",
		}
	} else {
		preferred = []string{
			"plp-linux-" + goarch,
			"plp-" + goarch,
		}
	}
	for _, want := range preferred {
		for _, a := range rel.Assets {
			if a.Name == want && a.BrowserDownloadURL != "" {
				return a.BrowserDownloadURL
			}
		}
	}
	// Adaptive fallback: any matching asset by kind+arch.
	for _, a := range rel.Assets {
		name := a.Name
		if a.BrowserDownloadURL == "" {
			continue
		}
		isApp := strings.HasSuffix(strings.ToLower(name), ".appimage")
		if isApp != wantAppImage {
			continue
		}
		if archMatch(name) {
			return a.BrowserDownloadURL
		}
	}
	// Last resort for appimage: any appimage asset.
	if wantAppImage {
		for _, a := range rel.Assets {
			if strings.HasSuffix(strings.ToLower(a.Name), ".appimage") && a.BrowserDownloadURL != "" {
				return a.BrowserDownloadURL
			}
		}
	}
	return ""
}

func doUpdate() int {
	target := ""
	wantAppImage := false
	if appImagePath, ok := isAppImageInstall(); ok {
		target = appImagePath
		wantAppImage = true
	} else {
		exe, err := os.Executable()
		if err != nil {
			fmt.Println("cannot find executable:", err)
			return 1
		}
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		target = exe
	}

	goarch := runtime.GOARCH
	uname := unameArch()
	apiClient := &http.Client{Timeout: 30 * time.Second}
	client := &http.Client{Timeout: 30 * time.Minute}

	url := ""
	// Prefer release API discovery (adaptive to future asset names/installers).
	if rel, err := fetchLatestRelease(apiClient); err == nil {
		if rel.TagName != "" {
			fmt.Printf("latest release: %s (current: %s)\n", rel.TagName, Version)
		}
		url = pickAsset(rel, wantAppImage, goarch, uname)
	} else {
		fmt.Println("release lookup:", err)
	}

	// Fallbacks for when API is unavailable or asset naming is unexpected.
	if url == "" {
		if wantAppImage {
			candidates := []string{
				taglineGH + "/releases/latest/download/PlaylistPlayer-Build10-" + uname + ".AppImage",
				taglineGH + "/releases/latest/download/PlaylistPlayer-Build9-" + uname + ".AppImage",
				taglineGH + "/releases/latest/download/PlaylistPlayer-Build8-" + uname + ".AppImage",
				taglineGH + "/releases/latest/download/PlaylistPlayer-Build7-" + uname + ".AppImage",
				taglineGH + "/releases/latest/download/PlaylistPlayer-Build6-" + uname + ".AppImage",
				taglineGH + "/releases/latest/download/PlaylistPlayer-" + uname + ".AppImage",
				taglineGH + "/releases/latest/download/plp-linux-" + goarch + ".AppImage",
			}
			for _, c := range candidates {
				url = c
				break
			}
		} else {
			url = taglineGH + "/releases/latest/download/plp-linux-" + goarch
		}
	}

	fmt.Println("downloading", url, "...")
	resp, err := client.Get(url)
	if err != nil {
		fmt.Println("download failed:", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		fmt.Printf("download failed: HTTP %d (no matching release asset yet?)\n", resp.StatusCode)
		if wantAppImage {
			fmt.Println("hint: for AppImage installs the release must include a linux AppImage asset; plain binary installs use plp-linux-" + goarch)
		}
		return 1
	}
	tmp := target + ".download-tmp"
	f, err := os.Create(tmp)
	if err != nil {
		fmt.Println("cannot write temp:", err)
		return 1
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		fmt.Println("download failed:", err)
		return 1
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		fmt.Println("cannot write temp:", err)
		return 1
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		_ = os.Remove(tmp)
		fmt.Println("cannot chmod temp:", err)
		return 1
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		fmt.Println("cannot replace binary:", err)
		return 1
	}
	if wantAppImage {
		fmt.Println("updated AppImage:", target, "- restart plp")
	} else {
		fmt.Println("updated:", target, "- restart plp")
	}
	return 0
}

func main() {
	prog := filepath.Base(os.Args[0])
	fs := flag.NewFlagSet("plp", flag.ContinueOnError)
	settingsF := fs.Bool("settings", false, "open settings screen only")
	urlF := fs.String("url", "", "playlist URL or local file (overrides config)")
	checkF := fs.Bool("check", false, "print dependency/config check and exit")
	updateF := fs.Bool("update", false, "download latest binary from GitHub releases")
	versionF := fs.Bool("version", false, "print version and exit")
	_ = fs.Parse(os.Args[1:])

	if *versionF {
		fmt.Printf("plp %s (%s)\n", Version, BuildName)
		os.Exit(0)
	}
	conf := loadConfig()
	if *checkF {
		os.Exit(doCheck(&conf))
	}
	if *updateF || strings.Contains(prog, "update") {
		os.Exit(doUpdate())
	}
	startSettings := *settingsF || strings.Contains(prog, "config")
	initialURL := *urlF
	if initialURL == "" && fs.NArg() > 0 {
		initialURL = fs.Arg(0)
	}
	if initialURL == "" {
		initialURL = conf.PlaylistURL
	}
	os.Exit(runApp(&conf, initialURL, startSettings))
}

func runApp(conf *Config, initialURL string, startSettings bool) int {
	screen, err := tcell.NewScreen()
	if err != nil {
		fmt.Fprintf(os.Stderr, "cannot initialize terminal (%v). TERM=%s\n", err, os.Getenv("TERM"))
		return 1
	}
	if err := screen.Init(); err != nil {
		fmt.Fprintf(os.Stderr, "cannot initialize terminal (%v). TERM=%s\n", err, os.Getenv("TERM"))
		return 1
	}
	defer screen.Fini()
	app := NewApp(*conf, initialURL, startSettings)
	app.screen = screen
	app.Run()
	return 0
}
