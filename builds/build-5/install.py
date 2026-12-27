#!/usr/bin/env python3
import argparse
import getpass
import importlib.util
import json
import locale
import os
import platform
import pwd
import re
import shutil
import subprocess
import sys
import urllib.request

ROOT_DIR = os.path.dirname(os.path.realpath(__file__))
GITHUB_RAW_URL = "https://github.com/andrew1284prod/PlayListPlayer/raw/refs/heads/main/builds/build-5/"
RELEASE_URL = "https://github.com/andrew1284prod/PlayListPlayer/releases/latest/download/plp-linux-{arch}"
APP_FILES = ["plp", "install.py", "version.json"]

# Canonical commands (like whoami: real executables/symlinks in PATH, not shell aliases).
# Build-2: one TUI binary; plp_tui.py picks mode by argv[0] (config/update).
# Legacy names kept as symlinks so old habits keep working.
LAUNCHERS = {
    "plp": "plp",
    "plp-config": "plp",
    "plp-update": "plp",
    "playlist": "plp",
    "playlistconfig": "plp",
    "playlistupdate": "plp",
    "playlistupd": "plp",
}
KNOWN_ALIAS_NAMES = set(LAUNCHERS) | {"plpcfg", "plpupd"}
ALIAS_SCRIPT_MARKERS = ("run_mpv.py", "gui_config.py", "playlistupd.py", "plp_tui.py")

# logical dep -> how to check it, package name per distro family
# Build-2 drops tmux/cava/socat/tkinter: own TUI, engine in-process,
# mpv IPC over a stdlib unix socket, visualizer from parec/ffmpeg.
# ffmpeg feeds the visualizer; parec is optional (ffmpeg pulse fallback).
DEPS = {
    "mpv": {"cmd": "mpv", "pkg": {"arch": "mpv", "debian": "mpv", "fedora": "mpv", "void": "mpv", "suse": "mpv", "alpine": "mpv"}},
    "yt-dlp": {"cmd": "yt-dlp", "pkg": {"arch": "yt-dlp", "debian": "yt-dlp", "fedora": "yt-dlp", "void": "yt-dlp", "suse": "yt-dlp", "alpine": "yt-dlp"}},
    "ffmpeg": {"cmd": "ffmpeg", "pkg": {"arch": "ffmpeg", "debian": "ffmpeg", "fedora": "ffmpeg", "void": "ffmpeg", "suse": "ffmpeg", "alpine": "ffmpeg"}},
    "libnotify": {"cmd": "notify-send", "pkg": {"arch": "libnotify", "debian": "libnotify-bin", "fedora": "libnotify", "void": "libnotify", "suse": "libnotify", "alpine": "libnotify"}},
}

PM_COMMANDS = {
    "arch": ["sudo", "pacman", "-S", "--needed", "--noconfirm"],
    "debian": ["sudo", "apt-get", "install", "-y"],
    "fedora": ["sudo", "dnf", "install", "-y"],
    "void": ["sudo", "xbps-install", "-Sy"],
    "suse": ["sudo", "zypper", "--non-interactive", "install"],
    "alpine": ["sudo", "apk", "add"],
}

ID_TO_FAMILY = {
    "arch": "arch", "manjaro": "arch", "endeavouros": "arch", "garuda": "arch",
    "debian": "debian", "ubuntu": "debian", "linuxmint": "debian", "pop": "debian", "raspbian": "debian",
    "fedora": "fedora", "rhel": "fedora", "centos": "fedora", "rocky": "fedora", "almalinux": "fedora",
    "void": "void",
    "opensuse": "suse", "opensuse-leap": "suse", "opensuse-tumbleweed": "suse", "sles": "suse",
    "alpine": "alpine",
}


def get_sys_lang():
    try:
        lang = locale.getlocale()[0]
        return lang[:2] if lang and lang[:2] in ("ru", "en") else "en"
    except Exception:
        return "en"


