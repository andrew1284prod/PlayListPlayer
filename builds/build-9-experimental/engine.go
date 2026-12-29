package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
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

const (
	audioRate      = 44100
	audioChannels  = 2
	audioFrameSize = 4 // s16le stereo
)

type sinkProc struct {
	name   string
	cmd    *exec.Cmd
	in     io.WriteCloser
	done   chan error
	exited chan struct{}
}

type sinkCandidate struct {
	name string
	args []string
}

func sinkCandidates() []sinkCandidate {
	pulse := []string{"--playback", "--raw", "--format=s16le", "--rate=44100",
		"--channels=2", "--client-name=PlaylistPlayer", "--stream-name=PlaylistPlayer",
		"--latency-msec=100", "--process-time-msec=50"}
	return []sinkCandidate{
		{"paplay", append([]string{}, pulse...)},
		{"pacat", append([]string{}, pulse...)},
		{"pw-cat", []string{"--playback", "--raw", "--format=s16", "--rate=44100",
			"--channels=2", "-"}},
		{"aplay", []string{"-q", "-t", "raw", "-f", "S16_LE", "-r", "44100",
			"-c", "2", "-"}},
	}
}

func firstAvailableSink() string {
	for _, c := range sinkCandidates() {
		if _, err := exec.LookPath(c.name); err == nil {
			return c.name
		}
	}
	return ""
}

// AudioEngine plays local files with ffmpeg (decoder) and a system PCM
// sink (paplay/pacat, pw-cat, aplay). It exposes the same surface the UI
// used with mpv, without an mpv process or socket.
type AudioEngine struct {
	conf *Config

	mu       sync.Mutex
	wake     *sync.Cond
	state    EngineState
	started  bool
	lastURL  string
	volume   int
	gen      int
	dec      *exec.Cmd
	decDone  chan struct{}
	sink     *sinkProc
	sinkName string
	basePos  float64
	pos      float64
	duration float64

	loadAt     time.Time
	loadedAt   time.Time
	progressAt time.Time
	eofAt      time.Time
	loadErrAt  time.Time
	maxPos     float64
	errCount   int
	lastErrMsg string

	logMu   sync.Mutex
	logFile *os.File
}

func NewEngine(conf *Config) *AudioEngine {
	e := &AudioEngine{conf: conf, volume: clampVolume(conf.Volume)}
	e.wake = sync.NewCond(&e.mu)
	e.state = EngineState{Paused: true, Idle: true, Volume: float64(e.volume),
		Metadata: map[string]string{}}
	return e
}

func clampVolume(v int) int {
	if v < 0 {
		return 0
	}
	if v > 130 {
		return 130
	}
	return v
}

func (e *AudioEngine) Snapshot() EngineState {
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

func (e *AudioEngine) SinkInfo() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.sinkName != "" {
		return "ffmpeg+" + e.sinkName
	}
	return "ffmpeg"
}

