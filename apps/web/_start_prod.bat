@echo off
REM Dashboard production launcher (used by scripts/kernel-watchdog.ps1).
REM Fixes 2026-12-04: path is now relative to this script (%~dp0) instead of a
REM hardcoded (and mis-cased) absolute path, and node errors go to a log file
REM instead of nul — silent failures here cost an hours-long dashboard outage.
set PORT=7779
cd /d "%~dp0"
start /MIN /B cmd /c "node .next-build\standalone\apps\web\server.js >> "%~dp0_dash.err" 2>&1"
REM Fix 2026-12-06: REMOVED dual-brand leftovers (cd to sibling hypernexus/
REM tormentnexus workspaces + a second 'start' with >nul). The second start
REM raced the canonical server for :7779; when canonical server.js was
REM mid-merge (MODULE_NOT_FOUND logged to _dash.err at 11:22), a wrong-dir
REM server won the port and served HTML whose hashed assets 404'd on every
REM page (103/103 routes broken while HTTP / returned 200). Exactly one
REM server starts here, from the canonical build dir.
