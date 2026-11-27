#!/usr/bin/env bash
# Shared helpers for build scripts (sourced, not executed).
set -euo pipefail

WAILS_VERSION="${WAILS_VERSION:-v2.10.1}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
APP_VERSION="${APP_VERSION:-$(sed -n 's/.*"productVersion": *"\([^"]*\)".*/\1/p' "$ROOT/wails.json")}"
LDFLAGS="-s -w -X main.version=${APP_VERSION}"

c_info() { printf '\033[1;32m==>\033[0m %s\n' "$*"; }
c_warn() { printf '\033[1;33m!!\033[0m %s\n' "$*" >&2; }
c_fail() { printf '\033[1;31mxx\033[0m %s\n' "$*" >&2; exit 1; }

require() {
  command -v "$1" >/dev/null 2>&1 || c_fail "Missing '$1'. $2"
}

check_go() {
  require go "Install Go 1.22+ from https://go.dev/dl/"
  local v
  v="$(go env GOVERSION | sed 's/go//')"
  local major minor
  major="${v%%.*}"; minor="$(echo "$v" | cut -d. -f2)"
  if [ "$major" -lt 1 ] || { [ "$major" -eq 1 ] && [ "$minor" -lt 22 ]; }; then
    c_fail "Go $v is too old, need 1.22+"
  fi
}

check_node() {
  require node "Install Node.js 18+ from https://nodejs.org/"
  require npm "npm comes with Node.js"
}

ensure_wails() {
  export PATH="$(go env GOPATH)/bin:$PATH"
  if ! command -v wails >/dev/null 2>&1; then
    c_info "Installing Wails CLI ${WAILS_VERSION}"
    go install "github.com/wailsapp/wails/v2/cmd/wails@${WAILS_VERSION}"
  fi
  c_info "Wails: $(wails version 2>/dev/null | head -1)"
}

# Force the host OS/arch for helper binaries. A globally set GOOS/GOARCH
# (e.g. "go env -w GOARCH=amd64") makes Wails build its "wailsbindings"
# helper for the wrong platform -> "fork/exec ...wailsbindings: exec format error".
use_host_platform() {
  export GOOS="$(go env GOHOSTOS)"
  export GOARCH="$(go env GOHOSTARCH)"
}

# Generate frontend/wailsjs bindings natively for this machine. Builds then run
# with -skipbindings, so cross-compiling never tries to execute a foreign binary.
gen_bindings() {
  c_info "Generating JS bindings (${GOOS}/${GOARCH})"
  if [ -n "${BINDINGS_TAGS:-}" ]; then
    wails generate module -tags "$BINDINGS_TAGS"
  else
    wails generate module
  fi
}

prepare() {
  cd "$ROOT"
  check_go
  use_host_platform
  check_node
  ensure_wails
  c_info "Resolving Go modules"
  mkdir -p frontend/dist
  [ -e frontend/dist/.gitkeep ] || touch frontend/dist/.gitkeep
  go mod tidy
  c_info "Running backend tests"
  go test ./internal/... >/dev/null || c_fail "Backend tests failed (run: go test ./internal/...)"
  gen_bindings
}
