#!/usr/bin/env bash
# Cross-compile Treehemoth for Windows from macOS or Linux (no CGO needed on Windows).
#   ./scripts/build-windows.sh                 -> build/bin/Treehemoth.exe (amd64)
#   ./scripts/build-windows.sh arm64           -> ARM64 build
#   ./scripts/build-windows.sh amd64 --nsis    -> plus NSIS installer (needs makensis in PATH)
# On Windows itself use scripts\build-windows.ps1 (or build-windows.bat).
source "$(dirname "$0")/common.sh"

ARCH="amd64"
NSIS=0
for a in "$@"; do
  case "$a" in
    amd64|arm64) ARCH="$a" ;;
    --nsis) NSIS=1 ;;
    *) c_fail "Unknown option: $a" ;;
  esac
done

prepare
EXTRA=()
if [ "$NSIS" = 1 ]; then
  require makensis "Install NSIS (macOS: brew install makensis, Debian/Ubuntu: apt install nsis)."
  EXTRA+=(-nsis)
fi
c_info "Building windows/${ARCH} (version ${APP_VERSION})"
# -webview2 download: the app installs the WebView2 runtime on first start if missing
wails build -clean -skipbindings -platform "windows/${ARCH}" -trimpath -webview2 download -ldflags "${LDFLAGS}" ${EXTRA[@]+"${EXTRA[@]}"}
c_info "Done: $ROOT/build/bin/Treehemoth.exe"
