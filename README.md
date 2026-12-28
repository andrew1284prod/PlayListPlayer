# PlaylistPlayer (Linux CLI)

**ENG**

> **⚠ Experimental:** The Go rewrite is currently experimental and may contain a large number of bugs.

PlaylistPlayer is a lightweight terminal player for playing YouTube playlists.
No browsers, no heavy GUIs, and no background bloat. Just pure audio, visualization, the terminal, and your depression.

![PlaylistPlayer screenshot](screenshot.png)

## Build

Current build: [build-7](builds/build-7/README.md) (`build-7.0.0`)

- Go + tcell TUI, static binary
- mpv + yt-dlp + ffmpeg/parec/ffprobe for playback, metadata, waveform and visualizer
- Settings inside the TUI (`plp-config` / `s`), adaptive self-updater (`plp-update`), uninstall from settings

## Install

The AppImage is the installer: it bundles the player,
mpv built against glibc 2.35 (+ its shared libs) and yt-dlp, installs everything into user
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

## Билд

Актуальный билд: [build-7](builds/build-7/README.md) (`build-7.0.0`)

- Go + tcell TUI, статичный бинарник
- mpv + yt-dlp + ffmpeg/parec/ffprobe для воспроизведения, метаданных, waveform и визуалайзера
- Настройки прямо в TUI (`plp-config` / `s`), адаптивный self-updater (`plp-update`), удаление из настроек

## Установка

AppImage — он же установщик: внутри бинарь плеера, mpv, собранный под glibc 2.35 (со своими
либами), и yt-dlp; ставит всё в юзерспейс (без sudo и пакетного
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
