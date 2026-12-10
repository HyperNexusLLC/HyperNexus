# HyperNexus service supervisor — FALLBACK health-check for the kernel (7778)
# and the dashboard (7779). Runs as scheduled task `HyperNexus-Supervisor`
# every 2 minutes.
#
# OWNERSHIP (2026-12-10 reconcile): `scripts/kernel-watchdog.ps1` (task
# `HyperNexus-KernelWatchdog`, elevated, 30s loop) is the PRIMARY owner of
# :7778 kernel, :7779 dashboard (prod `_start_prod.bat`), and :7781 trace-arm.
# This script is a last-resort safety net only.
#
# WHY THE GATE EXISTS: both scripts used to revive the same ports. Observed
# 2026-12-09 20:47-21:03: this script launched `dev.mjs` on :7779 while the
# watchdog launched `_start_prod.bat`, and both raced the kernel through
# overlapping restart windows (4x "kernel DOWN - reviving" here vs watchdog
# "Max failures reached" / "failed to bind"). Double-revive produced EADDRINUSE
# loops, a dev server replacing the prod dashboard, and zombie kernels.
#
# RULES WHEN THE WATCHDOG IS ALIVE:
#   1. Do NOT Start-Kernel / Start-Dashboard. TCP-check only.
#   2. Log at most one HEARTBEAT per hour so the file proves this loop is up.
# RULES WHEN THE WATCHDOG IS DEAD:
#   1. First try to re-arm the watchdog (`Start-ScheduledTask`) — it has the
#      richer health checks, clean shutdown, stale-build detection, and the
#      same start recipes.
#   2. Only if ports are still down after that, last-resort revive using the
#      SAME start methods as the watchdog (never `dev.mjs` on :7779 — the
#      observation deck is the production standalone build).
#
# Logging: appends one line per action to logs/supervisor.log. Bounded at 5MB.

$ErrorActionPreference = 'SilentlyContinue'

$Root     = 'C:\Users\hyper\workspace\HyperNexus'
$Kernel   = Join-Path $Root 'bin\hypernexus.exe'
$WebDir   = Join-Path $Root 'apps\web'
$LogDir   = Join-Path $Root 'logs'
$LogFile  = Join-Path $LogDir 'supervisor.log'
$KernelPort = 7778
$DashPort   = 7779

function Write-Log([string]$Message) {
    $line = "[{0}] {1}" -f (Get-Date -Format 'yyyy-MM-dd HH:mm:ss'), $Message
    Add-Content -Path $LogFile -Value $line
    # Bound the log (this script runs ~720x/day).
    if ((Get-Item $LogFile -ErrorAction SilentlyContinue).Length -gt 5MB) {
        Set-Content -Path $LogFile -Value "$line  (log rotated)"
    }
}

function Test-Port([int]$Port) {
    # TCP connect is the revive gate: it proves a process is LISTENING and
    # accepting (not a zombie holding state). HTTP latency is telemetry only.
    try {
        $client = New-Object System.Net.Sockets.TcpClient
        $iar = $client.BeginConnect('127.0.0.1', $Port, $null, $null)
        $ok = $iar.AsyncWaitHandle.WaitOne(800)
        if ($ok -and $client.Connected) { $client.Close(); return $true }
        $client.Close()
        return $false
    } catch { return $false }
}

function Test-WatchdogOwns {
    # The watchdog task runs ELEVATED (RunLevel Highest). A Limited caller
    # cannot read its CommandLine — observed 2026-12-10: PID existed with an
    # empty CommandLine, so a process-name regex returned false and this
    # script tried to "re-arm" a healthy watchdog. Portable signals only:
    #
    #   1. Task Scheduler state = Running (the script is a while($true) loop).
    #   2. EITHER the watchdog log is fresh (its ~55-minute heartbeat, or any
    #      event line), OR both service ports are bound. Port-bound is the
    #      proof the owner is doing its job even when the loop is quiet.
    #
    # A crashed loop can leave State=Running with a stale log AND dead ports
    # — that combination is the only "watchdog is gone" case, and it falls
    # through to re-arm + last-resort revive. 90-minute window covers one
    # missed heartbeat before treating the log as stale.
    $task = Get-ScheduledTask -TaskName 'HyperNexus-KernelWatchdog' -ErrorAction SilentlyContinue
    if (-not $task -or $task.State -ne 'Running') { return $false }
    $wdLog = Join-Path $Root '.hypernexus\logs\kernel-watchdog.log'
    $logFresh = (Test-Path $wdLog) -and ((Get-Item $wdLog).LastWriteTime -gt (Get-Date).AddMinutes(-90))
    if ($logFresh) { return $true }
    # Quiet + stale log: if the services are up, the owner is still doing its
    # job. Do not race it just because it has not logged lately.
    if ((Test-Port $KernelPort) -and (Test-Port $DashPort)) { return $true }
    # Same-integrity fallback (hand-run from an elevated shell). Never primary.
    $proc = Get-CimInstance Win32_Process -Filter "Name='powershell.exe' OR Name='pwsh.exe'" -ErrorAction SilentlyContinue |
        Where-Object { $_.CommandLine -match 'kernel-watchdog\.ps1' } |
        Select-Object -First 1
    return [bool]$proc
}

