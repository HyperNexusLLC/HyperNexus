# HyperNexus service supervisor — health-checks the kernel (7778) and the
# dashboard (7779) and revives whichever is dead. Designed to run as the
# scheduled task `HyperNexus-Supervisor` every 2 minutes AND at logon.
#
# WHY THIS EXISTS (2026-02-08): both services were dying silently and staying
# dead for hours. Root causes, in order of impact:
#   1. Nothing revived them after a crash or a swap. restart-kernel.ps1's
#      Start-Process launched the kernel but no loop watched it afterward.
#   2. Start-Process from an agent/tool-call context is unreliable on
#      Windows (observed failing silently twice), so one-shot restarts
#      sometimes never took effect at all.
#   3. Kernel binary swaps (bin/swap-kernel.ps1) replace the binary; if the
#      restart half doesn't stick the box runs without a kernel until a
#      human or another agent notices — observed a 5-hour gap (zombie PID
#      from 12:00, live kernel only from 17:50).
#
# This script is idempotent and safe to run concurrently: it only ACTS when
# a port is down, and it never kills a healthy listener.
#
# Logging: appends one line per action to logs/supervisor.log (and mirrors to
# the scheduled-task-visible output). Log growth is bounded by log rotation
# in the task's weekly trigger (kept simple: truncate at 5 MB here).

$ErrorActionPreference = 'SilentlyContinue'

$Root     = 'C:\Users\hyper\workspace\HyperNexus'
$Kernel   = Join-Path $Root 'bin\hypernexus.exe'
$NodeExe  = 'C:\Users\hyper\AppData\Local\node22\node.exe'
$DevMjs   = Join-Path $Root 'apps\web\scripts\dev.mjs'
$LogDir   = Join-Path $Root 'logs'
$LogFile  = Join-Path $LogDir 'supervisor.log'
$KernelPort = 7778
$DashPort   = 7779

function Write-Log([string]$Message) {
    $line = "[{0}] {1}" -f (Get-Date -Format 'yyyy-MM-dd HH:mm:ss'), $Message
    Add-Content -Path $LogFile -Value $line
    # Bound the log (the supervisor runs ~720x/day).
    if ((Get-Item $LogFile -ErrorAction SilentlyContinue).Length -gt 5MB) {
        Set-Content -Path $LogFile -Value "$line  (log rotated)"
    }
}

function Test-Port([int]$Port) {
    # A TCP connect to the port is the only truth that matters: it proves a
    # process is LISTENING and accepting (not just a zombie holding state).
    try {
        $client = New-Object System.Net.Sockets.TcpClient
        $iar = $client.BeginConnect('127.0.0.1', $Port, $null, $null)
        $ok = $iar.AsyncWaitHandle.WaitOne(800)
        if ($ok -and $client.Connected) { $client.Close(); return $true }
        $client.Close()
        return $false
    } catch { return $false }
}

function Start-Kernel {
    Write-Log "kernel:7778 DOWN - reviving $Kernel"
    $env:HYPERNEXUS_WORKSPACE_ROOT = $Root
    # cmd /c start detaches from this task's process tree so the kernel
    # survives the supervisor's own exit (the lesson from 2026-02-08: plain
    # Start-Process from transient contexts is unreliable; the redirection
    # gives the child valid stdout handles so it can't die on EPIPE).
    $cmd = 'start "" /belownormal "' + $Kernel + '" serve > "' + (Join-Path $LogDir 'kernel-serve.log') + '" 2>&1'
    Start-Process -FilePath 'cmd.exe' -ArgumentList '/c', $cmd -WindowStyle Hidden -WorkingDirectory $Root
}

function Start-Dashboard {
    Write-Log "dashboard:7779 DOWN - reviving dev.mjs"
    $cmd = 'start "" /belownormal "' + $NodeExe + '" "' + $DevMjs + '" --port ' + $DashPort + ' > "' + (Join-Path $LogDir 'dashboard-serve.log') + '" 2>&1'
    Start-Process -FilePath 'cmd.exe' -ArgumentList '/c', $cmd -WindowStyle Hidden -WorkingDirectory $Root
}

# --- main -----------------------------------------------------------------
if (-not (Test-Port $KernelPort)) { Start-Kernel } 
if (-not (Test-Port $DashPort))   { Start-Dashboard }

function Get-HttpMs([string]$Url) {
    # Latency SAMPLE only (telemetry), never a revive gate: on this machine a
    # cold Next.js compile legitimately takes 60-90s of silence on a bound
    # socket (2026-12-09: two instances looked 'wedged' and were then probed
    # at 200 in 2.9s once the compile finished). TCP-bound = alive is the
    # correct revive gate; HTTP latency is logged so slow compiles are
    # visible instead of mysterious. 15s cap keeps the task tick bounded.
    $sw = [Diagnostics.Stopwatch]::StartNew()
    try { Invoke-WebRequest -Uri $Url -UseBasicParsing -TimeoutSec 15 | Out-Null } catch {}
    $sw.Stop()
    return [int]$sw.ElapsedMilliseconds
}

# Quiet when healthy (a log line per 2-minute tick would drown the file).
if ((Test-Port $KernelPort) -and (Test-Port $DashPort)) {
    # Heartbeat at most once per hour so the log proves the loop is alive.
    $last = Get-Content $LogFile -Tail 200 -ErrorAction SilentlyContinue |
        Select-String 'HEARTBEAT' | Select-Object -Last 1
    if (-not $last -or $last.Line.Substring(1, 13) -lt (Get-Date).AddHours(-1).ToString('yyyy-MM-dd HH')) {
        $kms = Get-HttpMs 'http://127.0.0.1:7778/health'
        $dms = Get-HttpMs 'http://127.0.0.1:7779/dashboard'
        Write-Log ("HEARTBEAT kernel=up dashboard=up http-k={0:n0}ms http-d={1:n0}ms" -f $kms, $dms)
    }
}
