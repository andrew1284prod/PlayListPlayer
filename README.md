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
longer bundled or needed at all.

![PlaylistPlayer screenshot](screenshot.png)

## Build

Current build: [build-7](builds/build-7/README.md) (`build-7.1.0`)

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
cd builds/build-7 && ./make_appimage.sh && ./dist/PlaylistPlayer-Build7-x86_64.AppImage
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
сейчас. yt-dlp больше не бандлится и не нужен вообще.

## Билд

Актуальный билд: [build-7](builds/build-7/README.md) (`build-7.1.0`)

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
cd builds/build-7 && ./make_appimage.sh && ./dist/PlaylistPlayer-Build7-x86_64.AppImage
```

Команды после установки: `plp` (плеер), `plp-config` (настройки), `plp-update` (обновление).

---

**AI-Assisted:** Andrew1284prod is not a coder — ideas & testing are his, the code is written by AI.
**AI-ассистировано:** автор — не кодер (идеи и тесты — Andrew1284prod), код пишет ИИ.