func (e *AudioEngine) Start(url string) error {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return fmt.Errorf("ffmpeg not found in PATH (install ffmpeg)")
	}
	if f, err := openEngineLog(); err == nil {
		e.logFile = f
	}
	e.mu.Lock()
	e.volume = clampVolume(e.conf.Volume)
	e.state = EngineState{Paused: true, Idle: true, Volume: float64(e.volume),
		Metadata: map[string]string{}}
	e.started = true
	e.wake.Broadcast()
	e.mu.Unlock()

	if err := e.ensureSink(); err != nil {
		e.mu.Lock()
		e.started = false
		e.mu.Unlock()
		e.closeLog()
		return err
	}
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
	return os.OpenFile(filepath.Join(dir, "engine.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
}

func (e *AudioEngine) closeLog() {
	e.logMu.Lock()
	if e.logFile != nil {
		_ = e.logFile.Close()
		e.logFile = nil
	}
	e.logMu.Unlock()
}

func (e *AudioEngine) logf(format string, args ...interface{}) {
	e.logMu.Lock()
	defer e.logMu.Unlock()
	if e.logFile != nil {
		fmt.Fprintf(e.logFile, "%s %s\n", time.Now().Format("15:04:05"), fmt.Sprintf(format, args...))
	}
}

func (e *AudioEngine) Stop() {
	e.mu.Lock()
	e.started = false
	e.gen++
	e.wake.Broadcast()
	e.mu.Unlock()
	e.stopDecoder()
	e.mu.Lock()
	sp := e.sink
	e.sink = nil
	e.sinkName = ""
	e.mu.Unlock()
	e.stopSink(sp)
	e.closeLog()
}

// ---------- sink ----------

func (e *AudioEngine) spawnSink() (*sinkProc, error) {
	var tried []string
	for _, c := range sinkCandidates() {
		bin, err := exec.LookPath(c.name)
		if err != nil {
			continue
		}
		cmd := exec.Command(bin, c.args...)
		cmd.Env = cleanHelperEnv()
		stdin, err := cmd.StdinPipe()
		if err != nil {
			tried = append(tried, c.name)
			continue
		}
		cmd.Stdout = nil
		if e.logFile != nil {
			cmd.Stderr = e.logFile
		}
		if err := cmd.Start(); err != nil {
			tried = append(tried, c.name)
			continue
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case <-done:
			_ = stdin.Close()
			tried = append(tried, c.name)
			continue
		case <-time.After(120 * time.Millisecond):
		}
		sp := &sinkProc{name: c.name, cmd: cmd, in: stdin, done: done,
			exited: make(chan struct{})}
		e.logf("audio sink started: %s", c.name)
		return sp, nil
	}
	if len(tried) == 0 {
		return nil, errors.New("no audio output tool found (need paplay/pacat, pw-cat or aplay)")
	}
	return nil, fmt.Errorf("audio output failed to start (%s)", strings.Join(tried, ", "))
}

func (e *AudioEngine) ensureSink() error {
	e.mu.Lock()
	if !e.started {
		e.mu.Unlock()
		return errors.New("engine stopped")
	}
	if e.sink != nil {
		e.mu.Unlock()
		return nil
	}
	e.mu.Unlock()

	sp, err := e.spawnSink()
	if err != nil {
		return err
	}
	e.mu.Lock()
	if !e.started {
		e.mu.Unlock()
		e.stopSink(sp)
		return errors.New("engine stopped")
	}
	if e.sink != nil {
		e.mu.Unlock()
		e.stopSink(sp)
		return nil
	}
	e.sink = sp
	e.sinkName = sp.name
	e.mu.Unlock()
	go e.watchSink(sp)
	return nil
}

func (e *AudioEngine) watchSink(sp *sinkProc) {
	<-sp.done
	close(sp.exited)
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.sink != sp {
		return
	}
	e.sink = nil
	if e.started && e.dec != nil {
		e.logf("audio sink exited unexpectedly: %s", sp.name)
		e.failLoadLocked(errors.New("audio output exited"))
	}
}

func (e *AudioEngine) stopSink(sp *sinkProc) {
	if sp == nil {
		return
	}
	if sp.in != nil {
		_ = sp.in.Close()
	}
	select {
	case <-sp.exited:
		return
	case <-time.After(300 * time.Millisecond):
	}
	if sp.cmd != nil && sp.cmd.Process != nil {
		_ = sp.cmd.Process.Kill()
	}
	select {
	case <-sp.exited:
	case <-time.After(time.Second):
	}
}

func (e *AudioEngine) writeSink(gen int, p []byte) error {
	e.mu.Lock()
	if !e.started || e.gen != gen {
		e.mu.Unlock()
		return errors.New("playback cancelled")
	}
	sp := e.sink
	e.mu.Unlock()
	if sp == nil || sp.in == nil {
		return errors.New("no audio output")
	}
	_, err := sp.in.Write(p)
	return err
}

// ---------- decoder ----------

func (e *AudioEngine) stopDecoder() {
	e.mu.Lock()
	e.gen++
	proc := e.dec
	done := e.decDone
	e.dec = nil
	e.decDone = nil
	e.wake.Broadcast()
	e.mu.Unlock()
	if proc != nil && proc.Process != nil {
		_ = proc.Process.Kill()
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(time.Second):
		}
	}
}

