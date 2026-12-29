# PlaylistPlayer — build 10

**ENG**

PlaylistPlayer is a lightweight Go + tcell terminal player for YouTube playlists on Linux. It does not use mpv and it does not need a browser: system `ffmpeg` decodes the local file to 44.1 kHz stereo s16le PCM (with optional `loudnorm`), a system PCM sink plays it, and its own `ytdlp-go` extractor downloads YouTube playlists to temporary files first. Build 10 ships the new vinyl-play logo as the app icon, site favicon and README avatar, and installs the desktop entry and icons into user space.

## Main features

- **Terminal UI:** Go + tcell, single static stripped binary, minimum 90×32, keyboard and mouse everywhere (drag disc/waveform, wheel seek/volume, right-click mode/remove, middle-click pause), themes, settings overlay with draft semantics (`s` saves, `Esc` cancels), snapshot restore, console log (`t`).
- **Playback engine without mpv:** system `ffmpeg` decodes to PCM, a host PCM sink plays it — `paplay`/`pacat` (PulseAudio/PipeWire-Pulse) → `pw-cat` (PipeWire) → `aplay` (ALSA), first working one wins. Pause freezes the PCM feed, seek restarts `ffmpeg` at the target offset, volume is scaled in software (0–130), EOF and load errors come from the ffmpeg process, and playback is paced in real time so the timeline matches the audio. The sink stays alive across tracks.
- **YouTube without Python:** its own [ytdlp-go](https://github.com/Andrew1284prod/ytdlp-go) (pinned v0.4.1, 7 MB, stdlib only, no Python, no `yt-dlp`). Playlists expand; every track downloads to tmp first, is verified with `ffprobe` under a staging name, then plays as a local file. One prioritized worker handles the current track first and prefetches in the real playback order (including shuffle); retries use backoff and corrupt tmp files are removed and re-downloaded.
- **DOWNLOADS panel:** a side panel next to the queue shows current download progress and state.
- **Visualizer and artwork:** cava 1.0 (exact core port of `cavacore.c`: 4096/8192 FFT, Hann windows, bass/mid/treble split, autosens, smoothing, stereo mirror, 44.1 kHz stereo capture via `parec`, pauses at 1 fps when unfocused), spinning Braille disc or sphere, waveform progress from cached ffmpeg RMS, diagonal gradient background, thick progress bar and outlined transport buttons.
- **Logo and desktop integration (build 10):** dark plum vinyl with a pink play label and terminal cursor (`AppDir` SVG + 256px PNG). The AppImage includes the icon and `playlistplayer.desktop`; the installer copies the desktop entry and hicolor icons to `~/.local/share/applications` and `~/.local/share/icons/hicolor`, and uninstall removes them.
- **Settings and lifecycle:** TUI settings (`s`), `plp-config`, adaptive self-updater (`plp-update`), uninstall from settings.
- **AppImage installer:** `PlaylistPlayer-Build10-<arch>.AppImage` (~6.6 MB) bundles `plp` and `ytdlp-go`, installs into `~/.local/share/playlistplayer` and `~/.local/bin` without sudo or a package manager, and writes no bundled libraries or mpv. On install it prefers the latest `plp-linux-<arch>` updater asset from GitHub and falls back to the bundled binary (`PLP_APPIMAGE_OFFLINE=1` forces the bundled copy).

## How it compares

| | PlaylistPlayer | Browser (YouTube) | mpv + yt-dlp / VLC | Electron music apps |
|---|---|---|---|---|
| Interface | terminal TUI, mouse + keys | browser tab | mpv CLI / VLC GUI | desktop window |
| YouTube playlists without a browser | built in via ytdlp-go | playlist in browser | mpv needs yt-dlp; VLC limited | service account / app only |
| Download before playback | every track to tmp, progress panel, ffprobe check | streams in browser | mpv streams or separate yt-dlp | streams or app cache |
| Playback backend | own Go PCM engine + host ffmpeg + PCM sink | browser media engine | mpv/libmpv or VLC engine | Electron + service SDK |
| Local files | yes, same queue | yes | yes | app-dependent |
| Visualizer | cava 1.0 + Braille disc/sphere + waveform | no | via scripts/plugins | varies |
| Over SSH / headless | TUI works; audio plays on host | no | mpv CLI only | no |
| Footprint | single TUI binary, no Electron or bundled libs; ffmpeg child while playing | heavy browser | moderate native app | heavy Electron runtime |
| Updates | built-in `plp-update` | browser updates | package manager | app store / electron-updater |

## Install

The AppImage is the installer. Run it to install into user space and launch, or pass `--install-only` to install without launching.

Host dependencies:

- `ffmpeg` and `ffprobe` (playback, visualizer, waveform, metadata)
- one of `paplay`/`pacat` (PulseAudio/PipeWire-Pulse), `pw-cat` (PipeWire), `aplay` (ALSA)
- optional: `parec` (visualizer), `notify-send` (notifications)

```bash
./dist/PlaylistPlayer-Build10-x86_64.AppImage
```

To build both release assets:

```bash
./make_appimage.sh
# dist/PlaylistPlayer-Build10-x86_64.AppImage
# dist/plp-linux-amd64
```

Commands after install: `plp` · `plp-config` (settings) · `plp-update` (downloads the latest release asset). Legacy `playlist*` names keep working.

Controls: `p` pause, `n`/`b` next/prev, `←`/`→` seek ±5s, `↑`/`↓` queue, `Enter` play, `s` settings, `t` log, `?` help, `q` quit. Full list inside the app (`?`).

## Notes and limits

- Host `ffmpeg`/`ffprobe` are required for playback and downloads; there is no bundled fallback.
- Memory while playing: ~83 MB PSS with `loudnorm` within ffmpeg (~50 MB PSS without it); `plp` itself is ~17 MB. Installed tree is ~15 MB.
- Pause latency is roughly the sink buffer (~100 ms); real audio output depends on the selected host sink.
- `plp -check` validates `ytdlp-go` (and prints its version), `ffmpeg`, `ffprobe`, optional helpers and reports the selected audio output (`ffmpeg + paplay`, etc.).

---

**RU**

PlaylistPlayer — лёгкий терминальный плеер на Go + tcell для плейлистов YouTube на Linux. Он не использует mpv и не требует браузера: системный `ffmpeg` декодирует локальный файл в PCM 44.1 kHz stereo s16le (опционально с `loudnorm`), системный PCM-приёмник выводит звук, а собственный экстрактор `ytdlp-go` сначала скачивает плейлисты YouTube во временные файлы. В build 10 — новый логотип-винил как иконка приложения, favicon сайта и аватар в README; установщик также ставит desktop-запись и иконки в юзерспейс.

## Главные фишки

- **Терминальный интерфейс:** Go + tcell, один статичный stripped-бинарник, минимум 90×32, клавиатура и мышь везде (drag диска/waveform, колесо — seek/громкость, ПКМ — режим/удалить, средняя кнопка — пауза), темы, окно настроек с черновиком (`s` сохраняет, `Esc` отменяет), восстановление сессии, консольный лог (`t`).
- **Движок воспроизведения без mpv:** системный `ffmpeg` декодирует в PCM, системный PCM-приёмник играет — `paplay`/`pacat` (PulseAudio/PipeWire-Pulse) → `pw-cat` (PipeWire) → `aplay` (ALSA), побеждает первый рабочий. Пауза останавливает подачу PCM, seek перезапускает `ffmpeg` с нужной позиции, громкость масштабируется в софте (0–130), EOF и ошибки загрузки определяются по завершению ffmpeg, воспроизведение идёт в реальном времени, чтобы таймлайн совпадал со звуком. Приёмник живёт между треками.
- **YouTube без Python:** собственный [ytdlp-go](https://github.com/Andrew1284prod/ytdlp-go) (запинен v0.4.1, 7 MB, только stdlib, без Python и `yt-dlp`). Плейлисты разворачиваются; каждый трек сначала качается в tmp, проверяется через `ffprobe` под staging-именем и потом играет локальным файлом. Один приоритетный воркер: сначала текущий трек, предзагрузка в реальном порядке воспроизведения (включая шафл); ретраи с бэкоффом, битые tmp-файлы удаляются и качаются заново.
- **Панель Загрузки:** сбоку от очереди показывает текущий прогресс и состояние загрузки.
- **Визуализатор и артворк:** cava 1.0 (точный порт ядра `cavacore.c`: FFT 4096/8192, окна Ханна, разделение bass/mid/treble, autosens, сглаживание, stereo mirror, захват 44.1 kHz stereo через `parec`, пауза до 1 fps при потере фокуса), крутящийся Braille-диск или сфера, waveform-прогресс из кэша ffmpeg RMS, диагональный градиент фона, толстый прогрессбар и контурные кнопки.
- **Логотип и интеграция в систему (build 10):** тёмно-сливовый винил с розовой play-меткой и терминальным курсором (SVG + PNG 256px в `AppDir`). AppImage содержит иконку и `playlistplayer.desktop`; установщик копирует desktop-запись и иконки hicolor в `~/.local/share/applications` и `~/.local/share/icons/hicolor`, а удаление их убирает.
- **Настройки и жизненный цикл:** настройки в TUI (`s`), `plp-config`, адаптивный self-updater (`plp-update`), удаление из настроек.
- **AppImage-установщик:** `PlaylistPlayer-Build10-<arch>.AppImage` (~6.6 MB) внутри `plp` и `ytdlp-go`, ставит в `~/.local/share/playlistplayer` и `~/.local/bin` без sudo и пакетного менеджера, не тащит бандленные библиотеки и mpv. При установке предпочитает свежий `plp-linux-<arch>` из GitHub, иначе берёт встроенный бинарник (`PLP_APPIMAGE_OFFLINE=1` заставляет использовать встроенный).

## Сравнение с другими

| | PlaylistPlayer | Браузер (YouTube) | mpv + yt-dlp / VLC | Electron-приложения |
|---|---|---|---|---|
| Интерфейс | терминальный TUI, мышь + клавиши | вкладка браузера | mpv CLI / VLC GUI | окно приложения |
| Плейлисты YouTube без браузера | встроено через ytdlp-go | плейлист в браузере | mpv нужен yt-dlp; VLC ограниченно | только аккаунт/приложение сервиса |
| Скачивание перед воспроизведением | каждый трек в tmp, панель прогресса, проверка ffprobe | стриминг в браузере | mpv стримит или отдельный yt-dlp | стриминг или кэш приложения |
| Движок воспроизведения | свой PCM-движок на Go + системный ffmpeg + PCM-приёмник | медиадвижок браузера | движок mpv/libmpv или VLC | Electron + SDK сервиса |
| Локальные файлы | да, в той же очереди | да | да | зависит от приложения |
| Визуализатор | cava 1.0 + Braille-диск/сфера + waveform | нет | через скрипты/плагины | по-разному |
| По SSH / без дисплея | TUI работает; звук на хосте | нет | только mpv CLI | нет |
| Вес | один TUI-бинарник, без Electron и бандленных библиотек; ffmpeg-процесс при игре | тяжёлый браузер | среднее нативное приложение | тяжёлый Electron-runtime |
| Обновления | встроенный `plp-update` | обновления браузера | пакетный менеджер | магазин приложений / electron-updater |

## Установка

AppImage — он же установщик. Запусти, чтобы поставить в юзерспейс и открыть плеер, или передай `--install-only`, чтобы только установить.

Зависимости хоста:

- `ffmpeg` и `ffprobe` (воспроизведение, визуализатор, waveform, метаданные)
- один из `paplay`/`pacat` (PulseAudio/PipeWire-Pulse), `pw-cat` (PipeWire), `aplay` (ALSA)
- опционально: `parec` (визуализатор), `notify-send` (уведомления)

```bash
./dist/PlaylistPlayer-Build10-x86_64.AppImage
```

Собрать оба релизных ассета:

```bash
./make_appimage.sh
# dist/PlaylistPlayer-Build10-x86_64.AppImage
# dist/plp-linux-amd64
```

Команды после установки: `plp` · `plp-config` (настройки) · `plp-update` (скачивает свежий релизный ассет). Старые имена `playlist*` работают.

Управление: `p` пауза, `n`/`b` след./пред., `←`/`→` ±5с, `↑`/`↓` очередь, `Enter` играть, `s` настройки, `t` лог, `?` справка, `q` выход. Полный список внутри приложения (`?`).

## Заметки и ограничения

- Системные `ffmpeg`/`ffprobe` обязательны для воспроизведения и загрузок; встроенной замены нет.
- ОЗУ при воспроизведении: ~83 MB PSS с `loudnorm` внутри ffmpeg (~50 MB PSS без него); сам `plp` ~17 MB. Установленное дерево ~15 MB.
- Задержка паузы примерно равна буферу приёмника (~100 мс); реальный вывод звука зависит от выбранного системного приёмника.
- `plp -check` проверяет `ytdlp-go` (и печатает версию), `ffmpeg`, `ffprobe`, опциональные хелперы и показывает выбранный аудиовыход (`ffmpeg + paplay` и т.п.).
