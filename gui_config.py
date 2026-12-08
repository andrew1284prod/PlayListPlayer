#!/usr/bin/env python3
import os
import json
import re
import math
import locale
import tkinter as tk
from tkinter import colorchooser
import webbrowser

# Пути к файлам
ROOT_DIR = os.path.dirname(os.path.realpath(__file__))


def _config_path(name):
    # XDG config dir (~/.config/playlistplayer), legacy in-app configs/ as fallback.
    xdg = os.environ.get("XDG_CONFIG_HOME") or os.path.expanduser("~/.config")
    path = os.path.join(xdg, "playlistplayer", name)
    legacy = os.path.join(ROOT_DIR, "configs", name)
    if not os.path.exists(path) and os.path.exists(legacy):
        return legacy
    return path


CONFIG_PATH = _config_path("config.json")
CUSTOM_PATH = _config_path("custom.json")
CONFIG_DIR = os.path.dirname(CONFIG_PATH)
VERSION_PATH = os.path.join(ROOT_DIR, "version.json")

os.makedirs(CONFIG_DIR, exist_ok=True)
os.makedirs(os.path.dirname(CUSTOM_PATH), exist_ok=True)

DEFAULT_COLOR1 = "#11111b"
DEFAULT_COLOR2 = "#313244"

# Локализация интерфейса
STRINGS = {
    "ru": {
        "title": "Конфигурация плеера",
        "url_label": "Ссылка на плейлист YouTube",
        "quality_label": "Качество аудиопотока",
        "vol_label": "Уровень громкости",
        "shuffle": "Случайный порядок",
        "loop": "Повтор плейлиста",
        "prefetch": "Предзагрузка",
        "gapless": "Воспроизведение без пауз",
        "loudnorm": "Нормализация звука",
        "notifications": "Уведомления",
        "save": "СОХРАНИТЬ ПАРАМЕТРЫ",
        "saved_msg": "КОНФИГУРАЦИЯ ОБНОВЛЕНА",
        "custom_btn": "ДИЗАЙН"
    },
    "en": {
        "title": "Player Configuration",
        "url_label": "YouTube Playlist URL",
        "quality_label": "Audio Quality",
        "vol_label": "Volume Level",
        "shuffle": "Shuffle Mode",
        "loop": "Loop Playlist",
        "prefetch": "Prefetching",
        "gapless": "Gapless Playback",
        "loudnorm": "Loudness Normalization",
        "notifications": "Notifications",
        "save": "SAVE CONFIGURATION",
        "saved_msg": "CONFIGURATION UPDATED",
        "custom_btn": "DESIGN"
    }
}

QUALITY_MAP = {"Best": "bestaudio", "Balanced": "bestaudio[abr<=192]", "Potato": "worstaudio"}
CHECK_KEYS = ["shuffle", "loop", "prefetch", "gapless", "loudnorm", "allow_notifications"]


def get_version_info():
    """Чтение данных о версии из локального JSON"""
    try:
        if os.path.exists(VERSION_PATH):
            with open(VERSION_PATH, 'r') as f:
                d = json.load(f)
                v = d.get('version', '?.?')
                p = d.get('versionpreview', 'Stable')
                t = d.get('versiontype', 'standard')
                return f"v{v} | {p} ({t})"
    except Exception:
        pass
    return "vUnknown | Data missing"


def _valid_hex(value, fallback):
    return value if isinstance(value, str) and re.fullmatch(r"#[0-9a-fA-F]{6}", value) else fallback


def _lerp_color(c1, c2, factor):
    def rgb(c):
        return tuple(int(c[i:i + 2], 16) for i in (1, 3, 5))
    a, b = rgb(c1), rgb(c2)
    mixed = tuple(round(x + (y - x) * factor) for x, y in zip(a, b))
    return "#%02x%02x%02x" % mixed