func (e *AudioEngine) startDecoder(path string, startPos float64) {
	e.stopDecoder()
	if err := e.ensureSink(); err != nil {
		e.mu.Lock()
		if e.started {
			e.failLoadLocked(err)
		}
		e.mu.Unlock()
		return
	}
	e.mu.Lock()
	if !e.started {
		e.mu.Unlock()
		return
	}
	e.gen++
	gen := e.gen
	e.basePos = startPos
	e.pos = startPos
	e.mu.Unlock()

	args := []string{"-v", "error", "-nostdin"}
	if startPos > 0.001 {
		args = append(args, "-ss", fmt.Sprintf("%.3f", startPos))
	}
	args = append(args, "-i", path, "-vn", "-sn", "-dn")
	if e.conf.Loudnorm {
		args = append(args, "-af", "loudnorm=I=-24:TP=-2:LRA=7")
	}
	args = append(args, "-f", "s16le", "-ac", strconv.Itoa(audioChannels),
		"-ar", strconv.Itoa(audioRate), "-")

	cmd := exec.Command("ffmpeg", args...)
	cmd.Env = cleanHelperEnv()
	if e.logFile != nil {
		cmd.Stderr = e.logFile
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		e.failLoad(err)
		return
	}
	if err := cmd.Start(); err != nil {
		e.failLoad(fmt.Errorf("ffmpeg start: %w", err))
		return
	}
	done := make(chan struct{})
	e.mu.Lock()
	if !e.started || e.gen != gen {
		e.mu.Unlock()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return
	}
	e.dec = cmd
	e.decDone = done
	e.mu.Unlock()
	go e.decodeLoop(gen, cmd, stdout, done)
}

// waitUnpaused blocks while playback is paused. It returns false when the
// decoder generation was cancelled. When it waited, anchor is shifted
// forward by the paused duration so pacing does not burst after resume.
func (e *AudioEngine) waitUnpaused(gen int, anchor *time.Time) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	pausedAt := time.Time{}
	for e.started && e.gen == gen && e.state.Paused {
		if pausedAt.IsZero() {
			pausedAt = time.Now()
		}
		e.wake.Wait()
	}
	ok := e.started && e.gen == gen
	if ok && !pausedAt.IsZero() && !anchor.IsZero() {
		*anchor = anchor.Add(time.Since(pausedAt))
	}
	return ok
}

// sleepUntil paces the decoder to real time and aborts early when the
// generation is cancelled.
func (e *AudioEngine) sleepUntil(gen int, deadline time.Time) bool {
	for {
		left := time.Until(deadline)
		if left <= 0 {
			return true
		}
		if left > 10*time.Millisecond {
			left = 10 * time.Millisecond
		}
		time.Sleep(left)
		e.mu.Lock()
		ok := e.started && e.gen == gen
		e.mu.Unlock()
		if !ok {
			return false
		}
	}
}

func (e *AudioEngine) decodeLoop(gen int, cmd *exec.Cmd, stdout io.ReadCloser, done chan struct{}) {
	defer close(done)
	defer stdout.Close()
	buf := make([]byte, 16384)
	const bytesPerSec = float64(audioRate * audioChannels * audioFrameSize / 2)
	var readErr error
	var written int64
	anchor := time.Now()
	for {
		if !e.waitUnpaused(gen, &anchor) {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			return
		}
		n, err := stdout.Read(buf)
		if n > 0 {
			if !e.waitUnpaused(gen, &anchor) {
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
				return
			}
			e.scalePCM(buf[:n])
			if werr := e.writeSink(gen, buf[:n]); werr != nil {
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
				e.mu.Lock()
				if e.started && e.gen == gen {
					e.dec = nil
					e.failLoadLocked(werr)
				}
				e.mu.Unlock()
				return
			}
			written += int64(n)
			deadline := anchor.Add(time.Duration(float64(written) / bytesPerSec * float64(time.Second)))
			if !e.sleepUntil(gen, deadline) {
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
				return
			}
			e.advancePos(gen, float64(n)/bytesPerSec)
		}
		if err != nil {
			readErr = err
			break
		}
	}
	werr := cmd.Wait()
	now := time.Now()
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.started || e.gen != gen {
		return
	}
	e.dec = nil
	if werr == nil && (readErr == io.EOF || readErr == nil) {
		e.maxPos = maxFloat(e.maxPos, e.pos)
		e.state.TimePos = e.pos
		e.state.EOF = true
		e.state.FileLoaded = false
		e.state.Idle = true
		e.eofAt = now
		e.progressAt = now
		e.wake.Broadcast()
		return
	}
	if werr == nil {
		werr = readErr
	}
	if werr == nil {
		werr = errors.New("decoder stopped")
	}
	e.failLoadLocked(werr)
}

