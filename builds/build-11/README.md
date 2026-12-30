# PlaylistPlayer (Linux CLI)

<img src="../../docs/icon.png" alt="PlaylistPlayer logo" width="112">

**ENG**

PlaylistPlayer is a lightweight terminal player for YouTube playlists and local audio on Linux. It runs entirely in the terminal: Go + tcell, one binary, no browser, no Electron and no mpv. System `ffmpeg` decodes audio to PCM, a host PCM sink plays it, and the bundled `ytdlp-go` extractor downloads YouTube tracks to temporary files before playback.

## What it does

- **YouTube playlists and single videos:** paste a playlist, a video, a video inside a playlist, a local folder, an M3U file or an audio file from the `[l] Link` dialog. The dialog detects the link type, offers “This video only” or “Whole playlist” for a video inside a playlist, and starts playback by button, mouse or `Enter`. The last link and choice are saved automatically and used on the next launch.
- **Terminal UI:** keyboard and mouse everywhere, spinning disc or sphere artwork, cava visualizer, waveform progress bar, volume bar, queue, downloads panel, console log, help overlay, themes and session restore. Below 90×32 a compact mini layout shows the spinning disc and a smaller queue without cava. Recommended terminal size is 90×32 or larger; the smallest supported size is 36×10.
- **Own playback engine:** system `ffmpeg` decodes the file (optional `loudnorm`), and `paplay`/`pacat`, `pw-cat` or `aplay` outputs PCM — first working sink wins. Pause, seek, volume 0–130, replay and track transitions are handled by the player; the sink stays alive between tracks.
- **Download pipeline:** playlists expand asynchronously; tracks download to temporary files, are checked with `ffprobe`, then play as local files. Current track and prefetch jobs share a parallel worker pool with priority handling, configurable retries, timeouts and cancellation.
- **Auto-saving settings:** categories, selection dialogs, inline custom values and immediate atomic config writes with a “Saved” indicator; write errors are shown in the UI.
- **Localization:** built-in English and Russian plus custom `.lang` files in `~/.config/playlistplayer/languages/` (created automatically with templates and a short README; new languages appear in the language list).
- **AppImage installer:** bundles `plp` and `ytdlp-go`, installs into user space with a desktop entry and icons, checks host dependencies, updates through `plp-update` and uninstalls from settings.

## Who it is for

Linux users who prefer a terminal workflow, run players over SSH or on low-resource machines, keep music collections locally, or want YouTube playlists without opening a browser or signing in.

## Customization

Open settings with `s` or the settings button. Use `←`/`→` to switch categories and `↑`/`↓` to select a row; `Esc` closes the active dialog and then settings.

- **General:** language, volume, notifications.
- **Playback:** shuffle, loop playlist, restore session, loudness normalization, download format, reuse temporary downloads.
- **Customization:** color theme, accent override, left artwork, visualizer style, disc style, disc size, record spin speed, mouse wheel seek step, panel height (normal and mini mode), background gradient, border style, waveform smoothing.
- **Optimization:** prefetch next track, parallel downloads, cache limit and cache clearing, interface FPS (VSync at monitor refresh by default; fixed presets 30–144 or custom 10–240), power saving, audio buffer, network timeout, download retries.
- **Other:** About, open config folder, open root folder, reset defaults, uninstall; reset, cache clear and uninstall ask for confirmation.

Every change is saved immediately and atomically. Toggles and choices open selection dialogs; numeric settings also accept an inline custom value. Language files are plain `key = value` text files: copy `~/.config/playlistplayer/languages/english.lang.template` (or `russian.lang.template`) to `<name>.lang`, translate values and set `language_code` and `language_name`. New languages appear in the language list after reopening Settings. Built-in language codes take precedence over files with the same code.

## Install

The AppImage is the installer. It installs into `~/.local/share/playlistplayer` and commands into `~/.local/bin` without sudo or a package manager, writes a desktop entry and icons, checks host dependencies and launches the player.

