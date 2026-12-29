# PlaylistPlayer (Linux CLI)

<img src="docs/icon.png" alt="PlaylistPlayer icon" width="112">

**ENG**

PlaylistPlayer is a lightweight terminal player for playing YouTube playlists.
No browsers, no heavy GUIs, and no background bloat. Just pure audio, visualization, the terminal, and your depression.

## Build 9.0.0 — ready

Current build: [build-9](builds/build-9/README.md) (`build-9.0.0`)

**Ready**

- Go + tcell TUI, single static binary, settings right in the TUI (`s`), adaptive self-updater (`plp-update`), uninstall from settings.
- Own playback engine with **no mpv**: system `ffmpeg` decodes the local file to 44.1 kHz stereo PCM (optional `loudnorm`), and a system PCM sink plays it — `paplay`/`pacat`, `pw-cat` or `aplay`, first working one wins. No mpv process, no mpv socket, no bundled libraries.
- YouTube loading runs on the player's own [ytdlp-go](https://github.com/Andrew1284prod/ytdlp-go) (no Python, no yt-dlp): playlists expand through it, every track downloads to tmp first and then plays as a ready local file, and a side **DOWNLOADS** panel shows current progress.
- AppImage **6.6 MB**: bundles only `plp` and `ytdlp-go`, installs into user space (no sudo, no package manager), and drops stale bundled mpv/libs on upgrade.
- cava 1.0 visualizer (exact core port, 44.1 kHz stereo) under the spinning Braille disc/sphere, waveform progress (ffmpeg RMS, cached), themes, mouse everywhere.

**Fixed**

- Download queue: the playing track always goes first, prefetch follows the actual playback order under shuffle, failed downloads retry with backoff, and files are ffprobe-verified under staging names before they count as downloaded. Corrupt tmp files are removed and re-downloaded.
- Queue UI: double-click and current-track highlight work, right-click removes the displayed row, disc scale reaches 200% (overflowing over the visualizer), and YouTube URLs in m3u files parse correctly.
- Helper processes (`ytdlp-go`, `ffmpeg`, `ffprobe`, `parec`, `notify-send`) run with `LD_LIBRARY_PATH` stripped, so download conversion/verification no longer stalls and retries forever.
- Tracks advance to the next one when they finish playing; Next on a still-downloading track stops the current audio immediately and promotes that download to priority instead of skipping it.
- Playback engine: pause holds the timeline, seek restarts decoding at the target position, EOF/load errors come from the ffmpeg process, seeking near the end advances correctly, reload (`r`) resets the track.

**Added in build 9**

- New in-process Go engine replacing mpv: real-time pacing, software volume 0–130, sink kept alive across tracks, pause/seek/reload and retry handling.
- `plp -check` validates `ytdlp-go`, `ffmpeg`/`ffprobe` and the selected audio output (`ffmpeg + paplay`, etc.).
- Measured memory while playing: ~83 MB PSS with `loudnorm` (~50 MB without); the player itself is ~17 MB.

## Install

The AppImage **is** the installer: it bundles the player and `ytdlp-go`, installs everything into user space (`~/.local/share/playlistplayer`, commands in `~/.local/bin`), and launches the player.

Host dependencies: `ffmpeg`/`ffprobe` and one of `paplay`/`pacat` (PulseAudio/PipeWire), `pw-cat` (PipeWire) or `aplay` (ALSA). Optional: `parec` (visualizer), `notify-send`.

```bash
curl -LO https://github.com/andrew1284prod/PlayListPlayer/releases/latest/download/PlaylistPlayer-Build9-x86_64.AppImage
chmod +x PlaylistPlayer-Build9-x86_64.AppImage
./PlaylistPlayer-Build9-x86_64.AppImage
```

`--install-only` installs without launching. Or build from source:

```bash
cd builds/build-9 && ./make_appimage.sh
./dist/PlaylistPlayer-Build9-x86_64.AppImage
```

The script also produces the updater binary `dist/plp-linux-amd64`.

Commands after install: `plp` (player), `plp-config` (settings), `plp-update` (update). Legacy `playlist*` names keep working.

![PlaylistPlayer screenshot](screenshot.png)

---

**RU**

PlaylistPlayer — лёгкий терминальный плеер для плейлистов YouTube.
Без браузеров, тяжёлых GUI и лишнего мусора в фоне. Только звук, визуализация, терминал и ваша депрессия.

## Build 9.0.0 — готов

Актуальный билд: [build-9](builds/build-9/README.md) (`build-9.0.0`)

