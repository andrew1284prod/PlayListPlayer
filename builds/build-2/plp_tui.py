#!/usr/bin/env python3
"""PlaylistPlayer build-2: own curses TUI player (mpv + yt-dlp inside).

No tmux, no cava, no tkinter: one process, mpv over its IPC socket,
audio visualizer from the pulse/pipewire monitor (parec/ffmpeg),
a spinning vinyl record, settings menu in the same TUI.
Stdlib only. Optional numpy speeds up the FFT, not required.
"""
import argparse
import getpass
import json
import locale
import math
import os
import re
import shutil
import socket
import struct
import subprocess
import sys
import threading
import time
import urllib.request

BUILD_NAME = "build-2"
VERSION = "2.0.0"
APP_DIR = os.path.dirname(os.path.realpath(__file__))
GITHUB_RAW = "https://github.com/andrew1284prod/PlayListPlayer/raw/refs/heads/main/builds/build-2/"
UPDATE_FILES = ["plp_tui.py", "install.py", "version.json"]


# ---------------- config ----------------

def _config_path(name):
    xdg = os.environ.get("XDG_CONFIG_HOME") or os.path.expanduser("~/.config")
    path = os.path.join(xdg, "playlistplayer", name)
    legacy = os.path.join(APP_DIR, "configs", name)
    if not os.path.exists(path) and os.path.exists(legacy):
        return legacy
    return path


CONFIG_PATH = _config_path("config.json")
CUSTOM_PATH = _config_path("custom.json")


def _sys_lang():
    try:
        lang = locale.getlocale()[0]
        return lang[:2] if lang and lang[:2] in ("ru", "en") else "en"
    except Exception:
        return "en"


QUALITY_MAP = {"Best": "bestaudio", "Balanced": "bestaudio[abr<=192]", "Potato": "worstaudio"}
QUALITY_FORMATS = list(QUALITY_MAP.values())
THEME_NAMES = ["catppuccin", "matrix", "amber", "crimson", "ocean", "mono"]
VIZ_STYLES = ["bars", "segments"]
NBANDS = 24

# Fixed vs build-1: prefetch/gapless default OFF (they clustered the
# intermittent googlevideo 403s at track transitions, see bugreports).
DEFAULT_CONFIG = {
    "lang": _sys_lang(),
    "playlist_url": "",
    "volume": 70,
    "ytdl_format": "bestaudio",
    "shuffle": True,
    "loop": True,
    "prefetch": False,
    "gapless": False,
    "loudnorm": True,
    "allow_notifications": True,
    "theme": "catppuccin",
    "viz_style": "bars",
    "spin_speed": 1.0,
    "socket_path": "",
    "mpv_extra_args": [],
}
BOOL_KEYS = ["shuffle", "loop", "prefetch", "gapless", "loudnorm", "allow_notifications"]


def _valid_hex(value, fallback):
    return value if isinstance(value, str) and re.fullmatch(r"#[0-9a-fA-F]{6}", value) else fallback


def load_custom_colors():
    try:
        with open(CUSTOM_PATH) as f:
            c = json.load(f)
        if isinstance(c, dict):
            c1 = _valid_hex(c.get("color1"), None)
            c2 = _valid_hex(c.get("color2"), None)
            if c1 and c2:
                return c1, c2
    except Exception:
        pass
    return None


def load_config():
    conf = dict(DEFAULT_CONFIG)
    try:
        with open(CONFIG_PATH) as f:
            data = json.load(f)
        if isinstance(data, dict):
            conf.update(data)
    except Exception:
        pass
    if conf.get("lang") not in ("ru", "en"):
        conf["lang"] = _sys_lang()
    try:
        conf["volume"] = max(0, min(130, int(conf.get("volume", 70))))
    except Exception:
        conf["volume"] = 70
    for k in BOOL_KEYS:
        conf[k] = bool(conf.get(k, DEFAULT_CONFIG[k]))
    if not isinstance(conf.get("ytdl_format"), str) or not conf["ytdl_format"]:
        conf["ytdl_format"] = "bestaudio"
    if not isinstance(conf.get("playlist_url"), str):
        conf["playlist_url"] = ""
    themes = THEME_NAMES + (["legacy"] if load_custom_colors() else [])
    if conf.get("theme") not in themes:
        conf["theme"] = "catppuccin"
    if conf.get("viz_style") not in VIZ_STYLES:
        conf["viz_style"] = "bars"
    try:
        conf["spin_speed"] = max(0.0, min(3.0, float(conf.get("spin_speed", 1.0))))
    except Exception:
        conf["spin_speed"] = 1.0
    if not isinstance(conf.get("socket_path"), str):
        conf["socket_path"] = ""
    if not isinstance(conf.get("mpv_extra_args"), list):
        conf["mpv_extra_args"] = []
    return conf


def save_config(conf):
    os.makedirs(os.path.dirname(CONFIG_PATH), exist_ok=True)
    with open(CONFIG_PATH, "w") as f:
        json.dump(conf, f, indent=4)
    return CONFIG_PATH


def socket_path_for(conf):
    env = os.environ.get("PLP_SOCKET_PATH")
    if env:
        return env
    if conf.get("socket_path"):
        return conf["socket_path"]
    user = "".join(c if c.isalnum() or c in "_.-" else "_" for c in getpass.getuser())
    return f"/tmp/mpv-socket-{user}"


def normalize_url(text):
    m = re.search(r"list=([A-Za-z0-9_-]+)", text or "")
    return f"https://www.youtube.com/playlist?list={m.group(1)}" if m else (text or "").strip()


# ---------------- themes ----------------

THEMES = {
    "catppuccin": {"bg": "#11111b", "fg": "#cdd6f4", "muted": "#7f849c", "accent": "#89b4fa",
                   "accent2": "#f38ba8", "warn": "#f9e2af", "record": "#181825", "label": "#313244"},
    "matrix": {"bg": "#02120a", "fg": "#a6f4c5", "muted": "#3f7d5a", "accent": "#00e676",
               "accent2": "#00b0ff", "warn": "#ffee58", "record": "#03150d", "label": "#0a3d24"},
    "amber": {"bg": "#140d02", "fg": "#ffd98a", "muted": "#9a7b3f", "accent": "#ffb300",
              "accent2": "#ff7043", "warn": "#ffecb3", "record": "#1d1403", "label": "#6d4c00"},
    "crimson": {"bg": "#160409", "fg": "#ffc9d1", "muted": "#8d5560", "accent": "#ff2d55",
                "accent2": "#ff9500", "warn": "#ffe082", "record": "#1f0a12", "label": "#5c1224"},
    "ocean": {"bg": "#02141c", "fg": "#b3e5fc", "muted": "#527f95", "accent": "#00bcd4",
              "accent2": "#69f0ae", "warn": "#ffea00", "record": "#03212e", "label": "#0b4a5e"},
    "mono": {"bg": "#0a0a0a", "fg": "#e5e5e5", "muted": "#8a8a8a", "accent": "#ffffff",
             "accent2": "#9e9e9e", "warn": "#e0e0e0", "record": "#141414", "label": "#2b2b2b"},
}


