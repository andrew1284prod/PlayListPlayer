# PlaylistPlayer (Linux CLI)

<img src="docs/icon.png" alt="PlaylistPlayer logo" width="112">

**ENG**

PlaylistPlayer is a lightweight terminal player for YouTube playlists on Linux. No browser, no Electron, no heavy GUI — a Go terminal UI with a live visualizer, its own YouTube downloader and a small playback engine on top of system `ffmpeg`. Build 10 brings the new vinyl-play logo.

## Build 10

Current build: [build 10](builds/build-10/README.md) (`build-10`)

**Main features**

- **Terminal UI, not a desktop app:** Go + tcell, one static binary, keyboard and mouse everywhere, themes, settings overlay, session restore, queue, console log and a side **DOWNLOADS** panel. Minimum terminal size 90×32.
- **Own playback engine, no mpv:** system `ffmpeg` decodes the local file to 44.1 kHz stereo PCM (optional `loudnorm`), and a host PCM sink plays it — `paplay`/`pacat` → `pw-cat` → `aplay`, first working one wins. Pause, seek, volume 0–130 and EOF are handled by the player; the sink stays alive between tracks.
- **YouTube without a browser or Python:** its own [ytdlp-go](https://github.com/Andrew1284prod/ytdlp-go) extractor (v0.4.1, stdlib only, no `yt-dlp`) expands playlists, downloads every track to a temporary file first and then plays that local file. One prioritized worker: current track first, prefetch in real playback order (including shuffle), retries with backoff and `ffprobe` validation under staging names.
- **Visualizer:** cava 1.0 (exact core port, 4096/8192 FFT, stereo mirror, 44.1 kHz capture) under a spinning Braille disc or sphere, plus a cached waveform based on ffmpeg RMS.
- **New logo and launcher integration (build 10):** a dark plum vinyl with a pink play label and terminal cursor as the AppImage icon, site favicon and README avatar. The AppImage installer now also installs a desktop entry and hicolor SVG/PNG icons into user space.
- **Self-contained workflow:** AppImage ~6.6 MB bundles only `plp` + `ytdlp-go`, installs without sudo or a package manager, updates with `plp-update` and uninstalls from settings.

**How it compares**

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

### Install

The AppImage **is** the installer: it bundles the player and `ytdlp-go`, installs into user space (`~/.local/share/playlistplayer`, commands in `~/.local/bin`), installs the desktop entry and logo/icon, checks host dependencies, and launches the player.

```bash
curl -LO https://github.com/andrew1284prod/PlayListPlayer/releases/latest/download/PlaylistPlayer-Build10-x86_64.AppImage
chmod +x PlaylistPlayer-Build10-x86_64.AppImage
./PlaylistPlayer-Build10-x86_64.AppImage
```

`--install-only` installs without launching. Or build from source:

```bash
cd builds/build-10 && ./make_appimage.sh
./dist/PlaylistPlayer-Build10-x86_64.AppImage
```

The script also produces the updater binary `dist/plp-linux-amd64`.

Host dependencies: `ffmpeg`/`ffprobe` and one of `paplay`/`pacat` (PulseAudio/PipeWire), `pw-cat` (PipeWire) or `aplay` (ALSA). Optional: `parec` (visualizer), `notify-send`.

Commands after install: `plp` (player), `plp-config` (settings), `plp-update` (update). Legacy `playlist*` names keep working. Controls: `p` pause, `n`/`b` next/prev, `←`/`→` seek ±5s, `↑`/`↓` queue, `Enter` play, `s` settings, `t` log, `?` help, `q` quit.

**Notes and limits**

- Host `ffmpeg`/`ffprobe` are required; there is no bundled fallback.
- Memory while playing: ~83 MB PSS with `loudnorm` inside ffmpeg (~50 MB PSS without it); `plp` itself is ~17 MB. Installed tree ~15 MB.
- Pause latency is roughly the sink buffer (~100 ms); real audio output depends on the selected sink.

![PlaylistPlayer screenshot](screenshot.png)

---

**RU**

PlaylistPlayer — лёгкий терминальный плеер для плейлистов YouTube на Linux. Без браузера, Electron и тяжёлых GUI — терминальный интерфейс на Go с живым визуализатором, собственным загрузчиком YouTube и небольшим движком воспроизведения поверх системного `ffmpeg`. В build 10 — новый логотип-винил.

## Build 10

Актуальный билд: [build 10](builds/build-10/README.md) (`build-10`)

**Главные фишки**

- **Терминальный интерфейс, а не desktop-приложение:** Go + tcell, один статичный бинарник, клавиатура и мышь везде, темы, окно настроек, восстановление сессии, очередь, консольный лог и боковая панель **Загрузки**. Минимальный размер терминала 90×32.
- **Свой движок воспроизведения, без mpv:** системный `ffmpeg` декодирует локальный файл в PCM 44.1 kHz stereo (опционально `loudnorm`), а системный PCM-приёмник выводит звук — `paplay`/`pacat` → `pw-cat` → `aplay`, побеждает первый рабочий. Пауза, seek, громкость 0–130 и EOF обрабатываются плеером; приёмник живёт между треками.
- **YouTube без браузера и Python:** собственный экстрактор [ytdlp-go](https://github.com/Andrew1284prod/ytdlp-go) (v0.4.1, только stdlib, без `yt-dlp`) разворачивает плейлисты, каждый трек сначала качается во временный файл и потом играет локальным файлом. Один приоритетный воркер: сначала текущий трек, предзагрузка в реальном порядке воспроизведения (включая шафл), ретраи с бэкоффом и проверка `ffprobe` под staging-именем.
- **Визуализатор:** cava 1.0 (точный порт ядра, FFT 4096/8192, stereo mirror, захват 44.1 kHz) под крутящимся Braille-диском или сферой, плюс кэшируемый waveform на основе ffmpeg RMS.
- **Новый логотип и интеграция в систему (build 10):** тёмно-сливовый винил с розовой play-меткой и терминальным курсором — иконка AppImage, favicon сайта и аватар в README. Установщик AppImage теперь ставит в юзерспейс desktop-запись и иконки hicolor SVG/PNG.
- **Самодостаточный workflow:** AppImage ~6.6 MB внутри только `plp` + `ytdlp-go`, ставится без sudo и пакетного менеджера, обновляется через `plp-update` и удаляется из настроек.

**Сравнение с другими**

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

### Установка

AppImage — он же установщик: внутри плеер и `ytdlp-go`, ставит всё в юзерспейс (`~/.local/share/playlistplayer`, команды в `~/.local/bin`), ставит desktop-запись и логотип-иконку, проверяет зависимости хоста и запускает плеер.

```bash
curl -LO https://github.com/andrew1284prod/PlayListPlayer/releases/latest/download/PlaylistPlayer-Build10-x86_64.AppImage
chmod +x PlaylistPlayer-Build10-x86_64.AppImage
./PlaylistPlayer-Build10-x86_64.AppImage
```

`--install-only` — поставить без запуска. Или собрать из исходников:

```bash
cd builds/build-10 && ./make_appimage.sh
./dist/PlaylistPlayer-Build10-x86_64.AppImage
```

Скрипт также собирает бинарник для обновления `dist/plp-linux-amd64`.

Зависимости хоста: `ffmpeg`/`ffprobe` и один из `paplay`/`pacat` (PulseAudio/PipeWire), `pw-cat` (PipeWire) или `aplay` (ALSA). Опционально: `parec` (визуализатор), `notify-send`.

Команды после установки: `plp` (плеер), `plp-config` (настройки), `plp-update` (обновление). Старые имена `playlist*` продолжают работать. Управление: `p` пауза, `n`/`b` след./пред., `←`/`→` перемотка ±5с, `↑`/`↓` очередь, `Enter` играть, `s` настройки, `t` лог, `?` справка, `q` выход.

**Заметки и ограничения**

- Системные `ffmpeg`/`ffprobe` обязательны, встроенной замены нет.
- ОЗУ при воспроизведении: ~83 MB PSS с `loudnorm` внутри ffmpeg (~50 MB PSS без него); сам `plp` ~17 MB. Установленное дерево ~15 MB.
- Задержка паузы примерно равна буферу приёмника (~100 мс); реальный вывод звука зависит от выбранного приёмника.

---

**AI-Assisted:** Andrew1284prod is not a coder — ideas & testing are his, the code is written by AI.
**AI-ассистировано:** автор — не кодер (идеи и тесты — Andrew1284prod), код пишет ИИ.
