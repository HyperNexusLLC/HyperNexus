@echo off
setlocal
set "NEXUS_EXECUTABLE=hypernexus.exe"
if /i "%HN_EDITION%"=="tormentnexus" set "NEXUS_EXECUTABLE=tormentnexus.exe"
"%~dp0..\bin\%NEXUS_EXECUTABLE%" mcp
