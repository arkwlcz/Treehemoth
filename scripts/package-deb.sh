#!/usr/bin/env bash
# Build a .deb package (Debian, Ubuntu, Linux Mint, Pop!_OS, …) from the Linux build.
#   ./scripts/build-linux.sh && ./scripts/package-deb.sh     (or: ./scripts/build-linux.sh --deb)
# Result: build/bin/treehemoth_<version>_<arch>.deb
# Install:  sudo apt install ./build/bin/treehemoth_<version>_<arch>.deb   (or double-click it)
# The package installs /usr/bin/treehemoth, a menu entry with icons and
# "Open with" associations for JSON / XML. Uninstall: sudo apt remove treehemoth
source "$(dirname "$0")/common.sh"

BIN="$ROOT/build/bin/Treehemoth"
[ -x "$BIN" ] || c_fail "Linux binary not found ($BIN) – run ./scripts/build-linux.sh first."
require dpkg-deb "Install dpkg (sudo apt install dpkg)."

ARCH="${1:-}"
if [ -z "$ARCH" ]; then
  case "$(uname -m)" in
    x86_64) ARCH=amd64 ;;
    aarch64|arm64) ARCH=arm64 ;;
    *) c_fail "Unknown architecture $(uname -m) – pass it as the first argument (amd64 / arm64)." ;;
  esac
fi

# Debian versions: "1.2.0-beta.1" must sort before "1.2.0" → "1.2.0~beta.1"
DEB_VERSION="${APP_VERSION//-/\~}"

# Runtime dependency matching the WebKitGTK the binary was linked against
if grep -qa 'libwebkit2gtk-4.1.so' "$BIN"; then
  WEBKIT_DEP="libwebkit2gtk-4.1-0"
else
  WEBKIT_DEP="libwebkit2gtk-4.0-37"
fi

STAGE="$(mktemp -d)"
trap 'rm -rf "$STAGE"' EXIT
PKG="$STAGE/treehemoth"

put() { # put <src> <dest-in-package> <mode>
  mkdir -p "$(dirname "$PKG/$2")"
  cp "$1" "$PKG/$2"
  chmod "$3" "$PKG/$2"
}

put "$BIN" usr/bin/treehemoth 0755
put "$ROOT/build/linux/treehemoth.desktop" usr/share/applications/treehemoth.desktop 0644
for s in 16 24 32 48 64 128 256 512; do
  put "$ROOT/build/linux/icons/$s.png" "usr/share/icons/hicolor/${s}x${s}/apps/treehemoth.png" 0644
done
put "$ROOT/build/linux/icons/256.png" usr/share/pixmaps/treehemoth.png 0644
[ -f "$ROOT/LICENSE" ] && put "$ROOT/LICENSE" usr/share/doc/treehemoth/copyright 0644

INSTALLED_SIZE="$(du -sk "$PKG" | cut -f1)"
mkdir -p "$PKG/DEBIAN"
cat > "$PKG/DEBIAN/control" <<EOF
Package: treehemoth
Version: ${DEB_VERSION}
Architecture: ${ARCH}
Maintainer: arkwlcz <41942293+arkwlcz@users.noreply.github.com>
Installed-Size: ${INSTALLED_SIZE}
Depends: libgtk-3-0 (>= 3.22), ${WEBKIT_DEP}
Section: devel
Priority: optional
Homepage: https://github.com/arkwlcz/Treehemoth
Description: Explorer for huge XML and JSON files
 Treehemoth File Explorer opens multi-gigabyte XML, JSON and JSON Lines
 files instantly (memory mapped), shows them as a lazy tree, searches them,
 builds XPath / JSONPath queries by clicking and edits them safely.
 Includes JSON / XML beautifier and validator, JWT viewer and bcrypt generator.
EOF

# refresh menus and icon caches (dpkg triggers usually do this; harmless if repeated)
cat > "$PKG/DEBIAN/postinst" <<'EOF'
#!/bin/sh
set -e
if [ "$1" = "configure" ]; then
  command -v update-desktop-database >/dev/null 2>&1 && update-desktop-database -q /usr/share/applications || true
  command -v gtk-update-icon-cache >/dev/null 2>&1 && gtk-update-icon-cache -q -t -f /usr/share/icons/hicolor || true
fi
exit 0
EOF
cp "$PKG/DEBIAN/postinst" "$PKG/DEBIAN/postrm"
sed -i.bak 's/= "configure"/= "remove"/' "$PKG/DEBIAN/postrm" && rm -f "$PKG/DEBIAN/postrm.bak"
chmod 0755 "$PKG/DEBIAN/postinst" "$PKG/DEBIAN/postrm"
find "$PKG" -type d -exec chmod 0755 {} +

OUT="$ROOT/build/bin/treehemoth_${DEB_VERSION}_${ARCH}.deb"
rm -f "$OUT"
dpkg-deb --build --root-owner-group -Zxz "$PKG" "$OUT" >/dev/null
c_info "Package: $OUT"
c_info "Install with: sudo apt install ./$(basename "$OUT")"
