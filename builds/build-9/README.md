# PlaylistPlayer — build-9

**ENG**

Build 9.0.0 is ready. It is a Go + tcell terminal player with its own playback engine: **mpv is not used**. System `ffmpeg` decodes the local file to 44.1 kHz stereo s16le PCM (with optional `loudnorm`), and a host PCM sink plays it — `paplay`/`pacat` (PulseAudio/PipeWire-Pulse), `pw-cat` (PipeWire) or `aplay` (ALSA), first working one wins. Pause freezes the PCM feed, seek restarts `ffmpeg` at the target offset, volume is scaled in software (0–130), EOF and load errors come from the ffmpeg process, and playback is paced in real time so the timeline matches the audio. The sink stays alive across tracks. There is no mpv process, no mpv socket and no bundled libraries.

## Ready

- Go + tcell TUI, single static stripped binary. Config/cache/snapshot formats stay compatible.
- YouTube loading through the player's own [ytdlp-go](https://github.com/Andrew1284prod/ytdlp-go) (pinned v0.4.1, 7 MB, stdlib only, no Python, no yt-dlp): playlists expand and every track downloads to tmp first, then plays as a ready local file.
- Side **DOWNLOADS** panel next to the queue shows current progress.
- cava 1.0 visualizer (exact core port of `cavacore.c`: 4096/8192 FFT, Hann windows, bass/mid/treble split, autosens, smoothing, stereo mirror, 44.1 kHz stereo capture via `parec`, pauses at 1 fps when unfocused).
- Spinning Braille disc/sphere, waveform progress (ffmpeg RMS, cached), diagonal gradient background, thick progress bar, outlined transport buttons with hover, queue panel, console log (`t`), settings overlay with draft semantics (`s` saves, `Esc` cancels), snapshot restore, mouse everywhere (drag disc/waveform, wheel seek/volume, right-click mode/remove, middle-click pause).
- Settings right in the TUI (`s`), `plp-config`, adaptive self-updater (`plp-update`), uninstall from settings.

## Fixed

- **Downloads:** one prioritized worker — the playing track goes first, prefetch fills gaps and is cancelled when a now-playing download arrives. Retries use backoff; files land under staging names and are ffprobe-verified (duration sanity included) before they count as downloaded. Corrupt tmp files detected by the watchdog are deleted and re-downloaded.
- **Prefetch order:** prefetch follows the real playback order (user queue first, then mode order; shuffle uses a generated permutation shared with advance/next).
- **Queue UI:** double-click and current-track highlight work, right-click removes the displayed row, disc scale reaches 200% (artwork overflows over the cava bars while layout stays put; default 100%), and m3u files with YouTube URLs parse as YouTube tracks.
- **Helper environment:** `ytdlp-go`, `ffmpeg`, `ffprobe`, `parec` and `notify-send` run with `LD_LIBRARY_PATH` stripped, so helper processes cannot inherit stale library paths and break conversion/verification.
- **Track end:** a finished track advances to the next one; the EOF-handled marker is not reset while the next track still needs an async download.
- **Next on a downloading track:** the previous audio stops immediately, the prefetch job for the same track is promoted to priority (or restarted) instead of being marked skipped, and an active prefetch for another track is cancelled. Covered by `downloads_test.go`.
- **Engine:** pause holds the position, seek restarts decoding, software volume 0–130 works, seeking near the end advances correctly, reload (`r`) resets the track, ffmpeg exit drives EOF/load errors, and watchdog retry handles failures.

## Added in build 9

- In-process Go audio engine replacing mpv: real-time PCM pacing, sink fallback chain, software volume, pause/seek/reload, EOF/error handling, sink lifecycle across tracks.
- `plp -check` validates `ytdlp-go` (and prints its version), `ffmpeg`, `ffprobe`, optional helpers, and reports the selected audio output (`ffmpeg + paplay`, etc.).
- Installer removes stale bundled `deps/lib` and `deps/bin/mpv`; the `plp` wrapper no longer exports `LD_LIBRARY_PATH`.
- AppImage bundles only `plp` and `ytdlp-go` (**6.6 MB**); installed tree is ~15 MB.
- Measured memory while playing: ~83 MB PSS with `loudnorm` within ffmpeg (~50 MB PSS without it), `plp` itself ~17 MB.

## Install