LANG = get_sys_lang()
MSG = {
    "ru": {
        "plan": "[План] Дистрибутив: {} (семейство пакетов: {})",
        "missing": "[Система] Отсутствуют зависимости: {}",
        "install_prompt": "Установить их через {}? (y/n): ",
        "installing": "[Система] Установка пакетов: {}",
        "skip_deps": "[Внимание] Пропускаю установку зависимостей (--skip-deps). Вручную: {}",
        "no_pm": "[Ошибка] Не знаю пакетный менеджер для этого дистрибутива. Поставьте пакеты вручную: {}",
        "declined": "[!] Установка прервана: отсутствуют зависимости.",
        "still_missing": "[Внимание] Всё ещё отсутствуют: {}. Плеер может не заработать полностью.",
        "copying": "[Процесс] Копирую файлы в {}",
        "downloading": "[Сеть] Файл {} не найден локально, качаю с гитхаба...",
        "launchers": "[Процесс] Команды в PATH: {} -> {}",
        "cleanup": "[Система] Чищу старые алиасы из {}",
        "migrating": "[Конфиг] Переношу старый конфиг: {}",
        "desktop": "[Система] Ярлык приложения: {}",
        "path_hint": "[Внимание] {} не в PATH. Для {} добавь: {}",
        "dry_run": "[Dry-run] Ничего не пишу, только план выше.",
        "fix403": "[Фикс] Выключаю prefetch/gapless в существующем конфиге: в build-1 они провоцировали HTTP 403 от googlevideo на переходах треков.",
        "done": "[Успех] Установка завершена. Запуск: plp (TUI-плеер), plp-config (настройки в TUI), plp-update (обновление).",
    },
    "en": {
        "plan": "[Plan] Distro: {} (package family: {})",
        "missing": "[System] Missing dependencies: {}",
        "install_prompt": "Install them with {}? (y/n): ",
        "installing": "[System] Installing packages: {}",
        "skip_deps": "[Warning] Skipping dependency install (--skip-deps). Manually: {}",
        "no_pm": "[Error] Unknown package manager for this distro. Install packages manually: {}",
        "declined": "[!] Installation aborted: missing dependencies.",
        "still_missing": "[Warning] Still missing: {}. The player may not fully work.",
        "copying": "[Process] Copying files to {}",
        "downloading": "[Network] File {} not found locally, downloading from GitHub...",
        "launchers": "[Process] Commands in PATH: {} -> {}",
        "cleanup": "[System] Cleaning old aliases from {}",
        "migrating": "[Config] Migrating legacy config: {}",
        "desktop": "[System] Desktop entry: {}",
        "path_hint": "[Warning] {} is not in PATH. For {} add: {}",
        "dry_run": "[Dry-run] Writing nothing, plan only above.",
        "fix403": "[Fix] Turning prefetch/gapless off in the existing config: in build-1 they provoked googlevideo HTTP 403 at track transitions.",
        "done": "[Success] Installation complete. Run: plp (TUI player), plp-config (in-TUI settings), plp-update (updater).",
    },
}


def parse_os_release(text):
    data = {}
    for line in text.splitlines():
        if "=" in line:
            key, value = line.split("=", 1)
            data[key.strip()] = value.strip().strip('"')
    return data


def read_os_release(path="/etc/os-release"):
    try:
        with open(path) as f:
            return parse_os_release(f.read())
    except Exception:
        return {}


def distro_family(data):
    distro_id = (data.get("ID") or "").lower()
    if distro_id in ID_TO_FAMILY:
        return ID_TO_FAMILY[distro_id], distro_id or "unknown"
    for token in (data.get("ID_LIKE") or "").lower().split():
        if token in ID_TO_FAMILY:
            return ID_TO_FAMILY[token], distro_id or token
    return "unknown", distro_id or "unknown"


def _module_present(name):
    try:
        if importlib.util.find_spec(name) is None:
            return False
        # tkinter package without the _tkinter C extension is a broken install.
        if name == "tkinter":
            return importlib.util.find_spec("_tkinter") is not None
        return True
    except Exception:
        return False


def check_deps():
    missing = []
    for logical, spec in DEPS.items():
        if spec["cmd"]:
            if not shutil.which(spec["cmd"]):
                missing.append(logical)
        elif spec.get("module") and not _module_present(spec["module"]):
            missing.append(logical)
    return missing


def package_names(family, missing):
    names = []
    for logical in missing:
        pkg = DEPS[logical]["pkg"].get(family) or DEPS[logical]["pkg"].get("arch")
        if pkg and pkg not in names:
            names.append(pkg)
    return names


