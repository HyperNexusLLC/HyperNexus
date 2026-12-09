# DEPLOY.md — HyperNexus Deployment Guide

## Quick Start (Local Development)

### Prerequisites

- Go 1.25+
- Node.js 20+
- pnpm 10+
- Edge browser (for CDP automation)

### 1. Clone Repository

```bash
git clone https://gitlab.com/HyperNexusLLC/HyperNexus.git
cd HyperNexus
```

### 2. Install Dependencies

```bash
pnpm install
```

### 3. Build Go Backend

# TormentNexus Deployment Instructions

_This document contains the latest deployment instructions for the TormentNexus Universal AI Dashboard and Cognitive Control Plane (TormentNexus)._

## Prerequisites

1.  **Node.js**: >= 24.x (For maximum runtime compatibility)
2.  **pnpm**: Recommended package manager (`npm install -g pnpm@10.28`)
3.  **Go**: >= 1.23 (For the Go control plane sidecar)
4.  **Git**: For submodule fetching and version control.

## Initial Setup

1.  **Clone the Repository**:
    ```bash
    git clone https://github.com/NexusSoftMDMA/TormentNexus.git
    cd tormentnexus
    ```

2.  **Initialize Submodules**:
    ```bash
    git submodule update --init --recursive
    ```

3.  **Install Dependencies**:
    ```bash
    pnpm install
    ```
    *Note: If you are running Node 24, you must rebuild `better-sqlite3` bindings post-install:*
    ```bash
    pnpm rebuild better-sqlite3
    ```

4.  **Environment Variables**:
    Copy `.env.example` to `.env` and fill in the required API keys (OpenAI, Anthropic, Gemini, etc.).
    ```bash
    cp .env.example .env
    ```

## Running the Platform

TormentNexus is designed as a long-running service that manages PC memory, CPU, disk, and bandwidth usage.

### Standard Build & Run (Production/Development)

To run the TypeScript monorepo and its dashboard in one shot:
```bash
pnpm run build
pnpm run start
```
This will compile all TypeScript packages, build the web assets, and launch the primary Node.js CLI orchestrator alongside the web dashboard.

### Windows Startup Script

Use the provided startup batch file:
```powershell
.\start.bat
```
`start.bat` defaults to `pnpm run build:workspace` (skipping extension-only build stages for a much faster boot). It also triggers a native-runtime preflight to verify SQLite and Electron bindings.

**Startup Overrides**:
- **Bypass Install**: `set TORMENTNEXUS_SKIP_INSTALL=1`
- **Bypass Build**: `set TORMENTNEXUS_SKIP_BUILD=1`
- **Force Full Monorepo Build**: `set TORMENTNEXUS_FULL_BUILD=1`
- **Bypass Native Preflight**: `set TORMENTNEXUS_SKIP_NATIVE_PREFLIGHT=1`

### Linux/macOS Startup Script

```bash
./start.sh
```

### Start Electron Maestro Separately

Maestro is launched independently from the main control plane:
```bash
pnpm -C apps/maestro start
```

---

## Go Sidecar Kernel

### High-Performance Native Tools
TormentNexus includes native Go implementations for core development tools. Ensure these are in your PATH for maximum performance:
- **Ripgrep (rg)**: Required for high-speed regex search.
- **Anyquery**: SQL interface to various data sources.
- **Supervisor Monitor**: Background watchdog for session inactivity.

To build and run the Go control plane sidecar alongside the main TS engine:
```bash
cd go
# Version-stamped kernel build (single version source: repo-root VERSION file)
go build -ldflags "-s -w -X gitlab.com/HyperNexusLLC/HyperNexus/internal/buildinfo.Version=$(cat ../VERSION)" -buildvcs=false -o ../bin/hypernexus-new.exe ./cmd/nexus
go build -o ../bin/hypernexus-cloud ./cmd/cloud
```

Or on Windows simply run `build.bat` (reads `VERSION`, stamps the kernel, writes `bin/hypernexus.exe`).

### 3b. Start Dashboard

```bash
cd apps/web
node node_modules/next/dist/bin/next start -p 7779   # production, after `npx next build`
```

Current ops notes (2026-12-08, v1.0.108; supersedes the 2026-11-16 notes below the fold):