**Что готово**

- Go + tcell TUI, один статичный бинарник, настройки прямо в TUI (`s`), адаптивный self-updater (`plp-update`), удаление из настроек.
- Свой движок воспроизведения **без mpv**: системный `ffmpeg` декодирует локальный файл в PCM 44.1 kHz stereo (опционально `loudnorm`), а системный PCM-приёмник выводит звук — `paplay`/`pacat`, `pw-cat` или `aplay`, побеждает первый рабочий. Ни процесса mpv, ни сокета, ни бандленных библиотек.
- Загрузка с YouTube идёт через собственный [ytdlp-go](https://github.com/Andrew1284prod/ytdlp-go) (без Python и yt-dlp): плейлисты разворачиваются через него, каждый трек сначала качается в tmp и потом играет готовым локальным файлом, а сбоку от очереди панель **Загрузки** показывает прогресс.
- AppImage **6.6 MB**: внутри только `plp` и `ytdlp-go`, ставится в юзерспейс (без sudo и пакетного менеджера), при обновлении удаляет старые бандленные mpv/библиотеки.
- Визуализатор cava 1.0 (точный порт ядра, 44.1 kHz stereo) под крутящимся Braille-диском/сферой, waveform-прогресс (ffmpeg RMS, кэш), темы, мышь везде.

**Что исправлено**

- Очередь загрузок: играющий трек всегда первый, предзагрузка следует реальному порядку воспроизведения при шафле, упавшие загрузки повторяются с бэкоффом, а файлы проверяются через ffprobe под staging-именем, прежде чем считаться скачанными. Битые tmp-файлы удаляются и качаются заново.
- Очередь в UI: снова работают двойной клик и подсветка текущего трека, ПКМ удаляет отображаемую строку, размер диска до 200% (выступает поверх визуализатора), YouTube-ссылки в m3u разбираются правильно.
- Вспомогательные процессы (`ytdlp-go`, `ffmpeg`, `ffprobe`, `parec`, `notify-send`) запускаются без `LD_LIBRARY_PATH`, поэтому конвертация/проверка загрузок больше не застревает в бесконечных ретраях.
- Трек переключается на следующий по окончании воспроизведения; Next на ещё качающийся трек сразу глушит текущий звук и поднимает его загрузку в приоритет, а не пропускает трек.
- Движок: пауза держит таймлайн, seek перезапускает декодирование с нужной позиции, EOF/ошибки загрузки берутся из завершения ffmpeg, seek у конца трека корректно переводит на следующий, reload (`r`) сбрасывает трек.

**Что добавлено в build 9**

- Новый движок на Go вместо mpv: пейсинг в реальном времени, программная громкость 0–130, приёмник живёт между треками, пауза/seek/reload и ретраи.
- `plp -check` проверяет `ytdlp-go`, `ffmpeg`/`ffprobe` и выбранный аудиовыход (`ffmpeg + paplay` и т.п.).
- Замер ОЗУ при воспроизведении: ~83 MB PSS с `loudnorm` (~50 MB без него); сам плеер ~17 MB.

## Установка

AppImage — он же установщик: внутри плеер и `ytdlp-go`, ставит всё в юзерспейс (`~/.local/share/playlistplayer`, команды в `~/.local/bin`) и запускает плеер.

Зависимости хоста: `ffmpeg`/`ffprobe` и один из `paplay`/`pacat` (PulseAudio/PipeWire), `pw-cat` (PipeWire) или `aplay` (ALSA). Опционально: `parec` (визуализатор), `notify-send`.

```bash
curl -LO https://github.com/andrew1284prod/PlayListPlayer/releases/latest/download/PlaylistPlayer-Build9-x86_64.AppImage
chmod +x PlaylistPlayer-Build9-x86_64.AppImage
./PlaylistPlayer-Build9-x86_64.AppImage
```

`--install-only` — поставить без запуска. Или собрать из исходников:

```bash
cd builds/build-9 && ./make_appimage.sh
./dist/PlaylistPlayer-Build9-x86_64.AppImage
```

Скрипт также собирает бинарник для обновления `dist/plp-linux-amd64`.

Команды после установки: `plp` (плеер), `plp-config` (настройки), `plp-update` (обновление). Старые имена `playlist*` продолжают работать.

---

**AI-Assisted:** Andrew1284prod is not a coder — ideas & testing are his, the code is written by AI.
**AI-ассистировано:** автор — не кодер (идеи и тесты — Andrew1284prod), код пишет ИИ.