def install_command(family, packages):
    base = PM_COMMANDS.get(family)
    return base + packages if base else None


def target_user(env=None):
    env = os.environ if env is None else env
    return env.get("SUDO_USER") or getpass.getuser()


def resolve_target_home(env=None, override=None):
    if override:
        return override
    env = os.environ if env is None else env
    try:
        return pwd.getpwnam(target_user(env)).pw_dir
    except Exception:
        return os.path.expanduser("~")


def target_shell(env=None):
    env = os.environ if env is None else env
    try:
        shell = pwd.getpwnam(target_user(env)).pw_shell
    except Exception:
        shell = env.get("SHELL", "")
    return os.path.basename(shell or env.get("SHELL", ""))


def _run_privileged(argv):
    # argv already includes sudo if needed (see _with_sudo)
    return subprocess.run(argv)


def _with_sudo(argv):
    if os.geteuid() == 0:
        return argv[1:] if argv and argv[0] == "sudo" else argv
    return argv


def _mkdir(path, dry_run=False):
    if dry_run:
        return
    try:
        os.makedirs(path, exist_ok=True)
    except PermissionError:
        _run_privileged(_with_sudo(["sudo", "mkdir", "-p", path]))


def _copy(src, dst, dry_run=False):
    if dry_run or os.path.realpath(src) == os.path.realpath(dst):
        return
    _mkdir(os.path.dirname(dst))
    try:
        tmp = dst + ".tmp-install"
        shutil.copy2(src, tmp)
        os.replace(tmp, dst)  # rename over a running binary works (copy2 would ETXTBSY)
    except PermissionError:
        _run_privileged(_with_sudo(["sudo", "cp", src, dst]))


def _chmod(path, mode, dry_run=False):
    if dry_run:
        return
    try:
        os.chmod(path, mode)
    except PermissionError:
        _run_privileged(_with_sudo(["sudo", "chmod", oct(mode), path]))


def _symlink(target, link, dry_run=False):
    if dry_run:
        return
    try:
        if os.path.lexists(link):
            os.unlink(link)
        os.symlink(target, link)
    except PermissionError:
        _run_privileged(_with_sudo(["sudo", "ln", "-sfn", target, link]))


def ensure_files(files, dry_run=False):
    m = MSG[LANG]
    for name in files:
        target = os.path.join(ROOT_DIR, name)
        if not os.path.exists(target):
            print(m["downloading"].format(name))
            if dry_run:
                continue
            try:
                if name == "plp":
                    arch = {"x86_64": "amd64", "aarch64": "arm64", "arm64": "arm64"}.get(
                        platform.machine(), platform.machine())
                    urllib.request.urlretrieve(RELEASE_URL.format(arch=arch), target)
                    os.chmod(target, 0o755)
                else:
                    urllib.request.urlretrieve(GITHUB_RAW_URL + name, target)
            except Exception as e:
                print(f"[!] {name}: {e}")
                if name == "plp":
                    print("[!] Build it yourself: cd builds/build-5 && go build -o plp .")
                sys.exit(1)


def cleanup_old_aliases(home, dry_run=False):
    """Remove PlaylistPlayer alias lines from .bashrc/.zshrc (commands live in PATH now)."""
    m = MSG[LANG]
    changed_files = []
    for rc_name in (".bashrc", ".zshrc"):
        rc_path = os.path.join(home, rc_name)
        if not os.path.isfile(rc_path):
            continue
        with open(rc_path) as f:
            lines = f.readlines()
        kept = []
        changed = False
        for line in lines:
            stripped = line.strip()
            if stripped in ("# PlaylistPlayer", "# PlaylistPlayer Aliases"):
                changed = True
                continue
            match = re.match(r"alias\s+([A-Za-z0-9_-]+)=", stripped)
            if match and match.group(1) in KNOWN_ALIAS_NAMES and any(s in line for s in ALIAS_SCRIPT_MARKERS):
                changed = True
                continue
            kept.append(line)
        if changed:
            changed_files.append(rc_path)
            print(m["cleanup"].format(rc_path))
            if not dry_run:
                with open(rc_path, "w") as f:
                    f.writelines(kept)
    return changed_files


