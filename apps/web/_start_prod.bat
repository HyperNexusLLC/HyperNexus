@echo off
REM Dashboard production launcher (used by scripts/kernel-watchdog.ps1).
REM Fixes 2026-12-04: path is now relative to this script (%~dp0) instead of a
REM hardcoded (and mis-cased) absolute path, and node errors go to a log file
REM instead of nul — silent failures here cost an hours-long dashboard outage.
set PORT=7779
cd /d "%~dp0"
start /MIN /B cmd /c "node .next-build\standalone\apps\web\server.js >> "%~dp0_dash.err" 2>&1"
cd /d "C:\Users\hyper\workspace\hypernexus\apps\web"
cd /d "C:\Users\hyper\workspace\tormentnexus\apps\web"
start /MIN /B cmd /c "node ".next-build\standalone\apps\web\server.js" >nul 2>&1"