- **Remote state (changed since 2026-11-16):** GitLab (`gitlab.com/HyperNexusLLC/HyperNexus`) is **LFS-storage-quota blocked** and rejects pushes; GitHub (`github.com/HyperNexusLLC/HyperNexus`) is the working shipping remote this era — every v1.0.104→v1.0.108 release landed there. The old "authoritative upstream" designation is left to the owner to re-state; until then ship to GitHub and keep GitLab attempts in the log.
- **Kernel swap (corrected procedure — the documented `-Start` flag is unreliable):** build with `node scripts/sync-versions.mjs` FIRST (regenerates `winresources.syso`; skipping it makes the EXE lie about its commit hash), then `go build -o ../bin/hypernexus-new.exe ./cmd/nexus` (from `go/`; `go build ./...` fails on unrelated wails/go.sum noise — pre-existing), then `powershell -File bin/swap-kernel.ps1 -Staged bin\hypernexus-new.exe`, then **`powershell -File bin/restart-kernel.ps1`** — swap-kernel replaces the binary but does NOT reliably relaunch (its `-Start`/watchdog paths have been observed to print a PID that dies instantly). The staging name `bin/hypernexus-staging.exe` also works; the script's default is `hypernexus-new.exe`.
- **Kernel boot profile:** after restart the kernel takes **60–90s to bind :7778**. Probes in that window return empty/000 — that is startup latency, not a crash. Check `tasklist` (a healthy boot shows `hypernexus.exe` growing toward ~240 MB) before concluding dead.
- **Latency/honesty state (v1.0.107+):** config reads are pure-SELECT (`ensureConfigSchema` one-time init) — `/api/billing/status` went 13.5s→30s-timeouts→~3s. The local billing preview reports explicit unknown + `source: local-preview-unverified`; it never fabricates subscription state (pinned by `go/internal/httpapi/billing_honesty_test.go`). Semantic search: warm ~2.1s, no reload penalty after idle (`vecCacheTTL` 5min safety net).
- **Deploy kit (pull-based; SSH to Hetzner is port-22-filtered, HTTPS healthy):** `scripts/deploy/pull-deploy.sh`, `rollback-drill.sh`, `hypernexus-deploy.service`, `hypernexus-deploy.timer`, runbook `docs/ops/PULL_DEPLOY.md`. Install on the server = the 3-minute console sequence in the runbook.
- **`pnpm` hygiene:** if `pnpm install` cannot parse the lockfile, the file has racing-lane merge artifacts (duplicate importer keys, mid-literal splices, null debris). Repair recipe: backup → `YAML.parseDocument(src, { uniqueKeys: false })` → `YAML.stringify(doc.toJS())` (emitting from the resolved value drops duplicate keys — emitting from the AST keeps them) → hand-verify workspace-link entries against manifests → plain `pnpm install`. `npx vitest` has a machine-level resolution quirk (phantom `workspace\vitest\vitest.mjs`); use `node node_modules/vitest/vitest.mjs run <path>` or `pnpm exec vitest`.

Current ops notes (2026-11-16, v1.0.84; SUPERSEDED by the 2026-12-08 block above; retained for history):