The AppImage is the installer. It bundles `plp` and `ytdlp-go`, installs into user space (`~/.local/share/playlistplayer`, launcher wrappers in `~/.local/bin` — no sudo, no package manager), checks host dependencies, and launches the player. On install it prefers the latest `plp-linux-<arch>` updater asset from GitHub when available and falls back to the bundled binary; `PLP_APPIMAGE_OFFLINE=1` forces the bundled copy.

Host dependencies:

- `ffmpeg` and `ffprobe` (playback, visualizer, waveform, metadata)
- one of `paplay`/`pacat` (PulseAudio/PipeWire-Pulse), `pw-cat` (PipeWire), `aplay` (ALSA)
- optional: `parec` (visualizer), `notify-send` (notifications)

```bash
./dist/PlaylistPlayer-Build9-x86_64.AppImage
```

`--install-only` installs without launching. To build both release assets:

```bash
./make_appimage.sh
# dist/PlaylistPlayer-Build9-x86_64.AppImage
# dist/plp-linux-amd64
```

Commands after install: `plp` · `plp-config` (settings) · `plp-update` (downloads the latest release asset). Legacy `playlist*` names keep working.

Controls: `p` pause, `n`/`b` next/prev, `←`/`→` seek ±5s, `↑`/`↓` queue, `Enter` play, `s` settings, `t` log, `?` help, `q` quit. Full list inside the app (`?`).

## Notes and limits

- No ear check was done in automated tests (test runs used `volume=0`); real audio output depends on the selected host sink.
- Pause latency is roughly the sink buffer (~100 ms).
- `loudnorm` adds noticeable memory in ffmpeg; turn it off in settings to drop to ~50 MB PSS total.
- Host `ffmpeg`/`ffprobe` are required for playback and downloads; there is no bundled fallback.

---

**RU**

Build 9.0.0 готов. Это терминальный плеер на Go + tcell с собственным движком воспроизведения: **mpv не используется**. Системный `ffmpeg` декодирует локальный файл в PCM 44.1 kHz stereo s16le (опционально с `loudnorm`), а системный PCM-приёмник выводит звук — `paplay`/`pacat` (PulseAudio/PipeWire-Pulse), `pw-cat` (PipeWire) или `aplay` (ALSA), побеждает первый рабочий. Пауза останавливает подачу PCM, seek перезапускает `ffmpeg` с нужной позиции, громкость масштабируется в софте (0–130), EOF и ошибки загрузки определяются по завершению ffmpeg, воспроизведение идёт в реальном времени, чтобы таймлайн совпадал со звуком. Приёмник живёт между треками. Нет ни процесса mpv, ни сокета, ни бандленных библиотек.

## Что готово