```bash
curl -LO https://github.com/andrew1284prod/PlayListPlayer/releases/latest/download/PlaylistPlayer-x86_64.AppImage
chmod +x PlaylistPlayer-x86_64.AppImage
./PlaylistPlayer-x86_64.AppImage
```

Pass `--install-only` to install without launching. The same release also provides the plain binary `plp-linux-amd64` and `plp-update` downloads the newest one on demand. For AppImage installs, `plp-update` replaces the AppImage in place.

Build from source in the project build directory:

```bash
./make_appimage.sh
./dist/PlaylistPlayer-x86_64.AppImage
```

The script builds `dist/PlaylistPlayer-x86_64.AppImage` and `dist/plp-linux-amd64`; it needs the Go toolchain from `go.mod`, or a Go toolchain in `~/.local/go-sdk/bin`.

Commands after install: `plp` (player), `plp-config` (settings), `plp-update` (update). Legacy `playlist*` command names keep working.

## System requirements and dependencies

- Linux on x86_64 (the build script also supports arm64/aarch64).
- A terminal of at least 36×10 cells (90×32 or larger recommended); mouse support is optional.
- `ffmpeg` and `ffprobe` are required for playback, conversion, metadata, waveform and visualizer.
- One audio output tool: `paplay`/`pacat` (PulseAudio/PipeWire-Pulse), `pw-cat` (PipeWire) or `aplay` (ALSA).
- Optional: `parec` for the live visualizer, `notify-send` for desktop notifications.
- For source builds: Go toolchain compatible with `go.mod` and a POSIX shell.

`plp -check` reports detected tools and the selected audio path. `ytdlp-go` is installed by the AppImage; it uses only system `ffmpeg`/`ffprobe` and needs no Python or `yt-dlp`.

## Measured resource use

Measured on Void Linux x86_64 in a 120×40 terminal using PSS from `/proc/<pid>/smaps_rollup`, default settings, local audio playback:

| State | Total PSS | Details |
|---|---|---|
| Idle player | ~17 MB | `plp` ~16 MB, sink/visualizer helpers ~2 MB |
| Local playback, loudness normalization off | ~30 MB | `plp` ~17 MB, `ffmpeg` ~12 MB, helpers ~2 MB |
| Local playback, loudness normalization on (default) | ~51 MB | `plp` ~16 MB, `ffmpeg` ~33 MB, helpers ~2 MB |
| Disk footprint | AppImage 6.6 MB, updater binary 7.8 MB, installed tree 15 MB | x86_64 release build |

Network transfers, stream codec and visualizer capture can change `ffmpeg` memory use. The numbers above do not include downloads still in progress.

## Controls

`p` pause · `n`/`b` next/previous · `←`/`→` seek ±5 s · `↑`/`↓` queue · `Enter` play · `l` link dialog · `s` settings · `t` log · `?` help · `q` quit. Mouse clicks, drags, wheel and right-click work on the player and settings; `Esc` closes dialogs and settings.

## Notes and limits

- Host `ffmpeg`/`ffprobe` are required; there is no bundled fallback.
- Pause latency is roughly the sink buffer (~100 ms); actual audio depends on the selected sink.
- A single video opens with the queue hidden and a full-width download panel; after playback starts the player stretches full width.
- YouTube availability depends on the bundled extractor and the current site behavior. No account login is supported.

![PlaylistPlayer screenshot](screenshot.png)

---

**RU**

PlaylistPlayer — лёгкий терминальный плеер для плейлистов YouTube и локального аудио на Linux. Он работает полностью в терминале: Go + tcell, один бинарник, без браузера, Electron и mpv. Системный `ffmpeg` декодирует звук в PCM, системный PCM-приёмник выводит его, а встроенный экстрактор `ytdlp-go` сначала скачивает треки YouTube во временные файлы.

## Что умеет

