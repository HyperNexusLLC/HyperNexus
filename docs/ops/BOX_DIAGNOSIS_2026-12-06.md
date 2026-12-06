# Box Diagnosis — 2026-12-06 (consensus Phase 1, local workstation)

Probes run 2026-12-06 ~14:40–14:50 local. Every statement below is from a tool
result this session; nothing inferred.

## Verdict

The workstation is **healthy**. The two overnight "memory pressure" scares were
**transient working-set spikes**, not chronic starvation — so Gemini's
"add swap / resource starvation" hypothesis is **moot** (evidence below). The
open mysteries are narrow: watchdog instance churn, and the stderr log that
won't appear until the next kernel restart.

## Resources (measured)

| Resource | Reading | Verdict |
|---|---|---|
| Disk C: | 3.7 T total, **1.1 T free** (71% used) | healthy |
| RAM | 95.9 G total, **41 G free** | healthy now |
| Pagefile | 16 G allocated, **peak use 1.4 G** | swap untouched → swap is not the bottleneck |

Top working sets at probe time: Memory Compression 5.9 G, Everything (indexer)
4.2 G, Tabby 1.6 + 1.0 G, vmmemWSL 1.6 G, node 588 M. The pressure events
coincide with heavyweight local apps, not the kernel's own footprint.

**Throttle policy (directive):** heavyweight build/deploy processes run
below-normal priority — the pull-deploy kit builds at `Nice=10`, and local
builds should be launched with `start /low` or `nice` where the shell allows.
User-owned apps (Everything, Tabby, WSL) are left alone.

## Watchdog log (`.hypernexus/logs/kernel-watchdog.log`, 247 lines)

1. **Memory-pressure events — watchdog behaved correctly twice:**
   - `[2026-12-05 20:10:46] Kernel alive (port bound) but HTTP slow - likely memory pressure. Not restarting.`
   - `[2026-12-06 05:30:53] Kernel alive (port bound) but HTTP slow - likely memory pressure. Not restarting.`
   Declining to restart during slow-HTTP is the right call (a restart under
   pressure makes things worse).
2. **Restart loop 12:38–12:41 (today) — the outage recovery in action:**
   `Dashboard failed to respond after 15s` → `Dashboard unhealthy (shell or
   build assets failing), restarting...` ×2 cycles → recovered
   `[12:41:51] Dashboard started (after 1s)`. This is the deep asset health
   check correctly rejecting the broken build (200-HTML-with-404-assets); it
   settled once a good build landed. Working as designed.
3. **Instance churn — still open:** `HyperNexus Kernel Watchdog started` at
   `[11:42:43]` and again at `[11:59:56]` (two starts 17 min apart). Why the
   first instance exited is not in the log. Next step when it recurs: capture
   `Get-ScheduledTaskInfo -TaskName HyperNexus-KernelWatchdog` LastTaskResult +
   the task's own event-log entries.

## Kernel observability fix — VERIFIED ACTIVE (2026-12-06 evening)

Correcting the earlier note: the stderr-redirect activates at the next
**watchdog task restart** (PowerShell loads the .ps1 at task start), not at the
next kernel restart. Executed and verified: `Stop-ScheduledTask` +
`Start-ScheduledTask` on `HyperNexus-KernelWatchdog`, then one clean kernel
bounce — `kernel-serve.log` (950 B) + `kernel-serve.err.log` (628 B) now exist,
stamped 18:29–18:30. The pipes work: stdout shows ProjectDB/CatalogSync/
SessionImport import lines; stderr shows CrashCapture registration, license
state, stale-lock self-heal and the listen banner. **Systray**: no `[systray]`
lines in the capture = clean init (the loud `UNAVAILABLE` line would appear on
failure).

### Two path bugs the new logs exposed immediately (root cause found)

1. `[CrashCapture] kernel fatals -> C:\WINDOWS\system32\.hypernexus\kernel-crash.log`
2. `[ProjectDB] Imported 1 memories from ...\HyperNexus\HyperNexus\.memdb`
   (doubled segment)

Root cause: the watchdog's `Start-Process` sets no `-WorkingDirectory`, so the
kernel inherits the scheduled task's default CWD (`system32`) and every
RELATIVE path resolves wrong. Fix applied to `scripts/kernel-watchdog.ps1`
(`-WorkingDirectory` = repo root derived from `$KernelPath`); kernel-side
absolute-path hardening queued as a TODO (defense in depth).

## Services at probe time

| Service | State |
|---|---|
| Go kernel `:7778` | `ok`, `hypernexus-go` v1.0.95, uptime 85,299 s |
| Dashboard `:7779` | HTTP 200 |
| **Trace arm `:7781`** | **IDENTIFIED** — `scripts/trace-arm.cjs` ("per-session causal chains over the fleet's event sources"), read-only collector supervised by the watchdog. Route = `/api/traces` (the watchdog's own keepalive calls it). Verified: HTTP 200, `{"success":true,"data":{"chains":[{"session":"unattributed","count":5241},{"session":"methodical-test","count":1}]}}`. The earlier "identity/routes unknown" open item is **closed**; note the earlier 404s were just wrong probe paths (`/health`, `/status`), not breakage. |

## Actions folded into the standing queue

1. After the next kernel restart: confirm `kernel-serve.err.log` exists.
2. Watchdog churn: capture `LastTaskResult` on the next unexpected instance exit.
3. Trace arm: its chain store reads "unattributed" (5,241 chains) — session
   attribution is the next quality step (ties into the replay/proof surface).
