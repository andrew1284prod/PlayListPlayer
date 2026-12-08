#!/usr/bin/env python3
import os
import pwd
import re
import shutil
import urllib.request
import hashlib
import locale
import json

# Конфигурация путей
ROOT_DIR = os.path.dirname(os.path.realpath(__file__))
CONFIG_DIR = os.path.join(ROOT_DIR, "configs")
TMP_DIR = "/tmp/playlist_update_check"
GITHUB_RAW_URL = "https://github.com/andrew1284prod/PlayListPlayer/raw/refs/heads/main/"

# Файлы
VERSION_FILE = "version.json"
LOCAL_VERSION_PATH = os.path.join(ROOT_DIR, VERSION_FILE)
FILES_TO_CHECK = ["gui_config.py", "run_mpv.py", "playlistupd.py", "install.py", "version.json"]

# Canonical commands in ~/.local/bin (symlinks, like whoami), legacy names kept.
LAUNCHERS = {
    "plp": "run_mpv.py",
    "plp-config": "gui_config.py",
    "plp-update": "playlistupd.py",
    "playlist": "run_mpv.py",
    "playlistconfig": "gui_config.py",
    "playlistupdate": "playlistupd.py",
    "playlistupd": "playlistupd.py",
}
KNOWN_ALIAS_NAMES = set(LAUNCHERS) | {"plpcfg", "plpupd"}
ALIAS_SCRIPT_MARKERS = ("run_mpv.py", "gui_config.py", "playlistupd.py")

def get_sys_lang():
    try:
        lang = locale.getlocale()[0]
        return lang[:2] if lang else "en"
    except Exception: 
        return "en"

LANG = get_sys_lang()
MSG = {
    "ru": {
        "ver_check": "[Информация] Сверка локальной версии с репозиторием...",
        "ver_match": "[Информация] Версии идентичны (v{}). Запустить глубокую проверку файлов? (y/n): ",
        "new_ver": "[Обновление] Найдена новая версия: {} (Текущая: {}). Установить? (y/n): ",
        "start": "[Информация] Запуск побайтовой верификации компонентов...",
        "updating": "[Обновление] Файл {} изменен. Перезапись...",
        "no_change": "[Информация] Компонент {} актуален.",
        "cleanup": "[Система] Очистка временных данных из RAM...",
        "done": "[Успех] Проверка завершена. Все файлы синхронизированы.",
        "error_net": "[Ошибка] Не удалось получить данные с сервера: {}",
        "deep_on_error": "[Ошибка] Не удалось сверить версии. Запустить глубокую проверку файлов? (y/n): ",
        "error_local": "[Ошибка] Локальный файл версии не найден. Будет выполнена полная проверка.",
        "ask_alias": "\n[Команды] Пересоздать команды plp / plp-config / plp-update в ~/.local/bin и убрать старые алиасы? (y/n): ",
        "alias_done": "[Успех] Команды готовы в {}! Старые алиасы из .bashrc/.zshrc убраны."
    },
    "en": {
        "ver_check": "[Info] Comparing local version with repository...",
        "ver_match": "[Info] Versions match (v{}). Run deep file integrity check? (y/n): ",
        "new_ver": "[Update] New version available: {} (Current: {}). Install? (y/n): ",
        "start": "[Info] Starting byte-by-byte verification...",
        "updating": "[Update] File {} has changed. Overwriting...",
        "no_change": "[Info] Component {} is up to date.",
        "cleanup": "[System] Clearing temporary RAM data...",
        "done": "[Success] Verification complete. All files synchronized.",
        "error_net": "[Error] Failed to fetch server data: {}",
        "deep_on_error": "[Error] Could not compare versions. Run a deep file check? (y/n): ",
        "error_local": "[Error] Local version file not found. Full check initiated.",
        "ask_alias": "\n[Commands] Recreate plp / plp-config / plp-update commands in ~/.local/bin and remove old aliases? (y/n): ",
        "alias_done": "[Success] Commands ready in {}! Old aliases removed from .bashrc/.zshrc."
    }
}