- **Плейлисты и отдельные видео YouTube:** вставь плейлист, видео, видео внутри плейлиста, локальную папку, M3U или аудиофайл в окне `[l] Ссылка`. Окно распознаёт тип ссылки, для видео внутри плейлиста предлагает «Только это видео» или «Весь плейлист» и запускает воспроизведение кнопкой, мышью или `Enter`. Последняя ссылка и выбор сохраняются автоматически и используются при следующем запуске.
- **Терминальный интерфейс:** клавиатура и мышь, крутящийся диск или сфера, визуализатор cava, waveform-прогресс, шкала громкости, очередь, панель загрузок, консольный лог, справка, темы и восстановление сессии. При размере меньше 90×32 компактный мини-режим показывает крутящуюся пластинку и уменьшенную очередь без cava. Рекомендуемый размер терминала — 90×32 или больше; минимально поддерживаемый — 36×10.
- **Свой движок воспроизведения:** системный `ffmpeg` декодирует файл (опционально `loudnorm`), а `paplay`/`pacat`, `pw-cat` или `aplay` выводит PCM — побеждает первый рабочий приёмник. Пауза, перемотка, громкость 0–130, повтор и переходы между треками обрабатываются плеером; приёмник живёт между треками.
- **Загрузки:** плейлисты разворачиваются асинхронно; треки качаются во временные файлы, проверяются через `ffprobe` и затем играют как локальные файлы. Текущий трек и предзагрузка используют общий пул параллельных воркеров с приоритетами, настраиваемыми повторами, таймаутами и отменой.
- **Настройки с автосохранением:** категории, окна выбора, встроенный ввод своего значения и атомарная запись конфига сразу после изменения с индикатором «Сохранено»; ошибки записи показываются в интерфейсе.
- **Локализация:** встроенные английский и русский языки плюс свои файлы `.lang` в `~/.config/playlistplayer/languages/` (папка создаётся автоматически с шаблонами и коротким README; новые языки появляются в списке выбора языка).
- **AppImage-установщик:** внутри `plp` и `ytdlp-go`, установка в юзерспейс с desktop-записью и иконками, проверка зависимостей хоста, обновление через `plp-update` и удаление из настроек.

## Для кого

Для пользователей Linux, которым удобнее терминал, кто запускает плеер по SSH или на слабых машинах, хранит музыку локально или хочет слушать плейлисты YouTube без браузера и входа в аккаунт.

## Кастомизация

Открой настройки клавишей `s` или кнопкой настроек. `←`/`→` переключают категории, `↑`/`↓` выбирают строку; `Esc` закрывает активное окно, затем настройки.

- **Основное:** язык, громкость, уведомления.
- **Работа плеера:** случайный порядок, повтор плейлиста, восстановление сессии, нормализация громкости, формат скачивания, повторное использование временных загрузок.
- **Кастомизация:** тема оформления, акцент, артворк слева, стиль визуализатора, стиль диска, размер диска, скорость вращения, шаг перемотки колесом, высота панели (обычный и мини-режим), градиент фона, стиль рамок, сглаживание waveform.
- **Оптимизация:** предзагрузка следующего трека, параллельные загрузки, лимит и очистка кэша, FPS интерфейса (по умолчанию VSync по герцовке монитора; пресеты 30–144 или своё 10–240), энергосбережение, аудиобуфер, таймаут сети, повторы загрузки.
- **Другое:** информация о программе, открыть папку с конфигами, открыть корневую папку, сброс настроек, удаление; сброс, очистка кэша и удаление спрашивают подтверждение.

Каждое изменение сразу и атомарно сохраняется. Переключатели и варианты открывают окно выбора; числовые настройки также принимают своё значение прямо в строке. Файлы языков — обычный текст `ключ = значение`: скопируй `~/.config/playlistplayer/languages/english.lang.template` (или `russian.lang.template`) в `<имя>.lang`, переведи значения и задай `language_code` и `language_name`. Новые языки появляются в списке после повторного открытия настроек. Встроенные коды языков имеют приоритет над файлами с тем же кодом.

## Установка

AppImage — это установщик. Он ставит программу в `~/.local/share/playlistplayer`, команды в `~/.local/bin` без sudo и пакетного менеджера, создаёт desktop-запись и иконки, проверяет зависимости хоста и запускает плеер.

