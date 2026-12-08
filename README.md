# Legacy installer branch

`setup.py`, `apt_setup.py` and `dnf_setup.py` on this branch are thin
shims kept for old instructions: each downloads the current unified
installer (`install.py`) from the `main` branch and runs it with the
same arguments. All three files do exactly the same thing now — the
distro is detected automatically.

Recommended way (see the main README):

```bash
git clone https://github.com/andrew1284prod/PlayListPlayer.git && cd PlayListPlayer && python3 install.py
```
