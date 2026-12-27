#!/bin/sh
# Build the build-4 AppImage: bundles the Go binary itself.
#   dist/PlaylistPlayer-Build4-<arch>.AppImage
# Host deps remain: mpv, yt-dlp (auto-downloaded by AppRun if missing),
# ffmpeg/ffprobe (visualizer/waveform/metadata).
set -eu
cd "$(dirname "$0")"

ARCH="${ARCH:-$(uname -m)}"
GO="$(command -v go || true)"
if [ -z "$GO" ] && [ -x "$HOME/.local/go-sdk/bin/go" ]; then
    GO="$HOME/.local/go-sdk/bin/go"
fi
if [ -z "$GO" ]; then
    echo "error: go toolchain not found in PATH or ~/.local/go-sdk/bin" >&2
    echo "download it from https://go.dev/dl/ and extract to ~/.local/go-sdk" >&2
    exit 1
fi

mkdir -p dist AppDir/usr/bin AppDir/usr/share/applications AppDir/usr/share/icons/hicolor/scalable/apps
"$GO" build -trimpath -ldflags="-s -w" -o AppDir/usr/bin/plp .
chmod 755 AppDir/AppRun AppDir/usr/bin/plp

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

OUT="dist/PlaylistPlayer-Build4-$ARCH.AppImage"
ARCH="$ARCH" "$TOOL" --appimage-extract-and-run AppDir "$OUT"
chmod +x "$OUT"
echo "built: $OUT ($(du -h "$OUT" | cut -f1))"
