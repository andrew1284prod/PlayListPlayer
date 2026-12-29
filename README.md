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

---

**AI-Assisted:** Andrew1284prod is not a coder — ideas & testing are his, the code is written by AI.
**AI-ассистировано:** автор — не кодер (идеи и тесты — Andrew1284prod), код пишет ИИ.
