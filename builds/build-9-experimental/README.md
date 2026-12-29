# PlaylistPlayer — build-9-experimental

**ENG**

**9.0.0-exp — no mpv: ffmpeg + system audio output.** This experimental
folder replaces the mpv process with a small in-process engine: system
`ffmpeg` decodes the local file to 44.1 kHz stereo s16le PCM (with
optional `loudnorm`), and a system PCM sink plays it — `paplay`/`pacat`
(PulseAudio/PipeWire-Pulse), `pw-cat` (PipeWire) or `aplay` (ALSA), first
working one wins. Pause freezes the feed loop, seek restarts ffmpeg at
the target offset, volume is scaled in software (0–130), EOF and load
errors come from the ffmpeg process itself, and playback is paced in real
time so the timeline matches the audio. No mpv binary, no mpv socket,
no 200 MB of bundled libraries: the AppImage ships only `plp` and
`ytdlp-go` (~10 MB). Host deps: `ffmpeg`/`ffprobe` and one of
`paplay`/`pacat`, `pw-cat`, `aplay`.

The notes below (build-8 and earlier) are the history this branch is
based on.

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

**7.1.0 — YouTube loading replaced.** yt-dlp is gone. Playlists expand
and tracks download through the player's own
[ytdlp-go](https://github.com/Andrew1284prod/ytdlp-go) (7 MB static
binary, stdlib only, no Python): a track downloads to tmp first and
only then plays as a ready local file — no mpv streaming, no
`--ytdl-format`, no JS runtime. A side **DOWNLOADS** panel next to the
queue shows whatever is downloading right now (title + progress;
informative only, not clickable). The approach this replaces — mpv
playlist streaming through a 41 MB yt-dlp bundle — fit the player
badly twice over: heavy to ship, and the streaming path was the main
403/retry source. Downloads-first removes that whole class of
problems; the settings gained a download-format cycle
(opus/orig/mp3/m4a/flac/wav) and prefetch now downloads the next track
to tmp in the background instead of asking mpv to prefetch a stream.

**8.0.1 — helper environment fix and track-end advance.** The `plp` wrapper exports
`LD_LIBRARY_PATH` so the bundled mpv finds its own libraries, and that
environment leaked into `ytdlp-go`'s `ffmpeg` conversion and the
player's `ffprobe` verification. The old bundled `libstdc++`/`libm`
broke the system ffmpeg/ffprobe, so downloads reached 100% as raw
`.part` files, never converted or verified, and retried forever on the
real installation (while tests run without the wrapper passed). Helper
processes (`ytdlp-go`, `ffmpeg`, `ffprobe`, `parec`, `notify-send`) now
run with `LD_LIBRARY_PATH` stripped; mpv keeps it. Also, a track
reaching its end now advances to the next one: with `--idle=yes` and
no keep-open mpv unloads at EOF without `eof-reached` ever becoming
true, so the engine only saw `end-file` reason `error`; it now treats
`end-file` reason `eof` as end of track. `playEntry` no longer resets
the handled-EOF marker while the next track still needs an async
download.

**8.0.0 — download queue hardening.** Downloads now run through a
single prioritized worker: the track playing now always goes first,
prefetch fills the gaps, and a running prefetch is cancelled when a
now-playing download arrives. Failed downloads retry with backoff and
the result is verified with ffprobe (duration sanity included) before
it counts as downloaded; downloads land under a staging name and are
renamed only after verification, so closing the app mid-download can
never leave a half file that later counts as complete. Prefetch
follows the actual playback order (user queue, then mode order —
shuffle uses a generated permutation shared with advance/next), not
blindly `index+1`. Queue double-click and the current-track highlight
work again (matching is by track identity across the
downloaded-local transformation), right-click removes from the
displayed list, and corrupt tmp files detected by the watchdog are
deleted and re-downloaded instead of stalling the timeline. The disc
scale setting now goes to 200%: past 100% the artwork overflows its
slot over the cava bars (drawn on the layer above them) while the
layout underneath stays put; default remains 100%.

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
mpv built against glibc 2.35 (+ its shared libs) and ytdlp-go (pinned
release binary, downloaded by `make_appimage.sh` into `dist/cache`),
installs everything into user
space (`~/.local/share/playlistplayer`, launcher wrappers in
`~/.local/bin` — no sudo, no package manager), then launches the
player. Bundled mpv/ytdlp-go are preferred; a system copy is the
fallback if the bundled one won't start. Upgrading from 7.0.0 removes
the stale bundled yt-dlp from `deps/bin`.
The bundled mpv targets glibc >= 2.35; ./fetch_mpv_bundle.sh rebuilds it
from an Ubuntu 22.04 sandbox (bwrap, no root).

Host dependency: `ffmpeg`/`ffprobe` only — visualizer, waveform and
metadata degrade without them, playback itself works. Optional:
`parec`, `notify-send`. No JS runtime, no Python, no yt-dlp.