def get_file_hash(filepath):
    hasher = hashlib.sha256()
    with open(filepath, 'rb') as f:
        for chunk in iter(lambda: f.read(4096), b""):
            hasher.update(chunk)
    return hasher.hexdigest()

def ask_user(text):
    ans = input(text).lower()
    return ans in ['y', 'yes', 'д', 'да']

def _home_dir():
    # Under sudo, install for the invoking user (whoami), not root.
    try:
        return pwd.getpwnam(os.environ["SUDO_USER"]).pw_dir
    except Exception:
        return os.path.expanduser("~")


def cleanup_old_aliases(home):
    """Remove PlaylistPlayer alias lines from .bashrc/.zshrc (commands live in PATH now)."""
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
            with open(rc_path, "w") as f:
                f.writelines(kept)


def install_launchers(m):
    """(Re)create plp* symlinks in ~/.local/bin and remove legacy shell aliases."""
    home = _home_dir()
    bin_dir = os.path.join(home, ".local", "bin")
    os.makedirs(bin_dir, exist_ok=True)
    for script in set(LAUNCHERS.values()):
        try:
            os.chmod(os.path.join(ROOT_DIR, script), 0o755)
        except Exception:
            pass
    for name, script in LAUNCHERS.items():
        link = os.path.join(bin_dir, name)
        if os.path.lexists(link):
            os.unlink(link)
        os.symlink(os.path.join(ROOT_DIR, script), link)
    cleanup_old_aliases(home)
    print(m["alias_done"].format(bin_dir))


def run_update():
    m = MSG.get(LANG, MSG["en"])
    print(m["ver_check"])
    
    remote_v = "unknown"
    local_v = "unknown"
    should_deep_check = False
    fetch_failed = False

    # 1. Получаем удаленную версию
    try:
        with urllib.request.urlopen(GITHUB_RAW_URL + VERSION_FILE, timeout=7) as response:
            remote_data = json.loads(response.read().decode())
            remote_v = str(remote_data.get("version", "0.0"))
    except Exception as e:
        print(m["error_net"].format(e))
        fetch_failed = True
        should_deep_check = ask_user(m["deep_on_error"])

    # 2. Получаем локальную версию
    if os.path.exists(LOCAL_VERSION_PATH):
        try:
            with open(LOCAL_VERSION_PATH, 'r') as f:
                local_data = json.load(f)
                local_v = str(local_data.get("version", "0.0"))
        except Exception: 
            pass
    else:
        print(m["error_local"])
        should_deep_check = True

    # 3. Логика сравнения (если не ушли в форсированную проверку из-за ошибок)
    if not should_deep_check and not fetch_failed:
        if remote_v == local_v and remote_v != "unknown":
            should_deep_check = ask_user(m["ver_match"].format(local_v))
        else:
            should_deep_check = ask_user(m["new_ver"].format(remote_v, local_v))

    # 4. Проверка через /tmp (RAM), только если нужно
    if should_deep_check:
        print(m["start"])
        if os.path.exists(TMP_DIR): 
            shutil.rmtree(TMP_DIR)
        os.makedirs(TMP_DIR)

        try:
            for filename in FILES_TO_CHECK:
                local_path = os.path.join(ROOT_DIR, filename)
                tmp_path = os.path.join(TMP_DIR, filename)
                
                try:
                    urllib.request.urlretrieve(GITHUB_RAW_URL + filename, tmp_path)
                except Exception:
                    continue

                if os.path.exists(local_path):
                    if get_file_hash(local_path) != get_file_hash(tmp_path):
                        print(m["updating"].format(filename))
                        shutil.copy2(tmp_path, local_path)
                        if filename.endswith(".py"):
                            os.chmod(local_path, 0o755)
                    else:
                        print(m["no_change"].format(filename))
                else:
                    print(m["updating"].format(filename))
                    shutil.copy2(tmp_path, local_path)
                    if filename.endswith(".py"):
                        os.chmod(local_path, 0o755)
        finally:
            print(m["cleanup"])
            shutil.rmtree(TMP_DIR)
            print(m["done"])

    # 5. Команды в PATH в самом конце выполнения скрипта
    if ask_user(m["ask_alias"]):
        install_launchers(m)

if __name__ == "__main__":
    run_update()
