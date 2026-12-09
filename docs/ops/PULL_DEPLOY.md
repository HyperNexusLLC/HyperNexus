# Pull-Based Deploy & Rollback Drill — Runbook

> Status: **ready to install** (2026-12-06). This is the CONSENSUS-2026-12-06
> Phase-1 deliverable: a deploy path that does **not** depend on SSH from the
> ops workstation (port 22 to 5.161.250.43 has been filtered since 2026-12-06;
> the host serves HTTPS normally). Push-based `scripts/ci-deploy-hetzner.sh`
> still exists and works whenever SSH is open, but pull-based is canonical.

## How it works

```
every 10m (systemd timer)
  └─ pull-deploy.sh
       1. flock (single instance)        5. build natively (nice 10)
       2. baseline health of live svc    6. systemctl restart services
       3. git fetch + ff-only merge      7. health gate (4 endpoints, 8 probes)
       4. snapshot current artifacts     8. FAIL? restore snapshot + restart
                                              + re-verify -> exit 5 (recovered)
                                              or exit 6 (ROLLBACK FAILED)
```

- **Build runs on the server** — Next.js standalone builds are platform-specific
  (ops skill rule: always build on the target OS).
- **Rollback is artifact-snapshot-based** — restoring the previous binary +
  standalone tree needs no rebuild, so rollback can succeed even when the new
  build is what broke.
- **Exit codes carry meaning** (see the header of `pull-deploy.sh`): 5 = new
  build rejected, old one serving; 6 = neither serves — human eyes immediately.

## Install (the one owner/server-gated step)

On the server (paths default to `/opt/tormentnexus`, matching the live clone
used by `ci-deploy-hetzner.sh` — override with env if the clone moved):

```bash
cd /opt/tormentnexus && git pull --ff-only   # or clone fresh from GitHub
scripts/deploy/pull-deploy.sh --check        # validate config + health, no changes
# Fix anything --check flags (artifact paths come from:
#   systemctl cat hypernexus-kernel hypernexus-dashboard )
cp scripts/deploy/hypernexus-deploy.service scripts/deploy/hypernexus-deploy.timer /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now hypernexus-deploy.timer
systemctl start hypernexus-deploy.service    # first deploy immediately
systemctl status hypernexus-deploy.timer
```

Set `ARTIFACTS` in the unit to the real kernel binary + dashboard standalone
dir. Without it, rollback still resets the git tree, but cannot restore the
built binaries — so treat it as required config.

## Rollback drill — do this before trusting it

**Sim drill (safe anywhere, no services touched):**

```bash
scripts/deploy/rollback-drill.sh
```

Asserts three scenarios: clean deploy (exit 0), build failure (exit 4), health
failure with rollback recovery (exit 5). All three must PASS.

**Live drill (owner-run, real restarts):**

```bash
scripts/deploy/rollback-drill.sh --live
```

Deploys the current upstream ref for real, then re-runs expecting the clean
no-op path. Watch `journalctl -u hypernexus-deploy -f` during it.

**Break-glass manual rollback** (if a deploy ever exits 6):

```bash
systemctl stop hypernexus-deploy.timer
cat /var/lib/hypernexus-deploy/last-good-ref   # ref to restore
cd /opt/tormentnexus && git reset --hard <that-ref>
cp -a /var/lib/hypernexus-deploy/snap-*/… <artifact paths>
systemctl restart hypernexus-kernel hypernexus-dashboard
curl -sk https://hypernexus.site/api/go/health
```

## Health gate (canonical 4 — ops skill)

| Endpoint | Meaning |
|---|---|
| `https://hypernexus.site/api/go/health` | Go kernel |
| `https://hypernexus.site/trpc/mcp.getStatus` | tRPC layer |
| `https://hypernexus.site/dashboard` | Next.js |
| `https://hypernexus.site/api/go/api/mcp/status` | API proxy |

8 probes × 2s tolerates restart/merge-back windows (the same double-probe
discipline as the local watchdog's deep health check).

## Why not just fix SSH?

Do that too (Hetzner Cloud Console can clear a firewall/fail2ban block on port
22). But the consensus position stands: a deploy path that dies when one
workstation's network path is filtered is not a deploy path. The server pulls;
any machine can push to GitHub; the timer does the rest.

## Relationship to existing scripts

- `scripts/ci-deploy-hetzner.sh` — push-based (scp+ssh). Keep for emergencies
  while SSH is open; not canonical.
- `scripts/deploy-hetzner.sh` — legacy TormentNexus-era helper (ollama install +
  `hypernexus-new.exe` swap). Superseded; left in place (nondestructive policy).
- `scripts/archive/2026-11/deploy-*.sh` — archived one-offs; do not resurrect.