func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func (e *AudioEngine) scalePCM(p []byte) {
	e.mu.Lock()
	vol := e.volume
	e.mu.Unlock()
	if vol == 100 {
		return
	}
	f := float32(vol) / 100
	for i := 0; i+1 < len(p); i += 2 {
		s := int16(binary.LittleEndian.Uint16(p[i:]))
		v := int(float32(s) * f)
		if v > 32767 {
			v = 32767
		} else if v < -32768 {
			v = -32768
		}
		binary.LittleEndian.PutUint16(p[i:], uint16(int16(v)))
	}
}

func (e *AudioEngine) advancePos(gen int, dt float64) {
	now := time.Now()
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.started || e.gen != gen {
		return
	}
	if !e.state.FileLoaded {
		e.state.FileLoaded = true
		e.state.Idle = false
		e.loadedAt = now
		e.progressAt = now
	}
	e.pos += dt
	if e.duration > 0 && e.pos > e.duration {
		e.pos = e.duration
	}
	e.state.TimePos = e.pos
	if e.pos > e.maxPos+0.05 {
		e.maxPos = e.pos
		e.progressAt = now
	}
}

func (e *AudioEngine) failLoad(err error) {
	e.mu.Lock()
	e.failLoadLocked(err)
	e.mu.Unlock()
}

func (e *AudioEngine) failLoadLocked(err error) {
	now := time.Now()
	e.loadErrAt = now
	e.eofAt = now
	e.maxPos = maxFloat(e.maxPos, e.pos)
	e.state.TimePos = e.pos
	e.state.EOF = true
	e.state.FileLoaded = false
	e.state.Idle = true
	e.state.Paused = false
	e.progressAt = now
	e.lastErrMsg = err.Error()
	e.errCount++
	e.logf("playback error: %v", err)
	e.wake.Broadcast()
}

// ---------- public engine API ----------

func probeDuration(path string) float64 {
	probe := func(entries string) float64 {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "ffprobe", "-v", "error",
			"-show_entries", entries, "-of", "default=noprint_wrappers=1:nokey=1", path)
		cmd.Env = cleanHelperEnv()
		out, err := cmd.Output()
		if err != nil {
			return 0
		}
		for _, line := range strings.Fields(string(out)) {
			d, err := strconv.ParseFloat(line, 64)
			if err == nil && d > 0 {
				return d
			}
		}
		return 0
	}
	if d := probe("format=duration"); d > 0 {
		return d
	}
	return probe("stream=duration")
}

func (e *AudioEngine) loadFresh(url string) {
	e.stopDecoder()
	dur := probeDuration(url)
	e.mu.Lock()
	if !e.started {
		e.mu.Unlock()
		return
	}
	now := time.Now()
	e.lastURL = url
	e.duration = dur
	e.basePos = 0
	e.pos = 0
	e.state = EngineState{
		Path:     url,
		TimePos:  0,
		Duration: dur,
		Paused:   false,
		Volume:   float64(e.volume),
		Metadata: map[string]string{},
		Idle:     false,
	}
	e.loadAt = now
	e.loadedAt = time.Time{}
	e.progressAt = now
	e.eofAt = time.Time{}
	e.loadErrAt = time.Time{}
	e.maxPos = 0
	e.wake.Broadcast()
	e.mu.Unlock()
	e.startDecoder(url, 0)
}

func (e *AudioEngine) Load(url string) map[string]interface{} {
	if url == "" {
		return nil
	}
	e.loadFresh(url)
	return map[string]interface{}{"error": "success"}
}

func (e *AudioEngine) ReloadCurrent() map[string]interface{} {
	e.mu.Lock()
	url := e.lastURL
	started := e.started
	e.mu.Unlock()
	if !started || url == "" {
		return nil
	}
	e.loadFresh(url)
	return map[string]interface{}{"error": "success"}
}

func (e *AudioEngine) TogglePause() map[string]interface{} {
	e.mu.Lock()
	if !e.started {
		e.mu.Unlock()
		return nil
	}
	e.state.Paused = !e.state.Paused
	e.wake.Broadcast()
	e.mu.Unlock()
	return map[string]interface{}{"error": "success"}
}