class ModernConfigApp:
    def __init__(self, root):
        self.root = root
        try:
            sys_lang = locale.getlocale()[0][:2]
        except Exception:
            sys_lang = "en"
        self.lang = sys_lang if sys_lang in ["ru", "en"] else "en"

        # Начальные цвета (если нет кастомных)
        self.color1 = DEFAULT_COLOR1
        self.color2 = DEFAULT_COLOR2
        self.anim_speed = 0
        self.anim_step = 0.0
        self._bg_widgets = []

        self.root.title("Playlist Player Settings")
        self.root.geometry("520x600")
        self.root.resizable(False, False)
        self.root.configure(bg=self.color1)

        self.load_custom_config()
        self.root.configure(bg=self.color1)

        # Переменные контролов (load/save работают только с ними)
        self.url_var = tk.StringVar(self.root)
        self.vol_var = tk.IntVar(self.root, 70)
        self.quality_var = tk.StringVar(self.root, "Best")
        self.lang_var = tk.StringVar(self.root, "Русский" if self.lang == "ru" else "English")
        self.cb_vars = [tk.BooleanVar(self.root, True) for _ in CHECK_KEYS]
        self.quality_map = dict(QUALITY_MAP)

        self.init_ui()
        self.load_settings()
        self.update_ui_text()

        if self.anim_speed > 0:
            self.root.after(16, self.animate_bg)

    def load_custom_config(self):
        if os.path.exists(CUSTOM_PATH):
            try:
                with open(CUSTOM_PATH, 'r') as f:
                    c = json.load(f)
                if isinstance(c, dict):
                    self.color1 = _valid_hex(c.get("color1"), DEFAULT_COLOR1)
                    self.color2 = _valid_hex(c.get("color2"), DEFAULT_COLOR2)
                    try:
                        self.anim_speed = max(0, min(50, int(c.get("speed", 0))))
                    except Exception:
                        self.anim_speed = 0
            except Exception:
                pass

    def save_custom_config(self):
        conf = {"color1": self.color1, "color2": self.color2, "speed": self.anim_speed}
        os.makedirs(os.path.dirname(CUSTOM_PATH), exist_ok=True)
        with open(CUSTOM_PATH, 'w') as f:
            json.dump(conf, f, indent=4)

    def _bg(self, widget):
        self._bg_widgets.append(widget)
        return widget

    def animate_bg(self):
        self.anim_step += self.anim_speed / 500
        if self.anim_step > 1.0:
            self.anim_step = 0
        factor = (math.sin(self.anim_step * 2 * math.pi) + 1) / 2
        color = _lerp_color(self.color1, self.color2, factor)
        for widget in self._bg_widgets:
            try:
                widget.configure(bg=color)
            except Exception:
                pass
        if self.anim_speed > 0:
            self.root.after(16, self.animate_bg)

    def init_ui(self):
        bg = self.color1
        fg = "white"
        main = self._bg(tk.Frame(self.root, bg=bg, padx=35, pady=25))
        main.pack(fill="both", expand=True)
        self.main_frame = main

        # Верхняя панель управления
        top_bar = self._bg(tk.Frame(main, bg=bg))
        top_bar.pack(fill="x")
        self.lang_combo = tk.OptionMenu(top_bar, self.lang_var, "Русский", "English",
                                        command=lambda *_: self.change_lang())
        self.lang_combo.configure(bg="#313244", fg=fg, activebackground="#45475a", highlightthickness=0)
        self.lang_combo.pack(side="left")
        self.custom_btn = tk.Button(top_bar, command=self.show_design_dialog,
                                    bg="#313244", fg=fg, activebackground="#45475a",
                                    relief="flat", padx=10, pady=4)
        self.custom_btn.pack(side="right")

        # Заголовок
        self.title_label = self._bg(tk.Label(main, text="Playlist Player", bg=bg, fg=fg,
                                             font=("TkDefaultFont", 26, "bold")))
        self.title_label.pack(pady=(5, 10))

        # Поля ввода и настройки
        self.l_url = self._bg(tk.Label(main, bg=bg, fg=fg, anchor="w"))
        self.l_url.pack(fill="x")
        self.url_input = tk.Entry(main, textvariable=self.url_var,
                                  bg="#181825", fg=fg, insertbackground=fg, relief="flat")
        self.url_input.pack(fill="x", pady=(2, 10))

        self.l_qual = self._bg(tk.Label(main, bg=bg, fg=fg, anchor="w"))
        self.l_qual.pack(fill="x")
        self.quality_combo = tk.OptionMenu(main, self.quality_var, *QUALITY_MAP.keys())
        self.quality_combo.configure(bg="#181825", fg=fg, activebackground="#313244", highlightthickness=0)
        self.quality_combo.pack(fill="x", pady=(2, 10))

        self.vol_label = self._bg(tk.Label(main, bg=bg, fg=fg, anchor="w"))
        self.vol_label.pack(fill="x")
        self.vol_slider = tk.Scale(main, variable=self.vol_var, from_=0, to=100,
                                   orient="horizontal", showvalue=False,
                                   bg=bg, fg=fg, troughcolor="#313244",
                                   activebackground="#45475a", highlightthickness=0,
                                   command=lambda *_: self.update_vol_label())
        self.vol_slider.pack(fill="x", pady=(2, 10))

        # Сетка чекбоксов
        grid = self._bg(tk.Frame(main, bg=bg))
        grid.pack(fill="x", pady=(5, 0))
        self.cbs = []
        for i, var in enumerate(self.cb_vars):
            cb = tk.Checkbutton(grid, variable=var, bg=bg, fg=fg, activebackground=bg,
                                selectcolor="#45475a", highlightthickness=0,
                                font=("TkDefaultFont", 13))
            cb.grid(row=i // 2, column=i % 2, sticky="w", padx=(0, 8), pady=2)
            self._bg(cb)
            self.cbs.append(cb)

        # Кнопка сохранения
        self.save_btn = tk.Button(main, command=self.save_settings,
                                  bg="#2ecc71", fg="white", activebackground="#27ae60",
                                  relief="flat", font=("TkDefaultFont", 13, "bold"), pady=10)
        self.save_btn.pack(fill="x", pady=(20, 0))

        spacer = self._bg(tk.Frame(main, bg=bg))
        spacer.pack(expand=True)

        # Футер (Автор слева, Версия справа)
        footer = self._bg(tk.Frame(main, bg=bg))
        footer.pack(fill="x")
        self.footer_left = tk.Button(footer, text="By andrew1284prod", bg=bg, fg="#a6adc8",
                                     activebackground=bg, relief="flat", borderwidth=0,
                                     command=lambda: webbrowser.open("https://github.com/andrew1284prod/PlayListPlayer"))
        self.footer_left.pack(side="left")
        self.footer_right = self._bg(tk.Label(footer, text=get_version_info(), bg=bg, fg="#7f849c",
                                              font=("TkDefaultFont", 10)))
        self.footer_right.pack(side="right")

    def show_design_dialog(self):
        d = tk.Toplevel(self.root)
        d.title("Design Settings")
        d.geometry("300x190")
        d.configure(bg="#181825")
        d.transient(self.root)

        btn_c1 = tk.Button(d, text=f"Color 1: {self.color1}", bg="#313244", fg="white",
                           activebackground="#45475a", relief="flat")
        btn_c1.configure(command=lambda: self.pick_color(1, btn_c1, d))
        btn_c2 = tk.Button(d, text=f"Color 2: {self.color2}", bg="#313244", fg="white",
                           activebackground="#45475a", relief="flat")
        btn_c2.configure(command=lambda: self.pick_color(2, btn_c2, d))
        btn_ok = tk.Button(d, text="OK", bg="#2ecc71", fg="white", activebackground="#27ae60",
                           relief="flat", command=d.destroy)
        for w in (btn_c1, btn_c2, btn_ok):
            w.pack(fill="x", padx=15, pady=8)

    def pick_color(self, n, btn, parent=None):
        initial = self.color1 if n == 1 else self.color2
        _rgb, hex_color = colorchooser.askcolor(initialcolor=initial, parent=parent or self.root)
        if hex_color:
            if n == 1:
                self.color1 = hex_color
            else:
                self.color2 = hex_color
            btn.configure(text=f"Color {n}: {hex_color}")
            self.save_custom_config()
            if self.anim_speed <= 0:
                for widget in self._bg_widgets:
                    try:
                        widget.configure(bg=self.color1)
                    except Exception:
                        pass

    def update_vol_label(self, *_):
        self.vol_label.configure(text=f"{STRINGS[self.lang]['vol_label']}: {int(self.vol_var.get())}%")

    def update_ui_text(self):
        s = STRINGS[self.lang]
        self.l_url.configure(text=s["url_label"])
        self.l_qual.configure(text=s["quality_label"])
        self.update_vol_label()
        keys = ["shuffle", "loop", "prefetch", "gapless", "loudnorm", "notifications"]
        for cb, key in zip(self.cbs, keys):
            cb.configure(text=s[key])
        self.save_btn.configure(text=s["save"])
        self.custom_btn.configure(text=s["custom_btn"])

    def change_lang(self):
        self.lang = "ru" if self.lang_var.get() == "Русский" else "en"
        self.update_ui_text()

    def load_settings(self):
        if os.path.exists(CONFIG_PATH):
            try:
                with open(CONFIG_PATH, 'r') as f:
                    d = json.load(f)
                if not isinstance(d, dict):
                    return
                lang = d.get("lang", self.lang)
                self.lang = lang if lang in ("ru", "en") else self.lang
                self.lang_var.set("Русский" if self.lang == "ru" else "English")
                self.url_var.set(d.get("playlist_url", "") or "")
                try:
                    self.vol_var.set(int(d.get("volume", 70)))
                except Exception:
                    self.vol_var.set(70)
                fmt = d.get("ytdl_format", "bestaudio")
                for qname, qvalue in self.quality_map.items():
                    if qvalue == fmt:
                        self.quality_var.set(qname)
                        break
                for var, key in zip(self.cb_vars, CHECK_KEYS):
                    var.set(bool(d.get(key, True)))
            except Exception:
                pass

    def save_settings(self):
        match = re.search(r"list=([A-Za-z0-9_-]+)", self.url_var.get())
        url = f"https://www.youtube.com/playlist?list={match.group(1)}" if match else self.url_var.get()
        conf = {
            "lang": self.lang, "playlist_url": url, "volume": int(self.vol_var.get()),
            "ytdl_format": self.quality_map.get(self.quality_var.get(), "bestaudio"),
            "allow_notifications": bool(self.cb_vars[5].get()),
            "shuffle": bool(self.cb_vars[0].get()), "loop": bool(self.cb_vars[1].get()),
            "prefetch": bool(self.cb_vars[2].get()), "gapless": bool(self.cb_vars[3].get()),
            "loudnorm": bool(self.cb_vars[4].get())
        }
        os.makedirs(os.path.dirname(CONFIG_PATH), exist_ok=True)
        with open(CONFIG_PATH, 'w') as f:
            json.dump(conf, f, indent=4)
        saved_text = STRINGS[self.lang]["saved_msg"]
        self.save_btn.configure(text=saved_text)
        try:
            self.root.after(1500, lambda: self.save_btn.configure(text=STRINGS[self.lang]["save"]))
        except Exception:
            pass


if __name__ == "__main__":
    root = tk.Tk()
    ModernConfigApp(root)
    root.mainloop()
