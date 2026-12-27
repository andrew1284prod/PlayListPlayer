# PlaylistPlayer (Linux CLI)

**ENG**

PlaylistPlayer is a lightweight terminal player for playing YouTube playlists.
No browsers, no heavy GUIs, and no background bloat. Just pure audio, visualization, the terminal, and your depression.

![PlaylistPlayer screenshot](screenshot.png)

## Build

Current build: [build-5](builds/build-5/README.md) (`build-5.0.0`)

- Go + tcell TUI, static binary
- mpv + yt-dlp + ffmpeg/parec/ffprobe for playback, metadata, waveform and visualizer
- Settings inside the TUI (`plp-config` / `s`), adaptive self-updater (`plp-update`), uninstall from settings

## Install

AppImage (installs the binary, registers commands in PATH, works on any distro with `mpv`):

```bash
cd builds/build-5 && ./make_appimage.sh && ./dist/PlaylistPlayer-Build5-x86_64.AppImage
```

Or the installer script (detects your distro from `/etc/os-release` and installs dependencies with the native package manager — Arch, Debian/Ubuntu, Fedora, Void, openSUSE, Alpine):

```bash
git clone https://github.com/andrew1284prod/PlayListPlayer.git && cd PlayListPlayer && python3 builds/build-5/install.py
```

Commands after install: `plp` (player), `plp-config` (settings), `plp-update` (update).

---

**RU**

PlaylistPlayer — лёгкий терминальный плеер для плейлистов YouTube.
Без браузеров, тяжёлых GUI и лишнего мусора в фоне. Только звук, визуализация, терминал и ваша депрессия.

## Билд

Актуальный билд: [build-5](builds/build-5/README.md) (`build-5.0.0`)

- Go + tcell TUI, статичный бинарник
- mpv + yt-dlp + ffmpeg/parec/ffprobe для воспроизведения, метаданных, waveform и визуалайзера
- Настройки прямо в TUI (`plp-config` / `s`), адаптивный self-updater (`plp-update`), удаление из настроек

## Установка

AppImage (ставит бинарник, прописывает команды в PATH, работает на любом дистрибутиве с `mpv`):

```bash
cd builds/build-5 && ./make_appimage.sh && ./dist/PlaylistPlayer-Build5-x86_64.AppImage
```

Или скрипт-установщик (определяет дистрибутив по `/etc/os-release` и ставит зависимости родным пакетным менеджером — Arch, Debian/Ubuntu, Fedora, Void, openSUSE, Alpine):

```bash
git clone https://github.com/andrew1284prod/PlayListPlayer.git && cd PlayListPlayer && python3 builds/build-5/install.py
```

Команды после установки: `plp` (плеер), `plp-config` (настройки), `plp-update` (обновление).

---

**AI-Assisted:** Andrew1284prod is not a coder — ideas & testing are his, the code is written by AI.
**AI-ассистировано:** автор — не кодер (идеи и тесты — Andrew1284prod), код пишет ИИ.
