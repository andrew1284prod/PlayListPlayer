#!/bin/sh
# Fetch an mpv bundle built against glibc 2.35 (Ubuntu 22.04) into
# dist/cache/mpv-oldglibc/{bin,lib}. make_appimage.sh prefers this
# bundle over the build host's mpv, so the AppImage runs on any
# distro with glibc >= 2.35 instead of requiring the host's glibc.
# Needs: curl, tar, bwrap. amd64 only (Ubuntu base arm64 has no mpv
# in the default repos? it does, but untested here).
set -eu
cd "$(dirname "$0")"

ARCH="${ARCH:-$(uname -m)}"
case "$ARCH" in
    x86_64|amd64) UB_ARCH=amd64 ;;
    *) echo "error: old-glibc mpv bundle only staged for x86_64 (got $ARCH)" >&2; exit 1 ;;
esac

WORK="${PLP_MPV_BUNDLE_WORK:-$PWD/dist/cache/u2204-work}"
ROOTFS="$WORK/rootfs"
OUT="$PWD/dist/cache/mpv-oldglibc"

mkdir -p "$WORK" "$OUT/bin" "$OUT/lib"
if [ ! -f "$WORK/base.tar.gz" ]; then
    echo "downloading ubuntu-base 22.04 ..."
    curl -fL --max-time 600 \
        "https://cdimage.ubuntu.com/ubuntu-base/releases/22.04/release/ubuntu-base-22.04.5-base-$UB_ARCH.tar.gz" \
        -o "$WORK/base.tar.gz.tmp"
    mv "$WORK/base.tar.gz.tmp" "$WORK/base.tar.gz"
fi
if [ ! -x "$ROOTFS/usr/bin/mpv" ]; then
    echo "extracting rootfs + installing mpv (bwrap sandbox) ..."
    rm -rf "$ROOTFS"
    mkdir -p "$ROOTFS"
    tar xzf "$WORK/base.tar.gz" -C "$ROOTFS"
    bwrap --uid 0 --gid 0 --bind "$ROOTFS" / --dev-bind /dev /dev --proc /proc \
        --bind /etc/resolv.conf /etc/resolv.conf --tmpfs /tmp \
        --setenv DEBIAN_FRONTEND noninteractive --setenv HOME /root \
        sh -c 'apt-get -o APT::Sandbox::User=root update -qq && apt-get -o APT::Sandbox::User=root install -y -qq mpv >/tmp/apt.log 2>&1 || true'
fi
[ -x "$ROOTFS/usr/bin/mpv" ] || { echo "error: mpv install failed in sandbox" >&2; exit 1; }

echo "staging mpv + libs ..."
cp -L "$ROOTFS/usr/bin/mpv" "$OUT/bin/mpv"
chmod 755 "$OUT/bin/mpv"
rm -f "$OUT/lib/"*.so*
# ldd inside the sandbox resolves against the 22.04 libs; copy those files out.
bwrap --uid 0 --gid 0 --bind "$ROOTFS" / --dev-bind /dev /dev --proc /proc --tmpfs /tmp \
    sh -c 'ldd /usr/bin/mpv' | awk '/=> \// {print $3} /^\// {print $1}' | sort -u | \
while read -r lib; do
    case "$lib" in
        */ld-linux*|*/libc.so*|*/libpthread*|*/libdl.so*|*/librt.so*) ;;
        *) cp -L "$ROOTFS$lib" "$OUT/lib/$(basename "$lib")" 2>/dev/null || true ;;
    esac
done

# Sanity: nothing in the bundle may require glibc > 2.35.
python3 - "$OUT" <<'PYEOF'
import glob, re, sys
mx = set()
for f in glob.glob(sys.argv[1] + "/bin/mpv") + glob.glob(sys.argv[1] + "/lib/*.so*"):
    try:
        data = open(f, "rb").read()
    except OSError:
        continue
    mx.update(m.decode() for m in re.findall(rb"GLIBC_[0-9.]+", data))
def key(s):
    return [int(x) for x in s.split("_")[1].split(".")]
top = sorted(mx, key=key)[-1] if mx else "none"
print(f"max GLIBC_ needed: {top}")
if top != "none" and key(top) > [2, 35]:
    sys.exit(f"error: bundle needs {top} > GLIBC_2.35")
PYEOF

LD_LIBRARY_PATH="$OUT/lib" "$OUT/bin/mpv" --version | head -1
echo "bundle ready: $OUT ($(du -sh "$OUT" | cut -f1))"
