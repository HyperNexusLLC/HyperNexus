@echo off
setlocal
cd /d "%~dp0"

:menu
echo Select edition to build:
echo   1. TormentNexus
echo   2. HyperNexus
echo   3. Both editions
echo   4. Exit
set "CHOICE="
set /p CHOICE="Enter choice (1-4): "

if "%CHOICE%"=="1" goto torment
if "%CHOICE%"=="2" goto hyper
if "%CHOICE%"=="3" goto both
if "%CHOICE%"=="4" exit /b 0
goto menu

:both
call :build tormentnexus
if errorlevel 1 exit /b 1
:hyper
call :build hypernexus /DCORPORATE=1
exit /b %ERRORLEVEL%

:torment
call :build tormentnexus
exit /b %ERRORLEVEL%

:build
set "HN_EDITION=%~1"
node scripts\build-kernel.mjs
if errorlevel 1 exit /b 1

pushd installer
makensis %2 hypernexus.nsi
set "RESULT=%ERRORLEVEL%"
popd
exit /b %RESULT%