- **Authoritative upstream: GitLab** (`gitlab.com/HyperNexusLLC/HyperNexus`, `main` kept 0/0). All lanes commit and push there; it is the single source of truth for what is shipped. The GitHub remote is a non-authoritative mirror that has diverged (52 ahead / 382 behind at last fetch) pending the owner's secret-blob unblock/rewrite decision — do not merge it, force-push to it, or treat its state as shipped until the owner rules. This designation answers the "repository divergence" criticism from the three-lane roast: one upstream, named, with the other explicitly quarantined.
- The live :7778 kernel is the repo build `bin/hypernexus.exe serve` (v1.0.84). The `HyperNexus-KernelWatchdog` scheduled task is **Running**: it health-checks `:7778` every 30s (stall-aware), restarts the dashboard if `:7779` dies, and pins LLM processes BelowNormal.
- **Kernel swap (sanctioned path)**: build to `bin/hypernexus-staging.exe`, then `powershell -File bin/swap-kernel.ps1 -Staged bin\hypernexus-staging.exe -Version <VERSION> -Start`. It takes an exclusive lock, requests graceful `/api/shutdown`, verifies all hypernexus processes are gone, size-verifies the copy, and starts the new kernel. It **does** stop sibling MCP stdio children — expect agent sessions on the stdio bridge to need reconnecting; the `:7779` dashboard survives (verify after every swap anyway). This is the procedure used for the v1.0.84 tool-search ranking deploy.
- **Dashboard rebuild (`apps/web`)**: `npm run build` cleans `.next-build\standalone` and fails with `EBUSY` while the watchdog-spawned (elevated) dashboard serves from it. From a non-elevated shell you cannot stop that process. Owner procedure, elevated PowerShell: stop the `:7779` listener PID (`netstat -ano | Select-String ':7779 .*LISTENING'`), run `npm run build`, then let the watchdog restart `:7779` (or start `apps/web/_start_prod.bat`). Verify `GET :7778/health` and `:7779/dashboard` 200.
- Legacy note (2026-11-13, v1.0.64, historical): exact-PID WMI swaps with a QUOTed `set "HYPERNEXUS_WORKSPACE_ROOT=..."` (unquoted `set VAR=value &&` bakes a trailing space into the root and breaks facts/add with a mkdir 503); never kill pre-existing hypernexus processes owned by other sessions without coordination.
- Set heavyweight processes (kernel, llama-server, large node) to BelowNormal priority: `scripts/set-llm-priority.ps1` plus a manual sweep after every start/swap.
- If system Git for Windows fails with `BUG (fork bomb)`, its `mingw64/bin` is damaged — reinstall Git, or use GitHub Desktop's bundled git (`%LOCALAPPDATA%/GitHubDesktop/app-*/resources/app/git/ucrt64/bin/git.exe`).
- System tray ships with the repo kernel (`go/internal/systray`): version/status header, log lines, Open Dashboard (:7779), Open Kernel API Index (:7778), log window, autostart toggle, Exit All (confirm dialog, full-suite shutdown).

### 4. Start Services


go run ./cmd/tormentnexus serve
```
Alternatively, build the binary:
```bash
ssh root@hypernexus.site
```

### 2. Create Service User

```bash
useradd -m -s /bin/bash hypernexus
mkdir -p /opt/hypernexus
chown hypernexus:hypernexus /opt/hypernexus
```

### 3. Upload Binaries

```bash
# From local machine
scp bin/hypernexus-linux-amd64 root@hypernexus.site:/opt/hypernexus/bin/hypernexus
scp bin/hypernexus-cloud-linux-amd64 root@hypernexus.site:/opt/hypernexus/bin/hypernexus-cloud
```

### 4. Create systemd Services

```bash
# /etc/systemd/system/hypernexus.service
[Unit]
Description=HyperNexus AI Agent
After=network.target

[Service]
Type=simple
User=hypernexus
WorkingDirectory=/opt/hypernexus
ExecStart=/opt/hypernexus/bin/hypernexus -port 7778
Restart=always
RestartSec=10

[Install]
WantedBy=multi-user.target
```

```bash
# /etc/systemd/system/hypernexus-cloud.service
[Unit]
Description=HyperNexus Cloud Server
After=network.target

[Service]
Type=simple
User=hypernexus
WorkingDirectory=/opt/hypernexus
ExecStart=/opt/hypernexus/bin/hypernexus-cloud -port 7780 -db /opt/hypernexus/data/cloud.db
Restart=always
RestartSec=10

[Install]
WantedBy=multi-user.target
```

### 5. Start Services

```bash
systemctl daemon-reload
systemctl enable hypernexus hypernexus-cloud
systemctl start hypernexus hypernexus-cloud
```

### 6. Configure nginx

```nginx
# /etc/nginx/sites-available/hypernexus.site
server {
    listen 443 ssl http2;
    server_name hypernexus.site;

    ssl_certificate /etc/letsencrypt/live/hypernexus.site/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/hypernexus.site/privkey.pem;

    location / {
        proxy_pass http://localhost:7779;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection 'upgrade';
        proxy_set_header Host $host;
        proxy_cache_bypass $http_upgrade;
    }

    location /api/ {
        proxy_pass http://localhost:7778;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
    }

    location /cloud/ {
        proxy_pass http://localhost:7780;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
    }
}
```

### 7. Enable Site

```bash
ln -s /etc/nginx/sites-available/hypernexus.site /etc/nginx/sites-enabled/
nginx -t
systemctl reload nginx
cd go
go build -buildvcs=false ./cmd/tormentnexus
```

---

## Environment Variables

### Required

```bash
# .env
PORT=7778
ENVIRONMENT=production

