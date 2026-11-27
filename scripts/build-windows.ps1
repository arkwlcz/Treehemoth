<#
.SYNOPSIS
  Build Treehemoth for Windows (run on Windows, PowerShell 5+).
.EXAMPLE
  powershell -ExecutionPolicy Bypass -File scripts\build-windows.ps1
  powershell -ExecutionPolicy Bypass -File scripts\build-windows.ps1 -Arch arm64 -Installer
.NOTES
  Requires Go 1.22+ (https://go.dev/dl/) and Node.js 18+ (https://nodejs.org/).
  -Installer requires NSIS (https://nsis.sourceforge.io/), makensis.exe in PATH.
#>
param(
  [ValidateSet('amd64', 'arm64')][string]$Arch = 'amd64',
  [switch]$Installer,
  [ValidateSet('download', 'embed', 'browser', 'error')][string]$WebView2 = 'download'
)
$ErrorActionPreference = 'Stop'
$WailsVersion = if ($env:WAILS_VERSION) { $env:WAILS_VERSION } else { 'v2.10.1' }
$Root = Resolve-Path (Join-Path $PSScriptRoot '..')
Set-Location $Root

function Info($m) { Write-Host "==> $m" -ForegroundColor Green }
function Fail($m) { Write-Host "xx $m" -ForegroundColor Red; exit 1 }
function Require($cmd, $hint) { if (-not (Get-Command $cmd -ErrorAction SilentlyContinue)) { Fail "Missing '$cmd'. $hint" } }

Require go 'Install Go 1.22+ from https://go.dev/dl/'
Require node 'Install Node.js 18+ from https://nodejs.org/'
Require npm 'npm comes with Node.js'

$gopath = (go env GOPATH).Trim()
$env:PATH = "$gopath\bin;$env:PATH"
if (-not (Get-Command wails -ErrorAction SilentlyContinue)) {
  Info "Installing Wails CLI $WailsVersion"
  go install "github.com/wailsapp/wails/v2/cmd/wails@$WailsVersion"
  if ($LASTEXITCODE -ne 0) { Fail 'wails install failed' }
}

$wailsJson = Get-Content (Join-Path $Root 'wails.json') -Raw | ConvertFrom-Json
$version = $wailsJson.info.productVersion
$ldflags = "-s -w -X main.version=$version"

New-Item -ItemType Directory -Force -Path (Join-Path $Root 'frontend\dist') | Out-Null
$keep = Join-Path $Root 'frontend\dist\.gitkeep'
if (-not (Test-Path $keep)) { New-Item -ItemType File -Path $keep | Out-Null }

Info 'Resolving Go modules'
go mod tidy
if ($LASTEXITCODE -ne 0) { Fail 'go mod tidy failed' }

Info 'Running backend tests'
go test ./internal/...
if ($LASTEXITCODE -ne 0) { Fail 'Backend tests failed' }

# Generate JS bindings natively for this machine, then build with -skipbindings.
# Otherwise cross-arch builds (e.g. arm64 on an amd64 PC) fail with
# "wailsbindings: exec format error".
$env:GOOS = (go env GOHOSTOS).Trim()
$env:GOARCH = (go env GOHOSTARCH).Trim()
Info "Generating JS bindings ($($env:GOOS)/$($env:GOARCH))"
wails generate module
if ($LASTEXITCODE -ne 0) { Fail 'wails generate module failed' }

$wargs = @('build', '-clean', '-skipbindings', '-platform', "windows/$Arch", '-trimpath', '-webview2', $WebView2, '-ldflags', $ldflags)
if ($Installer) {
  Require makensis 'Install NSIS from https://nsis.sourceforge.io/ and add it to PATH.'
  $wargs += '-nsis'
}
Info "Building windows/$Arch (version $version)"
& wails @wargs
if ($LASTEXITCODE -ne 0) { Fail 'wails build failed' }

Info "Done: $Root\build\bin\Treehemoth.exe"
