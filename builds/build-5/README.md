# PlaylistPlayer — build-5

**ENG**

Build-5 is a rewrite of build-3 in **Go with tcell**: one static binary,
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

Dependencies on the host: `mpv`, `yt-dlp`, `ffmpeg`/`ffprobe`
(visualizer/waveform/metadata). Optional: `parec`, `notify-send`,
a JS runtime for yt-dlp (`node`/`deno`/`bun`).

**Option A — AppImage** (bundles the binary itself; AppRun installs it
to `~/.local/share/playlistplayer`, registers PATH commands, and
downloads a standalone yt-dlp if missing):

```bash
cd builds/build-5 && ./make_appimage.sh && ./dist/PlaylistPlayer-Build5-x86_64.AppImage
```

**Option B — Python installer** (same per-distro installer as before;
uses a locally built `./plp` if present, else downloads the release binary):

```bash
python3 builds/build-5/install.py
```

**Option C — build it yourself:**

```bash
cd builds/build-5 && go build -trimpath -ldflags="-s -w" -o plp . && ./install.py --skip-deps
```

Commands: `plp` · `plp-config` (settings) · `plp-update` (downloads the
latest release binary). Legacy `playlist*` names keep working.
Rollback to build-3 any time: `python3 builds/build-3/install.py`.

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

Установка: AppImage (`make_appimage.sh` соберёт бинарь сам),
`builds/build-5/install.py` (тот же дистрибутивный установщик;
бинарь берёт локальный `./plp` или качает релизный), или
`go build` вручную. Зависимости хоста: `mpv`, `yt-dlp`,
`ffmpeg`/`ffprobe`; опционально `parec`, `notify-send`, JS-рантайм
для yt-dlp. Откат на build-3 — его установщиком.

**AI-Assisted:** Andrew1284prod is not a coder — ideas & testing are his, the code is written by AI.
**AI-ассистировано:** автор — не кодер (идеи и тесты — Andrew1284prod), код пишет ИИ.