```bash
cd builds/build-8 && ./make_appimage.sh && ./dist/PlaylistPlayer-Build8-x86_64.AppImage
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

**7.1.0 — загрузка с YouTube заменена.** yt-dlp больше нет. Плейлисты
разворачиваются и треки качаются через собственный
[ytdlp-go](https://github.com/Andrew1284prod/ytdlp-go) плеера (7 MB,
только stdlib, без Python): трек сначала скачивается в tmp и только
потом играет готовым локальным файлом — никакого стриминга через mpv,
никакого `--ytdl-format`, никакого JS-рантайма. Сбоку от очереди —
панель **Загрузки**: показывает, что качается прямо сейчас (название
+ прогресс; только информирует, кликать некуда). То, что это
заменяет, — стриминг плейлиста через mpv и бандл yt-dlp на 41 MB —
плохо ложилось на идею плеера дважды: тяжело в поставке, а путь
стриминга был главным источником 403 и ретраев. Схема «сначала
скачать» убирает этот класс проблем целиком. В настройках вместо
формата yt-dlp теперь цикл формата скачивания
(opus/orig/mp3/m4a/flac/wav), а предзагрузка качает следующий трек
в tmp в фоне, вместо того чтобы просить mpv предзагрузить стрим.

**8.0.1 — фикс окружения вспомогательных процессов и переход к следующему треку.** Обёртка `plp`
выставляет `LD_LIBRARY_PATH` для бандленного mpv, и это окружение
утекало в `ffmpeg` при конвертации из `ytdlp-go` и в `ffprobe` при
проверке в плеере. Старые бандленные `libstdc++`/`libm` ломали
системные ffmpeg/ffprobe: скачивание доходило до 100% сырым `.part`,
не конвертировалось и не проверялось, и уходило в бесконечные ретраи
на реальной установке (тесты без обёртки при этом проходили).
Вспомогательные процессы (`ytdlp-go`, `ffmpeg`, `ffprobe`, `parec`,
`notify-send`) теперь запускаются без `LD_LIBRARY_PATH`; mpv его
сохраняет. Плюс трек по окончании теперь переключается на
следующий: при `--idle=yes` без keep-open mpv выгружает файл на EOF и
`eof-reached` никогда не становится true, поэтому движок видел только
`end-file` с причиной `error`; теперь `end-file` с причиной `eof`
считается концом трека. `playEntry` больше не сбрасывает отметку
обработанного EOF, пока следующий трек ещё асинхронно качается.

**8.0.0 — ужесточение очереди загрузок.** Скачивания идут через один
воркер с приоритетами: играющий сейчас трек всегда первый,
предзагрузка — когда свободно, а бегущая предзагрузка прерывается,
когда приходит загрузка играющего трека. Неудавшиеся загрузки
повторяются с бэкоффом, результат проверяется ffprobe (включая
длительность), и только после проверки считается скачанным; файл
пишется под staging-именем и переименовывается только после
верификации, поэтому закрытие приложения посреди загрузки не может
оставить полфайла, который потом сочтётся готовым. Предзагрузка
следует реальному порядку воспроизведения (очередь пользователя,
затем порядок режима — для шафла генерируется перестановка, общая с
advance/next), а не слепо `index+1`. Двойной клик по очереди и
подсветка играющего трека снова работают (матчинг по идентичности
трека сквозь трансформацию «скачанный локальный файл»), ПКМ убирает
строку из отображаемого списка, а битый tmp-файл, найденный
вотчдогом, удаляется и качается заново вместо зависания на таймлайне.
Масштаб диска в настройках теперь до 200%: за 100% артворк выступает
за свой слот поверх cava-баров (рисуется слоем выше), а раскладка
под ним не двигается; по умолчанию по-прежнему 100%.

Паритет с build-3.0.5: вращающийся Braille-диск/сфера по центру,
диагональный градиент, синхронные лирики (sidecar `.lrc` → LRCLIB),
waveform-прогресс, толстый прогрессбар, контурные кнопки с
hover-подсветкой, очередь-плейлист из mpv, настройки-черновик
(`s` сохраняет, `Esc` отменяет), лог (`t`), восстановление сессии,
ретрай против googlevideo-403, мышь везде (drag диска/waveform,
колесо seek/громкость, ПКМ режим/удаление, СКМ пауза).

Установка — только AppImage: она же установщик. Внутри — бинарь
плеера, mpv (glibc 2.35, со своими либами) и ytdlp-go (запиненная
релизная версия, `make_appimage.sh` качает её в `dist/cache`);
ставится всё в юзерспейс
(`~/.local/share/playlistplayer`, обёртки-команды в `~/.local/bin`),
без sudo и пакетного менеджера, потом плеер запускается.
Бандл-mpv/ytdlp-go в приоритете, системные — фолбэк; при апгрейде
с 7.0.0 старый бандльный yt-dlp удаляется из `deps/bin`. Зависимость
хоста одна: `ffmpeg`/`ffprobe` (без них деградируют визуализатор,
waveform и метаданные; само воспроизведение работает). Опционально:
`parec`, `notify-send`. Никакого JS-рантайма, Python и yt-dlp.
`--install-only` — поставить без запуска.

**AI-Assisted:** Andrew1284prod is not a coder — ideas & testing are his, the code is written by AI.
**AI-ассистировано:** автор — не кодер (идеи и тесты — Andrew1284prod), код пишет ИИ.
