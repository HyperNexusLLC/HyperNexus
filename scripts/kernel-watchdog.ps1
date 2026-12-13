# HyperNexus Kernel Watchdog
# PRIMARY owner of :7778 (kernel), :7779 (dashboard via _start_prod.bat), and
# :7781 (trace-arm). Scheduled task `HyperNexus-KernelWatchdog` (elevated).
# Usage: .\kernel-watchdog.ps1 [-KernelPath <path>] [-Port <port>]
#
# OWNERSHIP (2026-12-10 reconcile): `bin/hn-supervisor.ps1` (task
# `HyperNexus-Supervisor`) is a FALLBACK safety net only. It yields whenever
# a live `kernel-watchdog.ps1` process exists, so the two never race a revive.
# If you change a start recipe here, change the fallback copy there too.

param(
    [string]$KernelPath = "C:\Users\hyper\workspace\HyperNexus\bin\hypernexus.exe",
    [int]$Port = 7778,
    [int]$MaxRestartAttempts = 3,
    [int]$CheckIntervalSec = 30,
    [string]$WebhookUrl = "",
    [switch]$MonitorMCP
)

$ErrorActionPreference = 'SilentlyContinue'

# SINGLE-INSTANCE GUARD (added 2026-12-12, Bobbi): without this, every task
# repetition / supervisor fallback launch spawned another perpetual monitor
# loop; 540 instances accumulated over ~19h and saturated the machine.
# One watchdog only: if the mutex is held, this instance exits immediately.
$script:WatchdogMutex = New-Object System.Threading.Mutex($false, 'Global\HyperNexusKernelWatchdog')
if (-not $script:WatchdogMutex.WaitOne(0)) {
    exit 0
}


# Logging: this script's Write-Host history was previously DISCARDED (hidden
# window), which made the 2026-12-04 outage impossible to reconstruct.
# Start-Transcript does NOT work in hidden Windows PowerShell 5.1 sessions
# (fails silently) - shadow Write-Host instead: one wrapper captures everything.
$script:LogDir = "C:/Users/hyper/workspace/HyperNexus/.hypernexus/logs"
if (-not (Test-Path $script:LogDir)) { New-Item -ItemType Directory -Path $script:LogDir -Force | Out-Null }
$script:WatchdogLog = Join-Path $script:LogDir "kernel-watchdog.log"
if ((Test-Path $script:WatchdogLog) -and (Get-Item $script:WatchdogLog).Length -gt 5MB) {
	Move-Item $script:WatchdogLog "$script:WatchdogLog.old" -Force
}
function Write-Host {
	# NOTE: use the AUTOMATIC $args - a param named $Args is reserved and the
	# definition silently fails (2026-12-04).
	$line = ($args -join ' ')
	Microsoft.PowerShell.Utility\Write-Host $line
	try { Add-Content -Path $script:WatchdogLog -Value ("[" + (Get-Date -Format 'yyyy-MM-dd HH:mm:ss') + "] " + $line) } catch {}
}

function Send-Alert {
    param([string]$Message)
    if (-not $WebhookUrl) { return }
    try {
        $body = @{text = "[HyperNexus Watchdog] $Message"} | ConvertTo-Json
        Invoke-WebRequest -Uri $WebhookUrl -Method POST -Body $body -ContentType "application/json" -UseBasicParsing -TimeoutSec 5 | Out-Null
    } catch {}
}

function Test-KernelHealth {
    try {
        $response = Invoke-WebRequest -Uri "http://127.0.0.1:$Port/health" -UseBasicParsing -TimeoutSec 12
        $json = $response.Content | ConvertFrom-Json
        return $json.ok -eq $true
    } catch {
        return $false
    }
}

function Test-KernelAlive {
    # Liveness independent of HTTP latency: a kernel under memory pressure can
    # stall its request handlers (GC/scheduling) for several seconds while still
    # being alive and holding the port. That is NOT death and must not trigger a
    # restart (restarting a live kernel only adds memory churn). A real death is
    # the process being gone OR the port no longer bound.
    $portBound = [bool](netstat -ano | Select-String ":$Port .*LISTENING")
    if (-not $portBound) { return $false }
    $proc = Get-Process -Name "hypernexus" -ErrorAction SilentlyContinue
    return [bool]$proc
}

