package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type EngineState struct {
	Title         string
	Path          string
	TimePos       float64
	Duration      float64
	Paused        bool
	Volume        float64
	PlaylistPos   int
	HasPos        bool
	PlaylistCount int
	Metadata      map[string]string
	FileLoaded    bool
	EOF           bool
	Idle          bool
}

type MpdEntry struct {
	Title    string
	Filename string
	ID       string
}

type MpvEngine struct {
	conf     *Config
	sockPath string

	mu         sync.Mutex
	state      EngineState
	started    bool
	proc       *exec.Cmd
	procDone   chan error
	conn       net.Conn
	reader     *bufio.Reader
	logFile    *os.File
	futures    map[int]chan map[string]interface{}
	nextID     int
	sendMu     sync.Mutex
	lastURL    string
	loadAt     time.Time
	loadedAt   time.Time
	progressAt time.Time
	maxPos     float64
	eofAt      time.Time
	loadErrAt  time.Time
	ended      bool
}

func NewEngine(conf *Config) *MpvEngine {
	return &MpvEngine{
		conf: conf, sockPath: socketPathFor(conf),
		futures: map[int]chan map[string]interface{}{},
		state:   EngineState{Paused: true, Idle: true, Metadata: map[string]string{}},
	}
}

func (e *MpvEngine) Snapshot() EngineState {
	e.mu.Lock()
	defer e.mu.Unlock()
	st := e.state
	md := make(map[string]string, len(e.state.Metadata))
	for k, v := range e.state.Metadata {
		md[k] = v
	}
	st.Metadata = md
	return st
}

func (e *MpvEngine) checkExisting() bool {
	if _, err := os.Stat(e.sockPath); err != nil {
		return false
	}
	conn, err := net.DialTimeout("unix", e.sockPath, 500*time.Millisecond)
	if err != nil {
		return false
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(700 * time.Millisecond))
	_, _ = conn.Write([]byte("{\"command\":[\"get_property\",\"mpv-version\"],\"request_id\":1}\n"))
	buf := make([]byte, 8192)
	n, err := conn.Read(buf)
	if err != nil || n == 0 {
		return false
	}
	s := string(buf[:n])
	return strings.Contains(s, "\"data\"") || strings.Contains(s, "\"error\"")
}

