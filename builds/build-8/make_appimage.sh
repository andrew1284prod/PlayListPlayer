#!/bin/sh
# Build the build-8 AppImage: the single installer. Bundles the Go binary,
# mpv (+ libs; ./fetch_mpv_bundle.sh for the glibc-2.35 bundle) and ytdlp-go
# (own lightweight YouTube extractor, github.com/Andrew1284prod/ytdlp-go).
#   dist/PlaylistPlayer-Build8-<arch>.AppImage
# Host dep only: ffmpeg/ffprobe (visualizer/waveform/metadata), optional.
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

# Bundle mpv + every lib it needs (except ld-linux/libc: the loader and
# libc must come from the target system). Preferred source:
# dist/cache/mpv-oldglibc (see fetch_mpv_bundle.sh) — mpv built against
# glibc 2.35 (Ubuntu 22.04), so the AppImage runs on any distro with
# glibc >= 2.35. Fallback: the build host's mpv (needs host glibc).
# Best effort either way: AppRun tests the bundled copy and falls
# back to a system mpv.
if [ -x dist/cache/mpv-oldglibc/bin/mpv ]; then
    echo "bundling old-glibc mpv + libs (dist/cache/mpv-oldglibc) ..."
    mkdir -p AppDir/usr/lib
    rm -f AppDir/usr/bin/mpv
    rm -f AppDir/usr/lib/*.so*
    cp -L dist/cache/mpv-oldglibc/bin/mpv AppDir/usr/bin/mpv
    chmod 755 AppDir/usr/bin/mpv
    cp -a dist/cache/mpv-oldglibc/lib/. AppDir/usr/lib/
    if LD_LIBRARY_PATH="$PWD/AppDir/usr/lib" AppDir/usr/bin/mpv --version >/dev/null 2>&1; then
        echo "bundled old-glibc mpv works ($(du -sh AppDir/usr/lib | cut -f1) of libs)"
    else
        echo "warning: bundled old-glibc mpv did not start here; AppRun will fall back to system mpv" >&2
    fi
elif command -v mpv >/dev/null 2>&1; then
    echo "bundling mpv + libs ..."
    mkdir -p AppDir/usr/lib
    rm -f AppDir/usr/bin/mpv
    rm -f AppDir/usr/lib/*.so*
    cp -L "$(command -v mpv)" AppDir/usr/bin/mpv
    chmod 755 AppDir/usr/bin/mpv
    ldd "$(command -v mpv)" | awk '/=> \// {print $3} /^\// {print $1}' | sort -u | \
    while read -r lib; do
        case "$lib" in
            */ld-linux*|*/libc.so*|*/libpthread*|*/libdl.so*|*/librt.so*) ;;
            *) cp -L "$lib" "AppDir/usr/lib/$(basename "$lib")" 2>/dev/null || true ;;
        esac
    done
    if LD_LIBRARY_PATH="$PWD/AppDir/usr/lib" AppDir/usr/bin/mpv --version >/dev/null 2>&1; then
        echo "bundled mpv works ($(du -sh AppDir/usr/lib | cut -f1) of libs)"
    else
        echo "warning: bundled mpv did not start here; AppRun will fall back to system mpv" >&2
    fi
else
    echo "warning: no mpv on build host, AppImage will rely on system mpv" >&2
fi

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

OUT="dist/PlaylistPlayer-Build8-$ARCH.AppImage"
ARCH="$ARCH" "$TOOL" --appimage-extract-and-run AppDir "$OUT"
chmod +x "$OUT"
echo "built: $OUT ($(du -h "$OUT" | cut -f1))"