function Test-MCPHealth {
    # NOTE: Do NOT probe /api/agent/tool — it hangs on the 'echo' tool and
    # caused a false-failure restart loop (2026-10-16). Use /api/mcp/status,
    # a fast liveness endpoint, instead. Timeout is generous to tolerate
    # memory-pressure GC stalls rather than misread them as failure.
    try {
        $response = Invoke-WebRequest -Uri "http://127.0.0.1:$Port/api/mcp/status" -UseBasicParsing -TimeoutSec 12
        return $response.StatusCode -eq 200
    } catch {
        return $false
    }
}

function Start-Kernel {
    # Wait for the port to be free first — the kernel has a single-instance
    # guard that refuses to bind if the port is still live, which would make
    # this restart silently fail and loop.
    for ($i = 1; $i -le 8; $i++) {
        $portCheck = netstat -ano | Select-String ":$Port .*LISTENING"
        if (-not $portCheck) { break }
        Write-Host "[$(Get-Date -Format 'HH:mm:ss')] Port $Port still bound, waiting for release (${i}/8)..."
        Start-Sleep -Seconds 2
    }
    Write-Host "[$(Get-Date -Format 'HH:mm:ss')] Starting HyperNexus kernel..."
    # Redirect kernel stdout/stderr to a persistent log (2026-12-06): hidden
    # Start-Process with no redirect DISCARDED the kernel's startup prints -
    # including the loud '[systray] UNAVAILABLE' observability line that the
    # v1.0.90 fix added precisely because silent failures lie. Crash panics
    # and bind-refusal reasons were equally invisible.
    # -WorkingDirectory (2026-12-06): the kernel inherited the scheduled
    # task's default CWD (C:\WINDOWS\system32), silently misresolving EVERY
    # relative path - the first stderr capture showed crash fatals registering
    # at system32\.hypernexus\kernel-crash.log and memories importing from a
    # doubled HyperNexus\HyperNexus\.memdb segment. Anchor the kernel to the
    # repo root (derived from the binary's own location, so the script stays
    # movable). Kernel-side absolute-path hardening is TODO (defense in depth).
    $kproc = Start-Process -FilePath $KernelPath -ArgumentList "serve" -WindowStyle Hidden `
        -WorkingDirectory (Split-Path -Parent (Split-Path -Parent $KernelPath)) `
        -RedirectStandardOutput (Join-Path $script:LogDir "kernel-serve.log") `
        -RedirectStandardError (Join-Path $script:LogDir "kernel-serve.err.log") -PassThru
    # Throttle the kernel to BELOW-NORMAL priority (2026-12-09). WHY: root-caused the
    # long-standing kernel CPU/memory runaway to the memory-embedding worker
    # (memorystore.startEmbedWorker -> hugot FeatureExtractionPipeline -> GoMLX
    # transformer inference, plus SQLite FTS5). It legitimately saturates ~1.3 cores
    # for long stretches while indexing memories. Below-normal keeps the workstation
    # responsive while it works (per ops directive) instead of starving the UI.
    try { $kproc.PriorityClass = 'BelowNormal'; Write-Host "[$(Get-Date -Format 'HH:mm:ss')] Kernel PID $($kproc.Id) throttled to BelowNormal priority" } catch {}

    # Wait for port to actually bind (up to 15 seconds)
    for ($i = 1; $i -le 15; $i++) {
        Start-Sleep -Seconds 1
        if (Test-KernelHealth) {
            Write-Host "[$(Get-Date -Format 'HH:mm:ss')] Kernel started successfully (port $Port bound after ${i}s)"
            return $true
        }
    }
    Write-Host "[$(Get-Date -Format 'HH:mm:ss')] Kernel failed to bind port $Port after 15s"
    return $false
}

function Stop-Kernel {
    Write-Host "[$(Get-Date -Format 'HH:mm:ss')] Stopping kernel (clean shutdown first)..."
    # Clean shutdown via API so the systray icon is removed properly.
    # Force-kill leaves ghost tray icons.
    try {
        Invoke-WebRequest -Uri "http://127.0.0.1:$Port/api/shutdown" -Method POST -UseBasicParsing -TimeoutSec 5 | Out-Null
    } catch {}
    # Wait for the process to exit on its own (up to 10s)
    for ($i = 1; $i -le 10; $i++) {
        Start-Sleep -Seconds 1
        $proc = Get-Process -Name "hypernexus" -ErrorAction SilentlyContinue | Where-Object { $_.MainWindowTitle -ne '' -or $true }
        $portCheck = netstat -ano | Select-String ":$Port .*LISTENING"
        if (-not $portCheck) {
            Write-Host "[$(Get-Date -Format 'HH:mm:ss')] Kernel exited cleanly after ${i}s"
            return
        }
    }
    # Last resort: force kill only the 'serve' instance. Prefer the lock-file
    # PID (the serve process), else the port holder. Do NOT Stop-Process every
    # hypernexus — the 'mcp' stdio children are legitimate live client sessions.
    Write-Host "[$(Get-Date -Format 'HH:mm:ss')] Clean shutdown timed out, force-killing serve instance..."
    $lockPid = $null
    $lockFile = "C:\Users\hyper\.hypernexus\lock"
    if (Test-Path $lockFile) {
        try { $lockPid = (Get-Content $lockFile -Raw | ConvertFrom-Json).pid } catch {}
    }
    $holderPid = $null
    $portLine = netstat -ano | Select-String ":$Port .*LISTENING" | Select-Object -First 1
    if ($portLine) { $holderPid = [int](($portLine -split '\s+')[-1]) }
    $targets = @()
    if ($lockPid) { $targets += $lockPid }
    if ($holderPid -and $holderPid -ne $lockPid) { $targets += $holderPid }
    foreach ($t in $targets) {
        Stop-Process -Id $t -Force -ErrorAction SilentlyContinue
    }
    Start-Sleep -Seconds 2
}

# Main watchdog loop
# ── LLM Process Priority (keep inference from starving audio) ──────────────
# LLM inference processes (llama-server, ollama, LMS, etc.) run at BelowNormal
# so they never cause audio stutter or system unresponsiveness. This is
# re-enforced every watchdog cycle because new processes spawn at Normal.
$llmProcNames = @("llama-server", "ollama", "ollama-runner", "LMS", "lmstudio", "lmstudio-headless")
$llmExclude = @("mimo", "hypernexus-kernel", "hypernexus", "powershell", "pwsh", "cmd")
$llmPriority = 16384  # BelowNormal

function Set-LLMProcessPriorities {
    $n = 0
    foreach ($name in $llmProcNames) {
        $procs = Get-Process -Name $name -ErrorAction SilentlyContinue
        if (-not $procs) { continue }
        foreach ($p in $procs) {
            if ($llmExclude -contains $p.ProcessName) { continue }
            try {
                $null = & wmic process where "ProcessId=$($p.Id)" call setpriority $llmPriority 2>&1
                $n++
            } catch {}
        }
    }
    return $n
}

# ── Dashboard (Next.js :7779) health + restart ─────────────────────────────
# The dashboard is a core UI component; keep it alive like the kernel.
$script:WebDir = Join-Path (Split-Path (Split-Path $KernelPath -Parent) -Parent) "apps\web"

function Test-DashboardHealth {
    try {
        $r = Invoke-WebRequest -Uri "http://127.0.0.1:7779/" -UseBasicParsing -TimeoutSec 12
        if ($r.StatusCode -lt 200 -or $r.StatusCode -ge 500) { return $false }
        # DEEP check (added 2026-12-06): a served shell whose hashed build
        # assets 404 passes a status-only probe while EVERY page is broken in
        # the browser (observed live: 103/103 routes with console 404s while
        # this check reported healthy). Parse one hashed /_next/static ref out
        # of the live HTML and require it to actually load. Catches stale or
        # wrong-dir servers that answer 200 but cannot serve their own assets.
        $m = [regex]::Match($r.Content, '/_next/static/[^"''\s>]+\.(?:css|js)')
        if (-not $m.Success) { return $false }
        try {
            $a = Invoke-WebRequest -Uri ("http://127.0.0.1:7779" + $m.Value) -UseBasicParsing -TimeoutSec 12
            return $a.StatusCode -ge 200 -and $a.StatusCode -lt 300
        } catch { return $false }
    } catch { return $false }
}

function Start-Dashboard {
    $bat = Join-Path $WebDir "_start_prod.bat"
    if (-not (Test-Path $bat)) { Write-Host "[dashboard] start script missing: $bat"; return $false }
	# Free the port first: a WEDGED dashboard (accepts TCP, hangs HTTP) keeps
	# :7779 bound and every restart hits EADDRINUSE - the wedged instance then
	# survives forever because nothing ever stops it (2026-12-04 outage root
	# cause: hours of silent restart failures). The stale-build check only
	# catches OLD processes; a fresh-but-wedged one is caught by health, not by
	# age, so clear the port holder here.
	$conn = Get-NetTCPConnection -LocalPort 7779 -State Listen -ErrorAction SilentlyContinue | Select-Object -First 1
	if ($conn) {
		Write-Host "[$(Get-Date -Format 'HH:mm:ss')] Port 7779 held by PID $($conn.OwningProcess) - stopping it before restart..."
		Stop-Process -Id $conn.OwningProcess -Force -ErrorAction SilentlyContinue
		Start-Sleep -Seconds 2
	}
    Write-Host "[$(Get-Date -Format 'HH:mm:ss')] Starting dashboard (:7779)..."
    Start-Process -FilePath "cmd.exe" -ArgumentList "/c", "_start_prod.bat" -WorkingDirectory $WebDir -WindowStyle Hidden
    # 60s (was 15s): Next.js cold start/compile can exceed 15s, and the old tight
    # window made the watchdog declare failure and restart mid-boot (restart loop
    # observed 2026-12-09 17:55-18:01: 5x 'failed to respond after 15s'). Give the
    # dashboard real headroom to finish compiling before declaring it dead.
    for ($i = 1; $i -le 60; $i++) {
        Start-Sleep -Seconds 1
        if (Test-DashboardHealth) {
            Write-Host "[$(Get-Date -Format 'HH:mm:ss')] Dashboard started (after ${i}s)"
            return $true
        }
    }
    Write-Host "[$(Get-Date -Format 'HH:mm:ss')] Dashboard failed to respond after 60s"
    return $false
}

# Stale-build detection: a dashboard process that started BEFORE the deployed
# build's server.js was written is serving an old build (route fixes never
# reach it - observed live 2026-12-01: an 8-day-old process kept serving a
# build whose middleware redirected 57 routes). This task runs at Highest, so
# it can stop such a process and restart from the current build.
function Get-DashboardPortOwner {
    $conn = Get-NetTCPConnection -LocalPort 7779 -State Listen -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($conn) { return Get-Process -Id $conn.OwningProcess -ErrorAction SilentlyContinue }
    return $null
}

function Test-DashboardStale {
    $p = Get-DashboardPortOwner
    if (-not $p -or -not $p.StartTime) { return $false }
    $serverJs = Join-Path $WebDir ".next-build\standalone\apps\web\server.js"
    if (-not (Test-Path $serverJs)) {
        # The deployed build is gone (mid-rebuild or interrupted build) while
        # something still serves the port: it holds the now-orphaned build
        # directory open and blocks rebuilds with EBUSY - stop it.
        return $true
    }
    return $p.StartTime -lt (Get-Item $serverJs).LastWriteTime
}

function Restart-StaleDashboard {
    $owner = Get-DashboardPortOwner
    if ($owner) {
        Write-Host "[$(Get-Date -Format 'HH:mm:ss')] Dashboard process $($owner.Id) (started $($owner.StartTime)) predates current build - restarting..."
        Stop-Process -Id $owner.Id -Force -ErrorAction SilentlyContinue
        Start-Sleep -Seconds 2
    }
    Start-Dashboard | Out-Null
}

Write-Host "[$(Get-Date -Format 'HH:mm:ss')] HyperNexus Kernel Watchdog started (port=$Port, interval=${CheckIntervalSec}s, mcp=$MonitorMCP)"

$consecutiveFailures = 0
$mcpFailures = 0

while ($true) {
    if (Test-KernelHealth) {
        if ($consecutiveFailures -gt 0) {
            Write-Host "[$(Get-Date -Format 'HH:mm:ss')] Kernel recovered after $consecutiveFailures failures"
        }
        $consecutiveFailures = 0

        # Optional MCP health check
        if ($MonitorMCP) {
            if (Test-MCPHealth) {
                $mcpFailures = 0
            } else {
                $mcpFailures++
                Write-Host "[$(Get-Date -Format 'HH:mm:ss')] MCP health check FAILED ($mcpFailures)"
                if ($mcpFailures -ge 3) {
                    if (Test-KernelAlive) {
                        Write-Host "[$(Get-Date -Format 'HH:mm:ss')] MCP slow but kernel alive - likely memory pressure. Not restarting."
                        $mcpFailures = 0
                    } else {
                        Write-Host "[$(Get-Date -Format 'HH:mm:ss')] MCP unhealthy and kernel not alive, restarting kernel..."
                        Send-Alert "MCP tools unresponsive. Restarting kernel..."
                        Stop-Kernel
                        if (Start-Kernel) { $mcpFailures = 0; $consecutiveFailures = 0 }
                    }
                }
            }
        }
    } else {
        # HTTP probe failed. Distinguish a live-but-stalled kernel (memory
        # pressure) from a real death before deciding to restart.
        if (Test-KernelAlive) {
            Write-Host "[$(Get-Date -Format 'HH:mm:ss')] Kernel alive (port bound) but HTTP slow - likely memory pressure. Not restarting."
            $consecutiveFailures = 0
        } else {
            $consecutiveFailures++
            Write-Host "[$(Get-Date -Format 'HH:mm:ss')] Kernel health check FAILED (attempt $consecutiveFailures/$MaxRestartAttempts)"
            if ($consecutiveFailures -ge $MaxRestartAttempts) {
                Write-Host "[$(Get-Date -Format 'HH:mm:ss')] Max failures reached. Restarting kernel..."
                Send-Alert "Kernel DOWN after $MaxRestartAttempts failures. Restarting..."
                Stop-Kernel
                if (Start-Kernel) {
                    $consecutiveFailures = 0
                    Send-Alert "Kernel restarted successfully."
                } else {
                    Write-Host "[$(Get-Date -Format 'HH:mm:ss')] Restart failed. Will retry in ${CheckIntervalSec}s"
                }
            }
        }
    }
    # Keep LLM inference processes at BelowNormal so they never starve audio.
    $null = Set-LLMProcessPriorities
function Test-TraceArmHealth {
    # Any HTTP response means alive (the endpoint answers with a JSON body,
    # possibly empty chains). Timeout/refusal means down.
    try {
        Invoke-WebRequest -Uri "http://127.0.0.1:7781/api/traces" -UseBasicParsing -TimeoutSec 8 | Out-Null
        return $true
    } catch { return $false }
}

function Start-TraceArm {
    $root = Split-Path $script:WebDir -Parent
    $script = Join-Path (Split-Path $root -Parent) "scripts/trace-arm.cjs"
    if (-not (Test-Path $script)) { Write-Host "[trace-arm] missing: $script"; return $false }
    Write-Host "[$(Get-Date -Format 'HH:mm:ss')] Starting trace-arm (:7781)..."
    Start-Process -FilePath "node" -ArgumentList "scripts/trace-arm.cjs" -WorkingDirectory (Split-Path $root -Parent) -WindowStyle Hidden
    Start-Sleep -Seconds 3
    if (Test-TraceArmHealth) { Write-Host "[$(Get-Date -Format 'HH:mm:ss')] trace-arm started"; return $true }
    Write-Host "[$(Get-Date -Format 'HH:mm:ss')] trace-arm did not respond after start"
    return $false
}

    # Keep the dashboard (Next.js :7779) alive AND on the current build.
    if (Test-DashboardStale) {
        Restart-StaleDashboard
    } elseif (-not (Test-DashboardHealth)) {
        # Confirm before restarting: a build merge-back window can briefly
        # serve HTML whose new hashed assets are not copied over yet
        # (2026-12-06) - a single probe would kill a server that is seconds
        # away from healthy and could restart-loop during builds.
        Start-Sleep -Seconds 8
        if (-not (Test-DashboardHealth)) {
            Write-Host "[$(Get-Date -Format 'HH:mm:ss')] Dashboard unhealthy (shell or build assets failing), restarting..."
            Start-Dashboard | Out-Null
        }
    }
    # Keep the demo trace-arm (:7781, read-only chain collector) alive too.
    if (-not (Test-TraceArmHealth)) {
        Write-Host "[$(Get-Date -Format 'HH:mm:ss')] trace-arm down, restarting..."
        Start-TraceArm | Out-Null
    }
    # Heartbeat ~hourly so a quiet healthy loop is visible in the log. Without
    # this, hours of silence looked like the watchdog had died (and tempted
    # the fallback supervisor to start competing processes). Timestamp-based
    # (not wall-clock minute 0) so a drifting 30s loop cannot miss or double-fire.
    if (-not $script:lastHeartbeat -or ((Get-Date) - $script:lastHeartbeat).TotalMinutes -ge 55) {
        $script:lastHeartbeat = Get-Date
        Write-Host "[$(Get-Date -Format 'HH:mm:ss')] HEARTBEAT kernel=up (quiet loop alive)"
    }
    Start-Sleep -Seconds $CheckIntervalSec
}
