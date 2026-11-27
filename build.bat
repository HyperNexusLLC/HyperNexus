@echo off
setlocal

echo Building the selected Nexus edition...
node scripts/build-kernel.mjs
if errorlevel 1 exit /b %errorlevel%

:done
echo.
echo Build complete.