def install_launchers(install_dir, bin_dir, dry_run=False):
    m = MSG[LANG]
    _mkdir(bin_dir, dry_run)
    for script in set(LAUNCHERS.values()):
        _chmod(os.path.join(install_dir, script), 0o755, dry_run)
    for name, script in LAUNCHERS.items():
        target = os.path.join(install_dir, script)
        link = os.path.join(bin_dir, name)
        print(m["launchers"].format(link, target))
        _symlink(target, link, dry_run)


def write_desktop_entry(apps_dir, bin_dir, dry_run=False):
    desktop_path = os.path.join(apps_dir, "playlistplayer.desktop")
    content = (
        "[Desktop Entry]\n"
        "Type=Application\n"
        "Name=Playlist Player\n"
        "Comment=Terminal music player (build-3 TUI, spinning vinyl)\n"
        f"Exec={os.path.join(bin_dir, 'plp')}\n"
        "Icon=multimedia-volume-control\n"
        "Terminal=true\n"
        "Categories=AudioVideo;Audio;Player;\n"
    )
    if not dry_run:
        _mkdir(apps_dir)
        try:
            with open(desktop_path, "w") as f:
                f.write(content)
        except PermissionError:
            tmp = "/tmp/.plp-desktop-entry"
            with open(tmp, "w") as f:
                f.write(content)
            _run_privileged(_with_sudo(["sudo", "cp", tmp, desktop_path]))
    return desktop_path


def migrate_legacy_config(install_dir, config_dir, dry_run=False):
    m = MSG[LANG]
    migrated = []
    for cand_dir in (os.path.join(ROOT_DIR, "configs"), os.path.join(install_dir, "configs")):
        for name in ("config.json", "custom.json"):
            src = os.path.join(cand_dir, name)
            dst = os.path.join(config_dir, name)
            if os.path.isfile(src) and not os.path.exists(dst) and os.path.realpath(src) != os.path.realpath(dst):
                print(m["migrating"].format(src))
                migrated.append(dst)
                _copy(src, dst, dry_run)
    return migrated


def fix_prefetch_gapless(config_dir, dry_run=False):
    """Build-2 fix: build-1 prefetch/gapless provoked googlevideo 403s at
    track transitions (see bugreports.aitxt). Turn both off in an existing
    config, keep every other key. New configs already default to off."""
    path = os.path.join(config_dir, "config.json")
    if not os.path.isfile(path):
        return False
    try:
        with open(path) as f:
            conf = json.load(f)
    except Exception:
        return False
    if not isinstance(conf, dict) or not (conf.get("prefetch") or conf.get("gapless")):
        return False
    print(MSG[LANG]["fix403"])
    conf["prefetch"] = False
    conf["gapless"] = False
    if not dry_run:
        with open(path, "w") as f:
            json.dump(conf, f, indent=4)
    return True


def path_hint(bin_dir, home, env=None):
    env = os.environ if env is None else env
    if bin_dir in (env.get("PATH") or "").split(os.pathsep):
        return None
    shell = target_shell(env)
    if shell == "zsh":
        return f"echo 'export PATH=\"{bin_dir}:$PATH\"' >> {os.path.join(home, '.zprofile')}"
    if shell == "fish":
        return f"fish_add_path {bin_dir}"
    return f"echo 'export PATH=\"{bin_dir}:$PATH\"' >> {os.path.join(home, '.profile')}"


def build_plan(args):
    home = resolve_target_home(override=args.home)
    xdg_data = os.environ.get("XDG_DATA_HOME") or os.path.join(home, ".local", "share")
    xdg_config = os.environ.get("XDG_CONFIG_HOME") or os.path.join(home, ".config")
    install_dir = args.install_dir
    bin_dir = args.bin_dir
    apps_dir = args.apps_dir
    if args.system:
        install_dir = install_dir or "/usr/local/share/playlistplayer"
        bin_dir = bin_dir or "/usr/local/bin"
        apps_dir = apps_dir or "/usr/local/share/applications"
    else:
        install_dir = install_dir or os.path.join(xdg_data, "playlistplayer")
        bin_dir = bin_dir or os.path.join(home, ".local", "bin")
        apps_dir = apps_dir or os.path.join(xdg_data, "applications")
    config_dir = args.config_dir or os.path.join(xdg_config, "playlistplayer")
    return {"home": home, "install_dir": install_dir, "bin_dir": bin_dir,
            "apps_dir": apps_dir, "config_dir": config_dir}


