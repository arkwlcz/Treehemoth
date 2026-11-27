#!/usr/bin/env bash
# Build for the current OS and cross-compile the Windows version.
# macOS -> Treehemoth.app (universal) + Treehemoth.exe
# Linux -> Treehemoth (native arch)  + Treehemoth.exe
# Output is collected in build/dist/.
source "$(dirname "$0")/common.sh"
cd "$ROOT"
OUT="$ROOT/build/dist"
rm -rf "$OUT" && mkdir -p "$OUT"

case "$(uname -s)" in
  Darwin)
    "$ROOT/scripts/build-macos.sh" universal --dmg
    cp -R "$ROOT/build/bin/Treehemoth.app" "$OUT/"
    cp "$ROOT"/build/bin/*.dmg "$OUT/" 2>/dev/null || true
    ;;
  Linux)
    "$ROOT/scripts/build-linux.sh" --tar
    cp "$ROOT/build/bin/Treehemoth" "$OUT/Treehemoth-linux"
    cp "$ROOT"/build/bin/*.tar.gz "$OUT/" 2>/dev/null || true
    ;;
  *) c_fail "Use scripts\\build-windows.ps1 on Windows." ;;
esac

"$ROOT/scripts/build-windows.sh" amd64
cp "$ROOT/build/bin/Treehemoth.exe" "$OUT/Treehemoth-windows-amd64.exe"

c_info "Artifacts in $OUT:"
ls -la "$OUT"
