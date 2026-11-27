#!/usr/bin/env bash
# Build Treehemoth for Linux (native architecture; Wails needs CGO + GTK/WebKit).
#   ./scripts/build-linux.sh            -> build/bin/Treehemoth
#   ./scripts/build-linux.sh --tar      -> additionally a .tar.gz with .desktop file and icon
# System packages:
#   Debian/Ubuntu 24.04+: sudo apt install build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev
#   Debian/Ubuntu 22.04:  sudo apt install build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.0-dev
#   Fedora:               sudo dnf install gcc-c++ pkgconf-pkg-config gtk3-devel webkit2gtk4.1-devel
#   Arch:                 sudo pacman -S base-devel gtk3 webkit2gtk-4.1
source "$(dirname "$0")/common.sh"

TAR=0
for a in "$@"; do
  case "$a" in
    --tar) TAR=1 ;;
    *) c_fail "Unknown option: $a" ;;
  esac
done

[ "$(uname -s)" = "Linux" ] || c_fail "Linux builds must run on Linux."
require pkg-config "Install pkg-config (see the header of this script)."
pkg-config --exists gtk+-3.0 || c_fail "GTK3 dev package missing (see the header of this script)."

TAGS=""
if pkg-config --exists webkit2gtk-4.0; then
  TAGS=""
elif pkg-config --exists webkit2gtk-4.1; then
  TAGS="webkit2_41"
else
  c_fail "WebKit2GTK dev package missing (libwebkit2gtk-4.1-dev or -4.0-dev)."
fi

case "$(uname -m)" in
  x86_64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *) c_fail "Unsupported architecture $(uname -m)" ;;
esac

BINDINGS_TAGS="$TAGS"
prepare
c_info "Building linux/${ARCH} ${TAGS:+(tags: $TAGS)} (version ${APP_VERSION})"
if [ -n "$TAGS" ]; then
  wails build -clean -skipbindings -platform "linux/${ARCH}" -trimpath -tags "$TAGS" -ldflags "${LDFLAGS}"
else
  wails build -clean -skipbindings -platform "linux/${ARCH}" -trimpath -ldflags "${LDFLAGS}"
fi

BIN="$ROOT/build/bin/Treehemoth"
[ -x "$BIN" ] || c_fail "Build output not found: $BIN"

if [ "$TAR" = 1 ]; then
  STAGE="$(mktemp -d)/treehemoth"
  mkdir -p "$STAGE"
  cp "$BIN" "$STAGE/treehemoth"
  cp "$ROOT/build/appicon.png" "$STAGE/treehemoth.png"
  cat > "$STAGE/treehemoth.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=Treehemoth File Explorer
Comment=Explore huge XML and JSON files
Exec=treehemoth %f
Icon=treehemoth
Terminal=false
Categories=Development;Utility;
MimeType=application/json;application/xml;text/xml;
EOF
  OUT="$ROOT/build/bin/Treehemoth-${APP_VERSION}-linux-${ARCH}.tar.gz"
  tar -C "$(dirname "$STAGE")" -czf "$OUT" treehemoth
  c_info "Archive: $OUT"
fi

c_info "Done: $BIN"
