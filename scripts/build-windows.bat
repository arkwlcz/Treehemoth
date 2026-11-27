@echo off
rem Double-click friendly wrapper for build-windows.ps1
rem Usage: scripts\build-windows.bat [amd64|arm64] [installer]
setlocal
set ARCH=%1
if "%ARCH%"=="" set ARCH=amd64
set EXTRA=
if /I "%2"=="installer" set EXTRA=-Installer
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0build-windows.ps1" -Arch %ARCH% %EXTRA%
if errorlevel 1 (
  echo Build failed.
  pause
  exit /b 1
)
endlocal
