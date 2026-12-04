@echo off
REM Dashboard restart wrapper for the dev box (used by scripts/watchdog.py's
REM local override). Kills any wedged :7779 holder, then starts the standalone
REM server with the port pinned — the bare `node server.js` defaults to :3000,
REM which is exactly how the dashboard "disappeared" on 2026-12-03.
powershell -NoProfile -Command "Get-NetTCPConnection -LocalPort 7779 -State Listen -ErrorAction SilentlyContinue | ForEach-Object { Stop-Process -Id $_.OwningProcess -Force -ErrorAction SilentlyContinue }"
cd /d "C:\Users\hyper\workspace\HyperNexus\apps\web\.next-build\standalone\apps\web"
set PORT=7779
start "" /b node server.js
