#!/usr/bin/env python3
"""Legacy installer entry point, kept for old README instructions.

The real installer lives on the `main` branch as install.py (distro
detection for Arch/Debian/Fedora/Void/openSUSE/Alpine, real PATH
commands instead of shell aliases). This shim downloads and runs it,
passing through all arguments.
"""
import os
import runpy
import sys
import tempfile
import urllib.request

URL = "https://github.com/andrew1284prod/PlayListPlayer/raw/refs/heads/main/install.py"


def main():
    try:
        with urllib.request.urlopen(URL, timeout=15) as response:
            code = response.read()
    except Exception as e:
        print(f"Не удалось скачать установщик: {e}\n{URL}")
        return 1
    fd, path = tempfile.mkstemp(prefix="plp-install-", suffix=".py")
    try:
        with os.fdopen(fd, "wb") as f:
            f.write(code)
        sys.argv[0] = path
        runpy.run_path(path, run_name="__main__")
    finally:
        try:
            os.unlink(path)
        except OSError:
            pass
    return 0


if __name__ == "__main__":
    sys.exit(main())