function Start-Kernel {
    # Last-resort only (watchdog dead). Mirror scripts/kernel-watchdog.ps1:
    # anchor CWD to the repo root, redirect stdout/stderr, BelowNormal priority.
    # Plain Start-Process from transient contexts has been observed failing
    # silently (2026-02-08); cmd /c start detaches so the kernel survives this
    # script's exit and the redirection gives valid stdout handles (no EPIPE).
    Write-Log "kernel:7778 DOWN - last-resort revive (watchdog not alive)"
    $env:HYPERNEXUS_WORKSPACE_ROOT = $Root
    $out = Join-Path $LogDir 'kernel-serve.log'
    $cmd = 'start "" /belownormal "' + $Kernel + '" serve > "' + $out + '" 2>&1'
    Start-Process -FilePath 'cmd.exe' -ArgumentList '/c', $cmd -WindowStyle Hidden -WorkingDirectory $Root
}

function Start-Dashboard {
    # Last-resort only. MUST use the production launcher — `dev.mjs` on :7779
    # replaces the observation deck with a Next dev server (observed 2026-12-09
    # 19:05 / 21:00). Same recipe as the watchdog.
    Write-Log "dashboard:7779 DOWN - last-resort revive via _start_prod.bat"
    $bat = Join-Path $WebDir '_start_prod.bat'
    if (-not (Test-Path $bat)) {
        Write-Log "dashboard: start script missing: $bat"
        return
    }
    Start-Process -FilePath 'cmd.exe' -ArgumentList '/c', '_start_prod.bat' -WorkingDirectory $WebDir -WindowStyle Hidden
}

function Get-HttpMs([string]$Url) {
    # Latency SAMPLE only (telemetry), never a revive gate. A cold Next.js
    # compile legitimately takes 60-90s of silence on a bound socket. 15s cap
    # keeps this task tick bounded.
    $sw = [Diagnostics.Stopwatch]::StartNew()
    try { Invoke-WebRequest -Uri $Url -UseBasicParsing -TimeoutSec 15 | Out-Null } catch {}
    $sw.Stop()
    return [int]$sw.ElapsedMilliseconds
}

# --- main -----------------------------------------------------------------
$watchdogOwns = Test-WatchdogOwns

if ($watchdogOwns) {
    # Primary owner is alive: observe only. Never start competing processes.
    $kUp = Test-Port $KernelPort
    $dUp = Test-Port $DashPort
    $last = Get-Content $LogFile -Tail 200 -ErrorAction SilentlyContinue |
        Select-String 'HEARTBEAT' | Select-Object -Last 1
    $stale = (-not $last) -or
        ($last.Line.Substring(1, 13) -lt (Get-Date).AddHours(-1).ToString('yyyy-MM-dd HH'))
    if ($stale) {
        $kms = Get-HttpMs 'http://127.0.0.1:7778/health'
        $dms = Get-HttpMs 'http://127.0.0.1:7779/dashboard'
        $kState = if ($kUp) { 'up' } else { 'DOWN' }
        $dState = if ($dUp) { 'up' } else { 'DOWN' }
        Write-Log ("HEARTBEAT watchdog=owns kernel={0} dashboard={1} http-k={2:n0}ms http-d={3:n0}ms" -f $kState, $dState, $kms, $dms)
    }
    # If a port is down while the watchdog is alive, the watchdog's own 30s
    # loop (with consecutive-failure + alive-vs-dead distinction) is the
    # correct healer. Do not race it from here.
    exit 0
}

# Watchdog not alive. Re-arm the owner first; only then last-resort revive.
Write-Log "watchdog NOT alive - attempting to re-arm HyperNexus-KernelWatchdog"
Start-ScheduledTask -TaskName 'HyperNexus-KernelWatchdog' -ErrorAction SilentlyContinue
Start-Sleep -Seconds 8

if (Test-WatchdogOwns) {
    Write-Log "watchdog re-armed; leaving services to it"
    exit 0
}

if (-not (Test-Port $KernelPort)) { Start-Kernel }
if (-not (Test-Port $DashPort))   { Start-Dashboard }

# Heartbeat at most once per hour when we had to act or both are up.
if ((Test-Port $KernelPort) -and (Test-Port $DashPort)) {
    $last = Get-Content $LogFile -Tail 200 -ErrorAction SilentlyContinue |
        Select-String 'HEARTBEAT' | Select-Object -Last 1
    if (-not $last -or $last.Line.Substring(1, 13) -lt (Get-Date).AddHours(-1).ToString('yyyy-MM-dd HH')) {
        $kms = Get-HttpMs 'http://127.0.0.1:7778/health'
        $dms = Get-HttpMs 'http://127.0.0.1:7779/dashboard'
        Write-Log ("HEARTBEAT watchdog=absent kernel=up dashboard=up http-k={0:n0}ms http-d={1:n0}ms" -f $kms, $dms)
    }
}
