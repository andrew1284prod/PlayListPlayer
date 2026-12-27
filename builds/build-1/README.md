# PlaylistPlayer (Linux CLI)


**ENG**

**PlaylistPlayer** is a lightweight terminal player for playing YouTube playlists.
No browsers, no heavy GUIs, and no background bloat. Just pure audio, visualization, the terminal, and your depression.
By the way, I removed all emojis from this ReadMe so you could truly feel the depression of my vibe-code after I abandoned this project for 6 months.

## Tech Stack

* **MPV** — the audio playback core.
* **YT-DLP** — the engine for fetching streams.
* **CAVA** — a cross-platform audio visualizer.
* **TMUX** — terminal layout management.
* **Tkinter** — settings interface (stdlib, no extra GUI dependencies).


**RU**

**PlaylistPlayer** — это легковесный терминальный плеер для воспроизведения плейлистов YouTube. 
Никаких браузеров, тяжелых GUI и лишнего мусора в фоне. Только чистый звук, визуализация, терминал и ваша депрессия.
Я кстати убрал все эмодзи с этого ReadMe, чтобы вы чувствовали депрессию моего вайбкода после того, как я забил на этот проект на 6 месяцев.

## Технологический стек
* **MPV** — ядро воспроизведения аудио.
* **YT-DLP** — движок для получения потоков.
* **CAVA** — кроссплатформенный аудио-визуализатор.
* **TMUX** — управление раскладкой терминала.
* **Tkinter** — интерфейс настроек (только стандартная библиотека, без тяжёлых GUI-зависимостей).

---

## Установка / Installation
Один установщик для всех дистрибутивов (Arch, Debian/Ubuntu, Fedora, Void, openSUSE, Alpine — определяется по `/etc/os-release`, зависимости подтягиваются через родной пакетный менеджер):
```bash
git clone https://github.com/andrew1284prod/PlayListPlayer.git && cd PlayListPlayer && python3 install.py
```

One installer for every distro (detected via `/etc/os-release`, dependencies installed with your native package manager):
```bash
git clone https://github.com/andrew1284prod/PlayListPlayer.git && cd PlayListPlayer && python3 install.py
```

Что ставится / What gets installed:
- Файлы приложения — в `~/.local/share/playlistplayer` (или `/usr/local/share/playlistplayer` с `--system`), конфиг — в `~/.config/playlistplayer`
- Настоящие команды в PATH (не алиасы, работают в zsh/bash/fish и вне интерактивной оболочки): `plp` — плеер, `plp-config` — настройки, `plp-update` — обновление. Старые имена `playlist`, `playlistconfig`, `playlistupdate`, `playlistupd` продолжают работать как симлинки. Старые алиасы из `.bashrc`/`.zshrc` установщик убирает сам
- Опции: `--system`, `--install-dir DIR`, `--bin-dir DIR`, `--skip-deps`, `--dry-run` (только план, ничего не пишет)

---

**AI-Assisted:** Andrew1284prod is not a coder — ideas & testing are his, the code is written by AI.
**AI-ассистировано:** автор — не кодер (идеи и тесты — Andrew1284prod), код пишет ИИ.