func (e *AudioEngine) seekTo(target float64) map[string]interface{} {
	e.mu.Lock()
	if !e.started || e.state.Idle || e.lastURL == "" {
		e.mu.Unlock()
		return nil
	}
	if target < 0 {
		target = 0
	}
	if e.duration > 0 {
		lim := e.duration - 0.05
		if lim < 0 {
			lim = 0
		}
		if target > lim {
			target = lim
		}
	}
	e.pos = target
	e.basePos = target
	e.state.TimePos = target
	if target > e.maxPos {
		e.maxPos = target
	}
	e.eofAt = time.Time{}
	e.state.EOF = false
	e.progressAt = time.Now()
	url := e.lastURL
	e.wake.Broadcast()
	e.mu.Unlock()
	e.startDecoder(url, target)
	return map[string]interface{}{"error": "success"}
}

func (e *AudioEngine) Seek(delta float64) map[string]interface{} {
	e.mu.Lock()
	if !e.started || e.state.Idle {
		e.mu.Unlock()
		return nil
	}
	target := e.pos + delta
	e.mu.Unlock()
	return e.seekTo(target)
}

func (e *AudioEngine) SeekAbs(sec float64) map[string]interface{} {
	return e.seekTo(sec)
}

func (e *AudioEngine) SetVolume(v int) map[string]interface{} {
	v = clampVolume(v)
	e.mu.Lock()
	e.volume = v
	e.state.Volume = float64(v)
	e.mu.Unlock()
	return map[string]interface{}{"error": "success"}
}

func (e *AudioEngine) StopPlayback() map[string]interface{} {
	e.stopDecoder()
	e.mu.Lock()
	e.loadAt = time.Time{}
	e.loadedAt = time.Time{}
	e.loadErrAt = time.Time{}
	e.eofAt = time.Time{}
	e.maxPos = 0
	e.pos = 0
	e.basePos = 0
	e.lastURL = ""
	e.state = EngineState{
		Paused:   true,
		Idle:     true,
		Volume:   float64(e.volume),
		Metadata: map[string]string{},
	}
	e.wake.Broadcast()
	e.mu.Unlock()
	return map[string]interface{}{"error": "success"}
}

func (e *AudioEngine) Next() map[string]interface{} {
	return nil
}

func (e *AudioEngine) Prev() map[string]interface{} {
	return nil
}

func (e *AudioEngine) GetPlaylist() []MpdEntry {
	return nil
}

func (e *AudioEngine) Command(timeout time.Duration, args ...interface{}) map[string]interface{} {
	_ = timeout
	if len(args) == 0 {
		return nil
	}
	name, _ := args[0].(string)
	switch name {
	case "set_property":
		if len(args) >= 3 {
			prop, _ := args[1].(string)
			switch prop {
			case "volume":
				switch v := args[2].(type) {
				case int:
					return e.SetVolume(v)
				case float64:
					return e.SetVolume(int(v + 0.5))
				case string:
					if n, err := strconv.Atoi(v); err == nil {
						return e.SetVolume(n)
					}
				}
			}
		}
	case "stop":
		return e.StopPlayback()
	case "cycle":
		if len(args) >= 2 && args[1] == "pause" {
			return e.TogglePause()
		}
	case "seek":
		if len(args) >= 3 {
			if d, ok := args[1].(float64); ok {
				if mode, _ := args[2].(string); mode == "relative" {
					return e.Seek(d)
				}
				return e.SeekAbs(d)
			}
		}
	case "get_property":
		if len(args) >= 2 && args[1] == "playlist" {
			return map[string]interface{}{"data": []interface{}{}, "error": "success"}
		}
	}
	return map[string]interface{}{"error": "success"}
}

// RetryReason mirrors the build-3 watchdog: load error / load timeout /
// stall / instant end.
func (e *AudioEngine) RetryReason(now time.Time) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	st := e.state
	if !e.started || st.Paused {
		return ""
	}
	if !e.loadErrAt.IsZero() && !e.loadAt.IsZero() && !e.loadErrAt.Before(e.loadAt) {
		return "load error"
	}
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

func (e *AudioEngine) LoadTimes() (loadAt, eofAt time.Time, maxPos float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.loadAt, e.eofAt, e.maxPos
}
