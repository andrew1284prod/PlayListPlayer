#!/bin/sh
# Build the build-2 AppImage installer:
#   dist/PlaylistPlayer-Build2-<arch>.AppImage
# The AppImage is a bootstrap: it downloads (or unpacks its bundled copy of)
# the python TUI program, stores it under ~/.local/share/playlistplayer
# and registers plp commands in ~/.local/bin. See AppDir/AppRun.
set -eu
cd "$(dirname "$0")"

ARCH="${ARCH:-$(uname -m)}"
mkdir -p dist AppDir/usr/share/playlistplayer

cp plp_tui.py install.py version.json AppDir/usr/share/playlistplayer/
chmod 755 AppDir/AppRun

# appimagetool wants the desktop file and icon at the AppDir root too
cp AppDir/usr/share/applications/playlistplayer.desktop AppDir/playlistplayer.desktop
cp AppDir/usr/share/icons/hicolor/scalable/apps/playlistplayer.svg AppDir/playlistplayer.svg
ln -sf playlistplayer.svg AppDir/.DirIcon
trap 'rm -f AppDir/playlistplayer.desktop AppDir/playlistplayer.svg AppDir/.DirIcon' EXIT

TOOL="$(command -v appimagetool || true)"
if [ -z "$TOOL" ]; then
    TOOL="dist/appimagetool-$ARCH.AppImage"
    if [ ! -x "$TOOL" ]; then
        echo "downloading appimagetool ..."
        curl -fL --max-time 300 \
            "https://github.com/AppImage/appimagetool/releases/download/continuous/appimagetool-$ARCH.AppImage" \
            -o "$TOOL.tmp"
        mv "$TOOL.tmp" "$TOOL"
        chmod +x "$TOOL"
    fi
fi

OUT="dist/PlaylistPlayer-Build2-$ARCH.AppImage"
# --appimage-extract-and-run: works without FUSE (containers, CI sandbox)
ARCH="$ARCH" "$TOOL" --appimage-extract-and-run AppDir "$OUT"
chmod +x "$OUT"
echo "built: $OUT ($(du -h "$OUT" | cut -f1))"