- Go + tcell TUI, один статичный stripped-бинарник. Форматы конфига/кэша/snapshot совместимы.
- Загрузка с YouTube через собственный [ytdlp-go](https://github.com/Andrew1284prod/ytdlp-go) (запинен v0.4.1, 7 MB, только stdlib, без Python и yt-dlp): плейлисты разворачиваются, каждый трек сначала качается в tmp и потом играет готовым локальным файлом.
- Сбоку от очереди панель **Загрузки** с текущим прогрессом.
- Визуализатор cava 1.0 (точный порт ядра `cavacore.c`: FFT 4096/8192, окна Ханна, разделение bass/mid/treble, autosens, сглаживание, stereo mirror, захват 44.1 kHz stereo через `parec`, пауза до 1 fps при потере фокуса).
- Крутящийся Braille-диск/сфера, waveform-прогресс (ffmpeg RMS, кэш), диагональный градиент фона, толстый прогрессбар, контурные кнопки с hover, очередь, консольный лог (`t`), настройки-черновик (`s` сохраняет, `Esc` отменяет), восстановление сессии, мышь везде (drag диска/waveform, колесо — seek/громкость, ПКМ — режим/удалить, средняя кнопка — пауза).
- Настройки прямо в TUI (`s`), `plp-config`, адаптивный self-updater (`plp-update`), удаление из настроек.

## Что исправлено

- **Загрузки:** один приоритетный воркер — сначала играющий трек, предзагрузка занимает паузы и отменяется при приходе приоритетной задачи. Ретраи с бэкоффом; файлы пишутся под staging-именем и проверяются ffprobe (включая проверку длительности), только потом считаются скачанными. Битые tmp-файлы, найденные вотчдогом, удаляются и качаются заново.
- **Порядок предзагрузки:** предзагрузка следует реальному порядку воспроизведения (сначала очередь пользователя, потом режим; shuffle использует общую перестановку для advance/next).
- **Очередь в UI:** работают двойной клик и подсветка текущего трека, ПКМ удаляет отображаемую строку, размер диска до 200% (арт выступает поверх cava-баров, раскладка не едет; по умолчанию 100%), YouTube-ссылки в m3u разбираются как YouTube-треки.
- **Окружение вспомогательных процессов:** `ytdlp-go`, `ffmpeg`, `ffprobe`, `parec` и `notify-send` запускаются без `LD_LIBRARY_PATH`, чтобы не наследовать устаревшие пути к библиотекам и не ломать конвертацию/проверку.
- **Конец трека:** закончившийся трек переключается на следующий; маркер обработанного EOF не сбрасывается, пока следующий трек ещё асинхронно качается.
- **Next на качающийся трек:** предыдущий звук сразу замолкает, задача этого трека поднимается в приоритет (или перезапускается) вместо пометки «пропущено», активная предзагрузка другого трека отменяется. Покрыто `downloads_test.go`.
- **Движок:** пауза держит позицию, seek перезапускает декодирование, программная громкость 0–130 работает, seek у конца трека корректно переводит на следующий, reload (`r`) сбрасывает трек, завершение ffmpeg даёт EOF/ошибку загрузки, вотчдог делает retry.

## Что добавлено в build 9

- Встроенный движок на Go вместо mpv: пейсинг PCM в реальном времени, цепочка fallback приёмников, программная громкость, пауза/seek/reload, обработка EOF/ошибок, жизненный цикл приёмника между треками.
- `plp -check` проверяет `ytdlp-go` (и печатает версию), `ffmpeg`, `ffprobe`, опциональные хелперы и показывает выбранный аудиовыход (`ffmpeg + paplay` и т.п.).
- Установщик удаляет старые `deps/lib` и `deps/bin/mpv`; обёртка `plp` больше не экспортирует `LD_LIBRARY_PATH`.
- В AppImage только `plp` и `ytdlp-go` (**6.6 MB**); установленное дерево ~15 MB.
- Замер ОЗУ при воспроизведении: ~83 MB PSS с `loudnorm` внутри ffmpeg (~50 MB PSS без него), сам `plp` ~17 MB.

## Установка

AppImage — он же установщик. Внутри `plp` и `ytdlp-go`, ставит в юзерспейс (`~/.local/share/playlistplayer`, обёртки в `~/.local/bin` — без sudo и пакетного менеджера), проверяет зависимости хоста и запускает плеер. При установке предпочитает свежий `plp-linux-<arch>` из GitHub, если он доступен, иначе берёт встроенный бинарник; `PLP_APPIMAGE_OFFLINE=1` заставляет использовать встроенный.

Зависимости хоста:

- `ffmpeg` и `ffprobe` (воспроизведение, визуализатор, waveform, метаданные)
- один из `paplay`/`pacat` (PulseAudio/PipeWire-Pulse), `pw-cat` (PipeWire), `aplay` (ALSA)
- опционально: `parec` (визуализатор), `notify-send` (уведомления)

```bash
./dist/PlaylistPlayer-Build9-x86_64.AppImage
```

`--install-only` — поставить без запуска. Собрать оба релизных ассета:

```bash
./make_appimage.sh
# dist/PlaylistPlayer-Build9-x86_64.AppImage
# dist/plp-linux-amd64
```

Команды после установки: `plp` · `plp-config` (настройки) · `plp-update` (скачивает свежий релизный ассет). Старые имена `playlist*` работают.

Управление: `p` пауза, `n`/`b` след./пред., `←`/`→` ±5с, `↑`/`↓` очередь, `Enter` играть, `s` настройки, `t` лог, `?` справка, `q` выход. Полный список внутри приложения (`?`).

## Заметки и ограничения

- Автотесты не проверяли звук на слух (запуски с `volume=0`); реальный вывод зависит от выбранного системного приёмника.
- Задержка паузы примерно равна буферу приёмника (~100 мс).
- `loudnorm` заметно добавляет памяти ffmpeg; если выключить его в настройках, суммарно будет ~50 MB PSS.
- Системные `ffmpeg`/`ffprobe` обязательны для воспроизведения и загрузок; встроенной замены нет.