def theme_colors(name):
    if name == "legacy":
        custom = load_custom_colors()
        if custom:
            c1, c2 = custom
            return {"bg": c1, "fg": "#e8e8e8", "muted": "#9a9ab0", "accent": "#8ab4f8",
                    "accent2": c2, "warn": "#f9e2af", "record": c1, "label": c2}
    return dict(THEMES.get(name, THEMES["catppuccin"]))


def _hex_rgb(h):
    return tuple(int(h[i:i + 2], 16) for i in (1, 3, 5))


def _mix(h1, h2, f):
    a, b = _hex_rgb(h1), _hex_rgb(h2)
    return "#%02x%02x%02x" % tuple(round(x + (y - x) * f) for x, y in zip(a, b))


# ---------------- strings ----------------

STRINGS = {
    "ru": {
        "now_playing": "Сейчас играет", "paused": "Пауза", "loading": "Загрузка",
        "engine": "Движок", "viz": "Визуалайзер", "volume": "Громкость",
        "playlist": "Плейлист", "track": "Трек", "artist": "Артист", "album": "Альбом",
        "hints": "SPACE пауза  n/p следующий/пред.  ←/→ -10s/+10s  ↑/↓ громкость  s настройки  h помощь  ,/. крутить диск  r перезагрузка  q выход",
        "settings": "Настройки (build-2)", "back": "Назад к плееру",
        "url": "Ссылка плейлиста (YouTube или файл)", "quality": "Качество аудио",
        "shuffle": "Случайный порядок", "loop": "Повтор плейлиста",
        "prefetch": "Предзагрузка (может давать 403)", "gapless": "Без пауз между треками (может давать 403)",
        "loudnorm": "Нормализация звука", "notifications": "Уведомления",
        "theme": "Тема оформления", "viz_style": "Стиль визуалайзера", "spin": "Скорость вращения диска",
        "language": "Язык", "reset": "Сбросить настройки по умолчанию",
        "saved": "Сохранено", "url_saved": "Ссылка сохранена", "edit_hint": "Enter подтвердить, Esc отмена",
        "title": "PlaylistPlayer — build-2", "too_small": "Терминал слишком мал (минимум 80x24)",
        "on": "вкл", "off": "выкл", "retrying": "Ошибка отрезка, повтор со свежей ссылкой",
        "state_play": "Играет", "state_pause": "Пауза", "state_load": "Загрузка",
        "apply_restart": "Применится после рестарта движка",
    },
    "en": {
        "now_playing": "Now playing", "paused": "Paused", "loading": "Loading",
        "engine": "Engine", "viz": "Visualizer", "volume": "Volume",
        "playlist": "Playlist", "track": "Track", "artist": "Artist", "album": "Album",
        "hints": "SPACE pause  n/p next/prev  L/R -10s/+10s  U/D volume  s settings  h help  ,/. spin record  r reload  q quit",
        "settings": "Settings (build-2)", "back": "Back to player",
        "url": "Playlist URL (YouTube or file)", "quality": "Audio quality",
        "shuffle": "Shuffle", "loop": "Loop playlist",
        "prefetch": "Prefetch (may cause 403)", "gapless": "Gapless (may cause 403)",
        "loudnorm": "Loudness normalization", "notifications": "Notifications",
        "theme": "Color theme", "viz_style": "Visualizer style", "spin": "Record spin speed",
        "language": "Language", "reset": "Reset defaults",
        "saved": "Saved", "url_saved": "URL saved", "edit_hint": "Enter confirm, Esc cancel",
        "title": "PlaylistPlayer — build-2", "too_small": "Terminal too small (min 80x24)",
        "on": "on", "off": "off", "retrying": "Segment error, retrying with a fresh stream",
        "state_play": "Playing", "state_pause": "Paused", "state_load": "Loading",
        "apply_restart": "Applies after engine restart",
    },
}


def fmt_time(sec):
    try:
        sec = max(0, int(sec))
    except Exception:
        return "--:--"
    h, sec = divmod(sec, 3600)
    m, s = divmod(sec, 60)
    return f"{h}:{m:02d}:{s:02d}" if h else f"{m:02d}:{s:02d}"


# ---------------- mpv engine ----------------

class EngineState:
    def __init__(self):
        self.title = ""
        self.path = ""
        self.time_pos = 0.0
        self.duration = 0.0
        self.paused = True
        self.volume = 70.0
        self.playlist_pos = None
        self.playlist_count = 0
        self.metadata = {}
        self.file_loaded = False
        self.eof = False
        self.idle = True