func (e *MpvEngine) Start(url string) error {
	if e.checkExisting() {
		return fmt.Errorf("mpv socket already in use: %s (another player running? set socket_path)", e.sockPath)
	}
	_ = os.Remove(e.sockPath)
	argv := []string{"mpv", "--no-video", "--input-ipc-server=" + e.sockPath,
		fmt.Sprintf("--volume=%d", e.conf.Volume),
		"--ytdl-format=" + e.conf.YtdlFormat, "--term-osd-bar=no", "--really-quiet"}
	if e.conf.Shuffle {
		argv = append(argv, "--shuffle")
	}
	if e.conf.Loop {
		argv = append(argv, "--loop-playlist=inf")
	}
	if e.conf.Prefetch {
		argv = append(argv, "--prefetch-playlist=yes")
	}
	if e.conf.Gapless {
		argv = append(argv, "--gapless-audio=yes")
	}
	if e.conf.Loudnorm {
		argv = append(argv, "--af=loudnorm")
	}
	argv = append(argv, e.conf.MpvExtraArgs...)
	argv = append(argv, "--idle=yes")

	var stderr *os.File
	if f, err := openEngineLog(); err == nil {
		e.logFile = f
		stderr = f
	}
	bin, lookErr := exec.LookPath(argv[0])
	if lookErr != nil {
		return fmt.Errorf("mpv not found in PATH")
	}
	cmd := exec.Command(bin, argv[1:]...)
	cmd.Stdin = nil
	cmd.Stdout = nil
	if stderr != nil {
		cmd.Stderr = stderr
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	e.proc = cmd
	e.procDone = make(chan error, 1)
	go func() { e.procDone <- cmd.Wait() }()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-e.procDone:
			return fmt.Errorf("mpv exited early (%v; see ~/.cache/playlistplayer/mpv.log)", err)
		default:
		}
		// non-blocking check via goroutine-free poll: try connect
		conn, err := net.DialTimeout("unix", e.sockPath, 200*time.Millisecond)
		if err == nil {
			e.conn = conn
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if e.conn == nil {
		_ = cmd.Process.Kill()
		return fmt.Errorf("could not connect to mpv IPC socket")
	}
	e.reader = bufio.NewReaderSize(e.conn, 1<<20)
	go e.readLoop()
	props := []string{"time-pos", "duration", "pause", "media-title", "path",
		"playlist-pos", "playlist-count", "volume", "metadata", "eof-reached", "idle-active"}
	for i, p := range props {
		e.Command(2*time.Second, "observe_property", i+1, p)
	}
	e.mu.Lock()
	e.started = true
	e.mu.Unlock()
	if url != "" {
		e.Load(url)
	}
	return nil
}

func openEngineLog() (*os.File, error) {
	dir := cacheDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return os.OpenFile(filepath.Join(dir, "mpv.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
}

func (e *MpvEngine) Stop() {
	e.mu.Lock()
	started := e.started
	e.mu.Unlock()
	if started {
		e.Command(1*time.Second, "quit")
	}
	if e.proc != nil && e.proc.Process != nil {
		done := e.procDone
		if done == nil {
			done = make(chan error, 1)
			go func() { done <- e.proc.Wait() }()
		}
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			_ = e.proc.Process.Kill()
			<-done
		}
	}
	if e.conn != nil {
		_ = e.conn.Close()
	}
	if e.logFile != nil {
		_ = e.logFile.Close()
	}
	_ = os.Remove(e.sockPath)
	e.mu.Lock()
	e.started = false
	e.mu.Unlock()
}

func (e *MpvEngine) readLoop() {
	for {
		line, err := e.reader.ReadBytes('\n')
		if len(line) > 0 {
			var msg map[string]interface{}
			if json.Unmarshal(line, &msg) == nil {
				if ridRaw, ok := msg["request_id"]; ok {
					if rid, ok := ridRaw.(float64); ok {
						e.mu.Lock()
						ch := e.futures[int(rid)]
						delete(e.futures, int(rid))
						e.mu.Unlock()
						if ch != nil {
							ch <- msg
						}
						continue
					}
				}
				e.handleEvent(msg)
			}
		}
		if err != nil {
			return
		}
	}
}

func (e *MpvEngine) handleEvent(msg map[string]interface{}) {
	ev, _ := msg["event"].(string)
	now := time.Now()
	e.mu.Lock()
	defer e.mu.Unlock()
	st := &e.state
	switch ev {
	case "start-file":
		st.FileLoaded = false
		st.EOF = false
		st.TimePos = 0
		e.loadAt = now
		e.loadedAt = time.Time{}
		e.progressAt = now
		e.maxPos = 0
		e.eofAt = time.Time{}
		e.loadErrAt = time.Time{}
	case "file-loaded":
		st.FileLoaded = true
		e.loadedAt = now
		e.progressAt = now
	case "end-file":
		if msg["reason"] == "error" {
			e.loadErrAt = now
			st.EOF = true
			e.eofAt = now
		}
	case "eof-reached":
		st.EOF = true
		e.eofAt = now
	case "property-change":
		name, _ := msg["name"].(string)
		val := msg["data"]
		switch name {
		case "time-pos":
			if f, ok := val.(float64); ok {
				if f > e.maxPos+0.05 {
					e.maxPos = f
					e.progressAt = now
				}
				st.TimePos = f
			}
		case "duration":
			if f, ok := val.(float64); ok {
				st.Duration = f
			}
		case "pause":
			st.Paused, _ = val.(bool)
		case "media-title":
			st.Title, _ = val.(string)
		case "path":
			st.Path, _ = val.(string)
		case "playlist-pos":
			if f, ok := val.(float64); ok {
				st.PlaylistPos = int(f)
				st.HasPos = true
			} else {
				st.HasPos = false
			}
		case "playlist-count":
			if f, ok := val.(float64); ok {
				st.PlaylistCount = int(f)
			}
		case "volume":
			if f, ok := val.(float64); ok {
				st.Volume = f
			}
		case "metadata":
			md := map[string]string{}
			if m, ok := val.(map[string]interface{}); ok {
				for k, v := range m {
					if s, ok := v.(string); ok {
						md[k] = s
					}
				}
			}
			st.Metadata = md
		case "eof-reached":
			b, _ := val.(bool)
			st.EOF = b
			if b {
				e.eofAt = now
			}
		case "idle-active":
			st.Idle, _ = val.(bool)
		}
	}
}

func (e *MpvEngine) Command(timeout time.Duration, args ...interface{}) map[string]interface{} {
	e.mu.Lock()
	if e.conn == nil {
		e.mu.Unlock()
		return nil
	}
	e.nextID++
	rid := e.nextID
	ch := make(chan map[string]interface{}, 1)
	e.futures[rid] = ch
	conn := e.conn
	e.mu.Unlock()

	payload, _ := json.Marshal(map[string]interface{}{"command": args, "request_id": rid})
	e.sendMu.Lock()
	_, err := conn.Write(append(payload, '\n'))
	e.sendMu.Unlock()
	if err != nil {
		e.mu.Lock()
		delete(e.futures, rid)
		e.mu.Unlock()
		return nil
	}
	select {
	case res := <-ch:
		return res
	case <-time.After(timeout):
		e.mu.Lock()
		delete(e.futures, rid)
		e.mu.Unlock()
		return nil
	}
}

func (e *MpvEngine) markLoad() {
	now := time.Now()
	e.mu.Lock()
	e.loadAt = now
	e.loadedAt = time.Time{}
	e.progressAt = now
	e.maxPos = 0
	e.eofAt = time.Time{}
	e.loadErrAt = time.Time{}
	e.state.EOF = false
	e.mu.Unlock()
}

func (e *MpvEngine) Load(url string) map[string]interface{} {
	e.lastURL = url
	e.markLoad()
	return e.Command(10*time.Second, "loadfile", url, "replace")
}

func (e *MpvEngine) ReloadCurrent() map[string]interface{} {
	e.markLoad()
	e.mu.Lock()
	hasPos, pos, count := e.state.HasPos, e.state.PlaylistPos, e.state.PlaylistCount
	e.mu.Unlock()
	if count > 1 && hasPos {
		return e.Command(10*time.Second, "playlist-play-index", pos)
	}
	if e.lastURL != "" {
		return e.Command(10*time.Second, "loadfile", e.lastURL, "replace")
	}
	return nil
}

func (e *MpvEngine) TogglePause() map[string]interface{} {
	return e.Command(2*time.Second, "cycle", "pause")
}
func (e *MpvEngine) Next() map[string]interface{} {
	e.markLoad()
	return e.Command(5*time.Second, "playlist-next")
}
func (e *MpvEngine) Prev() map[string]interface{} {
	e.markLoad()
	return e.Command(5*time.Second, "playlist-prev")
}
func (e *MpvEngine) Seek(delta float64) map[string]interface{} {
	return e.Command(2*time.Second, "seek", delta, "relative")
}
func (e *MpvEngine) SeekAbs(sec float64) map[string]interface{} {
	return e.Command(2*time.Second, "seek", sec, "absolute")
}
func (e *MpvEngine) SetVolume(v int) map[string]interface{} {
	if v < 0 {
		v = 0
	}
	if v > 130 {
		v = 130
	}
	return e.Command(2*time.Second, "set_property", "volume", v)
}
func (e *MpvEngine) StopPlayback() map[string]interface{} {
	e.mu.Lock()
	e.loadAt = time.Time{}
	e.loadedAt = time.Time{}
	e.loadErrAt = time.Time{}
	e.eofAt = time.Time{}
	e.maxPos = 0
	e.mu.Unlock()
	return e.Command(2*time.Second, "stop")
}

func (e *MpvEngine) GetPlaylist() []MpdEntry {
	res := e.Command(3*time.Second, "get_property", "playlist")
	if res == nil {
		return nil
	}
	dataRaw, _ := res["data"].([]interface{})
	out := []MpdEntry{}
	for _, item := range dataRaw {
		m, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		fn, _ := m["filename"].(string)
		title, _ := m["title"].(string)
		if title == "" {
			title = filepath.Base(fn)
		}
		id := ""
		if f, ok := m["id"].(float64); ok {
			id = fmt.Sprintf("%d", int(f))
		}
		out = append(out, MpdEntry{Title: title, Filename: fn, ID: id})
	}
	return out
}

// RetryReason mirrors build-3 watchdog: load error / load timeout / stall / instant end.
func (e *MpvEngine) RetryReason(now time.Time) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	st := e.state
	if !e.started || st.Paused {
		return ""
	}
	if !e.loadErrAt.IsZero() && !e.loadAt.IsZero() && !e.loadErrAt.Before(e.loadAt) {
		return "load error"
	}
	// idle after a load attempt with no file loaded usually means failed/stuck load
	if st.Idle {
		if !e.loadAt.IsZero() && e.loadedAt.IsZero() && now.Sub(e.loadAt) > 8*time.Second {
			return "load timeout"
		}
		return ""
	}
	if !e.loadAt.IsZero() && e.loadedAt.IsZero() && now.Sub(e.loadAt) > 30*time.Second {
		return "load timeout"
	}
	if !e.loadedAt.IsZero() && e.maxPos > 0 && now.Sub(e.progressAt) > 10*time.Second {
		return "stall"
	}
	if st.EOF && !e.eofAt.IsZero() && st.Duration > 10 && e.maxPos < 3.0 {
		return "instant end"
	}
	return ""
}

func (e *MpvEngine) LoadTimes() (loadAt, eofAt time.Time, maxPos float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.loadAt, e.eofAt, e.maxPos
}