def main(argv=None):
    parser = argparse.ArgumentParser(prog="plp-install", description="PlaylistPlayer installer (any distro, zsh/bash aware)")
    parser.add_argument("--install-dir", help="where to copy app files (default: ~/.local/share/playlistplayer)")
    parser.add_argument("--bin-dir", help="where to put plp commands (default: ~/.local/bin)")
    parser.add_argument("--apps-dir", help="desktop entries dir (default: ~/.local/share/applications)")
    parser.add_argument("--config-dir", help="user config dir (default: ~/.config/playlistplayer)")
    parser.add_argument("--home", help="target user home override (default: home of whoami/SUDO_USER)")
    parser.add_argument("--system", action="store_true", help="install system-wide to /usr/local/share + /usr/local/bin (sudo)")
    parser.add_argument("--no-desktop", action="store_true", help="do not write a desktop entry for the configurator")
    parser.add_argument("--skip-deps", action="store_true", help="do not install missing dependencies, only report them")
    parser.add_argument("--dry-run", action="store_true", help="print the plan, write nothing")
    args = parser.parse_args(argv)

    m = MSG[LANG]
    plan = build_plan(args)
    osr = read_os_release()
    family, distro_id = distro_family(osr)
    print(m["plan"].format(distro_id, family))
    print(f"  user: {target_user()}  home: {plan['home']}")
    print(f"  install_dir: {plan['install_dir']}\n  bin_dir: {plan['bin_dir']}\n  config_dir: {plan['config_dir']}\n  apps_dir: {plan['apps_dir']}")

    missing = check_deps()
    if missing:
        pkgs = package_names(family, missing)
        print(m["missing"].format(", ".join(missing)))
        cmd = install_command(family, pkgs)
        if args.skip_deps:
            print(m["skip_deps"].format(" ".join(cmd) if cmd else ", ".join(pkgs)))
        elif cmd is None:
            print(m["no_pm"].format(", ".join(pkgs)))
            if not args.dry_run:
                return 1
        elif args.dry_run:
            print(f"  would install: {' '.join(cmd)}")
        else:
            try:
                answer = input(m["install_prompt"].format(cmd[1] if cmd[0] == "sudo" else cmd[0]))
            except EOFError:
                answer = ""
            if answer.strip().lower() not in ("y", "yes", "д", "да"):
                print(m["declined"])
                return 1
            print(m["installing"].format(", ".join(pkgs)))
            if family == "debian":
                _run_privileged(_with_sudo(["sudo", "apt-get", "update"]))
            _run_privileged(_with_sudo(cmd))
            still = check_deps()
            if still:
                print(m["still_missing"].format(", ".join(still)))

    ensure_files(APP_FILES, dry_run=args.dry_run)

    print(m["copying"].format(plan["install_dir"]))
    _mkdir(plan["install_dir"], args.dry_run)
    _mkdir(plan["config_dir"], args.dry_run)
    for name in APP_FILES:
        _copy(os.path.join(ROOT_DIR, name), os.path.join(plan["install_dir"], name), args.dry_run)
        if name.endswith(".py") or name == "plp":
            _chmod(os.path.join(plan["install_dir"], name), 0o755, args.dry_run)

    migrate_legacy_config(plan["install_dir"], plan["config_dir"], args.dry_run)
    fix_prefetch_gapless(plan["config_dir"], dry_run=args.dry_run)
    cleanup_old_aliases(plan["home"], dry_run=args.dry_run)
    install_launchers(plan["install_dir"], plan["bin_dir"], args.dry_run)

    if not args.no_desktop:
        print(m["desktop"].format(write_desktop_entry(plan["apps_dir"], plan["bin_dir"], args.dry_run)))

    hint = path_hint(plan["bin_dir"], plan["home"])
    if hint:
        print(m["path_hint"].format(plan["bin_dir"], target_shell(), hint))

    if args.dry_run:
        print(m["dry_run"])
    else:
        print(m["done"])
    return 0


if __name__ == "__main__":
    sys.exit(main())
