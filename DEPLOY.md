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

```bash
cd go
# Version-stamped kernel build (single version source: repo-root VERSION file)
go build -ldflags "-s -w -X gitlab.com/HyperNexusLLC/HyperNexus/internal/buildinfo.Version=$(cat ../VERSION)" -buildvcs=false -o ../bin/hypernexus-new.exe ./cmd/tormentnexus
go build -o ../bin/hypernexus-cloud ./cmd/cloud
```

Or on Windows simply run `build.bat` (reads `VERSION`, stamps the kernel, writes `bin/hypernexus.exe`).

### 3b. Start Dashboard

```bash
cd apps/web
node node_modules/next/dist/bin/next start -p 7779   # production, after `npx next build`
```

Current ops notes (2026-11-16, v1.0.84; supersedes the 2026-11-13 notes below the fold):

- **Authoritative upstream: GitLab** (`gitlab.com/HyperNexusLLC/HyperNexus`, `main` kept 0/0). All lanes commit and push there; it is the single source of truth for what is shipped. The GitHub remote is a non-authoritative mirror that has diverged (52 ahead / 382 behind at last fetch) pending the owner's secret-blob unblock/rewrite decision — do not merge it, force-push to it, or treat its state as shipped until the owner rules. This designation answers the "repository divergence" criticism from the three-lane roast: one upstream, named, with the other explicitly quarantined.
- The live :7778 kernel is the repo build `bin/hypernexus.exe serve` (v1.0.84). The `HyperNexus-KernelWatchdog` scheduled task is **Running**: it health-checks `:7778` every 30s (stall-aware), restarts the dashboard if `:7779` dies, and pins LLM processes BelowNormal.
- **Kernel swap (sanctioned path)**: build to `bin/hypernexus-staging.exe`, then `powershell -File bin/swap-kernel.ps1 -Staged bin\hypernexus-staging.exe -Version <VERSION> -Start`. It takes an exclusive lock, requests graceful `/api/shutdown`, verifies all hypernexus processes are gone, size-verifies the copy, and starts the new kernel. It **does** stop sibling MCP stdio children — expect agent sessions on the stdio bridge to need reconnecting; the `:7779` dashboard survives (verify after every swap anyway). This is the procedure used for the v1.0.84 tool-search ranking deploy.
- **Dashboard rebuild (`apps/web`)**: `npm run build` cleans `.next-build\standalone` and fails with `EBUSY` while the watchdog-spawned (elevated) dashboard serves from it. From a non-elevated shell you cannot stop that process. Owner procedure, elevated PowerShell: stop the `:7779` listener PID (`netstat -ano | Select-String ':7779 .*LISTENING'`), run `npm run build`, then let the watchdog restart `:7779` (or start `apps/web/_start_prod.bat`). Verify `GET :7778/health` and `:7779/dashboard` 200.
- Legacy note (2026-11-13, v1.0.64, historical): exact-PID WMI swaps with a QUOTed `set "HYPERNEXUS_WORKSPACE_ROOT=..."` (unquoted `set VAR=value &&` bakes a trailing space into the root and breaks facts/add with a mkdir 503); never kill pre-existing hypernexus processes owned by other sessions without coordination.
- Set heavyweight processes (kernel, llama-server, large node) to BelowNormal priority: `scripts/set-llm-priority.ps1` plus a manual sweep after every start/swap.
- If system Git for Windows fails with `BUG (fork bomb)`, its `mingw64/bin` is damaged — reinstall Git, or use GitHub Desktop's bundled git (`%LOCALAPPDATA%/GitHubDesktop/app-*/resources/app/git/ucrt64/bin/git.exe`).
- System tray ships with the repo kernel (`go/internal/systray`): version/status header, log lines, Open Dashboard (:7779), Open Kernel API Index (:7778), log window, autostart toggle, Exit All (confirm dialog, full-suite shutdown).

### 4. Start Services

```bash
# Terminal 1: Go kernel
./bin/hypernexus -port 7778

# Terminal 2: Cloud server
./bin/hypernexus-cloud -port 7780

# Terminal 3: Dashboard
cd apps/web
pnpm dev
```

### 5. Access Dashboard

Open <http://localhost:7779> in your browser.

---

## Production Deployment (Hetzner)

### Server Requirements

- Ubuntu 22.04 LTS
- 2 vCPUs, 4GB RAM minimum
- 50GB SSD storage
- Domain: hypernexus.site

### 1. SSH into Server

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
