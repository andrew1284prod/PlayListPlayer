#!/usr/bin/env python3
"""PlaylistPlayer build-3: browse-mode TUI player (mpv + yt-dlp inside).

Layout: braille disk
artwork (or audio-reactive sphere), metadata column, synced lyrics,
spectrum strip, waveform progress bar, local library list + queue
panels, fuzzy search, settings overlay, console log, snapshot restore.
Engine/config/installer scheme carries over from build-2.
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
import signal
import socket
import struct
import subprocess
import sys
import threading
import time
import urllib.request

BUILD_NAME = "build-3"
VERSION = "3.0.5"
APP_DIR = os.path.dirname(os.path.realpath(__file__))
GITHUB_RAW = "https://github.com/andrew1284prod/PlayListPlayer/raw/refs/heads/main/builds/build-3/"
CACHE_DIR = os.path.expanduser("~/.cache/playlistplayer")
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
VIZ_STYLES = ["spectrum", "bars", "segments"]
ARTWORKS = ["disc", "sphere"]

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
    "viz_style": "spectrum",
    "spin_speed": 1.0,
    "socket_path": "",
    "mpv_extra_args": [],
    # build-3 browse mode
    "local_music_dirs": ["~/Music"],
    "cache_streams": False,
    "lyrics_enabled": True,
    "artwork": "disc",
    "waveform_smooth": True,
    "restore_session": True,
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
        conf["viz_style"] = "spectrum"
    try:
        conf["spin_speed"] = max(0.0, min(3.0, float(conf.get("spin_speed", 1.0))))
    except Exception:
        conf["spin_speed"] = 1.0
    if not isinstance(conf.get("socket_path"), str):
        conf["socket_path"] = ""
    if not isinstance(conf.get("mpv_extra_args"), list):
        conf["mpv_extra_args"] = []
    dirs = conf.get("local_music_dirs")
    if not isinstance(dirs, list) or not all(isinstance(d, str) for d in dirs):
        conf["local_music_dirs"] = ["~/Music"]
    for k in ("cache_streams", "lyrics_enabled", "waveform_smooth", "restore_session"):
        conf[k] = bool(conf.get(k, DEFAULT_CONFIG[k]))
    if conf.get("artwork") not in ARTWORKS:
        conf["artwork"] = "disc"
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
        "hints": "p пауза  n/b след/пред  ←/→ ±5s  Tab панель  Enter играть  a в очередь  / поиск  s настройки  t лог  ? справка  q выход",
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
        "local_files": "ЛОКАЛЬНЫЕ ФАЙЛЫ", "queue": "ОЧЕРЕДЬ", "queue_empty": "ДОБАВЬТЕ ТРЕКИ В ОЧЕРЕДЬ (a)",
        "syncing": "синк", "search_local": "ПОИСК LOCAL", "progress_bar": "PROGRESS BAR",
        "volume_bar": "VOLUME BAR", "meta_name": "Name", "meta_artist": "Artist", "meta_year": "year",
        "meta_album": "album", "meta_type": "type", "meta_format": "format", "meta_size": "file size",
        "meta_location": "location", "meta_bitrate": "bitrate", "no_lyrics": "—",
        "log_title": "CONSOLE LOG", "mode_word": "режим", "artwork_word": "арт", "quit_hint": "выход",
        "hover_exit": "выход (клик)", "hover_prev": "предыдущий трек", "hover_play": "играть/пауза",
        "hover_next": "следующий трек", "hover_disc": "диск: drag — перемотка, клик — пауза, колесо — ±10s, ПКМ — режим",
        "hover_wave": "прогресс: клик/драг — перемотка, колесо — ±10s", "hover_queue": "очередь: клик — выбор, даблклик — играть, ПКМ — убрать",
        "local_dirs": "Папки музыки (через запятую)", "cache_streams": "Кэшировать потоки YouTube",
        "lyrics_on": "Синхронные лирики (LRCLIB)", "artwork": "Артворк слева", "wave_smooth": "Waveform smooth",
        "restore_session": "Восстанавливать сессию", "settings_save": "s — сохранить и выйти, Esc — отмена",
        "scanning": "Сканирую библиотеку...", "searching": "Ищу на YouTube...",
        "downloading": "Качаю...", "saved_to": "Сохранено в", "already_local": "Уже локальный файл",
        "lyrics_retry": "Лирики перезапрошены", "filter_folder": "Папка", "sort_word": "сортировка",
    },
    "en": {
        "now_playing": "Now playing", "paused": "Paused", "loading": "Loading",
        "engine": "Engine", "viz": "Visualizer", "volume": "Volume",
        "playlist": "Playlist", "track": "Track", "artist": "Artist", "album": "Album",
        "hints": "p pause  n/b next/prev  L/R ±5s  Tab panel  Enter play  a queue  / search  s settings  t log  ? help  q quit",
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
        "local_files": "LOCAL AUDIO FILES", "queue": "QUEUE", "queue_empty": "ADD TRACKS TO QUEUE (a)",
        "syncing": "syncing", "search_local": "SEARCH LOCAL", "progress_bar": "PROGRESS BAR",
        "volume_bar": "VOLUME BAR", "meta_name": "Name", "meta_artist": "Artist", "meta_year": "year",
        "meta_album": "album", "meta_type": "type", "meta_format": "format", "meta_size": "file size",
        "meta_location": "location", "meta_bitrate": "bitrate", "no_lyrics": "—",
        "log_title": "CONSOLE LOG", "mode_word": "mode", "artwork_word": "art", "quit_hint": "quit",
        "hover_exit": "quit (click)", "hover_prev": "previous track", "hover_play": "play/pause",
        "hover_next": "next track", "hover_disc": "disc: drag — scrub, click — pause, wheel — ±10s, right-click — mode",
        "hover_wave": "progress: click/drag — seek, wheel — ±10s", "hover_queue": "queue: click — select, double-click — play, right-click — remove",
        "local_dirs": "Music folders (comma separated)", "cache_streams": "Cache YouTube streams",
        "lyrics_on": "Synced lyrics (LRCLIB)", "artwork": "Left artwork", "wave_smooth": "Waveform smooth",
        "restore_session": "Restore session", "settings_save": "s — save & exit, Esc — cancel",
        "scanning": "Scanning library...", "searching": "Searching YouTube...",
        "downloading": "Downloading...", "saved_to": "Saved to", "already_local": "Already a local file",
        "lyrics_retry": "Lyrics re-fetched", "filter_folder": "Folder", "sort_word": "sort",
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
        self.load_error_at = 0.0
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
            self.load_error_at = 0.0
        elif ev == "end-file":
            if msg.get("reason") == "error":
                self.load_error_at = now
                st.eof = True
                self.eof_at = now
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
        self.load_error_at = 0.0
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
        if not self.started or st.paused:
            return None
        if self.load_error_at and self.load_at and self.load_error_at >= self.load_at:
            return "load error"
        if st.idle:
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
# 16 log bands 30..12000 Hz (low->high), spectrum strip mirrors them
# bass-to-center like the reference; dB window [-68, -18] below.
NBANDS = 16
BAND_EDGES = [30.0, 50.0, 80.0, 120.0, 180.0, 250.0, 350.0, 500.0,
              700.0, 1000.0, 1400.0, 2000.0, 2800.0, 4000.0, 5600.0, 8000.0, 12000.0]


def compute_bands(samples):
    """samples: list[float] in [-1,1], len CHUNK. Returns NBANDS levels 0..1."""
    n = len(samples)
    if n == 0:
        return [0.0] * NBANDS
    # dB window [-68, -18] over mean bin power, like the reference FFT strip
    def db_level(power):
        db = 10.0 * math.log10(power + 1e-12)
        return max(0.0, min(1.0, (db + 68.0) / 50.0))
    try:
        import numpy as np
        win = np.hanning(n)
        spec = np.fft.rfft(np.asarray(samples) * win)
        power = (spec.real ** 2 + spec.imag ** 2)
        freqs = np.fft.rfftfreq(n, 1.0 / SR)
        out = []
        for i in range(NBANDS):
            lo, hi = BAND_EDGES[i], BAND_EDGES[i + 1]
            sel = power[(freqs >= lo) & (freqs < hi)]
            e = float(sel.mean()) / float(n * n) if len(sel) else 0.0
            out.append(db_level(e))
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
        out.append(db_level((mag / (n * 0.5)) ** 2))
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
                try:
                    self.proc.wait(timeout=1.5)
                except Exception:
                    self.proc.kill()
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


# ---------------- braille artwork / waveform / lyrics / library ----------------

import bisect as _bisect  # noqa: E402
import hashlib as _hashlib  # noqa: E402
import urllib.parse as _urlparse  # noqa: E402

BRAILLE_BITS = [[0x01, 0x08], [0x02, 0x10], [0x04, 0x20], [0x40, 0x80]]
ZONE_PAIRS = {1: PAIR_REC_DARK, 2: PAIR_REC_LIGHT, 3: PAIR_REC_LABEL,
              4: PAIR_ACCENT2, 5: PAIR_WARN, 6: PAIR_MUTED}
ZONE_PRIORITY = {6: 0, 1: 1, 2: 2, 4: 3, 5: 4, 3: 5}


def _disc_zone(u, v):
    r = math.hypot(u, v)
    if r > 1.0:
        return 0
    if r < 0.055:
        return 6
    lx = u * 0.9397 + v * 0.3420 - 0.10
    ly = -u * 0.3420 + v * 0.9397 + 0.04
    if abs(lx) <= 0.30 and abs(ly) <= 0.30:
        # marker dot riding on the rotating label patch
        if (lx - 0.20) ** 2 + (ly - 0.20) ** 2 < 0.006:
            return 5
        return 3
    if r > 0.36:
        diff = (math.atan2(v, u) - 0.8) % (2 * math.pi)
        if diff < 0.45 or diff > 2 * math.pi - 0.45:
            return 4
    return 2 if int(r * 36) % 2 else 1


_DISC_SRC = None


def _disc_src():
    """Precomputed 161x161 zone bitmap in unit-disc coords (once)."""
    global _DISC_SRC
    if _DISC_SRC is None:
        n = 161
        half = 80.0
        bmp = []
        for j in range(n):
            v = (j - half) / half
            row = bytearray(n)
            for i in range(n):
                row[i] = _disc_zone((i - half) / half, v)
            bmp.append(row)
        _DISC_SRC = bmp
    return _DISC_SRC


_DISC_GRIDS = {}
_DISC_SRC_NP = None


_DISC_FRAMES = {}


def render_braille_disc(cols, rows, angle):
    """Cached wrapper: rotation quantized to 72 frames/revolution."""
    if cols < 6 or rows < 3:
        return []
    idx = int(round((angle % (2 * math.pi)) / (2 * math.pi) * 72)) % 72
    key = (cols, rows, idx)
    hit = _DISC_FRAMES.get(key)
    if hit is not None:
        return hit
    frame = _render_braille_disc_uncached(cols, rows, idx * 2 * math.pi / 72)
    if len(_DISC_FRAMES) > 216:
        _DISC_FRAMES.pop(next(iter(_DISC_FRAMES)))
    _DISC_FRAMES[key] = frame
    return frame


def _render_braille_disc_uncached(cols, rows, angle):
    """Rotating vinyl disc in braille subpixels; inverse-rotation sampling."""
    if cols < 6 or rows < 3:
        return []
    try:
        import numpy as np
        global _DISC_SRC_NP
        if _DISC_SRC_NP is None:
            _DISC_SRC_NP = np.array(_disc_src(), dtype=np.int64)
        key = (cols, rows)
        grids = _DISC_GRIDS.get(key)
        if grids is None:
            sub_w, sub_h = cols * 2, rows * 4
            cx, cy = (sub_w - 1) / 2.0, (sub_h - 1) / 2.0
            rad = min(sub_w, sub_h) / 2.0 - 0.5
            gx, gy = np.meshgrid(np.arange(sub_w), np.arange(sub_h))
            nx = (gx - cx) / rad
            ny = (gy - cy) / rad
            grids = (nx, ny, (nx * nx + ny * ny) <= 1.0, gx, gy)
            _DISC_GRIDS[key] = grids
        nx, ny, mask, gx, gy = grids
        c, s = math.cos(angle), math.sin(angle)
        ux = nx * c + ny * s
        uy = -nx * s + ny * c
        inside = mask & ((ux * ux + uy * uy) <= 1.0)
        sx = np.clip(np.rint((ux + 1.0) * 80.0), 0, 160).astype(np.int64)
        sy = np.clip(np.rint((uy + 1.0) * 80.0), 0, 160).astype(np.int64)
        zones = np.where(inside, _DISC_SRC_NP[sy, sx], 0)
        zones = np.where((zones == 3) & (((sx + sy) % 2) == 0), 0, zones)
        bits = np.array(BRAILLE_BITS, dtype=np.int64)
        zc = zones.reshape(rows, 4, cols, 2)
        active = (zc > 0) & (zc != 6)
        pattern = (active * bits).sum(axis=(1, 3))
        pri_lut = np.zeros(7, dtype=np.int64)
        for z, p in ZONE_PRIORITY.items():
            pri_lut[z] = p
        best_pri = pri_lut[zc].max(axis=(1, 3))
        best_zone = np.zeros_like(pattern)
        for z in range(1, 7):
            best_zone[best_pri == ZONE_PRIORITY[z]] = z
        out = []
        for ri in range(rows):
            row = []
            prow, zrow = pattern[ri], best_zone[ri]
            for ci in range(cols):
                pat = int(prow[ci])
                if pat == 0:
                    row.append((" ", PAIR_NORMAL))
                else:
                    row.append((chr(0x2800 + pat), ZONE_PAIRS.get(int(zrow[ci]), PAIR_REC_DARK)))
            out.append(row)
        return out
    except Exception:
        pass
    sub_w, sub_h = cols * 2, rows * 4
    cx, cy = (sub_w - 1) / 2.0, (sub_h - 1) / 2.0
    rad = min(sub_w, sub_h) / 2.0 - 0.5
    c, s = math.cos(angle), math.sin(angle)
    src = _disc_src()
    out = []
    for cell_y in range(rows):
        row = []
        for cell_x in range(cols):
            pattern, best_zone, best_pri = 0, 0, -1
            for dy in range(4):
                for dx in range(2):
                    gx, gy = cell_x * 2 + dx, cell_y * 4 + dy
                    nx, ny = (gx - cx) / rad, (gy - cy) / rad
                    if nx * nx + ny * ny > 1.0:
                        continue
                    ux, uy = nx * c + ny * s, -nx * s + ny * c
                    if ux * ux + uy * uy > 1.0:
                        continue
                    sx = min(160, max(0, int(round((ux + 1.0) * 80.0))))
                    sy = min(160, max(0, int(round((uy + 1.0) * 80.0))))
                    zone = src[sy][sx]
                    if zone == 3 and (sx + sy) % 2 == 0:
                        zone = 0  # hatched label: rotation visible in glyphs too
                    if zone and zone != 6:
                        pattern |= BRAILLE_BITS[dy][dx]
                        if ZONE_PRIORITY[zone] > best_pri:
                            best_pri, best_zone = ZONE_PRIORITY[zone], zone
            if best_zone == 0:
                row.append((" ", PAIR_NORMAL))
            else:
                row.append((chr(0x2800 + pattern), ZONE_PAIRS[best_zone]))
        out.append(row)
    return out


def render_sphere(cols, rows, bars, yaw):
    """Audio-reactive braille sphere (lat/lon mesh displaced by band levels)."""
    if cols < 6 or rows < 3:
        return []
    sub_w, sub_h = cols * 2, rows * 4
    buf = [[False] * sub_w for _ in range(sub_h)]
    bass = bars[0] if bars else 0.0
    macro = bars[len(bars) // 4] if bars else 0.0
    micro = bars[-1] if bars else 0.0
    pitch = 0.3
    base_radius, camera = 2.6, 14.0
    scale = min(sub_w, sub_h) * 2.8
    bass_scale = max(0.0, min(1.4, bass * 0.9))
    cp, sp = math.cos(pitch), math.sin(pitch)
    cy_, sy_ = math.cos(yaw), math.sin(yaw)
    lat_n, lon_n = 20, 40
    for lat in range(1, lat_n):
        phi = math.pi * lat / lat_n - math.pi / 2.0
        latf = abs(math.cos(phi))
        for lon in range(lon_n):
            theta = 2.0 * math.pi * lon / lon_n
            surface = latf * 0.6 + abs(math.sin(theta * 2.0)) * 0.4
            bidx = int(min(1.0, max(0.0, surface)) * (len(bars) - 1)) if bars else 0
            disp = (bars[bidx] * 0.6 if bars else 0.0) + macro * 0.35 * math.sin(3 * theta) * math.cos(2 * phi) \
                + micro * 0.22 * math.cos(8 * theta)
            rr = base_radius + bass_scale + disp
            rp, zv = rr * math.cos(phi), rr * math.sin(phi)
            x, y, z = rp * math.cos(theta), rp * math.sin(theta), zv
            y1, z1 = y * cp - z * sp, y * sp + z * cp
            x2, z2 = x * cy_ + z1 * sy_, -x * sy_ + z1 * cy_
            zp = 1.0 / (camera - z2)
            px = int(x2 * zp * scale + sub_w / 2.0)
            py = int(y1 * zp * scale + sub_h / 2.0)
            if 0 <= px < sub_w and 0 <= py < sub_h:
                buf[py][px] = True
    out = []
    for cell_y in range(rows):
        row = []
        for cell_x in range(cols):
            pattern = 0
            for dy in range(4):
                for dx in range(2):
                    if buf[cell_y * 4 + dy][cell_x * 2 + dx]:
                        pattern |= BRAILLE_BITS[dy][dx]
            row.append((chr(0x2800 + pattern), PAIR_REC_LIGHT) if pattern else (" ", PAIR_NORMAL))
        out.append(row)
    return out


WAVEFORM_COLUMNS = [
    (" ", "⠶", " "),
    (" ", "⣿", " "),
    ("⣀", "⣿", "⣉"),
    ("⣤", "⣿", "⠛"),
    ("⣶", "⣿", "⣿"),
    ("⣿", "⣿", "⣿"),
]
WAVEFORM_BINS = 1024


def finalize_envelope(raw, smooth):
    if not raw:
        return []
    src = list(raw)
    if smooth and len(src) > 2:
        sm = []
        for i in range(len(src)):
            total, wsum = 0.0, 0.0
            for j, wgt in ((-1, 0.15), (0, 0.70), (1, 0.15)):
                idx = i + j
                if 0 <= idx < len(src):
                    total += src[idx] * wgt
                    wsum += wgt
            sm.append(total / wsum if wsum else src[i])
        src = sm
    peak = max([v for v in src if math.isfinite(v)] + [0.0001])
    return [max(0.0, min(1.0, (max(0.0, v) / peak) ** 2.5)) for v in src]


def resample_waveform(raw, width, smooth):
    env = finalize_envelope(raw, smooth)
    if width <= 0:
        return []
    if not env:
        return [0] * width
    out = []
    ratio = len(env) / width
    for i in range(width):
        lo = int(i * ratio)
        hi = max(lo + 1, int((i + 1) * ratio))
        peak = max(env[lo:hi]) if lo < len(env) else 0.0
        out.append(0 if peak < 0.08 else int(round(peak * 5)))
    return out


def _sha(text):
    return _hashlib.sha1(str(text).encode()).hexdigest()


def waveform_cache_path(path):
    st = os.stat(path)
    return os.path.join(CACHE_DIR, "waveform", _sha(f"{path}|{st.st_mtime_ns}|{st.st_size}") + ".json")


def compute_waveform_raw(path):
    """RMS bins via ffmpeg decode; cached as JSON. Returns raw RMS list or None."""
    cache = waveform_cache_path(path)
    try:
        with open(cache) as f:
            return json.load(f)["raw"]
    except Exception:
        pass
    if not shutil.which("ffmpeg"):
        return None
    try:
        proc = subprocess.run(
            ["ffmpeg", "-v", "error", "-i", path, "-ac", "1", "-ar", "8000",
             "-f", "s16le", "-"],
            capture_output=True, timeout=180)
        data = proc.stdout[:64 * 1024 * 1024]
    except Exception:
        return None
    n = len(data) // 2
    if n == 0:
        return None
    samples = struct.unpack(f"<{n}h", data[:n * 2])
    raw = []
    per = max(1, n // WAVEFORM_BINS)
    for b in range(WAVEFORM_BINS):
        chunk = samples[b * per:(b + 1) * per]
        if not chunk:
            raw.append(0.0)
        else:
            raw.append(math.sqrt(sum((s / 32768.0) ** 2 for s in chunk) / len(chunk)))
    try:
        os.makedirs(os.path.dirname(cache), exist_ok=True)
        tmp = cache + ".tmp"
        with open(tmp, "w") as f:
            json.dump({"raw": raw}, f)
        os.replace(tmp, cache)
    except Exception:
        pass
    return raw


_LRC_RE = re.compile(r"\[(\d+):(\d+(?:\.\d+)?)\]\s*(.*)")


def parse_lrc(text):
    lines = []
    for m in _LRC_RE.finditer(text or ""):
        t = int(m.group(1)) * 60 + float(m.group(2))
        lines.append((t, m.group(3).strip()))
    lines.sort(key=lambda x: x[0])
    return lines


def lyric_index(lines, pos):
    times = [t for t, _ in lines]
    return _bisect.bisect_right(times, pos) - 1


def clean_title(title):
    t = title or ""
    t = re.sub(r"\s*-\s*Topic\s*$", "", t, flags=re.I)
    for _ in range(3):
        t2 = re.sub(r"\s*[\(\[][^)\]]*[\)\]]\s*$", "", t).strip()
        if t2 == t:
            break
        t = t2
    t = re.sub(r"(?i)\s+(lyrics?|official\s+(audio|video|music)|audio|visualizer)\s*$", "", t).strip()
    return t or (title or "")


def _lrclib_get(params):
    url = "https://lrclib.net/api/get?" + _urlparse.urlencode(params)
    req = urllib.request.Request(url, headers={"User-Agent": "PlaylistPlayer/3.0"})
    with urllib.request.urlopen(req, timeout=10) as r:
        return json.load(r)


def _lrclib_search(params):
    url = "https://lrclib.net/api/search?" + _urlparse.urlencode(params)
    req = urllib.request.Request(url, headers={"User-Agent": "PlaylistPlayer/3.0"})
    with urllib.request.urlopen(req, timeout=10) as r:
        return json.load(r)


def fetch_lyrics(title, artist, duration):
    """LRCLIB line-synced lyrics text or None."""
    params = {"track_name": clean_title(title)}
    if artist:
        params["artist_name"] = re.sub(r"\s*-\s*Topic\s*$", "", artist, flags=re.I)
    if duration:
        params["duration"] = str(int(duration))
    try:
        got = _lrclib_get(params)
        if got.get("syncedLyrics"):
            return got["syncedLyrics"]
    except Exception:
        pass
    try:
        for hit in _lrclib_search(params):
            if isinstance(hit, dict) and hit.get("syncedLyrics"):
                return hit["syncedLyrics"]
    except Exception:
        pass
    return None


AUDIO_EXTS = {".mp3", ".flac", ".ogg", ".opus", ".m4a", ".aac", ".wav", ".webm"}


def make_entry(kind, path, title="", artist="", duration=None, **kw):
    e = {"kind": kind, "path": path, "url": path, "title": title,
         "artist": artist, "duration": duration, "size": None, "codec": "",
         "format": "", "year": "", "album": "", "bitrate": "", "id": kw.get("id", "")}
    e.update(kw.get("extra") or {})
    return e


def scan_music_dirs(dirs):
    entries, seen = [], set()
    for d in dirs or []:
        base = os.path.expanduser(str(d))
        files = []
        if os.path.isfile(base):
            files = [base]
        elif os.path.isdir(base):
            for root, _sub, names in os.walk(base):
                for name in names:
                    if os.path.splitext(name)[1].lower() in AUDIO_EXTS:
                        files.append(os.path.join(root, name))
        for path in sorted(files):
            if os.path.splitext(path)[1].lower() not in AUDIO_EXTS:
                continue
            real = os.path.realpath(path)
            if real in seen:
                continue
            seen.add(real)
            stem = os.path.splitext(os.path.basename(path))[0]
            entries.append(make_entry("local", path, title=stem))
    entries.sort(key=lambda e: e["path"].lower())
    return entries


def probe_cache_path(entry):
    try:
        st = os.stat(entry["path"])
        key = f"{entry['path']}|{st.st_mtime_ns}|{st.st_size}"
    except Exception:
        return None
    return os.path.join(CACHE_DIR, "probe", _sha(key) + ".json")


def probe_entry(entry):
    if entry.get("kind") != "local":
        return entry
    cache = probe_cache_path(entry)
    data = None
    if cache:
        try:
            with open(cache) as f:
                data = json.load(f)
        except Exception:
            data = None
    if data is None:
        if not shutil.which("ffprobe"):
            return entry
        try:
            proc = subprocess.run(
                ["ffprobe", "-v", "error", "-show_entries",
                 "format=duration,size,bit_rate:format_tags=title,artist,album,date:"
                 "stream=codec_name,codec_type", "-of", "json", entry["path"]],
                capture_output=True, text=True, timeout=15)
            data = json.loads(proc.stdout or "{}")
        except Exception:
            return entry
        if cache:
            try:
                os.makedirs(os.path.dirname(cache), exist_ok=True)
                with open(cache, "w") as f:
                    json.dump(data, f)
            except Exception:
                pass
    fmt = data.get("format") or {}
    tags = {str(k).lower(): v for k, v in (fmt.get("tags") or {}).items()}
    streams = [s for s in (data.get("streams") or []) if s.get("codec_type") == "audio"]
    try:
        entry["duration"] = float(fmt.get("duration"))
    except Exception:
        pass
    try:
        entry["size"] = int(fmt.get("size"))
    except Exception:
        pass
    entry["bitrate"] = fmt.get("bit_rate", "")
    entry["format"] = (streams[0].get("codec_name") or "").upper() if streams else ""
    if tags.get("title"):
        entry["title"] = tags["title"]
    entry["artist"] = tags.get("artist", entry.get("artist", ""))
    entry["album"] = tags.get("album", "")
    entry["year"] = str(tags.get("date", ""))[:4]
    return entry


def fuzzy_match(query, text):
    q = (query or "").lower().strip()
    if not q:
        return True
    t = (text or "").lower()
    if all(tok in t for tok in q.split()):
        return True
    it = iter(t)
    return all(ch in it for ch in q.replace(" ", ""))


def detect_kind(url):
    """(kind, value) for a playlist_url / dropped path."""
    u = (url or "").strip()
    if u.startswith(("http://", "https://")):
        return ("ytplaylist", u) if ("list=" in u and "watch?v=" not in u) else ("ytvideo", u)
    if os.path.isdir(os.path.expanduser(u)):
        return ("dir", os.path.expanduser(u))
    if u.lower().endswith(".m3u"):
        return ("m3u", u)
    return ("local", u)


def parse_m3u(path):
    entries, title = [], ""
    try:
        lines = open(path, errors="ignore").read().splitlines()
    except Exception:
        return entries
    for line in lines:
        line = line.strip()
        if line.startswith("#EXTINF"):
            title = line.split(",", 1)[-1].strip()
        elif line and not line.startswith("#"):
            full = line if os.path.isabs(line) else os.path.join(os.path.dirname(path), line)
            kind, val = detect_kind(full)
            entries.append(make_entry(kind if kind in ("local", "ytvideo", "ytplaylist") else "local",
                                      val, title=title or os.path.splitext(os.path.basename(full))[0]))
            title = ""
    return entries


def yt_search_entries(query):
    if not shutil.which("yt-dlp"):
        return None
    try:
        proc = subprocess.run(["yt-dlp", "--flat-playlist", "-J", f"ytsearch10:{query}"],
                              capture_output=True, text=True, timeout=90)
        data = json.loads(proc.stdout or "{}")
    except Exception:
        return None
    out = []
    for ent in data.get("entries") or []:
        vid = ent.get("id") or ""
        if not vid:
            continue
        dur = ent.get("duration")
        out.append(make_entry("ytvideo", f"https://www.youtube.com/watch?v={vid}",
                              title=ent.get("title") or vid,
                              artist=ent.get("uploader") or ent.get("channel") or "",
                              duration=float(dur) if isinstance(dur, (int, float)) else None,
                              id=vid))
    return out


def download_entry(entry, dest_dir, template=None):
    """yt-dlp download (audio). Returns saved path or None. Blocking - call in a thread."""
    if not shutil.which("yt-dlp"):
        return None
    url = entry.get("url") or entry.get("path") or ""
    tmpl = template or os.path.join(dest_dir, "%(title)s.%(ext)s")
    try:
        before = set()
        if os.path.isdir(dest_dir):
            before = set(os.listdir(dest_dir))
        subprocess.run(["yt-dlp", "-x", "--audio-format", "opus", "-o", tmpl, url],
                       capture_output=True, timeout=1200)
        after = set(os.listdir(dest_dir)) if os.path.isdir(dest_dir) else set()
        new = [os.path.join(dest_dir, n) for n in (after - before)
               if os.path.splitext(n)[1].lower() in AUDIO_EXTS]
        return new[0] if new else None
    except Exception:
        return None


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
    MODES = ["list", "loop", "shuffle", "stop", "queue"]

    def __init__(self, conf, initial_url=None, start_settings=False):
        self.conf = conf
        self.lang = conf.get("lang", "en")
        self.initial_url = initial_url or conf.get("playlist_url", "")
        self.screen = "settings" if start_settings else "player"
        self.engine = None
        self.engine_error = ""
        self.viz = Visualizer()
        self.angle = 0.7
        self.sphere_yaw = 0.0
        self.status_msg = ""
        self.status_until = 0.0
        self.attempts = {}
        self.last_title = ""
        self.smoothed = [0.0] * NBANDS
        self.peaks = [0.0] * NBANDS
        self.record_bbox = None
        self.exit_bbox = None
        self.quit_requested = False
        self._grad_pairs = None
        self._grad_steps = 10
        self._grad_fill_pairs = []
        self._grad_fill_steps = 24
        self._grad_fill_cache = {}
        self.hover = None
        self.waveform_bbox = None
        self.list_bbox = None
        self.queue_bbox = None
        self.dragging = None
        self.wave_dragging = False
        self.settings_index = 0
        self.draft = None
        self.editing_key = None
        self.url_buffer = ""
        self.show_help = False
        self.show_log = False
        self.log_scroll = 0
        self._last_tick = time.monotonic()
        # browse state
        self.entries = []
        self._local_entries = []
        self.source_mode = "local"
        self.entries_lock = threading.Lock()
        self.scan_done = False
        self._scan_thread = None
        self.cursor = 0
        self.list_scroll = 0
        self.queue_cursor = 0
        self.queue_scroll = 0
        self.focus = "list"
        self.search_active = False
        self.search_buffer = ""
        self.search_query = ""
        self.folder_filter = None
        self.sort_mode = "folder"
        self.queue = []
        self.queue_history = []
        self.mode = "list"
        self.list_context = []
        self.context_index = 0
        self.current_entry = None
        self._view = []
        self._mpd_playlist = []
        self._pl_at = 0.0
        self._pl_pos = None
        self.btn_prev = self.btn_play = self.btn_next = None
        self.progress_bbox = None
        self._seek_bbox = None
        self.lyrics_lines = []
        self.lyrics_key = None
        self._lyrics_title_seen = ""
        self.waveform_raw = None
        self.waveform_for = None
        self.mute_prev = None
        self._initial_played = False
        self._eof_handled_at = 0.0
        self._job_lock = threading.Lock()
        self._yt_result = None
        self._yt_gen = 0
        self._lyrics_result = None
        self._wave_result = None
        self._wave_cache = None
        self._wave_cache_key = None
        self._bg_pad = None
        self._bg_pad_key = None
        self._pl_result = None
        self._pl_thread = None
        self._dl_result = None
        self._pending_context = None
        self._last_click = (0, 0, 0.0)
        self.logs = []
        self._log_f = None
        try:
            os.makedirs(os.path.join(CACHE_DIR, "logs"), exist_ok=True)
            self._log_f = open(os.path.join(CACHE_DIR, "logs", "console.log"), "w",
                               encoding="utf-8", errors="ignore")
        except Exception:
            self._log_f = None
        self._restore_snapshot()
        self.log(f"start {BUILD_NAME} v{VERSION}")

    # ---- helpers ----
    def t(self, key):
        return STRINGS[self.lang].get(key, STRINGS["en"].get(key, key))

    def log(self, msg):
        line = f"{time.strftime('%H:%M:%S')} {msg}"
        self.logs.append(line)
        if len(self.logs) > 800:
            del self.logs[:len(self.logs) - 800]
        if self._log_f:
            try:
                self._log_f.write(line + "\n")
                self._log_f.flush()
            except Exception:
                pass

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

    # ---- theming ----
    def setup_theme(self, theme_name=None):
        colors = theme_colors(theme_name or self.conf.get("theme", "catppuccin"))
        colors["record_light"] = _mix(colors["record"], "#ffffff", 0.38)
        colors["err"] = "#ff5252"
        colors["bg2"] = colors.get("bg2") or _mix(colors["bg"], colors["accent"], 0.22)
        self._bg_pad = None
        self._bg_pad_key = None
        curses.start_color()
        try:
            curses.use_default_colors()
        except Exception:
            pass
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
            try:
                steps = 10
                self._grad_steps = steps
                self._grad_pairs = []
                for s_i in range(steps):
                    g_hex = _mix(colors["bg"], colors["bg2"], s_i / (steps - 1))
                    slot = 32 + s_i
                    curses.init_color(slot, *_rgb1000(g_hex))
                    base = 32 + s_i * 3
                    curses.init_pair(base, slots["fg"], slot)
                    curses.init_pair(base + 1, slots["muted"], slot)
                    curses.init_pair(base + 2, slots["accent"], slot)
                    self._grad_pairs.append((base, base + 1, base + 2))
                # detailed diagonal fill: 24 steps, 3-stop bg -> accent tint -> bg2
                self._grad_fill_pairs = []
                self._grad_fill_cache = {}
                _mid = _mix(colors["bg"], colors["accent"], 0.18)
                for s_i in range(self._grad_fill_steps):
                    _t = s_i / (self._grad_fill_steps - 1)
                    _g = _mix(colors["bg"], _mid, _t * 2) if _t < 0.5 else \
                        _mix(_mid, colors["bg2"], (_t - 0.5) * 2)
                    _slot = 48 + s_i
                    curses.init_color(_slot, *_rgb1000(_g))
                    _pid = 120 + s_i
                    curses.init_pair(_pid, _slot, _slot)
                    self._grad_fill_pairs.append(_pid)
            except Exception:
                self._grad_pairs = [(PAIR_NORMAL, PAIR_MUTED, PAIR_ACCENT)] * 10
                self._grad_fill_pairs = []
                self._grad_fill_cache = {}
        else:
            fb = {"bg": curses.COLOR_BLACK, "fg": curses.COLOR_WHITE, "muted": curses.COLOR_WHITE,
                  "accent": curses.COLOR_CYAN, "accent2": curses.COLOR_MAGENTA, "warn": curses.COLOR_YELLOW,
                  "record": curses.COLOR_BLUE, "record_light": curses.COLOR_CYAN,
                  "label": curses.COLOR_CYAN, "err": curses.COLOR_RED}
            for pair, fg_name, bg_name in PAIR_DEFS:
                curses.init_pair(pair, fb[fg_name], fb[bg_name])
            self._grad_steps = 10
            self._grad_pairs = [(PAIR_NORMAL, PAIR_MUTED, PAIR_ACCENT)] * 10
            self._grad_fill_pairs = []
            self._grad_fill_cache = {}

    # ---- snapshot ----
    def snapshot_path(self):
        return os.path.join(CACHE_DIR, "snapshot.json")

    def _restore_snapshot(self):
        if not self.conf.get("restore_session", True):
            return
        path = self.snapshot_path()
        try:
            with open(path) as f:
                data = json.load(f)
            os.unlink(path)  # consumed once, like the reference
        except Exception:
            return
        if isinstance(data, dict):
            q = data.get("queue") or []
            self.queue = [e for e in q if isinstance(e, dict) and e.get("path")]
            h = data.get("queue_history") or []
            self.queue_history = [e for e in h if isinstance(e, dict) and e.get("path")]
            if data.get("mode") in self.MODES:
                self.mode = data["mode"]

    def save_snapshot(self):
        data = {"queue": self.queue, "queue_history": self.queue_history,
                "mode": self.mode, "volume": self.conf.get("volume", 70),
                "current": self.current_entry.get("path") if self.current_entry else ""}
        try:
            os.makedirs(CACHE_DIR, exist_ok=True)
            tmp = self.snapshot_path() + ".tmp"
            with open(tmp, "w") as f:
                json.dump(data, f)
            os.replace(tmp, self.snapshot_path())
        except Exception:
            pass

    # ---- library scan / probe ----
    def start_scan(self):
        if self._scan_thread and self._scan_thread.is_alive():
            return
        self.scan_done = False
        self._scan_thread = threading.Thread(target=self._scan_worker, daemon=True)
        self._scan_thread.start()

    def _scan_worker(self):
        entries = scan_music_dirs(self.conf.get("local_music_dirs") or [])
        with self.entries_lock:
            self._local_entries = entries
            if self.source_mode == "local":
                self.entries = entries
        self.scan_done = True
        self.log(f"library scan done: {len(entries)} files")
        for e in entries:
            probe_entry(e)

    def view_entries(self):
        with self.entries_lock:
            items = list(self.entries)
        if self.folder_filter:
            items = [e for e in items if os.path.dirname(e.get("path", "")) == self.folder_filter]
        if self.search_query:
            q = self.search_query
            items = [e for e in items if fuzzy_match(q, f"{e.get('title','')} {e.get('artist','')} "
                                                        f"{os.path.basename(e.get('path',''))}")]
        if self.sort_mode == "title":
            items.sort(key=lambda e: (e.get("title", "").lower(), e.get("path", "").lower()))
        elif self.sort_mode == "artist":
            items.sort(key=lambda e: (e.get("artist", "").lower(), e.get("title", "").lower()))
        else:
            items.sort(key=lambda e: e.get("path", "").lower())
        return items

    def folder_list(self):
        with self.entries_lock:
            items = list(self._local_entries or self.entries)
        folders = sorted({os.path.dirname(e.get("path", "")) for e in items
                          if e.get("kind") == "local" and os.path.dirname(e.get("path", ""))})
        return folders

    # ---- engine glue ----
    def ensure_engine(self):
        if self.engine and self.engine.started:
            return True
        if self.engine_error:
            return False
        try:
            self.engine = MpvEngine(self.conf)
            self.engine.start("")
            self.viz.start()
            self.log("mpv engine started")
            if not self._initial_played:
                self._initial_played = True
                self.initial_play()
            return True
        except Exception as e:
            self.engine_error = str(e)
            self.log(f"engine error: {e}")
            return False

    def initial_play(self):
        url = (self.initial_url or "").strip()
        if not url:
            return
        kind, val = detect_kind(url)
        if kind == "dir":
            entries = scan_music_dirs([val])
            with self.entries_lock:
                self._local_entries = entries
                self.entries = entries
            self.scan_done = True
            if entries:
                self.play_entry(entries[0], context=entries, context_index=0)
            return
        if kind == "m3u":
            # load the m3u itself so mpv owns the playlist (queue panel mirror)
            entry = make_entry("ytplaylist", os.path.expanduser(val),
                               title=os.path.splitext(os.path.basename(val))[0])
            # parse titles for the fallback context, mpd playlist wins when loaded
            parsed = parse_m3u(os.path.expanduser(val))
            self.play_entry(entry, context=parsed or [entry], context_index=0)
            return
        entry = make_entry(kind, val, title=os.path.splitext(os.path.basename(val))[0]
                           if kind == "local" else val)
        self.play_entry(entry, context=[entry], context_index=0)

    def _load_entry_now(self, entry):
        e = self.engine
        e.load(entry.get("url") or entry.get("path"))
        if entry.get("kind") == "ytplaylist":
            e.command("set_property", "shuffle", "yes" if self.conf.get("shuffle") else "no", timeout=2)
            e.command("set_property", "loop-playlist", "inf" if self.conf.get("loop") else "no", timeout=2)
        else:
            e.command("set_property", "loop-playlist", "no", timeout=2)
        self.log(f"play: {entry.get('title') or entry.get('path')} [{entry.get('kind')}]")
        if entry.get("kind") == "local":
            if entry.get("duration") is None:
                probe_entry(entry)
                with self.entries_lock:
                    for old in list(self._local_entries) + list(self.entries):
                        if old.get("path") == entry.get("path"):
                            old.update(entry)
            self._start_waveform(entry)
        if entry.get("kind") != "ytplaylist":
            self._start_lyrics(entry)
        self.save_snapshot()

    def play_entry(self, entry, context=None, context_index=0):
        if not self.ensure_engine():
            return False
        entry = dict(entry)
        self.current_entry = entry
        if context is not None:
            self.list_context = list(context)
            self.context_index = context_index
        self.lyrics_lines = []
        self.lyrics_key = None
        self.waveform_raw = None
        self.waveform_for = None
        self._eof_handled_at = 0.0
        if entry.get("kind") == "ytvideo" and self.conf.get("cache_streams"):
            cached = self._cached_stream_path(entry)
            if cached:
                local = dict(entry, kind="local", path=cached, url=cached)
                self.current_entry = local
                self._load_entry_now(local)
                return True
            self._pending_context = (context, context_index)
            self.set_status(self.t("downloading") + " " + (entry.get("title") or ""), 6)
            self.log(f"caching stream: {entry.get('title')}")
            threading.Thread(target=self._cache_worker, args=(entry,), daemon=True).start()
            return True
        self._load_entry_now(entry)
        return True

    def _cached_stream_path(self, entry):
        cache_dir = os.path.join(CACHE_DIR, "music")
        vid = entry.get("id") or ""
        if not vid or not os.path.isdir(cache_dir):
            return None
        for name in os.listdir(cache_dir):
            if name.startswith(vid + "."):
                return os.path.join(cache_dir, name)
        return None

    def _cache_worker(self, entry):
        dest = os.path.join(CACHE_DIR, "music")
        try:
            os.makedirs(dest, exist_ok=True)
        except Exception:
            pass
        tmpl = os.path.join(dest, f"{entry.get('id') or _sha(entry.get('url',''))}.%(ext)s")
        path = download_entry(entry, dest, template=tmpl)
        with self._job_lock:
            self._dl_result = ("cache", entry, path)

    def _start_waveform(self, entry):
        path = entry.get("path") or ""
        if entry.get("kind") != "local" or self.waveform_for == path:
            return
        self.waveform_for = path

        def worker():
            raw = compute_waveform_raw(path)
            with self._job_lock:
                self._wave_result = (path, raw)
        threading.Thread(target=worker, daemon=True).start()

    def _lyrics_key(self, entry):
        return f"{entry.get('kind')}|{entry.get('path')}|{entry.get('title','')}"

    def _start_lyrics(self, entry, force=False):
        if not self.conf.get("lyrics_enabled", True):
            return
        key = self._lyrics_key(entry)
        if not force and key == self.lyrics_key:
            return
        self.lyrics_key = key
        self.lyrics_lines = []

        def worker():
            lines = []
            cache = os.path.join(CACHE_DIR, "lrc", _sha(key) + ".lrc")
            text = None
            if entry.get("path") and os.path.isfile(entry["path"]):
                sidecar = os.path.splitext(entry.get("path", ""))[0] + ".lrc"
                if os.path.isfile(sidecar):
                    try:
                        text = open(sidecar, errors="ignore").read()
                    except Exception:
                        text = None
            if text is None:
                try:
                    text = open(cache, errors="ignore").read()
                except Exception:
                    text = None
            if text is None:
                text = fetch_lyrics(entry.get("title", ""), entry.get("artist", ""),
                                     entry.get("duration") or 0)
                if text:
                    try:
                        os.makedirs(os.path.dirname(cache), exist_ok=True)
                        with open(cache, "w") as f:
                            f.write(text)
                    except Exception:
                        pass
            if text:
                lines = parse_lrc(text)
            with self._job_lock:
                self._lyrics_result = (key, lines)
        threading.Thread(target=worker, daemon=True).start()

    def process_jobs(self):
        with self._job_lock:
            yt, lyr, wave, dl = self._yt_result, self._lyrics_result, self._wave_result, self._dl_result
            pl = self._pl_result
            self._yt_result = self._lyrics_result = self._wave_result = self._dl_result = self._pl_result = None
        if pl:
            self._mpd_playlist = pl
        if lyr and lyr[0] == self.lyrics_key:
            self.lyrics_lines = lyr[1]
            if lyr[1]:
                self.log(f"lyrics: {len(lyr[1])} lines")
        if wave and self.current_entry and wave[0] == self.current_entry.get("path"):
            self.waveform_raw = wave[1]
        if yt:
            gen, entries = yt
            if gen == self._yt_gen and entries:
                with self.entries_lock:
                    self.entries = entries
                self.source_mode = "yt"
                self.cursor = 0
                self.set_status(f"YouTube: {len(entries)}")
                self.log(f"youtube search: {len(entries)} results")
        if dl:
            kind, entry, path = dl
            if kind == "cache":
                if path:
                    local = dict(entry, kind="local", path=path, url=path)
                    ctx, cidx = self._pending_context or (None, 0)
                    self._pending_context = None
                    self.play_entry(local, context=ctx, context_index=cidx)
                else:
                    self._pending_context = None
                    self.current_entry = entry
                    self._load_entry_now(entry)
            elif kind == "save":
                if path:
                    self.set_status(f"{self.t('saved_to')} {path}", 6)
                    self.log(f"saved stream: {path}")
                else:
                    self.set_status("yt-dlp download failed", 5)
                    self.log("stream save failed")

    def start_yt_search(self, query):
        if not query:
            return
        self._yt_gen += 1
        gen = self._yt_gen
        self.set_status(self.t("searching") + " " + query, 8)

        def worker():
            res = yt_search_entries(query)
            with self._job_lock:
                self._yt_result = (gen, res or [])
        threading.Thread(target=worker, daemon=True).start()

    def save_stream(self):
        entry = self.current_entry
        if self._view and self.focus == "list":
            sel = self._view[self.cursor] if 0 <= self.cursor < len(self._view) else None
            if sel and sel.get("kind") in ("ytvideo", "ytplaylist"):
                entry = sel
        if not entry:
            return
        if entry.get("kind") == "local":
            self.set_status(self.t("already_local"), 3)
            return
        dest = os.path.expanduser((self.conf.get("local_music_dirs") or ["~/Music"])[0])
        target = entry
        if entry.get("kind") == "ytplaylist" and self.engine and self.engine.state.path:
            target = make_entry("ytvideo", self.engine.state.path,
                                title=self.engine.state.title or entry.get("title", ""))
        self.set_status(self.t("downloading") + " " + (target.get("title") or ""), 8)

        def worker():
            try:
                os.makedirs(dest, exist_ok=True)
            except Exception:
                pass
            path = download_entry(target, dest)
            with self._job_lock:
                self._dl_result = ("save", target, path)
        threading.Thread(target=worker, daemon=True).start()

    # ---- playback decisions ----
    def advance(self, manual=False):
        if not self.ensure_engine():
            return
        cur = self.current_entry or {}
        if self.mode == "stop" and not manual:
            self.set_status(self.t("state_pause"), 3)
            self.engine.command("stop", timeout=2)
            return
        if self.queue:
            nxt = self.queue.pop(0)
            self.queue_history.append(nxt)
            self.play_entry(nxt, context=None)
            self.save_snapshot()
            return
        if cur.get("kind") == "ytplaylist":
            self.engine.next()
            return
        if self.list_context:
            n = len(self.list_context)
            idx = self.context_index
            if self.mode == "loop":
                nidx = (idx + 1) % n
            elif self.mode == "shuffle":
                choices = [i for i in range(n) if i != idx] or [idx]
                nidx = choices[int(time.time() * 1000) % len(choices)]
            elif self.mode == "queue":
                if self.queue_history:
                    self.queue = list(self.queue_history)
                    self.queue_history = []
                    if self.queue:
                        nxt = self.queue.pop(0)
                        self.queue_history.append(nxt)
                        self.play_entry(nxt, context=None)
                        self.save_snapshot()
                return
            else:  # list
                if idx + 1 >= n:
                    self.set_status("end of list", 4)
                    self.engine.command("stop", timeout=2)
                    return
                nidx = idx + 1
            self.play_entry(self.list_context[nidx], context=self.list_context, context_index=nidx)
            return
        self.engine.next()

    def do_next(self):
        if not self.ensure_engine():
            return
        if self.queue:
            self.advance(manual=True)
            return
        cur = self.current_entry or {}
        if cur.get("kind") == "ytplaylist" or not self.list_context:
            self.engine.next()
            return
        idx = min(self.context_index + 1, len(self.list_context) - 1)
        self.play_entry(self.list_context[idx], context=self.list_context, context_index=idx)

    def do_prev(self):
        if not self.ensure_engine():
            return
        cur = self.current_entry or {}
        if cur.get("kind") == "ytplaylist" or not self.list_context:
            self.engine.prev()
            return
        idx = max(self.context_index - 1, 0)
        self.play_entry(self.list_context[idx], context=self.list_context, context_index=idx)

    def check_watchdog(self):
        if not self.engine or not self.engine.started:
            return
        reason = self.engine.retry_reason()
        if not reason:
            return
        st = self.engine.state
        cur = self.current_entry or {}
        key = (st.playlist_pos, st.path or cur.get("path", ""))
        n = self.attempts.get(key, 0)
        if n >= 2:
            self.log(f"retry gave up ({reason}): {cur.get('title')}")
            self.set_status(f"{reason}: skip", 4)
            self.attempts.pop(key, None)
            if cur.get("kind") == "ytplaylist":
                self.engine.next()
            else:
                self.advance(manual=False)
            return
        self.attempts[key] = n + 1
        self.set_status(f"{self.t('retrying')} ({n + 1}/2): {reason}", 5)
        self.log(f"retry {n + 1}/2 ({reason}): {cur.get('title')}")
        self.engine.reload_current()

    def check_eof(self):
        if not self.engine or not self.engine.started:
            return
        e = self.engine
        if not e.eof_at or e.eof_at < e.load_at or e.eof_at == self._eof_handled_at:
            return
        if e.retry_reason():
            return
        cur = self.current_entry or {}
        if cur.get("kind") == "ytplaylist" and e.state.playlist_count > 1:
            return
        if e.max_pos < 1.0 and e.state.duration:
            return
        self._eof_handled_at = e.eof_at
        self.advance(manual=False)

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

    # ---- drawing helpers ----
    def draw_braille_rows(self, win, x, y, rows):
        for ri, row in enumerate(rows):
            run_char, run_pair, run_start = None, None, x
            cur_x = x
            for ch, pair in row + [(" ", PAIR_NORMAL)]:
                if (ch, pair) != (run_char, run_pair):
                    if run_char not in (None, " "):
                        self.add(win, y + ri, run_start, run_char * (cur_x - run_start),
                                 curses.color_pair(run_pair))
                    run_char, run_pair, run_start = ch, pair, cur_x
                cur_x += 1

    def draw_panel(self, win, x, y, w, h, title, focused):
        pair = curses.color_pair(PAIR_ACCENT if focused else PAIR_MUTED)
        top = "┌─ " + title + " "
        top = top + "─" * max(0, w - len(top) - 2) + "┐"
        self.add(win, y, x, self.clip(top, w), pair)
        for yy in range(y + 1, y + h - 1):
            self.add(win, yy, x, "│", pair)
            self.add(win, yy, x + w - 1, "│", pair)
        self.add(win, y + h - 1, x, "└" + "─" * max(0, w - 2) + "┘", pair)

    def current_meta(self):
        e = self.current_entry or {}
        md = self.engine.state.metadata if self.engine else {}
        st = self.engine.state if self.engine else EngineState()
        if e.get("kind") == "ytplaylist":
            title = st.title or md.get("title") or e.get("title") or "—"
        else:
            title = md.get("title") or e.get("title") or st.title or st.path or "—"
        artist = e.get("artist") or md.get("artist") or md.get("uploader") or md.get("channel") or ""
        year = e.get("year") or str(md.get("date") or md.get("upload_date") or "")[:4]
        codec = e.get("format") or md.get("audio_codec") or md.get("format") or ""
        bitrate = e.get("bitrate") or md.get("bitrate") or ""
        if bitrate and str(bitrate).isdigit():
            bitrate = f"{int(bitrate) // 1000} kbps"
        size = e.get("size")
        size_s = ""
        if size:
            size_s = f"{size / 1048576:.2f} MB" if size >= 1048576 else f"{size // 1024} KB"
        loc = "youtube" if str(e.get("kind", "")).startswith("yt") else \
            (os.path.dirname(e.get("path", "")) if e.get("path") else "—")
        rows = [(self.t("meta_name"), title), (self.t("meta_artist"), artist or "-"),
                (self.t("meta_year"), year or "-"), (self.t("meta_album"), e.get("album") or md.get("album") or "-"),
                (self.t("meta_type"), "audio only"), (self.t("meta_format"), str(codec).upper() or "-"),
                (self.t("meta_size"), size_s or "-"), (self.t("meta_bitrate"), str(bitrate) or "-"),
                (self.t("meta_location"), loc)]
        return rows

    # ---- mpd playlist mirror (queue panel) ----
    def refresh_playlist(self, force=False):
        if not self.engine or not self.engine.started:
            return
        now = time.monotonic()
        pos = self.engine.state.playlist_pos
        if not force and now - self._pl_at < 3.0 and pos == self._pl_pos:
            return
        self._pl_at = now
        if pos != self._pl_pos:
            self._pl_pos = pos
            if pos is not None:
                self.queue_cursor = pos
        if self._pl_thread and self._pl_thread.is_alive():
            return

        def worker():
            res = self.engine.command("get_property", "playlist", timeout=3)
            entries = (res or {}).get("data") or []
            out = []
            if isinstance(entries, list):
                for e in entries:
                    if not isinstance(e, dict):
                        continue
                    fn = e.get("filename") or ""
                    title = e.get("title") or os.path.basename(fn) or fn
                    out.append({"kind": "mpd", "path": fn, "url": fn, "title": title,
                                "artist": "", "duration": None, "id": str(e.get("id") or "")})
            with self._job_lock:
                self._pl_result = out
        self._pl_thread = threading.Thread(target=worker, daemon=True)
        self._pl_thread.start()

    def display_queue(self):
        if self._mpd_playlist:
            return self._mpd_playlist
        if self.queue:
            return self.queue
        if self.current_entry:
            return [self.current_entry]
        return []

    def draw_button(self, win, x, y, w, label, pair):
        border_pair = curses.color_pair(pair)
        self.add(win, y, x, "┌" + "─" * (w - 2) + "┐", border_pair)
        inner = self.clip(label, w - 2)
        pad_l = max(0, (w - 2 - len(inner)) // 2)
        self.add(win, y + 1, x, "│" + " " * pad_l + inner + " " * max(0, w - 2 - pad_l - len(inner)) + "│",
                 border_pair)
        self.add(win, y + 2, x, "└" + "─" * (w - 2) + "┘", border_pair)
        return (x, y, w, 3)

    # ---- gradient helpers ----
    def band_pair(self, kind, row, height):
        if not self._grad_pairs:
            return (PAIR_NORMAL, PAIR_MUTED, PAIR_ACCENT)[kind]
        steps = len(self._grad_pairs)
        idx = min(steps - 1, max(0, row * steps // max(1, height)))
        return self._grad_pairs[idx][kind]

    def draw_gradient(self, win, h, w):
        if self._grad_fill_pairs:
            key = (w, h)
            rows = self._grad_fill_cache.get(key)
            if rows is None:
                steps = len(self._grad_fill_pairs)
                denom = max(1, w + h)
                rows = []
                for y in range(h):
                    segs = []
                    cur = min(steps - 1, y * steps // denom)
                    start = 0
                    for x in range(1, w + 1):
                        idx = min(steps - 1, (x + y) * steps // denom) if x < w else -1
                        if idx != cur:
                            segs.append((start, x, self._grad_fill_pairs[cur]))
                            cur, start = idx, x
                    rows.append(segs)
                self._grad_fill_cache[key] = rows
            if self._bg_pad is None or self._bg_pad_key != key:
                try:
                    pad = curses.newpad(h, w)
                    for yy, segs in enumerate(rows):
                        for x0, x1, pid in segs:
                            if x1 > x0:
                                try:
                                    pad.addstr(yy, x0, " " * (x1 - x0), curses.color_pair(pid))
                                except Exception:
                                    pass
                    self._bg_pad, self._bg_pad_key = pad, key
                except Exception:
                    self._bg_pad = None
            if self._bg_pad is not None:
                try:
                    win.copywin(self._bg_pad, 0, 0, 0, 0, h, w, False)
                    return
                except Exception:
                    self._bg_pad = None
            for y, segs in enumerate(rows):
                for x0, x1, pid in segs:
                    if x1 > x0:
                        self.add(win, y, x0, " " * (x1 - x0), curses.color_pair(pid))
            return
        if not self._grad_pairs:
            return
        steps = len(self._grad_pairs)
        for y in range(h):
            pair = self._grad_pairs[min(steps - 1, y * steps // max(1, h))][0]
            self.add(win, y, 0, " " * w, curses.color_pair(pair))

    # ---- player screen (build-3.0.2: static disc, outlined buttons, mpd queue) ----
    def draw_player(self, win):
        h, w = win.getmaxyx()
        win.erase()
        self.draw_gradient(win, h, w)
        if self.engine_error:
            self.add(win, 2, 2, self.clip(self.engine_error, w - 4), curses.color_pair(PAIR_ERR) | curses.A_BOLD)
            self.add(win, 4, 2, "s — settings, q — quit", curses.color_pair(self.band_pair(1, 4, h)))
            return
        if not self.engine or not self.engine.started:
            self.ensure_engine()
            if self.engine_error:
                self.add(win, 2, 2, self.clip(self.engine_error, w - 4), curses.color_pair(PAIR_ERR) | curses.A_BOLD)
                self.add(win, 4, 2, "s — settings, q — quit", curses.color_pair(self.band_pair(1, 4, h)))
                return
        st = self.engine.state
        playing = bool(self.engine.started and not st.paused and st.file_loaded)
        levels, viz_src = self.viz.get_levels(playing)
        for i in range(NBANDS):
            target = levels[i] if i < len(levels) else 0.0
            alpha = 0.55 if target > self.smoothed[i] else 0.14
            self.smoothed[i] += (target - self.smoothed[i]) * alpha
            self.peaks[i] = max(target, self.peaks[i] * 0.97)
        footer_h, topbar_h = 1, 3
        lyrics_h, spectrum_h, title_h, wave_h, bar_h, buttons_h = 3, 0, 2, 3, 1, 3  # spectrum strip removed in 3.0.3
        panels_h = max(6, int(h * 0.24))
        art_h = (h - topbar_h - lyrics_h - spectrum_h - title_h - wave_h - bar_h
                 - buttons_h - panels_h - footer_h)
        if art_h < 10:
            art_h = 10
            panels_h = max(4, h - topbar_h - art_h - lyrics_h - spectrum_h - title_h
                           - wave_h - bar_h - buttons_h - footer_h)
        art_cols = min(w - 8, art_h * 2)
        art_rows = art_cols // 2
        if art_rows > art_h:
            art_rows, art_cols = art_h, art_h * 2
        art_x, art_y = max(0, (w - art_cols) // 2), topbar_h
        # exit button (outlined, top-left) + status top-right
        exit_text = f"[q] {self.t('quit_hint')}"
        self.exit_bbox = self.draw_button(win, 0, 0, len(exit_text) + 4, exit_text,
                                          PAIR_SELECT if self.hover == ("exit",) else self.band_pair(2, 0, h))
        right_top = f"{self.t('mode_word')}: {self.mode} · {self.t('artwork_word')}: {self.conf.get('artwork')} · viz {viz_src}"
        self.add(win, 0, max(0, w - 1 - len(right_top)), self.clip(right_top, w // 2),
                 curses.color_pair(self.band_pair(1, 0, h)))
        # static hero artwork, centered
        if self.conf.get("artwork") == "sphere":
            rows = render_sphere(art_cols, art_rows, self.smoothed, self.sphere_yaw)
        else:
            rows = render_braille_disc(art_cols, art_rows, self.angle)
        self.draw_braille_rows(win, art_x, art_y, rows)
        self.record_bbox = (art_x, art_y, art_cols, art_rows)
        if self.hover == ("disc",) and art_cols > 4 and art_rows > 2:
            _bp = curses.color_pair(PAIR_ACCENT)
            self.add(win, art_y, art_x, "┌" + "─" * (art_cols - 2) + "┐", _bp)
            self.add(win, art_y + art_rows - 1, art_x, "└" + "─" * (art_cols - 2) + "┘", _bp)
            for _ry in range(art_y + 1, art_y + art_rows - 1):
                self.add(win, _ry, art_x, "│", _bp)
                self.add(win, _ry, art_x + art_cols - 1, "│", _bp)
        # spectrum silhouette under the disc
        sy = art_y + art_rows
        bars = max(8, w - 4)
        center = (bars - 1) / 2.0
        style = self.conf.get("viz_style", "spectrum")
        for ci in range(bars):
            if style == "spectrum":
                dist = abs(ci - center) / max(1.0, center)
                bi = min(NBANDS - 1, int(dist * NBANDS))
                col_h = int(max(0.0, min(1.0, self.smoothed[bi])) * spectrum_h)
                for ri in range(spectrum_h):
                    if spectrum_h - 1 - ri < col_h:
                        self.add(win, sy + ri, 2 + ci, "█",
                                 curses.color_pair(self.band_pair(2, sy + ri, h)))
            elif ci % 2 == 0:
                bi = min(NBANDS - 1, int(ci * NBANDS / bars))
                col_h = int(max(0.0, min(1.0, self.smoothed[bi])) * spectrum_h)
                for ri in range(spectrum_h):
                    fb = spectrum_h - 1 - ri
                    if fb < col_h and not (style == "segments" and fb % 2 == 1 and fb > 0):
                        self.add(win, sy + ri, 2 + ci, "█",
                                 curses.color_pair(self.band_pair(2, sy + ri, h)))
        # lyrics prev/current/next centered
        ly = sy + spectrum_h
        if self.lyrics_lines:
            idx = lyric_index(self.lyrics_lines, st.time_pos)
            for off, li in ((-1, idx - 1), (0, idx), (1, idx + 1)):
                if 0 <= li < len(self.lyrics_lines):
                    txt = self.clip(self.lyrics_lines[li][1], min(w - 8, 100))
                    attr = curses.color_pair(self.band_pair(2, ly + off + 1, h)) | curses.A_BOLD if off == 0 else \
                        curses.color_pair(self.band_pair(1, ly + off + 1, h)) if off < 0 else \
                        curses.color_pair(self.band_pair(0, ly + off + 1, h))
                    self.add(win, ly + off + 1, max(0, (w - len(txt)) // 2), txt, attr)
        else:
            txt = self.t("no_lyrics")
            self.add(win, ly + 1, max(0, (w - len(txt)) // 2), txt,
                     curses.color_pair(self.band_pair(1, ly + 1, h)))
        # track name + artist above the progress bar
        meta = self.current_meta()
        title = meta[0][1] if meta else "—"
        parts = [val for _lab, val in meta[1:4] if val and val != "-"]
        ty = ly + lyrics_h
        txt = self.clip(title, w - 8)
        self.add(win, ty, max(0, (w - len(txt)) // 2), txt,
                 curses.color_pair(self.band_pair(2, ty, h)) | curses.A_BOLD)
        sub = " • ".join(parts) if parts else "—"
        txt = self.clip(sub, w - 8)
        self.add(win, ty + 1, max(0, (w - len(txt)) // 2), txt,
                 curses.color_pair(self.band_pair(1, ty + 1, h)))
        # waveform (3 rows)
        wy = ty + title_h
        ww = w - 4
        if self.waveform_raw:
            _wk = (self.waveform_for, ww, bool(self.conf.get("waveform_smooth", True)))
            if self._wave_cache_key != _wk:
                self._wave_cache_key = _wk
                self._wave_cache = resample_waveform(self.waveform_raw, ww, _wk[2])
            levels_wave = self._wave_cache
        else:
            levels_wave = [0] * ww
        pos_frac = (st.time_pos / st.duration) if st.duration else 0.0
        for ri in range(3):
            _x = 2
            _ch = _pr = None
            _start = _x
            for ci, lvl in enumerate(levels_wave + [0]):
                ch = WAVEFORM_COLUMNS[max(0, min(5, lvl))][ri] if ci < len(levels_wave) else " "
                played = ci / max(1, ww) <= pos_frac
                pr = self.band_pair(2 if played else 1, wy + ri, h)
                if (ch, pr) != (_ch, _pr):
                    if _ch not in (None, " "):
                        self.add(win, wy + ri, _start, _ch * (_x - _start), curses.color_pair(_pr))
                    _ch, _pr, _start = ch, pr, _x
                _x += 1
        self.waveform_bbox = (2, wy, ww, wave_h)
        # thick progress bar with times at both ends
        by2 = wy + wave_h
        t_left = f"[{fmt_time(st.time_pos)}]"
        t_right = fmt_time(st.duration)
        self.add(win, by2, 2, t_left, curses.color_pair(self.band_pair(2, by2, h)) | curses.A_BOLD)
        bar_x = 2 + len(t_left) + 1
        bar_w = max(10, w - bar_x - len(t_right) - 3)
        head_i = max(0, min(bar_w - 1, int(pos_frac * bar_w)))
        _bp_acc = curses.color_pair(self.band_pair(2, by2, h))
        _bp_mut = curses.color_pair(self.band_pair(1, by2, h))
        if head_i > 0:
            self.add(win, by2, bar_x, "█" * head_i, _bp_acc)
        self.add(win, by2, bar_x + head_i, "◆", _bp_acc | curses.A_BOLD)
        if head_i + 1 < bar_w:
            self.add(win, by2, bar_x + head_i + 1, "▒" * (bar_w - head_i - 1), _bp_mut)
        self.progress_bbox = (bar_x, by2, bar_w, 1)
        self.add(win, by2, bar_x + bar_w + 1, t_right, curses.color_pair(self.band_pair(1, by2, h)))
        # outlined transport buttons (clickable)
        btn_y = by2 + bar_h
        total_bw = 9 + 2 + 16 + 2 + 9
        bx = max(0, (w - total_bw) // 2)
        self.btn_prev = self.draw_button(win, bx, btn_y, 9, "<<",
                                         PAIR_SELECT if self.hover == ("prev",) else self.band_pair(1, btn_y, h))
        play_label = "❚❚ PAUSE" if playing else "▶ PLAY"
        self.btn_play = self.draw_button(win, bx + 11, btn_y, 16, play_label,
                                         PAIR_SELECT if self.hover == ("play",) else self.band_pair(2, btn_y, h))
        self.btn_next = self.draw_button(win, bx + 29, btn_y, 9, ">>",
                                         PAIR_SELECT if self.hover == ("next",) else self.band_pair(1, btn_y, h))
        # volume on the buttons row, right side
        vol = int(round(st.volume)) if self.engine and self.engine.started else int(self.conf.get("volume", 70))
        volf = max(0, min(16, vol * 16 // 100))
        vol_s = f"{self.t('volume_bar')} [" + "█" * volf + "▒" * (16 - volf) + f"] {vol}%"
        self.add(win, btn_y + 1, max(bx + total_bw + 2, w - 2 - len(vol_s)), vol_s,
                 curses.color_pair(self.band_pair(0, btn_y + 1, h)))
        # playlist queue panel (mpv playlist mirror), full width
        py = btn_y + buttons_h
        bh = max(4, h - footer_h - py)
        dq = self.display_queue()
        self._view = dq
        cur_idx = st.playlist_pos if (self._mpd_playlist and st.playlist_pos is not None) else -1
        if cur_idx < 0 and dq:
            cur_path = (self.current_entry or {}).get("path", "")
            for i, e in enumerate(dq):
                if e.get("path") == cur_path:
                    cur_idx = i
                    break
        if self.queue_cursor >= len(dq):
            self.queue_cursor = max(0, len(dq) - 1)
        qtitle = f"{self.t('queue')} · mpv [{len(dq)}]"
        self.draw_panel(win, 0, py, w, bh, qtitle, True)
        self.queue_bbox = (0, py, w, bh)
        self.list_bbox = None
        inner_h = bh - 2
        if self.queue_cursor < self.queue_scroll:
            self.queue_scroll = self.queue_cursor
        if inner_h > 0 and self.queue_cursor >= self.queue_scroll + inner_h:
            self.queue_scroll = self.queue_cursor - inner_h + 1
        if not dq:
            self.add(win, py + 1, 2, self.clip(self.t("queue_empty"), w - 4),
                     curses.color_pair(PAIR_MUTED))
        for ri in range(inner_h):
            idx = self.queue_scroll + ri
            if idx >= len(dq):
                break
            e = dq[idx]
            dur = fmt_time(e.get("duration")) if e.get("duration") is not None else ""
            marker = "▶" if idx == cur_idx else " "
            text = f"{marker} {idx + 1} {e.get('title') or e.get('path')}"
            yy2 = py + 1 + ri
            avail = w - 4 - len(dur) - 1
            if idx == self.queue_cursor:
                self.add(win, yy2, 1, " " * (w - 2), curses.color_pair(PAIR_SELECT))
                self.add(win, yy2, 1, self.clip(text, avail), curses.color_pair(PAIR_SELECT))
                if dur:
                    self.add(win, yy2, w - 2 - len(dur), dur, curses.color_pair(PAIR_SELECT))
            else:
                pair = curses.color_pair(PAIR_ACCENT) if self.hover == ("queue", idx) else \
                    curses.color_pair(self.band_pair(0, yy2, h)) if idx == cur_idx else \
                    curses.color_pair(PAIR_NORMAL)
                self.add(win, yy2, 1, self.clip(text, avail), pair)
                if dur:
                    self.add(win, yy2, w - 2 - len(dur), dur, curses.color_pair(PAIR_MUTED))
        msg = self.status_msg if time.monotonic() < self.status_until else ""
        hover_hint = ""
        if self.hover:
            _hints = {"exit": "hover_exit", "prev": "hover_prev", "play": "hover_play",
                      "next": "hover_next", "disc": "hover_disc", "wave": "hover_wave",
                      "progress": "hover_wave", "queue": "hover_queue"}
            if self.hover[0] in _hints:
                hover_hint = self.t(_hints[self.hover[0]])
        footer = (msg + "   " if msg else (hover_hint + "   " if hover_hint else "")) + self.t("hints")
        self.add(win, h - 1, 2, self.clip(footer, w - 4),
                 curses.color_pair(self.band_pair(1, h - 1, h)))

    def quality_label(self, fmt):
        for name, val in QUALITY_MAP.items():
            if val == fmt:
                return name
        return fmt

    def settings_rows_for(self, conf):
        onoff = lambda b: self.t("on") if b else self.t("off")  # noqa: E731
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
            ("cache_streams", self.t("cache_streams"), "toggle", onoff(conf.get("cache_streams"))),
            ("lyrics_enabled", self.t("lyrics_on"), "toggle", onoff(conf.get("lyrics_enabled"))),
            ("waveform_smooth", self.t("wave_smooth"), "toggle", onoff(conf.get("waveform_smooth"))),
            ("restore_session", self.t("restore_session"), "toggle", onoff(conf.get("restore_session"))),
            ("theme", self.t("theme"), "cycle", conf.get("theme", "catppuccin")),
            ("artwork", self.t("artwork"), "cycle", conf.get("artwork", "disc")),
            ("spin_speed", self.t("spin"), "slider", f"{float(conf.get('spin_speed', 1.0)):.2f}x"),
            ("language", self.t("language"), "cycle", "Русский" if self.lang == "ru" else "English"),
            ("reset", self.t("reset"), "action", "⟲"),
            ("back", self.t("back"), "action", "↵"),
        ]

    def draw_settings(self, win):
        h, w = win.getmaxyx()
        win.erase()
        conf = self.draft if self.draft is not None else self.conf
        self.add(win, 0, 2, self.t("settings"), curses.color_pair(PAIR_ACCENT) | curses.A_BOLD)
        self.add(win, 1, 2, self.clip(self.t("settings_save") + "  ·  " + self.t("edit_hint"), w - 4),
                 curses.color_pair(PAIR_MUTED))
        rows = self.settings_rows_for(conf)
        if self.settings_index >= len(rows):
            self.settings_index = len(rows) - 1
        y = 3
        for i, (key, label, _kind, value) in enumerate(rows):
            if y >= h - 2:
                break
            cur = "▶ " if i == self.settings_index else "  "
            if self.editing_key == key:
                value = self.url_buffer + "▌"
            line = f"{cur}{label}: {value}"
            if i == self.settings_index:
                try:
                    win.addstr(y, 1, self.clip(" " + line, w - 2), curses.color_pair(PAIR_SELECT))
                except Exception:
                    pass
            else:
                self.add(win, y, 2, self.clip(line, w - 4), curses.color_pair(PAIR_NORMAL))
            y += 1
        if self.status_msg and time.monotonic() < self.status_until:
            self.add(win, h - 1, 2, self.clip(self.status_msg, w - 4), curses.color_pair(PAIR_ACCENT2))

    def draw_help(self, win):
        h, w = win.getmaxyx()
        lines = [
            "p / SPACE — play/pause        n / b — next / prev",
            "← / → — seek ∓5s              1 / 2 — volume ±5%",
            "↑ / ↓ — cursor                Tab — list ↔ queue focus",
            "Enter — play selected         a — add to queue (queue focus: add all)",
            "d — remove from queue         u / D — reorder queue item",
            "/ — local fuzzy search        /s:query — YouTube search (Enter)",
            "f — folder filter             c — clear filter   T — sort cycle",
            "m — play mode cycle           x — mute",
            "w — waveform smooth/raw       y — save stream to local music",
            "l — retry lyrics              r — reload current track",
            ", / . — rotate record         mouse drag record — scrub, click — pause",
            "s — settings                  t — console log   ? — this help",
            "Esc — reset view              q — quit",
        ]
        bw, bh = min(w - 4, 76), len(lines) + 4
        x0, y0 = max(0, (w - bw) // 2), max(0, (h - bh) // 2)
        for yy in range(y0, min(h, y0 + bh)):
            self.add(win, yy, x0, " " * bw, curses.color_pair(PAIR_SELECT))
        for i, line in enumerate(lines):
            self.add(win, y0 + 2 + i, x0 + 3, self.clip(line, bw - 6), curses.color_pair(PAIR_NORMAL))

    def draw_log(self, win):
        h, w = win.getmaxyx()
        win.erase()
        self.add(win, 0, 2, self.t("log_title") + " (t/Esc)", curses.color_pair(PAIR_ACCENT) | curses.A_BOLD)
        rows = h - 3
        end = len(self.logs) - self.log_scroll
        start = max(0, end - rows)
        for i, line in enumerate(self.logs[start:end]):
            self.add(win, 2 + i, 2, self.clip(line, w - 4), curses.color_pair(PAIR_NORMAL))

    # ---- settings changes (on draft) ----
    def apply_runtime_conf(self):
        if not self.engine or not self.engine.started:
            return
        e = self.engine
        e.command("set_property", "volume", self.conf.get("volume", 70), timeout=2)
        e.command("set_property", "shuffle", "yes" if self.conf.get("shuffle") else "no", timeout=2)
        if (self.current_entry or {}).get("kind") == "ytplaylist":
            e.command("set_property", "loop-playlist", "inf" if self.conf.get("loop") else "no", timeout=2)

    def cycle_value(self, key, delta, conf):
        if key == "quality":
            fmts = QUALITY_FORMATS
            cur = fmts.index(conf["ytdl_format"]) if conf.get("ytdl_format") in fmts else 0
            conf["ytdl_format"] = fmts[(cur + delta) % len(fmts)]
        elif key == "theme":
            names = THEME_NAMES + (["legacy"] if load_custom_colors() else [])
            cur = names.index(conf["theme"]) if conf.get("theme") in names else 0
            conf["theme"] = names[(cur + delta) % len(names)]
            self.setup_theme(conf["theme"])
        elif key == "viz_style":
            cur = VIZ_STYLES.index(conf["viz_style"]) if conf.get("viz_style") in VIZ_STYLES else 0
            conf["viz_style"] = VIZ_STYLES[(cur + delta) % len(VIZ_STYLES)]
        elif key == "artwork":
            cur = ARTWORKS.index(conf["artwork"]) if conf.get("artwork") in ARTWORKS else 0
            conf["artwork"] = ARTWORKS[(cur + delta) % len(ARTWORKS)]
        elif key == "language":
            langs = ["ru", "en"]
            conf["lang"] = langs[(langs.index(self.lang) + delta) % 2]
            self.lang = conf["lang"]

    def change_setting(self, key, delta, conf):
        if key in BOOL_KEYS or key in ("cache_streams", "lyrics_enabled", "waveform_smooth", "restore_session"):
            conf[key] = not conf.get(key, False)
        elif key == "volume":
            conf["volume"] = max(0, min(130, int(conf.get("volume", 70)) + delta * 5))
        elif key == "spin_speed":
            conf["spin_speed"] = round(max(0.0, min(3.0, float(conf.get("spin_speed", 1.0)) + delta * 0.25)), 2)
        else:
            self.cycle_value(key, delta, conf)

    def open_settings(self):
        self.draft = json.loads(json.dumps(self.conf))
        self.settings_index = 0
        self.editing_key = None
        self.screen = "settings"

    def save_and_exit_settings(self):
        old = self.conf
        new = self.draft if self.draft is not None else self.conf
        self.conf = new
        self.lang = new.get("lang", self.lang)
        save_config(self.conf)
        self.setup_theme(self.conf.get("theme"))
        self.apply_runtime_conf()
        self.draft = None
        self.editing_key = None
        self.screen = "player"
        self.set_status(self.t("saved"))
        self.log("settings saved")
        if old.get("local_music_dirs") != new.get("local_music_dirs"):
            self.source_mode = "local"
            self.start_scan()
        if old.get("playlist_url") != new.get("playlist_url") and new.get("playlist_url"):
            self.initial_url = new["playlist_url"]
            self.ensure_engine()
            if self.engine and self.engine.started:
                self._initial_played = True
                self.initial_play()

    def cancel_settings(self):
        self.draft = None
        self.editing_key = None
        self.lang = self.conf.get("lang", self.lang)
        self.setup_theme(self.conf.get("theme"))
        self.screen = "player"

    def handle_settings_key(self, win, key):
        conf = self.draft if self.draft is not None else self.conf
        rows = self.settings_rows_for(conf)
        if self.editing_key:
            ekey = self.editing_key
            if key == 27:
                self.editing_key = None
            elif key in (10, 13, curses.KEY_ENTER):
                if ekey == "url":
                    conf["playlist_url"] = normalize_url(self.url_buffer)
                elif ekey == "local_dirs":
                    conf["local_music_dirs"] = [d.strip() for d in self.url_buffer.split(",") if d.strip()] or ["~/Music"]
                self.editing_key = None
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
        if self.settings_index >= len(rows):
            self.settings_index = len(rows) - 1
        cur_key = rows[self.settings_index][0] if rows else "back"
        if key in (ord("s"), ord("S")):
            self.save_and_exit_settings()
        elif key in (27, ord("q"), ord("Q")):
            self.cancel_settings()
        elif key in (curses.KEY_UP,):
            self.settings_index = (self.settings_index - 1) % len(rows)
        elif key in (curses.KEY_DOWN,):
            self.settings_index = (self.settings_index + 1) % len(rows)
        elif key in (curses.KEY_LEFT, curses.KEY_RIGHT):
            delta = 1 if key == curses.KEY_RIGHT else -1
            if cur_key not in ("url", "local_dirs", "reset", "back"):
                self.change_setting(cur_key, delta, conf)
        elif key in (10, 13, curses.KEY_ENTER, ord(" ")):
            if cur_key == "url":
                self.editing_key = "url"
                self.url_buffer = conf.get("playlist_url", "")
            elif cur_key == "local_dirs":
                self.editing_key = "local_dirs"
                self.url_buffer = ", ".join(conf.get("local_music_dirs") or [])
            elif cur_key == "back":
                self.save_and_exit_settings()
            elif cur_key == "reset":
                keep = {"playlist_url": conf.get("playlist_url", ""), "lang": conf.get("lang", self.lang)}
                self.draft = dict(DEFAULT_CONFIG)
                self.draft.update(keep)
                self.lang = self.draft["lang"]
                self.setup_theme(self.draft.get("theme"))
            elif cur_key not in ("volume", "spin_speed"):
                self.change_setting(cur_key, 1, conf)
        return False

    # ---- search mode ----
    def handle_search_key(self, key):
        if key == 27:
            self.search_active = False
            self.search_buffer = ""
            self.search_query = ""
            if self.source_mode == "yt":
                self.source_mode = "local"
                if self._local_entries:
                    with self.entries_lock:
                        self.entries = list(self._local_entries)
                else:
                    self.start_scan()
            self.cursor = 0
            return
        if key in (10, 13, curses.KEY_ENTER):
            q = self.search_buffer.strip()
            self.search_active = False
            if q.startswith("s:"):
                self.start_yt_search(q[2:].strip())
            else:
                self.search_query = q
                self.cursor = 0
            return
        if key in (curses.KEY_BACKSPACE, 127, 8):
            self.search_buffer = self.search_buffer[:-1]
        elif 32 <= key < 0x110000:
            try:
                ch = chr(key)
            except Exception:
                ch = ""
            if ch.isprintable():
                self.search_buffer += ch
        if self.source_mode == "local":
            self.search_query = "" if self.search_buffer.startswith("s:") else self.search_buffer
            self.cursor = 0

    # ---- browse keys ----
    def handle_player_key(self, key):
        """Browse keys (3.0.2): queue panel is the mpv playlist mirror."""
        if key in (ord("q"), ord("Q")):
            return True
        dq = self.display_queue()
        self._view = dq
        if key == 9 or key == curses.KEY_BTAB:
            self.focus = "queue"
            return False
        if key == curses.KEY_UP:
            self.queue_cursor = max(0, self.queue_cursor - 1)
            return False
        if key == curses.KEY_DOWN:
            self.queue_cursor = min(max(0, len(dq) - 1), self.queue_cursor + 1)
            return False
        if key in (10, 13, curses.KEY_ENTER):
            if self._mpd_playlist and self.engine and self.engine.started \
                    and 0 <= self.queue_cursor < len(self._mpd_playlist):
                self.engine.command("playlist-play-index", self.queue_cursor, timeout=5)
                self.refresh_playlist(force=True)
            elif 0 <= self.queue_cursor < len(self.queue):
                entry = self.queue.pop(self.queue_cursor)
                self.queue_history.append(entry)
                self.play_entry(entry, context=None)
                self.save_snapshot()
            return False
        if key in (ord("p"), ord("P"), ord(" ")):
            if self.ensure_engine():
                self.engine.toggle_pause()
        elif key in (ord("n"), ord("N")):
            self.do_next()
        elif key == ord("b"):
            self.do_prev()
        elif key == curses.KEY_RIGHT:
            if self.ensure_engine():
                self.engine.seek(5)
        elif key == curses.KEY_LEFT:
            if self.ensure_engine():
                self.engine.seek(-5)
        elif key in (ord("1"), ord("+"), ord("=")):
            self.conf["volume"] = max(0, min(130, int(self.conf.get("volume", 70)) + 5))
            save_config(self.conf)
            if self.engine and self.engine.started:
                self.engine.set_volume(self.conf["volume"])
        elif key in (ord("2"), ord("-")):
            self.conf["volume"] = max(0, min(130, int(self.conf.get("volume", 70)) - 5))
            save_config(self.conf)
            if self.engine and self.engine.started:
                self.engine.set_volume(self.conf["volume"])
        elif key in (ord("x"), ord("X")):
            if self.ensure_engine():
                st = self.engine.state
                if st.volume > 0:
                    self.mute_prev = st.volume
                    self.engine.set_volume(0)
                else:
                    self.engine.set_volume(self.mute_prev or self.conf.get("volume", 70))
        elif key in (ord("m"), ord("M")):
            idx = (self.MODES.index(self.mode) + 1) % len(self.MODES)
            self.mode = self.MODES[idx]
            self.set_status(f"{self.t('mode_word')}: {self.mode}", 3)
            self.log(f"play mode: {self.mode}")
            if self.engine and self.engine.started:
                self.engine.command("set_property", "shuffle",
                                    "yes" if self.mode == "shuffle" else "no", timeout=2)
                if (self.current_entry or {}).get("kind") == "ytplaylist":
                    self.engine.command("set_property", "loop-playlist",
                                        "inf" if self.mode == "loop" else "no", timeout=2)
            self.save_snapshot()
        elif key == ord("a"):
            self.set_status(f"{self.t('queue')} · mpv", 3)
        elif key == ord("d"):
            if self._mpd_playlist and self.engine and self.engine.started \
                    and 0 <= self.queue_cursor < len(self._mpd_playlist):
                self.engine.command("playlist-remove", self.queue_cursor, timeout=3)
                self.refresh_playlist(force=True)
                self.set_status("- queue", 3)
        elif key == ord("u"):
            if self._mpd_playlist and self.queue_cursor > 0 and self.engine and self.engine.started:
                i = self.queue_cursor
                self.engine.command("playlist-move", i, i - 1, timeout=3)
                self.queue_cursor -= 1
                self.refresh_playlist(force=True)
        elif key == ord("D"):
            if self._mpd_playlist and self.queue_cursor < len(self._mpd_playlist) - 1 \
                    and self.engine and self.engine.started:
                i = self.queue_cursor
                self.engine.command("playlist-move", i, i + 1, timeout=3)
                self.queue_cursor += 1
                self.refresh_playlist(force=True)
        elif key in (ord("w"), ord("W")):
            self.conf["waveform_smooth"] = not self.conf.get("waveform_smooth", True)
            save_config(self.conf)
            self.set_status(f"waveform: {'smooth' if self.conf['waveform_smooth'] else 'raw'}", 3)
        elif key in (ord("y"), ord("Y")):
            self.save_stream()
        elif key in (ord("l"), ord("L")):
            if self.current_entry:
                key_s = self._lyrics_key(self.current_entry)
                try:
                    os.unlink(os.path.join(CACHE_DIR, "lrc", _sha(key_s) + ".lrc"))
                except Exception:
                    pass
                self.lyrics_key = None
                self._start_lyrics(self.current_entry, force=True)
                self.set_status(self.t("lyrics_retry"), 3)
        elif key in (ord("s"), ord("S")):
            self.ensure_engine()
            self.open_settings()
        elif key == ord("t"):
            self.show_log = True
            self.log_scroll = 0
        elif key == ord("?") or key == ord("h"):
            self.show_help = True
        elif key in (ord("k"), ord("K")):
            self.set_status("redraw", 1)
        elif key in (ord("r"), ord("R")):
            if self.ensure_engine():
                self.attempts.clear()
                self.set_status(self.t("retrying"), 3)
                self.engine.reload_current()
        elif key == 27:  # Esc: cursor back to the playing entry
            if self.engine and self.engine.state.playlist_pos is not None:
                self.queue_cursor = self.engine.state.playlist_pos
            self.focus = "queue"
        elif key == ord(","):
            self.angle -= math.pi / 12
        elif key == ord("."):
            self.angle += math.pi / 12
        return False

    def handle_mouse(self, win):
        # State-based drag (this curses has no BUTTON1_DRAGGED constant):
        # while a seek drag is active, any non-release event is motion.
        try:
            _mid, x, y, _z, bstate = curses.getmouse()
        except Exception:
            return
        if bstate & (curses.BUTTON1_PRESSED | curses.BUTTON1_RELEASED):
            self.log(f"mouse x={x} y={y} state={bstate:o} wave={self.wave_dragging}")
        now = time.monotonic()
        released = bool(bstate & curses.BUTTON1_RELEASED)
        pressed = bool(bstate & curses.BUTTON1_PRESSED)
        if self.wave_dragging:
            if released:
                self.wave_dragging = False
                self._seek_bbox = None
                return
            bbox = self._seek_bbox or self.waveform_bbox
            if bbox and self.engine and self.engine.started and self.engine.state.duration:
                bx, _by, bw, _bh = bbox
                frac = max(0.0, min(1.0, (x - bx) / max(1, bw)))
                self.engine.command("seek", frac * self.engine.state.duration, "absolute", timeout=2)
            return
        if self.dragging and self.record_bbox:
            rx, ry, rw, rh = self.record_bbox
            if released:
                total, moved = self.dragging["total"], self.dragging["moved"]
                self.dragging = None
                inside_now = rx <= x < rx + rw and ry <= y < ry + rh
                if moved and self.conf.get("artwork") != "sphere" and self.engine \
                        and self.engine.started and self.engine.state.duration:
                    self.engine.seek(total / (2 * math.pi) * self.engine.state.duration)
                elif not moved and inside_now and self.ensure_engine():
                    self.engine.toggle_pause()
                return
            a = pointer_angle(x, y, rx + rw / 2.0, ry + rh / 2.0, rw / 2.0, rh / 2.0)
            d = angle_delta(self.dragging["angle"], a)
            self.dragging["angle"] = a
            self.dragging["total"] += d
            self.dragging["moved"] = True
            if self.conf.get("artwork") == "sphere":
                self.sphere_yaw += d * 2.0
            else:
                self.angle += d
            return

        def inside(bbox):
            return bbox and bbox[0] <= x < bbox[0] + bbox[2] and bbox[1] <= y < bbox[1] + bbox[3]

        self.hover = None
        for _hk, _bbox in (("exit", self.exit_bbox), ("prev", self.btn_prev), ("play", self.btn_play),
                           ("next", self.btn_next), ("disc", self.record_bbox),
                           ("wave", self.waveform_bbox), ("progress", self.progress_bbox)):
            if inside(_bbox):
                self.hover = (_hk,)
                break
        if self.hover is None and self.queue_bbox and inside(self.queue_bbox):
            _qi = self.queue_scroll + (y - self.queue_bbox[1] - 1)
            if 0 <= _qi < len(self.display_queue()):
                self.hover = ("queue", _qi)

        if pressed:
            if inside(self.exit_bbox):
                self.quit_requested = True
                return
            if inside(self.btn_prev):
                self.do_prev()
                return
            if inside(self.btn_play):
                if self.ensure_engine():
                    self.engine.toggle_pause()
                return
            if inside(self.btn_next):
                self.do_next()
                return
            for bbox in (self.waveform_bbox, self.progress_bbox):
                if inside(bbox):
                    self.wave_dragging = True
                    self._seek_bbox = bbox
                    if self.engine and self.engine.started and self.engine.state.duration:
                        frac = max(0.0, min(1.0, (x - bbox[0]) / max(1, bbox[2])))
                        self.engine.command("seek", frac * self.engine.state.duration,
                                            "absolute", timeout=2)
                    return
        # wheel: seek over disc/waveform/progress, volume over the volume text
        wheel_down = getattr(curses, "BUTTON5_PRESSED", 0) and (bstate & curses.BUTTON5_PRESSED)
        wheel_up = getattr(curses, "BUTTON4_PRESSED", 0) and (bstate & curses.BUTTON4_PRESSED)
        if wheel_down or wheel_up:
            delta = 1 if wheel_down else -1
            if inside(self.record_bbox) or inside(self.waveform_bbox) or inside(self.progress_bbox):
                if self.ensure_engine():
                    self.engine.seek(delta * 10)
                return
            if self.btn_next and y == self.btn_next[1] + 1 and x >= self.btn_next[0] + self.btn_next[2]:
                self.conf["volume"] = max(0, min(130, int(self.conf.get("volume", 70)) - delta * 5))
                save_config(self.conf)
                if self.engine and self.engine.started:
                    self.engine.set_volume(self.conf["volume"])
                return
        # right-click: disc cycles play mode, queue row removes that entry
        if bstate & getattr(curses, "BUTTON3_PRESSED", 0):
            if inside(self.record_bbox):
                self.handle_player_key(ord("m"))
                return
            if self.queue_bbox and inside(self.queue_bbox):
                idx = self.queue_scroll + (y - self.queue_bbox[1] - 1)
                if self._mpd_playlist and 0 <= idx < len(self._mpd_playlist) \
                        and self.engine and self.engine.started:
                    self.queue_cursor = idx
                    self.engine.command("playlist-remove", idx, timeout=3)
                    self.refresh_playlist(force=True)
                return
        # middle-click disc: play/pause
        if bstate & getattr(curses, "BUTTON2_PRESSED", 0) and inside(self.record_bbox):
            if self.ensure_engine():
                self.engine.toggle_pause()
            return
        # queue panel: wheel, click select, double-click jump
        if self.queue_bbox and inside(self.queue_bbox):
            _bx, by, _bw, _bh = self.queue_bbox
            wheel_down = getattr(curses, "BUTTON5_PRESSED", 0) and (bstate & curses.BUTTON5_PRESSED)
            wheel_up = getattr(curses, "BUTTON4_PRESSED", 0) and (bstate & curses.BUTTON4_PRESSED)
            n = len(self.display_queue())
            if wheel_down or wheel_up:
                delta = 1 if wheel_down else -1
                self.queue_cursor = max(0, min(max(0, n - 1), self.queue_cursor + delta))
                return
            if pressed:
                row = y - by - 1
                idx = self.queue_scroll + row
                if 0 <= idx < n:
                    self.focus = "queue"
                    double = (self._last_click[0] == idx and now - self._last_click[2] < 0.5)
                    self.queue_cursor = idx
                    self._last_click = (idx, 2, now)
                    if double:
                        if self._mpd_playlist and self.engine and self.engine.started:
                            self.engine.command("playlist-play-index", idx, timeout=5)
                            self.refresh_playlist(force=True)
                        elif 0 <= idx < len(self.queue):
                            entry = self.queue.pop(idx)
                            self.queue_history.append(entry)
                            self.play_entry(entry, context=None)
                            self.save_snapshot()
                return
        # disc press starts a rotate/scrub drag (click without motion = pause)
        if pressed and inside(self.record_bbox):
            rx, ry, rw, rh = self.record_bbox
            self.dragging = {"angle": pointer_angle(x, y, rx + rw / 2.0, ry + rh / 2.0, rw / 2.0, rh / 2.0),
                             "total": 0.0, "moved": False}
            return

    def run(self, win):
        self.setup_theme()
        curses.curs_set(0)
        win.nodelay(True)
        win.timeout(50)
        win.keypad(True)
        try:
            curses.mousemask(curses.ALL_MOUSE_EVENTS | curses.REPORT_MOUSE_POSITION)
        except Exception:
            pass
        self.scan_done = True  # 3.0.2: no local library panel/scan
        try:
            if self.screen == "player":
                self.ensure_engine()
            while True:
                now = time.monotonic()
                dt = now - self._last_tick
                self._last_tick = now
                if self.screen == "player" and self.engine and self.engine.started:
                    st = self.engine.state
                    playing = not st.paused and st.file_loaded
                    if playing and not self.dragging:
                        self.angle += dt * (2 * math.pi / 1.8) * float(self.conf.get("spin_speed", 1.0))
                    if playing:
                        self.sphere_yaw += dt * 0.5
                    self.process_jobs()
                    self.refresh_playlist()
                    self.check_watchdog()
                    self.check_eof()
                    if st.title:
                        self.notify(st.title)
                        if (self.current_entry or {}).get("kind") == "ytplaylist" \
                                and st.title != self._lyrics_title_seen:
                            self._lyrics_title_seen = st.title
                            md = st.metadata or {}
                            synth = {"kind": "ytvideo", "path": st.path or st.title,
                                     "url": st.path or "", "title": st.title,
                                     "artist": md.get("artist") or md.get("uploader")
                                     or md.get("channel") or "",
                                     "duration": st.duration or None}
                            self._start_lyrics(synth)
                h, w = win.getmaxyx()
                if h < 32 or w < 90:
                    win.erase()
                    self.add(win, 0, 0, self.t("too_small") + " (90x32)", curses.color_pair(PAIR_WARN))
                    win.refresh()
                elif self.screen == "settings":
                    self.draw_settings(win)
                    win.refresh()
                else:
                    self.draw_player(win)
                    if self.show_help:
                        self.draw_help(win)
                    elif self.show_log:
                        self.draw_log(win)
                    win.refresh()
                key = win.getch()
                if key == -1:
                    continue
                if key == curses.KEY_MOUSE:
                    if self.screen == "player" and not self.show_help and not self.show_log:
                        self.handle_mouse(win)
                        if self.quit_requested:
                            break
                    continue
                if h < 32 or w < 90:
                    if key in (ord("q"), 27):
                        break
                    continue
                if self.show_help:
                    self.show_help = False
                    continue
                if self.show_log:
                    if key in (curses.KEY_UP,):
                        self.log_scroll = min(len(self.logs), self.log_scroll + 1)
                    elif key in (curses.KEY_DOWN,):
                        self.log_scroll = max(0, self.log_scroll - 1)
                    elif key in (27, ord("q"), ord("t")):
                        self.show_log = False
                    continue
                # search removed in 3.0.2
                if self.screen == "settings":
                    self.handle_settings_key(win, key)
                elif self.handle_player_key(key):
                    break
        finally:
            self.save_snapshot()
            self.viz.stop()
            if self.engine:
                self.engine.stop()
            if self._log_f:
                try:
                    self._log_f.close()
                except Exception:
                    pass


def run_app(conf, initial_url=None, start_settings=False):
    os.environ.setdefault("ESCDELAY", "25")
    locale.setlocale(locale.LC_ALL, "")

    def _sig(*_a):
        raise KeyboardInterrupt
    # so tmux kill-session / terminal close still runs App.run's finally cleanup
    for sig_name in ("SIGTERM", "SIGHUP"):
        if hasattr(signal, sig_name):
            try:
                signal.signal(getattr(signal, sig_name), _sig)
            except Exception:
                pass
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