```bash
curl -LO https://github.com/andrew1284prod/PlayListPlayer/releases/latest/download/PlaylistPlayer-x86_64.AppImage
chmod +x PlaylistPlayer-x86_64.AppImage
./PlaylistPlayer-x86_64.AppImage
```

С `--install-only` установка пройдёт без запуска. В том же релизе лежит обычный бинарник `plp-linux-amd64`; `plp-update` скачивает свежий при необходимости. Для установок через AppImage `plp-update` заменяет AppImage на месте.

Сборка из исходников в папке сборки проекта:

```bash
./make_appimage.sh
./dist/PlaylistPlayer-x86_64.AppImage
```

Скрипт собирает `dist/PlaylistPlayer-x86_64.AppImage` и `dist/plp-linux-amd64`; нужен Go из `go.mod` или тулчейн в `~/.local/go-sdk/bin`.

Команды после установки: `plp` (плеер), `plp-config` (настройки), `plp-update` (обновление). Старые имена команд `playlist*` продолжают работать.

## Требования и зависимости

- Linux x86_64 (скрипт сборки поддерживает также arm64/aarch64).
- Терминал минимум 36×10 (рекомендуется 90×32 или больше); поддержка мыши опциональна.
- `ffmpeg` и `ffprobe` обязательны для воспроизведения, конвертации, метаданных, waveform и визуализатора.
- Один инструмент вывода звука: `paplay`/`pacat` (PulseAudio/PipeWire-Pulse), `pw-cat` (PipeWire) или `aplay` (ALSA).
- Опционально: `parec` для живого визуализатора, `notify-send` для уведомлений.
- Для сборки из исходников: Go-тулчейн, совместимый с `go.mod`, и POSIX-шелл.

`plp -check` показывает найденные инструменты и выбранный путь вывода звука. `ytdlp-go` ставится вместе с AppImage; ему нужны только системные `ffmpeg`/`ffprobe`, без Python и `yt-dlp`.

## Измеренное потребление ресурсов

Замеры на Void Linux x86_64 в терминале 120×40 по PSS из `/proc/<pid>/smaps_rollup`, настройки по умолчанию, воспроизведение локального аудио:

| Состояние | Суммарный PSS | Детали |
|---|---|---|
| Плеер без воспроизведения | ~17 МБ | `plp` ~16 МБ, помощники приёмника/визуализатора ~2 МБ |
| Локальное воспроизведение без нормализации громкости | ~30 МБ | `plp` ~17 МБ, `ffmpeg` ~12 МБ, помощники ~2 МБ |
| Локальное воспроизведение с нормализацией громкости (по умолчанию) | ~51 МБ | `plp` ~16 МБ, `ffmpeg` ~33 МБ, помощники ~2 МБ |
| Размер на диске | AppImage 6,6 МБ, бинарник обновления 7,8 МБ, установленное дерево 15 МБ | сборка x86_64 |

Сетевые загрузки, кодек потока и захват визуализатора могут менять память `ffmpeg`. В замеры не входят активные скачивания.

## Управление

`p` пауза · `n`/`b` следующий/предыдущий · `←`/`→` перемотка ±5 с · `↑`/`↓` очередь · `Enter` играть · `l` окно ссылки · `s` настройки · `t` лог · `?` справка · `q` выход. Мышь работает в плеере и настройках: клики, перетаскивание, колесо и правая кнопка; `Esc` закрывает окна и настройки.

## Заметки и ограничения

- Системные `ffmpeg`/`ffprobe` обязательны; встроенной замены нет.
- Задержка паузы примерно равна буферу приёмника (~100 мс); реальный вывод звука зависит от выбранного приёмника.
- Одиночное видео открывается со скрытой очередью и панелью загрузки на всю ширину; после начала воспроизведения плеер занимает всю ширину.
- Доступность YouTube зависит от встроенного экстрактора и текущего поведения сайта. Вход в аккаунт не поддерживается.

---

**AI-Assisted:** Andrew1284prod is not a coder — ideas & testing are his, the code is written by AI.
**AI-ассистировано:** автор — не кодер (идеи и тесты — Andrew1284prod), код пишет ИИ.