class MpvEngine:
    def __init__(self, conf):
        self.conf = conf
        self.sock_path = socket_path_for(conf)
        self.proc = None
        self.sock = None
        self._rf = None
        self._lock = threading.Lock()
        self._futures = {}
        self._req_id = 0
        self._reader = None
        self.state = EngineState()
        self.started = False
        self.last_url = ""
        self.load_at = 0.0
        self.file_loaded_at = 0.0
        self.last_progress_at = 0.0
        self.max_pos = 0.0
        self.eof_at = 0.0
        self._log_f = None

    # -- lifecycle --
    def _check_existing(self):
        if not os.path.exists(self.sock_path):
            return False
        s = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        s.settimeout(0.5)
        try:
            s.connect(self.sock_path)
            s.sendall(b'{"command":["get_property","mpv-version"],"request_id":1}\n')
            data = s.recv(4096)
            return b'"data"' in data or b'"error"' in data
        except Exception:
            return False
        finally:
            try:
                s.close()
            except Exception:
                pass

    def start(self, url):
        if self._check_existing():
            raise RuntimeError(f"mpv socket already in use: {self.sock_path} "
                               "(another player running? set socket_path in settings)")
        try:
            os.unlink(self.sock_path)
        except FileNotFoundError:
            pass
        argv = ["mpv", "--no-video", f"--input-ipc-server={self.sock_path}",
                f"--volume={self.conf.get('volume', 70)}",
                f"--ytdl-format={self.conf.get('ytdl_format', 'bestaudio')}",
                "--term-osd-bar=no", "--really-quiet"]
        if self.conf.get("shuffle"):
            argv.append("--shuffle")
        if self.conf.get("loop"):
            argv.append("--loop-playlist=inf")
        if self.conf.get("prefetch"):
            argv.append("--prefetch-playlist=yes")
        if self.conf.get("gapless"):
            argv.append("--gapless-audio=yes")
        if self.conf.get("loudnorm"):
            argv.append("--af=loudnorm")
        for extra in self.conf.get("mpv_extra_args") or []:
            argv.append(str(extra))
        argv.append("--idle=yes")
        try:
            cache = os.path.expanduser("~/.cache/playlistplayer")
            os.makedirs(cache, exist_ok=True)
            self._log_f = open(os.path.join(cache, "mpv.log"), "ab")
            stderr = self._log_f
        except Exception:
            stderr = subprocess.DEVNULL
        self.proc = subprocess.Popen(argv, stdin=subprocess.DEVNULL,
                                     stdout=subprocess.DEVNULL, stderr=stderr)
        deadline = time.monotonic() + 8
        while time.monotonic() < deadline:
            if self.proc.poll() is not None:
                raise RuntimeError(f"mpv exited early with code {self.proc.returncode} (see ~/.cache/playlistplayer/mpv.log)")
            try:
                self.sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
                self.sock.connect(self.sock_path)
                break
            except Exception:
                try:
                    self.sock.close()
                except Exception:
                    pass
                self.sock = None
                time.sleep(0.1)
        if self.sock is None:
            raise RuntimeError("could not connect to mpv IPC socket")
        self._rf = self.sock.makefile("rb", buffering=0)
        self._reader = threading.Thread(target=self._read_loop, daemon=True)
        self._reader.start()
        for oid, prop in enumerate(["time-pos", "duration", "pause", "media-title", "path",
                                     "playlist-pos", "playlist-count", "volume", "metadata",
                                     "eof-reached", "idle-active"], start=1):
            self.command("observe_property", oid, prop, timeout=2)
        self.started = True
        if url:
            self.load(url)
        return self

    def stop(self):
        try:
            if self.started:
                self.command("quit", timeout=1)
        except Exception:
            pass
        try:
            if self.proc and self.proc.poll() is None:
                self.proc.terminate()
                try:
                    self.proc.wait(timeout=3)
                except Exception:
                    self.proc.kill()
        except Exception:
            pass
        for closer in (self._rf, self.sock):
            try:
                if closer:
                    closer.close()
            except Exception:
                pass
        if self._log_f:
            try:
                self._log_f.close()
            except Exception:
                pass
        try:
            os.unlink(self.sock_path)
        except Exception:
            pass
        self.started = False

    # -- IPC --
    def _read_loop(self):
        try:
            for raw in self._rf:
                if not raw:
                    break
                try:
                    msg = json.loads(raw)
                except Exception:
                    continue
                rid = msg.get("request_id")
                if rid is not None:
                    with self._lock:
                        fut = self._futures.pop(rid, None)
                    if fut:
                        fut["result"] = msg
                        fut["event"].set()
                    continue
                self._handle_event(msg)
        except Exception:
            pass

    def _handle_event(self, msg):
        ev = msg.get("event")
        now = time.monotonic()
        st = self.state
        if ev == "start-file":
            st.file_loaded = False
            st.eof = False
            st.time_pos = 0.0
            self.load_at = now
            self.file_loaded_at = 0.0
            self.last_progress_at = now
            self.max_pos = 0.0
            self.eof_at = 0.0
        elif ev == "file-loaded":
            st.file_loaded = True
            self.file_loaded_at = now
            self.last_progress_at = now
        elif ev == "eof-reached":
            if msg.get("reason") == "eof" or msg.get("error") is None:
                st.eof = True
                self.eof_at = now
        elif ev == "property-change":
            name, value = msg.get("name"), msg.get("data")
            if name == "time-pos" and isinstance(value, (int, float)):
                if value > self.max_pos + 0.05:
                    self.max_pos = float(value)
                    self.last_progress_at = now
                st.time_pos = float(value)
            elif name == "duration" and isinstance(value, (int, float)):
                st.duration = float(value)
            elif name == "pause":
                st.paused = bool(value)
            elif name == "media-title":
                st.title = value or ""
            elif name == "path":
                st.path = value or ""
            elif name == "playlist-pos":
                st.playlist_pos = int(value) if isinstance(value, int) else None
            elif name == "playlist-count":
                st.playlist_count = int(value) if isinstance(value, int) else 0
            elif name == "volume" and isinstance(value, (int, float)):
                st.volume = float(value)
            elif name == "metadata":
                st.metadata = value if isinstance(value, dict) else {}
            elif name == "eof-reached":
                st.eof = bool(value)
                if value:
                    self.eof_at = now
            elif name == "idle-active":
                st.idle = bool(value)

    def command(self, *args, timeout=5):
        if not self.started and self.sock is None:
            return None
        with self._lock:
            self._req_id += 1
            rid = self._req_id
            fut = {"event": threading.Event(), "result": None}
            self._futures[rid] = fut
        payload = json.dumps({"command": list(args), "request_id": rid}) + "\n"
        try:
            self.sock.sendall(payload.encode())
        except Exception:
            with self._lock:
                self._futures.pop(rid, None)
            return None
        if fut["event"].wait(timeout):
            return fut["result"]
        with self._lock:
            self._futures.pop(rid, None)
        return None

    # -- controls --
    def _mark_load(self):
        now = time.monotonic()
        self.load_at = now
        self.file_loaded_at = 0.0
        self.last_progress_at = now
        self.max_pos = 0.0
        self.eof_at = 0.0
        self.state.eof = False

    def load(self, url):
        self.last_url = url
        self._mark_load()
        return self.command("loadfile", url, "replace", timeout=10)

    def reload_current(self):
        self._mark_load()
        st = self.state
        if st.playlist_count > 1 and st.playlist_pos is not None:
            return self.command("playlist-play-index", st.playlist_pos, timeout=10)
        if self.last_url:
            return self.command("loadfile", self.last_url, "replace", timeout=10)
        return None

    def toggle_pause(self):
        return self.command("cycle", "pause", timeout=2)

    def set_pause(self, paused):
        return self.command("set_property", "pause", "yes" if paused else "no", timeout=2)

    def next(self):
        self._mark_load()
        return self.command("playlist-next", timeout=5)

    def prev(self):
        self._mark_load()
        return self.command("playlist-prev", timeout=5)

    def seek(self, delta):
        return self.command("seek", delta, "relative", timeout=2)

    def set_volume(self, volume):
        return self.command("set_property", "volume", max(0, min(130, int(volume))), timeout=2)

    # -- retry decision (the build-1 403 fix) --
    def retry_reason(self, now=None):
        now = time.monotonic() if now is None else now
        st = self.state
        if not self.started or st.paused or st.idle:
            return None
        if self.load_at and not self.file_loaded_at and now - self.load_at > 30:
            return "load timeout"
        if self.file_loaded_at and now - self.last_progress_at > 10 and self.max_pos > 0:
            return "stall"
        if st.eof and self.eof_at and st.duration > 10 and self.max_pos < 3.0:
            return "instant end"
        return None


# ---------------- visualizer ----------------

SR = 22050
CHUNK = 1024
BAND_EDGES = [50 * (10000 / 50) ** (i / NBANDS) for i in range(NBANDS + 1)]


