# PlaylistPlayer — build-2

**ENG**

Build-2 is a rewrite: PlaylistPlayer is now **one own TUI application**
instead of tmux + cava + mpv + a Tkinter settings window glued together
by a launcher script.

- **Own TUI** (`plp_tui.py`, stdlib `curses` only, no extra Python deps):
  player screen, settings menu, help overlay — all in one place.
- **Spinning vinyl record**: rotates while the track plays, freezes on
  pause. Drag it with the mouse to scrub, click it to play/pause,
  `,`/`.` rotate it by hand.
- **Built-in visualizer** (cava replacement): reads the PulseAudio/
  PipeWire monitor via `parec` or `ffmpeg -f pulse`, falls back to a
  demo animation when no monitor source is available.
- **Engine inside**: `mpv` is launched and driven over its IPC unix
  socket from Python (stdlib `socket`, no `socat`). yt-dlp runs through
  mpv's ytdl hook as before.
- **403 fix**: build-1's `prefetch` + `gapless` defaults provoked
  intermittent googlevideo `HTTP 403` at track transitions and whole
  tracks got skipped. In build-2 both default **off** (the installer
  also turns them off in an existing build-1 config), and the player
  retries a failed/stalling/instantly-ending track up to 2 times with
  a fresh stream extraction before skipping it.

## Install

Dependencies on any distro: `python3`, `mpv`, `yt-dlp`, `ffmpeg`
(visualizer). Optional: `parec` (pulseaudio-utils / pipewire-pulse),
`notify-send`, a JS runtime (`node`/`deno`/`bun`) so yt-dlp can use
its regular clients instead of limited fallbacks.

**Option A — AppImage installer** (distro-independent bootstrap; it
downloads the Python program, stores it in
`~/.local/share/playlistplayer`, registers `plp` commands in
`~/.local/bin`, and fetches a standalone `yt-dlp` binary if needed;
`mpv`/`python3` come from your distro):

```bash
./make_appimage.sh          # needs network once (appimagetool)
./dist/PlaylistPlayer-Build2-x86_64.AppImage          # install + launch
./dist/PlaylistPlayer-Build2-x86_64.AppImage --install-only
```

**Option B — Python installer** (same scheme as build-1, detects your
distro family from `/etc/os-release` and installs deps with the native
package manager: Arch/Debian/Fedora/Void/openSUSE/Alpine):

```bash
python3 builds/build-2/install.py          # --dry-run / --skip-deps / --system supported
```

Commands (real symlinks in PATH, legacy names keep working):
`plp` player · `plp-config` settings (same TUI) · `plp-update` self-update.

## Controls

`Space` play/pause · `n`/`p` next/prev · `←`/`→` seek ∓10s ·
`↑`/`↓` volume · `s` settings · `h` help · `,`/`.` spin record ·
`r` reload current track · mouse drag on the record scrubs ·
click record play/pause · `q` quit.

## Customization

In-TUI settings (`s`), saved immediately to
`~/.config/playlistplayer/config.json`: playlist URL (YouTube or a
local file/m3u), audio quality, volume, shuffle/loop/prefetch/gapless/
loudnorm/notifications, 6 color themes (+ your legacy `custom.json`
colors as "legacy"), visualizer style (`bars`/`segments`), record spin
speed, RU/EN language. Extra config keys: `socket_path`,
`mpv_extra_args` (list passed to mpv, e.g. `["--ao=null"]`).

---

**RU**

Build-2 — переписанная версия: теперь это **одно своё TUI-приложение**
вместо склейки tmux + cava + mpv + Tkinter-окна настроек.

- **Свой TUI** (`plp_tui.py`, только stdlib `curses`): экран плеера,
  меню настроек, справка — всё в одном месте.
- **Вращающаяся виниловая пластинка**: крутится, пока играет трек,
  стоит на паузе. Тянуть мышью — перемотка, клик — play/pause,
  `,`/`.` — крутить руками.
- **Свой визуалайзер** (замена cava): читает монитор PulseAudio/
  PipeWire через `parec` или `ffmpeg -f pulse`, без источника —
  демо-анимация.
- **Движок внутри**: mpv запускается и управляется из Python по его
  IPC-сокету (stdlib `socket`, без socat), yt-dlp — через хук mpv.
- **Фикс 403**: дефолты build-1 `prefetch`+`gapless` провоцировали
  периодические `HTTP 403` от googlevideo на переходах. В build-2 оба
  **выключены по умолчанию** (установщик также выключает их в старом
  конфиге), а плеер до 2 раз повторяет упавший/зависший трек со
  свежей экстракцией потока, прежде чем скипнуть.

Установка — AppImage-bootstrap (`make_appimage.sh`) или же
`builds/build-2/install.py` (тот же дистрибутивный установщик, что в
build-1). Зависимости: `python3`, `mpv`, `yt-dlp`, `ffmpeg`;
опционально `parec`, `notify-send`, JS-рантайм для yt-dlp.

Команды: `plp` · `plp-config` · `plp-update` (будут работать и
легаси-имена `playlist*`). Настройки — клавиша `s` прямо в TUI,
сохраняются сразу: ссылка, качество, громкость, тоглы, темы
(6 пресетов + legacy-цвета из `custom.json`), стиль визуалайзера,
скорость вращения, язык RU/EN.

**AI-Assisted:** Andrew1284prod is not a coder — ideas & testing are his, the code is written by AI.
**AI-ассистировано:** автор — не кодер (идеи и тесты — Andrew1284prod), код пишет ИИ.
