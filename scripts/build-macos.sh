#!/usr/bin/env bash
# Build Treehemoth for macOS.
#   ./scripts/build-macos.sh               -> universal binary (Intel + Apple Silicon)
#   ./scripts/build-macos.sh arm64         -> Apple Silicon only
#   ./scripts/build-macos.sh amd64 --dmg   -> Intel only + .dmg image
# Requires: macOS, Xcode Command Line Tools (xcode-select --install), Go 1.22+, Node 18+.
source "$(dirname "$0")/common.sh"

ARCH="universal"
DMG=0
for a in "$@"; do
  case "$a" in
    universal|arm64|amd64) ARCH="$a" ;;
    --dmg) DMG=1 ;;
    *) c_fail "Unknown option: $a" ;;
  esac
done

[ "$(uname -s)" = "Darwin" ] || c_fail "macOS builds must run on macOS (Wails needs the native toolchain)."
xcode-select -p >/dev/null 2>&1 || c_fail "Xcode Command Line Tools missing: run 'xcode-select --install'"

prepare
c_info "Building darwin/${ARCH} (version ${APP_VERSION})"
wails build -clean -skipbindings -platform "darwin/${ARCH}" -trimpath -ldflags "${LDFLAGS}"

APP="$ROOT/build/bin/Treehemoth.app"
[ -d "$APP" ] || c_fail "Build output not found: $APP"

# ad-hoc signature so Gatekeeper on Apple Silicon accepts the local build
codesign --force --deep --sign - "$APP" >/dev/null 2>&1 || c_warn "codesign failed (app still usable locally)"

if [ "$DMG" = 1 ]; then
  DMG_PATH="$ROOT/build/bin/Treehemoth-${APP_VERSION}-macos-${ARCH}.dmg"
  rm -f "$DMG_PATH"
  STAGE="$(mktemp -d)"
  cp -R "$APP" "$STAGE/"
  ln -s /Applications "$STAGE/Applications"
  # hdiutil occasionally fails with "Resource busy" (e.g. on CI) – retry a few times
  for i in 1 2 3 4 5; do
    hdiutil create -volname "Treehemoth" -srcfolder "$STAGE" -ov -format UDZO "$DMG_PATH" >/dev/null && break
    [ "$i" = 5 ] && c_fail "hdiutil failed"
    c_warn "hdiutil failed, retrying ($i)…"; sleep 3
  done
  rm -rf "$STAGE"
  c_info "DMG: $DMG_PATH"
fi

c_info "Done: $APP"
