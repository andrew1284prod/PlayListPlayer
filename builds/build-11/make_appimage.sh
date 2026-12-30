#!/bin/sh
# Build the PlaylistPlayer AppImage installer. Bundles the Go binary and
# ytdlp-go (own lightweight YouTube extractor). No bundled libraries:
# playback uses host ffmpeg + a system PCM sink (paplay/pacat, pw-cat or
# aplay).
#   dist/PlaylistPlayer-<arch>.AppImage
#   dist/plp-linux-<goarch>          (updater asset)
# Host deps: ffmpeg/ffprobe (playback, visualizer, waveform, metadata) and
# one of paplay/pacat, pw-cat, aplay.
set -eu
cd "$(dirname "$0")"

ARCH="${ARCH:-$(uname -m)}"
case "$ARCH" in
    aarch64|arm64) GOARCH=arm64 ;;
    x86_64|amd64) GOARCH=amd64 ;;
    *) GOARCH="$ARCH" ;;
esac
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
cp AppDir/usr/bin/plp "dist/plp-linux-$GOARCH"
chmod 755 "dist/plp-linux-$GOARCH"

# Bundle ytdlp-go (own extractor binary, cached in dist/cache).
mkdir -p dist/cache
YTDLP_GO_VERSION="v0.4.1"
case "$ARCH" in
    aarch64|arm64) YTDLP_GO_ASSET=ytdlp-go_linux_arm64 ;;
    *) YTDLP_GO_ASSET=ytdlp-go_linux_amd64 ;;
esac
if [ ! -x "dist/cache/$YTDLP_GO_ASSET" ]; then
    echo "downloading ytdlp-go $YTDLP_GO_VERSION ($YTDLP_GO_ASSET) ..."
    curl -fL --max-time 300 \
        "https://github.com/Andrew1284prod/ytdlp-go/releases/download/$YTDLP_GO_VERSION/$YTDLP_GO_ASSET" \
        -o "dist/cache/$YTDLP_GO_ASSET.tmp"
    mv "dist/cache/$YTDLP_GO_ASSET.tmp" "dist/cache/$YTDLP_GO_ASSET"
    chmod 755 "dist/cache/$YTDLP_GO_ASSET"
fi
rm -f AppDir/usr/bin/yt-dlp
cp "dist/cache/$YTDLP_GO_ASSET" AppDir/usr/bin/ytdlp-go
chmod 755 AppDir/usr/bin/ytdlp-go

cp AppDir/usr/share/applications/playlistplayer.desktop AppDir/playlistplayer.desktop
cp AppDir/usr/share/icons/hicolor/scalable/apps/playlistplayer.svg AppDir/playlistplayer.svg
cp AppDir/usr/share/icons/hicolor/256x256/apps/playlistplayer.png AppDir/playlistplayer.png
ln -sf playlistplayer.png AppDir/.DirIcon
trap 'rm -f AppDir/playlistplayer.desktop AppDir/playlistplayer.svg AppDir/playlistplayer.png AppDir/.DirIcon' EXIT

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

OUT="dist/PlaylistPlayer-$ARCH.AppImage"
TMP_OUT="$OUT.new"
rm -f "$TMP_OUT"
ARCH="$ARCH" "$TOOL" --appimage-extract-and-run AppDir "$TMP_OUT"
chmod +x "$TMP_OUT"
mv -f "$TMP_OUT" "$OUT"
echo "built: $OUT ($(du -h "$OUT" | cut -f1))"
echo "binary: dist/plp-linux-$GOARCH ($(du -h "dist/plp-linux-$GOARCH" | cut -f1))"
