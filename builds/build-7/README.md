# PlaylistPlayer — build-7

**ENG**

Build-7 is based on build-6 and replaces the old 16-band Goertzel visualizer
with an exact port of cava 1.0's core (`cavacore.c`): 4096/8192 FFT, Hann
windows, bass/mid/treble split, autosens, smoothing, stereo mirror layout.
Audio capture is 44.1 kHz stereo from PulseAudio (`parec`). The bar layer is
drawn in-terminal (cava-style 1/8 blocks, vertical gradient). When the window
loses focus the visualizer freezes at 1 fps to save CPU; it can also be turned
off in settings (`viz_style = off`).

Build-6 was a rewrite of build-3 in **Go with tcell**: one static binary,
no Python runtime, same TUI and feature set, same config/cache/snapshot
formats (your build-3 config, waveform/probe/lyrics caches keep working).

Why Go: single static binary (real AppImage), goroutines make the mpv
IPC and playlist polling naturally non-blocking (the build-3 freeze
source), stdlib covers JSON/HTTP/subprocesses, and the toolchain
installs into user space without sudo.

Parity with build-3.0.5: centered spinning Braille disc/sphere,
diagonal gradient background, synced lyrics (sidecar `.lrc` → LRCLIB),
waveform progress (ffmpeg RMS, cached), thick progress bar, outlined
transport buttons with hover highlights, mpv playlist queue panel,
settings overlay with draft semantics (`s` saves, `Esc` cancels),
console log (`t`), snapshot restore, googlevideo-403 retry watchdog,
mouse everywhere (drag disc/waveform, wheel seek/volume, right-click
mode/remove, middle-click pause).

## Install

There is one installer: the AppImage. It bundles the player binary,
mpv built against glibc 2.35 (+ its shared libs) and yt-dlp, installs everything into user
space (`~/.local/share/playlistplayer`, launcher wrappers in
`~/.local/bin` — no sudo, no package manager), then launches the
player. Bundled mpv/yt-dlp are preferred; a system copy is the
fallback if the bundled one won't start.
The bundled mpv targets glibc >= 2.35; ./fetch_mpv_bundle.sh rebuilds it
from an Ubuntu 22.04 sandbox (bwrap, no root).

Host dependency: `ffmpeg`/`ffprobe` only — visualizer, waveform and
metadata degrade without them, playback itself works. Optional:
`parec`, `notify-send`, a JS runtime for yt-dlp (`node`/`deno`/`bun`).

```bash
cd builds/build-6 && ./make_appimage.sh && ./dist/PlaylistPlayer-Build6-x86_64.AppImage
```

`--install-only` installs without launching.

Commands: `plp` · `plp-config` (settings) · `plp-update` (downloads the
latest release binary). Legacy `playlist*` names keep working.

Controls are the same as build-3 (see `?` inside the app).

---

**RU**

Build-5 — переписывание build-3 на **Go + tcell**: один статический
бинарь, без Python-рантайма, тот же TUI и набор функций, те же
форматы конфига/кэшей/snapshot (конфиг и кэши от build-3 продолжают
работать).

Почему Go: один статический бинарь (настоящий AppImage), горутины
естественно убирают блокирующий IPC (источник фризов в build-3),
stdlib закрывает JSON/HTTP/субпроцессы, тулчейн ставится в
юзерспейс без sudo.

Паритет с build-3.0.5: вращающийся Braille-диск/сфера по центру,
диагональный градиент, синхронные лирики (sidecar `.lrc` → LRCLIB),
waveform-прогресс, толстый прогрессбар, контурные кнопки с
hover-подсветкой, очередь-плейлист из mpv, настройки-черновик
(`s` сохраняет, `Esc` отменяет), лог (`t`), восстановление сессии,
ретрай против googlevideo-403, мышь везде (drag диска/waveform,
колесо seek/громкость, ПКМ режим/удаление, СКМ пауза).

Установка — только AppImage: она же установщик. Внутри — бинарь
плеера, mpv (glibc 2.35, со своими либами) и yt-dlp; ставится всё в юзерспейс
(`~/.local/share/playlistplayer`, обёртки-команды в `~/.local/bin`),
без sudo и пакетного менеджера, потом плеер запускается.
Бандл-mpv/yt-dlp в приоритете, системные — фолбэк. Зависимость
хоста одна: `ffmpeg`/`ffprobe` (без них деградируют визуализатор,
waveform и метаданные; само воспроизведение работает). Опционально:
`parec`, `notify-send`, JS-рантайм для yt-dlp. `--install-only` —
поставить без запуска.

**AI-Assisted:** Andrew1284prod is not a coder — ideas & testing are his, the code is written by AI.
**AI-ассистировано:** автор — не кодер (идеи и тесты — Andrew1284prod), код пишет ИИ.