# Stripe
STRIPE_API_KEY=sk_live_...
STRIPE_PUBLISHABLE_KEY=pk_live_...
STRIPE_WEBHOOK_SECRET=whsec_...

# Price IDs
STRIPE_PRICE_PROFESSIONAL=price_...
STRIPE_PRICE_ENTERPRISE=price_...
```

### Optional

```bash
# LLM Providers
OPENAI_API_KEY=sk-...
ANTHROPIC_API_KEY=sk-ant-...
OLLAMA_URL=http://localhost:11434

# Memory
MEMORY_DB_PATH=/opt/hypernexus/data/memory.db

# Logging
LOG_LEVEL=info
LOG_FILE=/var/log/hypernexus.log
## Extensions

To compile VS Code and Chrome/Firefox browser agents:
```bash
pnpm run build:extensions
```

## Production Docker

Build the production bundle inside a container:
```bash
docker build -f Dockerfile.prod -t tormentnexus:latest .
docker run -p 3000:3000 -p 4000:4000 -v tormentnexus-data:/root/.tormentnexus tormentnexus:latest
```

---

## Monitoring

### Health Checks

```bash
# Check Go kernel
curl http://localhost:7778/health

# Check Cloud server
curl http://localhost:7780/api/cloud/health

# Check Dashboard
curl -s -o /dev/null -w "%{http_code}" http://localhost:7779
```

### Logs

```bash
# View Go kernel logs
journalctl -u hypernexus -f

# View Cloud server logs
journalctl -u hypernexus-cloud -f

# View nginx logs
tail -f /var/log/nginx/access.log
tail -f /var/log/nginx/error.log
```

### Metrics

- Request rate: `/api/metrics/requests`
- Error rate: `/api/metrics/errors`
- Latency: `/api/metrics/latency`
- Memory usage: `/api/metrics/memory`

---

## Backup & Recovery

### Database Backup

```bash
# Backup SQLite databases
cp /opt/hypernexus/data/memory.db /opt/hypernexus/backups/memory-$(date +%Y%m%d).db
cp /opt/hypernexus/data/cloud.db /opt/hypernexus/backups/cloud-$(date +%Y%m%d).db
```

### Automated Backups

```bash
# Add to crontab
0 3 * * * /opt/hypernexus/scripts/backup.sh
```

### Recovery

```bash
# Restore from backup
cp /opt/hypernexus/backups/memory-20260727.db /opt/hypernexus/data/memory.db
systemctl restart hypernexus
## Package Manager Requirement

**pnpm v10 is required.** The root `package.json` locks `packageManager: pnpm@10.28.0`. Using pnpm v9 or below will produce `ERR_PNPM_BAD_PM_VERSION` and fail the build.
```bash
npm install -g pnpm@10
```

## Release Gate Validation

Before checking in code, run the CI release verification pipeline:
```bash
pnpm run check:release-gate:ci
```
This will execute standard placeholder checks, perform type-checking across `packages/core`, and lint the entire workspace.

To perform strict visual and screenshot sync checks:
```bash
pnpm run check:release-gate:ci:strict-visuals
```

---

## Troubleshooting

### Service Won't Start

```bash
# Check logs
journalctl -u hypernexus -n 100

# Check port availability
netstat -tlnp | grep 7778

# Check permissions
ls -la /opt/hypernexus/bin/
```

### High Memory Usage

```bash
# Check Go memory
curl http://localhost:7778/debug/pprof/heap > heap.prof
go tool pprof heap.prof
```

### SSL Certificate Issues

```bash
# Renew certificate
certbot renew --dry-run
systemctl reload nginx
```

---

## Security

### Firewall

```bash
# Allow only necessary ports
ufw allow 22/tcp   # SSH
ufw allow 80/tcp   # HTTP
ufw allow 443/tcp  # HTTPS
ufw enable
```

### SSH Hardening

```bash
# /etc/ssh/sshd_config
PermitRootLogin no
PasswordAuthentication no
MaxAuthTries 3
```

### Application Security

- All API endpoints require authentication
- RBAC for memory access
- Audit logging for all operations
- Encrypted storage for sensitive data

---

## Performance Tuning

### Go Kernel

```bash
# Increase file descriptor limit
ulimit -n 65536