def compute_bands(samples):
    """samples: list[float] in [-1,1], len CHUNK. Returns NBANDS levels 0..1."""
    n = len(samples)
    if n == 0:
        return [0.0] * NBANDS
    try:
        import numpy as np
        win = np.hanning(n)
        spec = np.abs(np.fft.rfft(np.asarray(samples) * win))
        freqs = np.fft.rfftfreq(n, 1.0 / SR)
        out = []
        for i in range(NBANDS):
            lo, hi = BAND_EDGES[i], BAND_EDGES[i + 1]
            sel = spec[(freqs >= lo) & (freqs < hi)]
            mag = float(sel.mean()) if len(sel) else 0.0
            out.append(max(0.0, min(1.0, mag / (n * 0.06))))
        return out
    except Exception:
        pass
    # Goertzel fallback, Hann window
    windowed = [s * (0.5 - 0.5 * math.cos(2 * math.pi * i / max(1, n - 1))) for i, s in enumerate(samples)]
    out = []
    for i in range(NBANDS):
        f = math.sqrt(BAND_EDGES[i] * BAND_EDGES[i + 1])
        w = 2 * math.pi * f / SR
        coeff = 2 * math.cos(w)
        s0 = s1 = s2 = 0.0
        for x in windowed:
            s0 = x + coeff * s1 - s2
            s2, s1 = s1, s0
        mag = math.sqrt(max(0.0, s1 * s1 + s2 * s2 - coeff * s1 * s2))
        out.append(max(0.0, min(1.0, mag / (n * 0.18))))
    return out


