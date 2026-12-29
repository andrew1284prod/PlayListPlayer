# PlaylistPlayer (Linux CLI)

**ENG**

> **⚠ Experimental:** The Go rewrite is currently experimental and may contain a large number of bugs.

PlaylistPlayer is a lightweight terminal player for playing YouTube playlists.
No browsers, no heavy GUIs, and no background bloat. Just pure audio, visualization, the terminal, and your depression.

Since 7.1.0 YouTube loading runs on the player's own
[ytdlp-go](https://github.com/Andrew1284prod/ytdlp-go) — a fast, tiny
(7 MB, no Python) extractor built for exactly this job — instead of
yt-dlp. Playlists expand through it, every track downloads to tmp first
and then plays as a ready local file, and a side **DOWNLOADS** panel
next to the queue shows what is downloading right now. yt-dlp is no
longer bundled or needed at all. 8.0.1 fixes helper processes launched via the `plp` wrapper inheriting the bundled mpv `LD_LIBRARY_PATH` (system ffmpeg/ffprobe failed to start, so downloads converted/verified forever and retried), and tracks now advance to the next one when they finish playing (mpv end-of-file was never detected after the single-file playback change); it also includes 8.0.0: fixes downloads are queued with priority (the playing track first, prefetch after), retried and verified before they count as downloaded, prefetches follow the actual playback order under shuffle, queue double-click/highlight work again, and the disc can be scaled past 100% to overlap the visualizer.

## Build 9 experimental (in development)

**build-9-experimental** is being prepared in [`builds/build-9-experimental`](builds/build-9-experimental/README.md) and is not released on GitHub yet. Goal: drop mpv completely. YouTube loading already uses our own `ytdlp-go`; playback moves to our own Go engine — system `ffmpeg` decodes the local file to PCM, a system PCM sink plays it (`paplay`/`pacat`, `pw-cat` or `aplay`), and pause, seek, volume and EOF are handled in the player itself. No mpv process, no mpv socket, no bundled mpv libraries.

| | Build 7 (before ytdlp-go) | Build 8 (ytdlp-go + mpv) | Build 9 experimental |
|---|---|---|---|
| YouTube loading | yt-dlp bundle (~41 MB, Python), streamed through mpv | own `ytdlp-go` (7 MB, no Python): playlist expands, every track downloads to tmp first, plays as a local file | own `ytdlp-go`, same download-first flow |
| Playback | mpv (bundled) | mpv (bundled, glibc 2.35 build + libs; system fallback) | own Go engine: `ffmpeg` decodes to PCM, system PCM sink plays it; mpv is gone |
| mpv needed | yes | yes | no |
| AppImage contents | player + yt-dlp + mpv + libs | player + ytdlp-go + mpv + ~200 MB libs | player + ytdlp-go only, no bundled libs |
| AppImage size | ~95 MB | ~85 MB | 6.6 MB |
| Host deps | ffmpeg/ffprobe (visualizer/waveform) | ffmpeg/ffprobe (download conversion, visualizer/waveform) | ffmpeg/ffprobe (playback) + `paplay`/`pacat`, `pw-cat` or `aplay` |
| RAM while playing | mpv (~85 MB PSS reference) | mpv (~85 MB PSS reference) | ~83 MB PSS with `loudnorm` (~50 MB without)* |

\* measured on build-9-experimental (player 17 MB + ffmpeg 63 MB with loudnorm + sink/visualizer ~2 MB); mpv number is a system mpv 0.42 reference. Status: local experimental folder, installed for testing on the author's machine; no release uploaded yet.

![PlaylistPlayer screenshot](screenshot.png)

## Build

Current build: [build-8](builds/build-8/README.md) (`build-8.0.1`)

- Go + tcell TUI, static binary
- mpv + own ytdlp-go + ffmpeg/parec/ffprobe for playback, downloads, metadata, waveform and visualizer
- Settings inside the TUI (`plp-config` / `s`), adaptive self-updater (`plp-update`), uninstall from settings

## Install

The AppImage is the installer: it bundles the player,
mpv built against glibc 2.35 (+ its shared libs) and ytdlp-go, installs everything into user
space (no sudo, no package manager), registers the commands in PATH,
and launches the player. Only host dependency: `ffmpeg`/`ffprobe`
(visualizer/waveform/metadata degrade without them). `--install-only`
installs without launching.

```bash
cd builds/build-8 && ./make_appimage.sh && ./dist/PlaylistPlayer-Build8-x86_64.AppImage
```

Commands after install: `plp` (player), `plp-config` (settings), `plp-update` (update).

---

**RU**

> **⚠ Экспериментально:** Переделка на Go сейчас экспериментальная — багов может быть очень много.

PlaylistPlayer — лёгкий терминальный плеер для плейлистов YouTube.
Без браузеров, тяжёлых GUI и лишнего мусора в фоне. Только звук, визуализация, терминал и ваша депрессия.

С версии 7.1.0 загрузка с YouTube идёт через собственный
[ytdlp-go](https://github.com/Andrew1284prod/ytdlp-go) — быстрый и
крошечный (7 MB, без Python) экстрактор, сделанный ровно под эту
задачу, — вместо yt-dlp. Плейлисты разворачиваются через него, каждый
трек сначала качается в tmp и потом играет готовым локальным файлом,
а сбоку от очереди — панель **Загрузки** с тем, что качается прямо
сейчас. yt-dlp больше не бандлится и не нужен вообще. 8.0.1 чинит запуск вспомогательных процессов через обёртку `plp`: они наследовали `LD_LIBRARY_PATH` бандленного mpv (системные ffmpeg/ffprobe не стартовали, из-за чего скачивание вечно не конвертировалось/не проверялось и уходило в ретраи), и трек теперь переключается на следующий по окончании воспроизведения (конец файла mpv не детектился после перехода на пофайловое воспроизведение); а также всё из 8.0.0: загрузки идут очередью с приоритетом (сначала играющий трек, потом предзагрузка), повторяются и проверяются, прежде чем считаться скачанными, предзагрузка следует реальному порядку воспроизведения при шафле, двойной клик и подсветка в очереди снова работают, а размер диска можно увеличить за 100% с вылетом на визуализатор.

## Билд

Актуальный билд: [build-8](builds/build-8/README.md) (`build-8.0.1`)

- Go + tcell TUI, статичный бинарник
- mpv + свой ytdlp-go + ffmpeg/parec/ffprobe для воспроизведения, скачивания, метаданных, waveform и визуалайзера
- Настройки прямо в TUI (`plp-config` / `s`), адаптивный self-updater (`plp-update`), удаление из настроек

## Установка

AppImage — он же установщик: внутри бинарь плеера, mpv, собранный под glibc 2.35 (со своими
либами), и ytdlp-go; ставит всё в юзерспейс (без sudo и пакетного
менеджера), прописывает команды в PATH и запускает плеер. Единственная
зависимость хоста — `ffmpeg`/`ffprobe` (без них деградируют
визуализатор/waveform/метаданные). `--install-only` — поставить без запуска.

```bash
cd builds/build-8 && ./make_appimage.sh && ./dist/PlaylistPlayer-Build8-x86_64.AppImage
```

Команды после установки: `plp` (плеер), `plp-config` (настройки), `plp-update` (обновление).

## build 9 experimental (готовится)

**build-9-experimental** готовится в [`builds/build-9-experimental`](builds/build-9-experimental/README.md), на GitHub пока не выложен. Цель — полностью убрать mpv. Загрузка с YouTube уже на собственном `ytdlp-go`; воспроизведение переезжает на свой движок на Go: системный `ffmpeg` декодирует локальный файл в PCM, системный PCM-приёмник выводит звук (`paplay`/`pacat`, `pw-cat` или `aplay`), а пауза, seek, громкость и EOF обрабатываются в самом плеере. Ни процесса mpv, ни сокета, ни бандленных библиотек mpv.

| | Build 7 (до ytdlp-go) | Build 8 (ytdlp-go + mpv) | Build 9 experimental |
|---|---|---|---|
| Загрузка с YouTube | бандл yt-dlp (~41 MB, Python), стриминг через mpv | свой `ytdlp-go` (7 MB, без Python): плейлист разворачивается, каждый трек сначала качается в tmp и играет локальным файлом | свой `ytdlp-go`, та же схема «сначала скачать» |
| Воспроизведение | mpv (в комплекте) | mpv (в комплекте, сборка под glibc 2.35 + либы; системная копия как запасной вариант) | свой движок на Go: `ffmpeg` декодирует в PCM, системный PCM-приёмник играет; mpv убран |
| Нужен mpv | да | да | нет |
| Что в AppImage | плеер + yt-dlp + mpv + либы | плеер + ytdlp-go + mpv + ~200 MB либ | только плеер + ytdlp-go, без бандленных либ |
| Размер AppImage | ~95 MB | ~85 MB | 6.6 MB |
| Зависимости хоста | ffmpeg/ffprobe (визуализатор/waveform) | ffmpeg/ffprobe (конвертация загрузок, визуализатор/waveform) | ffmpeg/ffprobe (воспроизведение) + `paplay`/`pacat`, `pw-cat` или `aplay` |
| ОЗУ при игре | mpv (~85 MB PSS для сравнения) | mpv (~85 MB PSS для сравнения) | ~83 MB PSS с `loudnorm` (~50 MB без него)* |

\* замер на build-9-experimental (плеер 17 MB + ffmpeg 63 MB с loudnorm + приёмник/визуализатор ~2 MB); цифра mpv — замер системного mpv 0.42. Статус: локальная экспериментальная папка, установлена для проверки на машине автора; релиз на GitHub пока не выкладывался.

---

**AI-Assisted:** Andrew1284prod is not a coder — ideas & testing are his, the code is written by AI.
**AI-ассистировано:** автор — не кодер (идеи и тесты — Andrew1284prod), код пишет ИИ.
