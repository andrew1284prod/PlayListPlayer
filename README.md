# PlaylistPlayer (Linux CLI)

**ENG**

PlaylistPlayer is a lightweight terminal player for playing YouTube playlists.
No browsers, no heavy GUIs, and no background bloat. Just pure audio, visualization, the terminal, and your depression.

## Builds

The repo is organized by builds. Each build is a self-contained snapshot
under `builds/build-N/` with its own git tag of the same name.

| Build | Tag | What it is | Stack |
|---|---|---|---|
| [build-1](builds/build-1/README.md) | `build-1` | Legacy version: tmux session + cava + mpv, Tkinter settings window | tmux · cava · mpv · yt-dlp · tkinter |
| [build-2](builds/build-2/README.md) | `build-2` | Rewritten own TUI player: spinning vinyl record, built-in visualizer, in-TUI settings, mpv IPC engine, 403 retry fix | curses TUI · mpv · yt-dlp · parec/ffmpeg |
| [build-3](builds/build-3/README.md) | `build-3` | Browse-mode TUI: Braille disk/sphere artwork, synced lyrics, waveform progress, library + queue, fuzzy/YouTube search | curses TUI · mpv · yt-dlp · parec/ffmpeg/ffprobe |
| [build-4](builds/build-4/README.md) | `build-4` | Go rewrite of build-3: static binary, tcell TUI, same features, no Python runtime | Go · tcell · mpv · yt-dlp · parec/ffmpeg/ffprobe |
| [build-5](builds/build-5/README.md) | `build-5.0.0` | build-4 + uninstall from settings, volume drag fix, adaptive self-updater | Go · tcell · mpv · yt-dlp · parec/ffmpeg/ffprobe |

## Install (current build = build-5)

AppImage bootstrap installer (downloads the Python program, registers
`plp`/`plp-config`/`plp-update` in PATH, works on any distro with
`python3` + `mpv`):

```bash
cd builds/build-5 && ./make_appimage.sh && ./dist/PlaylistPlayer-Build5-x86_64.AppImage
```

Or the Python installer (detects your distro from `/etc/os-release` and
installs dependencies with the native package manager — Arch, Debian/
Ubuntu, Fedora, Void, openSUSE, Alpine):

```bash
git clone https://github.com/andrew1284prod/PlayListPlayer.git && cd PlayListPlayer && python3 builds/build-5/install.py
```

---

**RU**

PlaylistPlayer — это легковесный терминальный плеер для воспроизведения плейлистов YouTube.
Никаких браузеров, тяжелых GUI и лишнего мусора в фоне. Только чистый звук, визуализация, терминал и ваша депрессия.

## Билды

Репозиторий организован по билдам. Каждый билд — самодостаточный
снапшот в `builds/build-N/` со своим git-тегом того же имени.

| Билд | Тег | Что это | Стек |
|---|---|---|---|
| [build-1](builds/build-1/README.md) | `build-1` | Легаси-версия: tmux-сессия + cava + mpv, окно настроек на Tkinter | tmux · cava · mpv · yt-dlp · tkinter |
| [build-2](builds/build-2/README.md) | `build-2` | Переписанный собственный TUI-плеер: вращающаяся пластинка, встроенный визуалайзер, настройки в TUI, движок mpv по IPC, фикс 403 | curses TUI · mpv · yt-dlp · parec/ffmpeg |
| [build-3](builds/build-3/README.md) | `build-3` | Browse-TUI: Braille-диск/сфера, синхронные лирики, waveform-прогресс, библиотека + очередь, fuzzy/YouTube-поиск | curses TUI · mpv · yt-dlp · parec/ffmpeg/ffprobe |
| [build-4](builds/build-4/README.md) | `build-4` | Go-переписывание build-3: статичный бинарь, TUI на tcell, те же функции, без Python | Go · tcell · mpv · yt-dlp · parec/ffmpeg/ffprobe |

## Установка (актуальный билд = build-4)

AppImage-установщик (скачивает питоновскую программу, прописывает
`plp`/`plp-config`/`plp-update` в PATH, работает на любом дистрибутиве
с `python3` + `mpv`):

```bash
cd builds/build-5 && ./make_appimage.sh && ./dist/PlaylistPlayer-Build5-x86_64.AppImage
```

Или python-установщик (определяет дистрибутив по `/etc/os-release` и
ставит зависимости родным пакетным менеджером — Arch, Debian/Ubuntu,
Fedora, Void, openSUSE, Alpine):

```bash
git clone https://github.com/andrew1284prod/PlayListPlayer.git && cd PlayListPlayer && python3 builds/build-5/install.py
```

---

**AI-Assisted:** Andrew1284prod is not a coder — ideas & testing are his, the code is written by AI.
**AI-ассистировано:** автор — не кодер (идеи и тесты — Andrew1284prod), код пишет ИИ.