# Set GOMAXPROCS
export GOMAXPROCS=4
```

### nginx

```nginx
# Enable gzip compression
gzip on;
gzip_types text/plain application/json application/javascript;

# Enable caching
proxy_cache_path /var/cache/nginx levels=1:2 keys_zone=my_cache:10m max_size=10g;
```

### SQLite

```sql
-- Enable WAL mode for better concurrency
PRAGMA journal_mode=WAL;

-- Increase cache size
PRAGMA cache_size=-64000;  -- 64MB
```

---

## Scaling

### Horizontal Scaling

- Deploy multiple Go kernel instances behind nginx load balancer
- Use shared SQLite database (NFS or distributed filesystem)
- Session affinity for WebSocket connections

### Vertical Scaling

- Increase server RAM for larger memory stores
- Add SSD storage for faster database operations
- Use dedicated server for Cloud operations

---

## Support

- **Documentation:** <https://hypernexus.site/docs>
- **Issues:** <https://gitlab.com/HyperNexusLLC/HyperNexus/issues>
- **Email:** <support@hypernexus.site>
- **Discord:** <https://discord.gg/hypernexus>
## Ports & Endpoints

| Service | Default Port | Override | Health Check Endpoint |
|---------|-------------|----------|-----------------------|
| Go Kernel Sidecar | 7778 | `tormentnexus serve --port <n>` | `http://localhost:7778/health` |
| Web Dashboard (Next.js) | 7779 | `PORT` | `http://localhost:7779/dashboard` |
| Socket.io Swarm Server | 3001 | — | — |
| Orchestrator tRPC | 3847 | `TORMENTNEXUS_ORCHESTRATOR_PORT` | `http://localhost:3847` |

## Health Checks
- `http://localhost:7778/health` - Go Kernel Sidecar Health
- `http://localhost:7779/dashboard` - Web Dashboard


---

## Corporate Cloud Deployment (HyperNexus)

HyperNexus supports enterprise cloud requirements including Single Sign-On (SSO), Role-Based Access Control (RBAC), Server-Sent Events (SSE) MCP network connections with authentication, and containerized data isolation.

### 1. SSO & RBAC System Integration
* **OIDC Identity Federation**: HyperNexus interfaces with industry-standard OIDC providers (Okta, Azure AD, Auth0, etc.). Toggle **SSO Active** in the settings console and configure your Client ID, Secret, and Issuer URL.
* **Granular RBAC**: Manage functional capabilities per identity role (Admin, Operator, Viewer) through the interactive role permission matrix.

### 2. Authenticated SSE MCP Connector
To connect external tools/processes to the cloud control plane:
1. Enable **SSE Client Authentication** in the Cloud Settings view.
2. Generate an SSE Client token (`CLOUDMCP_SSE_AUTH_TOKEN`).
3. Connect using standard Model Context Protocol (MCP) clients to:
   ```http
   GET http://YOUR_CLOUD_IP:4300/api/sse?token=hk_prod_YOUR_TOKEN
   ```
4. Client requests are POSTed as JSON-RPC payloads to `/api/sse/message?sessionId=client-xyz`.

### 3. Multi-Tenant Docker Process Isolation
For secure data and process separation per account:
* Spawn account services using the isolated compose blueprint:
  ```bash
  export TENANT_ID="tenant-company-a"
  export TENANT_PORT="3005"
  export CLOUDMCP_SSE_AUTH_TOKEN="hk_prod_secure_token_for_tenant_a"
  docker-compose -f docker-compose.isolated.yml up -d
  ```
* Resource boundaries, directory mounting (`/var/lib/hypernexus/tenants/tenant-company-a/`), and network interfaces are isolated automatically.

### 4. Cloud Autoscaling VM Groups
To configure automated horizontal scaling:
1. **VM Machine Image**: Create a base image (AMI/Snapshot) with Docker and Compose installed. Configure `systemd` to start the hypernexus orchestrator.
2. **Stateless Scale**: Ensure VM instances join a load balancer. Keep state stored in an external shared DB (e.g. Postgres RDS/Cloud SQL) and cache layers (Redis Enterprise) as defined in `docker-compose.yml`.
3. **Autoscaling Policies**: Setup CPU threshold triggers (e.g. scale up at >=70% CPU, scale down at <=30% CPU) using AWS Auto Scaling Groups, Azure VMSS, or Google Compute Engine Managed Instance Groups.

