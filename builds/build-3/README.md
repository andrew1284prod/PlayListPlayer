# PlaylistPlayer — build-3

**ENG**

Build-3 takes the build-2 engine/config/installer and replaces the
player screen with a browse-mode TUI in the spirit of
[mousiki](https://github.com/itzender5820/mousiki) (reimplemented in
Python/curses, not a port of its C++ code):

- **Top row**: rotating **Braille disk artwork** (or an audio-reactive
  **Braille sphere**, toggle in settings/`artwork`), a metadata column
  (name/artist/year/album/format/size/bitrate/location), and **synced
  lyrics** (sidecar `.lrc` → LRCLIB, cached under
  `~/.cache/playlistplayer/lrc/`). `l` re-fetches lyrics.
- **Spectrum strip**: bass-to-center mirrored FFT bars over a dB
  window (16 log bands 30 Hz–12 kHz), styles `spectrum`/`bars`/`segments`.
- **Waveform progress bar**: RMS envelope (ffmpeg decode, cached),
  peak-decimated Braille columns (`w` toggles smooth/raw), click/drag
  to seek. Streams without a local file show a flat line.
- **Library + queue panels**: recursive scan of `local_music_dirs`
  (background, `[syncing]`), ffprobe metadata/durations, sort
  (`T`: folder/title/artist), folder filter (`f`/`c`), live fuzzy
  search (`/`), YouTube search (`/s:query` via yt-dlp), queue with
  add/remove/reorder (`a`/`d`/`u`/`D`, `Tab` focus), play modes
  cycled with `m` (`list`/`loop`/`shuffle`/`stop`/`queue`, queue first).
- **Settings overlay** (`s`): draft semantics like the reference —
  `s` saves and exits, `Esc`/`q` cancels. Themes, quality, toggles,
  local dirs, artwork, viz style, spin speed, language.
- **Console log overlay** (`t`, also `~/.cache/playlistplayer/logs/console.log`)
  and cheatsheet (`?`).
- **Session snapshot**: queue/mode saved to
  `~/.cache/playlistplayer/snapshot.json` and restored once on launch.
- Build-2 carried over: mpv IPC engine with the googlevideo-403 retry
  (fresh extraction, ≤2 attempts), `prefetch`/`gapless` defaulting off,
  notifications, AppImage bootstrap installer and the per-distro
  Python installer.

Deliberate differences from mousiki: Python+curses instead of C++;
mpv+yt-dlp engine instead of miniaudio native decoding (YouTube
playlists keep mpv-internal playback); JSON config at the build-1/2
path instead of TOML; lyrics are line-synced LRC only (no TTML
word-sync/KuGou/Better Lyrics, no retry modal fields — `l` refetches);
queue-focus `a` adds the whole filtered list instead of a Bulk Add
modal; no quickstart cache.

## Install

```bash
# AppImage bootstrap (downloads this Python program, registers PATH commands)
cd builds/build-3 && ./make_appimage.sh && ./dist/PlaylistPlayer-Build3-x86_64.AppImage

# or the per-distro Python installer (Arch/Debian/Fedora/Void/openSUSE/Alpine)
python3 builds/build-3/install.py
```

Dependencies: `python3`, `mpv`, `yt-dlp`, `ffmpeg` (+ `ffprobe` for
metadata/waveform), optional `parec`, `notify-send`, a JS runtime for
yt-dlp (`node`/`deno`/`bun`). Commands: `plp`, `plp-config`, `plp-update`.

## Controls (browse mode)

`↑`/`↓` cursor · `Tab` list↔queue · `Enter` play · `p`/`Space` pause ·
`n`/`b` next/prev · `←`/`→` seek ∓5s · `1`/`2` volume · `x` mute ·
`m` mode · `a` add to queue · `d` remove · `u`/`D` reorder queue ·
`/` search (`/s:` YouTube) · `f` folder filter · `c` clear · `T` sort ·
`w` waveform smooth · `y` save stream locally · `l` lyrics refetch ·
`s` settings · `t` log · `?` help · `Esc` reset view · `q` quit ·
mouse: click/double-click items, drag record to scrub, click waveform to seek.

---

**RU**

Build-3 берёт движок/конфиг/установщик build-2 и заменяет экран плеера
на browse-режим в духе [mousiki](https://github.com/itzender5820/mousiki)
(перереализовано на Python/curses, не порт его C++ кода):

- **Верхний ряд**: вращающийся **Braille-диск** (или аудиореактивная
  **Braille-сфера**), колонка метаданных, **синхронные лирики**
  (sidecar `.lrc` → LRCLIB, кэш в `~/.cache/playlistplayer/lrc/`).
- **Полоса спектра**: FFT bass-in-center на dB-окне, 16 полос
  30 Гц–12 кГц, стили `spectrum`/`bars`/`segments`.
- **Waveform-прогресс**: RMS-огибающая через ffmpeg (кэш),
  Braille-колонки, клик/драг — перемотка; `w` — smooth/raw.
- **Библиотека + очередь**: рекурсивный скан `local_music_dirs`,
  ffprobe-метаданные, сортировка (`T`), фильтр по папке (`f`/`c`),
  живой fuzzy-поиск (`/`), поиск YouTube (`/s:`), очередь с
  добавлением/удалением/перестановкой, режимы с `m`
  (`list`/`loop`/`shuffle`/`stop`/`queue`, очередь в приоритете).
- **Настройки** (`s`): черновик до сохранения — `s` сохраняет и
  выходит, `Esc` отменяет. Темы, качество, тоглы, папки, артворк,
  стиль визуалайзера, скорость вращения, язык.
- **Лог** (`t`) и справка (`?`), **snapshot сессии** с восстановлением
  очереди один раз при старте.
- Из build-2: движок mpv по IPC с ретраем против googlevideo-403,
  `prefetch`/`gapless` по умолчанию off, AppImage-установщик и
  дистрибутивный python-установщик.

Отличия от mousiki осознанные: Python/curses вместо C++; движок
mpv+yt-dlp вместо нативного miniaudio (YouTube-плейлисты играет сам
mpv); JSON-конфиг по старому пути вместо TOML; лирики — только
строчно-синхронные LRC (без TTML word-sync, модалки ретрая нет —
`l` просто перекачивает); `a` в фокусе очереди добавляет весь
отфильтрованный список вместо Bulk Add модалки; quickstart-кэша нет.

Управление — как в mousiki (таблица выше в EN-секции и `?` внутри).
Установка: `./make_appimage.sh` + AppImage, или
`python3 builds/build-3/install.py`.

**AI-Assisted:** Andrew1284prod is not a coder — ideas & testing are his, the code is written by AI.
**AI-ассистировано:** автор — не кодер (идеи и тесты — Andrew1284prod), код пишет ИИ.
