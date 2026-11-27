#!/usr/bin/env bash
# Run Treehemoth in development mode with hot reload of the frontend.
#   ./scripts/dev.sh [path/to/file.json]
source "$(dirname "$0")/common.sh"
cd "$ROOT"
check_go
use_host_platform
check_node
ensure_wails
mkdir -p frontend/dist && touch frontend/dist/.gitkeep
go mod tidy
TAGS=()
if [ "$(uname -s)" = "Linux" ] && ! pkg-config --exists webkit2gtk-4.0 && pkg-config --exists webkit2gtk-4.1; then
  TAGS=(-tags webkit2_41)
fi
if [ $# -gt 0 ]; then
  wails dev ${TAGS[@]+"${TAGS[@]}"} -appargs "$1"
else
  wails dev ${TAGS[@]+"${TAGS[@]}"}
fi
