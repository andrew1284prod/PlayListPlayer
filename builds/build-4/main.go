package main

import (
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

func doCheck(conf *Config) int {
	ok := true
	fmt.Printf("PlaylistPlayer %s (%s)\n", Version, BuildName)
	fmt.Printf("go: %s  tcell: ok\n", runtime.Version())
	for _, cmdName := range []string{"mpv", "yt-dlp", "ffmpeg", "parec", "notify-send", "ffprobe"} {
		p, err := exec.LookPath(cmdName)
		if err != nil {
			fmt.Printf("%s: MISSING\n", cmdName)
			if cmdName == "mpv" || cmdName == "yt-dlp" {
				ok = false
			}
			continue
		}
		fmt.Printf("%s: %s\n", cmdName, p)
		if cmdName == "mpv" || cmdName == "yt-dlp" {
			out, err := exec.Command(cmdName, "--version").Output()
			if err == nil && len(out) > 0 {
				line := strings.SplitN(string(out), "\n", 2)[0]
				fmt.Printf("  %s\n", line)
			}
		}
	}
	js := []string{}
	for _, n := range []string{"node", "deno", "bun"} {
		if _, err := exec.LookPath(n); err == nil {
			js = append(js, n)
		}
	}
	if len(js) == 0 {
		fmt.Println("js runtime for yt-dlp: NONE (yt-dlp may use limited clients, e.g. VISIONOS)")
	} else {
		fmt.Printf("js runtime for yt-dlp: %s\n", strings.Join(js, ", "))
	}
	fmt.Printf("config: %s\n", configPath())
	fmt.Printf("socket: %s\n", socketPathFor(conf))
	fmt.Printf("theme: %s  viz: %s  artwork: %s  prefetch=%v gapless=%v\n",
		conf.Theme, conf.VizStyle, conf.Artwork, conf.Prefetch, conf.Gapless)
	if !ok {
		return 1
	}
	return 0
}

func doUpdate() int {
	exe, err := os.Executable()
	if err != nil {
		fmt.Println("cannot find executable:", err)
		return 1
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	arch := runtime.GOARCH
	asset := "plp-linux-" + arch
	url := taglineGH + "/releases/latest/download/" + asset
	fmt.Println("downloading", url, "...")
	client := &http.Client{Timeout: 120 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		fmt.Println("download failed:", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		fmt.Printf("download failed: HTTP %d (no release asset yet?)\n", resp.StatusCode)
		return 1
	}
	tmp := exe + ".download-tmp"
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
	_ = f.Close()
	if err := os.Chmod(tmp, 0o755); err != nil {
		return 1
	}
	if err := os.Rename(tmp, exe); err != nil {
		fmt.Println("cannot replace binary:", err)
		return 1
	}
	fmt.Println("updated:", exe, "- restart plp")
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