class Visualizer:
    def __init__(self):
        self.levels = [0.0] * NBANDS
        self._demo = [0.0] * NBANDS
        self.source = "demo"
        self.proc = None
        self._stop = threading.Event()
        self._thread = None
        self._last_frame = 0.0
        self._lock = threading.Lock()

    def start(self):
        cmds = []
        if shutil.which("parec"):
            cmds.append((["parec", "-d", "@DEFAULT_MONITOR@", "--format=s16le",
                          f"--rate={SR}", "--channels=1"], "parec"))
        if shutil.which("ffmpeg"):
            cmds.append((["ffmpeg", "-v", "error", "-f", "pulse", "-i", "@DEFAULT_MONITOR@",
                          "-ac", "1", "-ar", str(SR), "-f", "s16le", "-"], "ffmpeg/pulse"))
        for argv, name in cmds:
            try:
                self.proc = subprocess.Popen(argv, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
                self.source = name
                self._thread = threading.Thread(target=self._capture, daemon=True)
                self._thread.start()
                return self
            except Exception:
                self.proc = None
        self.source = "demo"
        return self

    def _capture(self):
        stream = self.proc.stdout
        need = CHUNK * 2
        while not self._stop.is_set():
            data = b""
            try:
                while len(data) < need:
                    chunk = stream.read(need - len(data))
                    if not chunk:
                        break
                    data += chunk
            except Exception:
                break
            if len(data) < need:
                break
            samples = [v / 32768.0 for v in struct.unpack(f"<{CHUNK}h", data[:need])]
            levels = compute_bands(samples)
            with self._lock:
                self.levels = levels
                self._last_frame = time.monotonic()
        if self.proc and self.proc.poll() is not None:
            self.source = "demo"

    def get_levels(self, playing):
        now = time.monotonic()
        if self.source != "demo" and now - self._last_frame < 2.0:
            with self._lock:
                return list(self.levels), self.source
        # demo fallback: beat-ish synthetic motion
        if not playing:
            self._demo = [v * 0.85 for v in self._demo]
            return list(self._demo), "demo"
        beat = math.exp(-((now % 0.5) / 0.09))
        out = []
        for i in range(NBANDS):
            target = 0.22 + 0.18 * math.sin(now * 2.1 + i * 0.65) ** 2 + 0.35 * beat * math.exp(-i / 9.0) \
                + 0.12 * math.sin(now * 7.3 + i * 1.7)
            target = max(0.03, min(1.0, target))
            self._demo[i] += (target - self._demo[i]) * 0.35
            out.append(self._demo[i])
        return out, "demo"

    def stop(self):
        self._stop.set()
        if self.proc:
            try:
                self.proc.terminate()
            except Exception:
                pass


# ---------------- vinyl record ----------------

PAIR_NORMAL, PAIR_MUTED, PAIR_ACCENT, PAIR_ACCENT2, PAIR_WARN = 1, 2, 3, 4, 5
PAIR_REC_DARK, PAIR_REC_LIGHT, PAIR_REC_LABEL, PAIR_LABEL_TEXT, PAIR_SELECT, PAIR_ERR = 6, 7, 8, 9, 10, 11


def render_record(width, height, angle, label="PLP"):
    """Rows of (char, pair) for a disc filling width x height terminal cells."""
    if width < 8 or height < 5:
        return []
    cx, cy = (width - 1) / 2.0, (height - 1) / 2.0
    ry = min(height / 2.0 - 0.5, width / 4.0 - 0.5)
    rx = ry * 2.0
    label_text_row = int(round(cy + ry * 0.18))
    text_x0 = int(round(cx - len(label) / 2.0))
    rows = []
    for y in range(height):
        row = []
        for x in range(width):
            dx, dy = (x - cx) / rx, (y - cy) / ry
            r2 = dx * dx + dy * dy
            if r2 > 1.0:
                row.append((" ", PAIR_NORMAL))
                continue
            r = math.sqrt(r2)
            ang = math.atan2(dy, dx)
            diff = (ang - angle) % (2 * math.pi)
            if r < 0.06:
                row.append(("○", PAIR_MUTED))
            elif r < 0.33:
                if y == label_text_row and text_x0 <= x < text_x0 + len(label):
                    row.append((label[x - text_x0], PAIR_LABEL_TEXT))
                elif abs(r - 0.30) < 0.05 and diff < 0.35:
                    row.append(("●", PAIR_ACCENT2))
                else:
                    row.append(("█", PAIR_REC_LABEL))
            elif r > 0.965:
                row.append(("█", PAIR_ACCENT2 if diff < 0.22 else PAIR_REC_LIGHT))
            elif diff < 0.45 or diff > 2 * math.pi - 0.45:
                row.append(("█", PAIR_REC_LIGHT))
            else:
                row.append(("█", PAIR_REC_DARK if int(r * 30) % 2 == 0 else PAIR_REC_LIGHT))
        rows.append(row)
    return rows


def angle_delta(a1, a2):
    d = (a2 - a1) % (2 * math.pi)
    return d - 2 * math.pi if d > math.pi else d


def pointer_angle(x, y, cx, cy, rx, ry):
    return math.atan2((y - cy) / max(ry, 0.001), (x - cx) / max(rx, 0.001))


# ---------------- TUI ----------------

import curses  # noqa: E402  (lazy feel: check/update do not need a tty, import is cheap)

PAIR_DEFS = [
    (PAIR_NORMAL, "fg", "bg"), (PAIR_MUTED, "muted", "bg"), (PAIR_ACCENT, "accent", "bg"),
    (PAIR_ACCENT2, "accent2", "bg"), (PAIR_WARN, "warn", "bg"),
    (PAIR_REC_DARK, "record", "bg"), (PAIR_REC_LIGHT, "record_light", "bg"),
    (PAIR_REC_LABEL, "label", "bg"), (PAIR_LABEL_TEXT, "fg", "label"),
    (PAIR_SELECT, "bg", "accent"), (PAIR_ERR, "err", "bg"),
]


def _rgb1000(hex_color):
    return tuple(v * 1000 // 255 for v in _hex_rgb(hex_color))


class App:
    def __init__(self, conf, initial_url=None, start_settings=False):
        self.conf = conf
        self.lang = conf.get("lang", "en")
        self.initial_url = initial_url or conf.get("playlist_url", "")
        self.screen = "settings" if start_settings else "player"
        self.engine = None
        self.engine_error = ""
        self.viz = Visualizer()
        self.angle = 0.7
        self.status_msg = ""
        self.status_until = 0.0
        self.attempts = {}
        self.last_title = ""
        self.smoothed = [0.0] * NBANDS
        self.peaks = [0.0] * NBANDS
        self.record_bbox = None
        self.dragging = None
        self.settings_index = 0
        self.editing_url = False
        self.url_buffer = ""
        self.show_help = False
        self._last_tick = time.monotonic()

    def t(self, key):
        return STRINGS[self.lang].get(key, STRINGS["en"].get(key, key))

    # ---- theming ----
    def setup_theme(self):
        colors = theme_colors(self.conf.get("theme", "catppuccin"))
        colors["record_light"] = _mix(colors["record"], "#ffffff", 0.38)
        colors["err"] = "#ff5252"
        curses.start_color()
        try:
            curses.use_default_colors()
        except Exception:
            pass
        # richer accents than default bg under blocks
        if curses.can_change_color() and curses.COLORS >= 27:
            slots = {}
            for i, name in enumerate(["bg", "fg", "muted", "accent", "accent2", "warn",
                                      "record", "record_light", "label", "err"]):
                slots[name] = 16 + i
                try:
                    curses.init_color(slots[name], *_rgb1000(colors[name]))
                except Exception:
                    slots[name] = curses.COLOR_WHITE
            for pair, fg_name, bg_name in PAIR_DEFS:
                curses.init_pair(pair, slots[fg_name], slots[bg_name])
        else:
            fb = {"bg": curses.COLOR_BLACK, "fg": curses.COLOR_WHITE, "muted": curses.COLOR_WHITE,
                  "accent": curses.COLOR_CYAN, "accent2": curses.COLOR_MAGENTA, "warn": curses.COLOR_YELLOW,
                  "record": curses.COLOR_BLUE, "record_light": curses.COLOR_CYAN,
                  "label": curses.COLOR_CYAN, "err": curses.COLOR_RED}
            for pair, fg_name, bg_name in PAIR_DEFS:
                curses.init_pair(pair, fb[fg_name], fb[bg_name])

    # ---- small helpers ----
    def set_status(self, msg, seconds=4):
        self.status_msg = msg
        self.status_until = time.monotonic() + seconds

    def save(self, msg_key="saved"):
        save_config(self.conf)
        self.set_status(self.t(msg_key))

    @staticmethod
    def add(win, y, x, text, attr=0):
        if y < 0 or x < 0:
            return
        try:
            win.addstr(y, x, text, attr)
        except Exception:
            pass

    def clip(self, text, width):
        text = str(text)
        return text if len(text) <= width else text[:max(0, width - 1)] + "…"

    # ---- engine glue ----
    def ensure_engine(self):
        if self.engine and self.engine.started:
            return True
        if self.engine_error:
            return False
        try:
            self.engine = MpvEngine(self.conf)
            self.engine.start(self.initial_url)
            self.viz.start()
            return True
        except Exception as e:
            self.engine_error = str(e)
            return False

    def check_watchdog(self):
        if not self.engine or not self.engine.started:
            return
        reason = self.engine.retry_reason()
        if not reason:
            return
        st = self.engine.state
        key = (st.playlist_pos, st.path)
        n = self.attempts.get(key, 0)
        if n >= 2:
            self.set_status(f"{reason}: giving up, next track", 5)
            self.attempts.pop(key, None)
            self.engine.next()
            return
        self.attempts[key] = n + 1
        self.set_status(f"{self.t('retrying')} ({n + 1}/2): {reason}", 5)
        self.engine.reload_current()

    def notify(self, title):
        if not self.conf.get("allow_notifications") or not title or title == self.last_title:
            return
        self.last_title = title
        if shutil.which("notify-send"):
            try:
                subprocess.Popen(["notify-send", "-i", "audio-speakers", "Playlist Player",
                                  f"{self.t('state_play')}: {title}"], stdout=subprocess.DEVNULL,
                                 stderr=subprocess.DEVNULL)
            except Exception:
                pass

    # ---- drawing ----
    def draw_player(self, win):
        h, w = win.getmaxyx()
        win.erase()
        if self.engine_error:
            self.add(win, h // 2 - 2, 2, self.clip(self.engine_error, w - 4), curses.color_pair(PAIR_ERR))
            self.add(win, h // 2, 2, "q — quit", curses.color_pair(PAIR_MUTED))
            return
        st = self.engine.state if self.engine else EngineState()
        playing = self.engine and self.engine.started and not st.paused and st.file_loaded
        # header
        self.add(win, 0, 2, f"{self.t('title')}  v{VERSION} ({BUILD_NAME})", curses.color_pair(PAIR_ACCENT) | curses.A_BOLD)
        title = st.title or st.path or self.initial_url or "—"
        self.add(win, 1, 2, self.clip(title, w - 4), curses.color_pair(PAIR_NORMAL) | curses.A_BOLD)
        status = self.t("state_pause") if st.paused else self.t("state_play")
        if not st.file_loaded and self.engine and self.engine.started:
            status = self.t("state_load")
        msg = self.status_msg if time.monotonic() < self.status_until else ""
        self.add(win, 2, 2, self.clip(f"{status}   {msg}", w - 4), curses.color_pair(PAIR_ACCENT2))
        # record
        footer_h, viz_h, head_h = 2, 8, 4
        main_h = h - head_h - viz_h - footer_h
        rec_h = max(9, min(main_h - 2, 36))
        rec_w = rec_h * 2
        max_rec_w = int(w * 0.44)
        if rec_w > max_rec_w:
            rec_w = max_rec_w if max_rec_w % 2 == 0 else max_rec_w - 1
            rec_h = rec_w // 2
        rec_x, rec_y = 2, head_h + 1
        rows = render_record(rec_w, rec_h, self.angle)
        for ri, row in enumerate(rows):
            x = rec_x
            run_char, run_pair, run_start = None, None, x
            for ci, (ch, pair) in enumerate(row + [(" ", PAIR_NORMAL)]):
                if (ch, pair) != (run_char, run_pair):
                    if run_char is not None and run_char != " ":
                        self.add(win, rec_y + ri, run_start, run_char * (x - run_start), curses.color_pair(run_pair))
                    run_char, run_pair, run_start = ch, pair, x
                x += 1
        self.record_bbox = (rec_x, rec_y, rec_w, rec_h)
        # right info panel
        rx = rec_x + rec_w + 3
        rw = w - rx - 2
        if rw >= 24:
            info = [
                (self.t("track"), st.title or st.path),
                (self.t("artist"), st.metadata.get("artist", "")),
                (self.t("album"), st.metadata.get("album", "")),
            ]
            yy = head_h + 1
            for label, val in info:
                if val:
                    self.add(win, yy, rx, label + ": ", curses.color_pair(PAIR_MUTED))
                    self.add(win, yy, rx + len(label) + 2, self.clip(val, rw - len(label) - 2),
                             curses.color_pair(PAIR_NORMAL))
                    yy += 1
            yy += 1
            frac = (st.time_pos / st.duration) if st.duration else 0.0
            filled = int(max(0.0, min(1.0, frac)) * 30)
            bar = "█" * filled + "░" * (30 - filled)
            self.add(win, yy, rx, f"{fmt_time(st.time_pos)} / {fmt_time(st.duration)}", curses.color_pair(PAIR_NORMAL))
            self.add(win, yy + 1, rx, bar, curses.color_pair(PAIR_ACCENT))
            yy += 3
            volf = int(max(0, min(130, round(st.volume))) / 130 * 20)
            self.add(win, yy, rx, f"{self.t('volume')}: {int(round(st.volume))}% " + "▮" * volf + "▯" * (20 - volf),
                     curses.color_pair(PAIR_NORMAL))
            yy += 1
            if st.playlist_count:
                self.add(win, yy, rx, f"{self.t('playlist')}: {(st.playlist_pos or 0) + 1}/{st.playlist_count}",
                         curses.color_pair(PAIR_NORMAL))
                yy += 1
            lv, src = self.viz.get_levels(bool(playing))
            self.add(win, yy, rx, f"{self.t('viz')}: {src}", curses.color_pair(PAIR_MUTED))
            yy += 1
            self.add(win, yy, rx, f"{self.t('engine')}: mpv ({'ok' if self.engine and self.engine.started else '—'})",
                     curses.color_pair(PAIR_MUTED))
        # visualizer
        viz_y = h - footer_h - viz_h
        levels, src = self.viz.get_levels(bool(playing))
        for i in range(NBANDS):
            self.smoothed[i] += (levels[i] - self.smoothed[i]) * 0.55
            self.peaks[i] = max(levels[i], self.peaks[i] * 0.96)
        self.add(win, viz_y, 2, f"{self.t('viz')} [{src}]  {self.conf.get('viz_style')}", curses.color_pair(PAIR_MUTED))
        bar_h = viz_h - 2
        usable_w = w - 4
        bars = max(8, min(56, usable_w // 2))
        top = viz_y + 1
        for bi in range(bars):
            idx = min(NBANDS - 1, int(bi * NBANDS / bars))
            lvl, peak = self.smoothed[idx], self.peaks[idx]
            col_h = int(max(0.0, min(1.0, lvl)) * bar_h)
            x = 2 + bi * 2
            for ri in range(bar_h):
                from_bottom = bar_h - 1 - ri
                if from_bottom < col_h:
                    if self.conf.get("viz_style") == "segments" and from_bottom % 2 == 1 and from_bottom > 0:
                        ch, pair = " ", PAIR_NORMAL
                    else:
                        ch = "█"
                        pair = PAIR_ACCENT if from_bottom < bar_h * 0.6 else PAIR_ACCENT2 if from_bottom < bar_h * 0.85 else PAIR_WARN
                    self.add(win, top + ri, x, ch, curses.color_pair(pair))
                elif abs(from_bottom - int(peak * bar_h)) == 0 and peak > 0.05:
                    self.add(win, top + ri, x, "–", curses.color_pair(PAIR_MUTED))
        self.add(win, h - footer_h + 1, 2, self.clip(self.t("hints"), w - 4), curses.color_pair(PAIR_MUTED))
        self.add(win, h - 1, 2, self.clip(self.t("edit_hint") if False else "", w - 4), 0)

    def quality_label(self, fmt):
        for name, val in QUALITY_MAP.items():
            if val == fmt:
                return name
        return fmt

    def settings_rows(self):
        conf = self.conf
        onoff = lambda b: self.t("on") if b else self.t("off")  # noqa: E731
        themes = THEME_NAMES + (["legacy"] if load_custom_colors() else [])
        return [
            ("url", self.t("url"), "text", self.clip(conf.get("playlist_url", ""), 60)),
            ("quality", self.t("quality"), "cycle", self.quality_label(conf.get("ytdl_format", "bestaudio"))),
            ("volume", self.t("volume"), "slider", f"{conf.get('volume', 70)}%"),
            ("shuffle", self.t("shuffle"), "toggle", onoff(conf.get("shuffle"))),
            ("loop", self.t("loop"), "toggle", onoff(conf.get("loop"))),
            ("prefetch", self.t("prefetch"), "toggle", onoff(conf.get("prefetch"))),
            ("gapless", self.t("gapless"), "toggle", onoff(conf.get("gapless"))),
            ("loudnorm", self.t("loudnorm"), "toggle", onoff(conf.get("loudnorm"))),
            ("allow_notifications", self.t("notifications"), "toggle", onoff(conf.get("allow_notifications"))),
            ("theme", self.t("theme"), "cycle", conf.get("theme", "catppuccin")),
            ("viz_style", self.t("viz_style"), "cycle", conf.get("viz_style", "bars")),
            ("spin_speed", self.t("spin"), "slider", f"{float(conf.get('spin_speed', 1.0)):.2f}x"),
            ("language", self.t("language"), "cycle", "Русский" if self.lang == "ru" else "English"),
            ("reset", self.t("reset"), "action", "⟲"),
            ("back", self.t("back"), "action", "↵"),
        ]

    def draw_settings(self, win):
        h, w = win.getmaxyx()
        win.erase()
        self.add(win, 0, 2, self.t("settings"), curses.color_pair(PAIR_ACCENT) | curses.A_BOLD)
        self.add(win, 1, 2, self.clip(self.t("edit_hint"), w - 4), curses.color_pair(PAIR_MUTED))
        rows = self.settings_rows()
        if self.settings_index >= len(rows):
            self.settings_index = len(rows) - 1
        y = 3
        for i, (_key, label, _kind, value) in enumerate(rows):
            if y >= h - 2:
                break
            cur = "▶ " if i == self.settings_index else "  "
            if self.editing_url and _key == "url":
                value = self.url_buffer + "▌"
            line = f"{cur}{label}: {value}"
            attr = curses.color_pair(PAIR_SELECT) if i == self.settings_index else curses.color_pair(PAIR_NORMAL)
            if i == self.settings_index:
                try:
                    win.addstr(y, 1, self.clip(" " + line, w - 2), attr)
                except Exception:
                    pass
            else:
                self.add(win, y, 2, self.clip(line, w - 4), attr)
            y += 1
        if self.status_msg and time.monotonic() < self.status_until:
            self.add(win, h - 1, 2, self.clip(self.status_msg, w - 4), curses.color_pair(PAIR_ACCENT2))

    def draw_help(self, win):
        h, w = win.getmaxyx()
        lines = [
            "q / Esc — " + ("выход/закрыть" if self.lang == "ru" else "quit/close"),
            "Space — play/pause", "n / p — next/prev", "←/→ — seek -10s/+10s",
            "↑/↓ — volume", "s — settings", "h — help", ", / . — spin record",
            "mouse drag on record — scrub", "click record — play/pause",
            "r — reload stream (fresh extraction)",
        ]
        bw, bh = min(w - 4, 62), len(lines) + 4
        x0, y0 = max(0, (w - bw) // 2), max(0, (h - bh) // 2)
        for yy in range(y0, min(h, y0 + bh)):
            self.add(win, yy, x0, " " * bw, curses.color_pair(PAIR_SELECT))
        for i, line in enumerate(lines):
            self.add(win, y0 + 2 + i, x0 + 3, self.clip(line, bw - 6), curses.color_pair(PAIR_NORMAL))

    # ---- settings changes ----
    def apply_runtime_conf(self):
        if not self.engine or not self.engine.started:
            return
        e = self.engine
        e.command("set_property", "volume", self.conf.get("volume", 70), timeout=2)
        e.command("set_property", "shuffle", "yes" if self.conf.get("shuffle") else "no", timeout=2)
        e.command("set_property", "loop-playlist", "inf" if self.conf.get("loop") else "no", timeout=2)

    def cycle_value(self, key, delta):
        conf = self.conf
        if key == "quality":
            fmts = QUALITY_FORMATS
            cur = fmts.index(conf["ytdl_format"]) if conf.get("ytdl_format") in fmts else 0
            conf["ytdl_format"] = fmts[(cur + delta) % len(fmts)]
            self.set_status(self.t("apply_restart"), 3)
        elif key == "theme":
            names = THEME_NAMES + (["legacy"] if load_custom_colors() else [])
            cur = names.index(conf["theme"]) if conf.get("theme") in names else 0
            conf["theme"] = names[(cur + delta) % len(names)]
            self.setup_theme()
        elif key == "viz_style":
            cur = VIZ_STYLES.index(conf["viz_style"]) if conf.get("viz_style") in VIZ_STYLES else 0
            conf["viz_style"] = VIZ_STYLES[(cur + delta) % len(VIZ_STYLES)]
        elif key == "language":
            langs = ["ru", "en"]
            conf["lang"] = langs[(langs.index(self.lang) + delta) % 2]
            self.lang = conf["lang"]
        self.save()

    def change_setting(self, key, delta):
        conf = self.conf
        if key in BOOL_KEYS:
            conf[key] = not conf.get(key, False)
            if key in ("prefetch", "gapless"):
                self.save("apply_restart")
            else:
                self.save()
            self.apply_runtime_conf()
        elif key == "volume":
            conf["volume"] = max(0, min(130, int(conf.get("volume", 70)) + delta * 5))
            self.save()
            self.apply_runtime_conf()
        elif key == "spin_speed":
            conf["spin_speed"] = round(max(0.0, min(3.0, float(conf.get("spin_speed", 1.0)) + delta * 0.25)), 2)
            self.save()
        else:
            self.cycle_value(key, delta)

    def handle_settings_key(self, win, key):
        rows = self.settings_rows()
        if self.editing_url:
            if key in (27,):
                self.editing_url = False
            elif key in (10, 13, curses.KEY_ENTER):
                self.conf["playlist_url"] = normalize_url(self.url_buffer)
                self.initial_url = self.conf["playlist_url"]
                self.editing_url = False
                self.save("url_saved")
                self.attempts.clear()
                if self.engine and self.engine.started and self.conf["playlist_url"]:
                    self.engine.load(self.conf["playlist_url"])
            elif key in (curses.KEY_BACKSPACE, 127, 8):
                self.url_buffer = self.url_buffer[:-1]
            elif 32 <= key < 0x110000:
                try:
                    ch = chr(key)
                except Exception:
                    ch = ""
                if ch.isprintable():
                    self.url_buffer += ch
            return False
        cur_key = rows[self.settings_index][0] if rows else "back"
        if key in (curses.KEY_UP, ord("k")):
            self.settings_index = (self.settings_index - 1) % len(rows)
        elif key in (curses.KEY_DOWN, ord("j")):
            self.settings_index = (self.settings_index + 1) % len(rows)
        elif key in (curses.KEY_LEFT, curses.KEY_RIGHT):
            delta = 1 if key == curses.KEY_RIGHT else -1
            if cur_key not in ("url", "reset", "back"):
                self.change_setting(cur_key, delta)
        elif key in (10, 13, curses.KEY_ENTER, ord(" ")):
            if cur_key == "url":
                self.editing_url = True
                self.url_buffer = self.conf.get("playlist_url", "")
            elif cur_key == "back":
                self.screen = "player"
            elif cur_key == "reset":
                keep = {"playlist_url": self.conf.get("playlist_url", ""), "lang": self.lang}
                self.conf = dict(DEFAULT_CONFIG)
                self.conf.update(keep)
                self.setup_theme()
                self.save()
            elif cur_key not in ("volume", "spin_speed"):
                self.change_setting(cur_key, 1)
        elif key == 27:  # esc
            self.screen = "player"
            return False
        return False

    # ---- main loop ----
    def handle_player_key(self, key):
        """Returns True to quit."""
        if key in (ord("q"),):
            return True
        if key == 27:
            return True
        if key == ord(" "):
            if self.ensure_engine():
                self.engine.toggle_pause()
        elif key == ord("n"):
            if self.ensure_engine():
                self.engine.next()
        elif key == ord("p"):
            if self.ensure_engine():
                self.engine.prev()
        elif key in (curses.KEY_RIGHT, ord("l")):
            if self.ensure_engine():
                self.engine.seek(10)
        elif key in (curses.KEY_LEFT, ord("h")):
            if self.ensure_engine():
                self.engine.seek(-10)
        elif key in (curses.KEY_UP, ord("+"), ord("=")):
            self.conf["volume"] = max(0, min(130, int(self.conf.get("volume", 70)) + 5))
            save_config(self.conf)
            if self.engine and self.engine.started:
                self.engine.set_volume(self.conf["volume"])
        elif key in (curses.KEY_DOWN, ord("-")):
            self.conf["volume"] = max(0, min(130, int(self.conf.get("volume", 70)) - 5))
            save_config(self.conf)
            if self.engine and self.engine.started:
                self.engine.set_volume(self.conf["volume"])
        elif key == ord("s"):
            self.screen = "settings"
        elif key == ord("r"):
            if self.ensure_engine():
                self.set_status(self.t("retrying"), 3)
                self.engine.reload_current()
        elif key == ord(","):
            self.angle -= math.pi / 12
        elif key == ord("."):
            self.angle += math.pi / 12
        elif key == ord("m"):
            if self.ensure_engine():
                st = self.engine.state
                target = 0 if st.volume > 0 else self.conf.get("volume", 70)
                self.engine.set_volume(target)
        return False

    def handle_mouse(self, win):
        try:
            _mid, x, y, _z, bstate = curses.getmouse()
        except Exception:
            return
        if not self.record_bbox:
            return
        rx, ry, rw, rh = self.record_bbox
        cx, cy = rx + rw / 2.0, ry + rh / 2.0
        crx, cry = rw / 2.0, rh / 2.0
        inside = rx <= x < rx + rw and ry <= y < ry + rh
        if bstate & curses.BUTTON1_PRESSED and inside:
            self.dragging = {"angle": pointer_angle(x, y, cx, cy, crx, cry),
                             "total": 0.0, "moved": False}
        elif bstate & curses.BUTTON1_DRAGGED and self.dragging:
            a = pointer_angle(x, y, cx, cy, crx, cry)
            d = angle_delta(self.dragging["angle"], a)
            self.dragging["angle"] = a
            self.dragging["total"] += d
            self.dragging["moved"] = True
            self.angle += d
        elif bstate & curses.BUTTON1_RELEASED and self.dragging:
            total, moved = self.dragging["total"], self.dragging["moved"]
            self.dragging = None
            if moved and self.engine and self.engine.started and self.engine.state.duration:
                self.engine.seek(total / (2 * math.pi) * self.engine.state.duration)
            elif not moved and inside and self.ensure_engine():
                self.engine.toggle_pause()

    def run(self, win):
        self.setup_theme()
        curses.curs_set(0)
        win.nodelay(True)
        win.timeout(100)
        win.keypad(True)
        try:
            curses.mousemask(curses.ALL_MOUSE_EVENTS | curses.REPORT_MOUSE_POSITION)
        except Exception:
            pass
        try:
            if self.screen == "player":
                self.ensure_engine()
            while True:
                now = time.monotonic()
                dt = now - self._last_tick
                self._last_tick = now
                if self.screen == "player" and self.engine and self.engine.started:
                    st = self.engine.state
                    if not st.paused and st.file_loaded and not self.dragging:
                        self.angle += dt * (2 * math.pi / 1.8) * float(self.conf.get("spin_speed", 1.0))
                    self.check_watchdog()
                    if st.title:
                        self.notify(st.title)
                h, w = win.getmaxyx()
                if h < 24 or w < 80:
                    win.erase()
                    self.add(win, 0, 0, self.t("too_small"), curses.color_pair(PAIR_WARN))
                    win.refresh()
                elif self.screen == "settings":
                    self.draw_settings(win)
                    win.refresh()
                else:
                    self.draw_player(win)
                    if self.show_help:
                        self.draw_help(win)
                    win.refresh()
                key = win.getch()
                if key == -1:
                    continue
                if key == curses.KEY_MOUSE:
                    if self.screen == "player" and not self.show_help:
                        self.handle_mouse(win)
                    continue
                if self.show_help:
                    self.show_help = False
                    continue
                if h < 24 or w < 80:
                    if key in (ord("q"), 27):
                        break
                    continue
                if self.screen == "settings":
                    self.handle_settings_key(win, key)
                elif key == ord("s"):
                    self.screen = "settings"
                elif key == ord("h"):
                    self.show_help = True
                elif self.handle_player_key(key):
                    break
        finally:
            if self.engine:
                self.engine.stop()
            self.viz.stop()


def run_app(conf, initial_url=None, start_settings=False):
    locale.setlocale(locale.LC_ALL, "")
    app = App(conf, initial_url=initial_url, start_settings=start_settings)
    try:
        curses.wrapper(app.run)
    except KeyboardInterrupt:
        pass
    return 0


# ---------------- cli helpers ----------------

def do_check(conf):
    ok = True
    print(f"PlaylistPlayer {VERSION} ({BUILD_NAME})")
    print(f"python: {sys.version.split()[0]}  curses: ok")
    for cmd in ("mpv", "yt-dlp", "ffmpeg", "parec", "notify-send"):
        path = shutil.which(cmd)
        print(f"{cmd}: {path or 'MISSING'}")
        if cmd == "ffmpeg" and not path:
            print("  (visualizer fallback: ffmpeg/pulse affects viz source only)")
        if cmd in ("mpv", "yt-dlp") and not path:
            ok = False
        if path and cmd in ("mpv", "yt-dlp"):
            try:
                out = subprocess.run([cmd, "--version"], capture_output=True, text=True, timeout=8)
                print(f"  {(out.stdout or out.stderr).splitlines()[0] if (out.stdout or out.stderr) else ''}")
            except Exception:
                pass
    js = [n for n in ("node", "deno", "bun") if shutil.which(n)]
    print(f"js runtime for yt-dlp: {', '.join(js) if js else 'NONE (yt-dlp may use limited clients, e.g. VISIONOS)'}")
    print(f"config: {CONFIG_PATH}")
    print(f"socket: {socket_path_for(conf)}")
    print(f"theme: {conf.get('theme')}  viz: {conf.get('viz_style')}  prefetch={conf.get('prefetch')} gapless={conf.get('gapless')}")
    return 0 if ok else 1


def do_update():
    for name in UPDATE_FILES:
        url = GITHUB_RAW + name
        dst = os.path.join(APP_DIR, name)
        tmp = dst + ".download-tmp"
        print(f"downloading {name} ...")
        try:
            with urllib.request.urlopen(url, timeout=30) as r:
                data = r.read()
            if name.endswith(".py"):
                compile(data, name, "exec")
            with open(tmp, "wb") as f:
                f.write(data)
            os.replace(tmp, dst)
            if name.endswith(".py"):
                os.chmod(dst, 0o755)
            print(f"  updated {name}")
        except Exception as e:
            print(f"  FAILED {name}: {e}")
            try:
                os.unlink(tmp)
            except Exception:
                pass
            return 1
    print("update done, restart plp")
    return 0


def main(argv=None):
    argv = list(sys.argv if argv is None else argv)
    prog = os.path.basename(argv[0]) if argv else "plp"
    parser = argparse.ArgumentParser(prog="plp", description="PlaylistPlayer build-2 TUI")
    parser.add_argument("--settings", action="store_true", help="open settings screen only")
    parser.add_argument("--url", default="", help="playlist URL or local file (overrides config)")
    parser.add_argument("--check", action="store_true", help="print dependency/config check and exit")
    parser.add_argument("--update", action="store_true", help="download latest build-2 files from GitHub")
    parser.add_argument("--version", action="store_true", help="print version and exit")
    parser.add_argument("positional_url", nargs="?", default="")
    args = parser.parse_args(argv[1:])
    if args.version:
        print(f"plp {VERSION} ({BUILD_NAME})")
        return 0
    conf = load_config()
    if args.check:
        return do_check(conf)
    if args.update or "update" in prog:
        return do_update()
    start_settings = args.settings or "config" in prog
    initial_url = args.url or args.positional_url or conf.get("playlist_url", "")
    return run_app(conf, initial_url=initial_url, start_settings=start_settings)


if __name__ == "__main__":
    sys.exit(main())
