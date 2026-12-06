# HyperNexus — Universal AI Control Plane

![Version](https://img.shields.io/badge/version-1.0.0-blue)
![Build](https://img.shields.io/badge/build-passing-brightgreen)
![Go](https://img.shields.io/badge/Go-1.25+-00ADD8?logo=go)
![TypeScript](https://img.shields.io/badge/TypeScript-5.x-3178C6?logo=typescript)
![Next.js](https://img.shields.io/badge/Next.js-16-000000?logo=next.js)
![License](https://img.shields.io/badge/license-Enterprise%2FOSS-orange)

> **HyperNexus** is the ultimate local-first control plane for multi-agent workflows, Model Context Protocol (MCP) tooling, provider routing, session continuity, and operator observability. It gives your AI persistent memory across 38+ tools.
> **Canonical development lives in [TormentNexus](https://github.com/MDMAtk/TormentNexus)** — the open-source original. This repository is the **commercial HyperNexus edition**: the same codebase under commercial license terms, for hosted deployment, support, and enterprise use. Build from TormentNexus; license it as HyperNexus. (Consolidation decided 2026-10-23.)

# HyperNexus

**HyperNexus is the commercial face of TormentNexus — not a separate codebase.** It is a local-first AI control plane (Go sidecar on `:7778` plus consolidated Next.js dashboard on `:7779`) that sits between AI coding clients (Claude Code, Cursor, Codex, Pi, Muse, Gemini CLI, Antigravity, and others) and the models/tools behind them. Its core jobs are **progressive MCP tool routing** (injecting only the tool schemas relevant to the current prompt instead of the whole catalog), **provider failover** across API and local models, **multi-tier memory** (L1 session scratchpad + L2 SQLite/vector semantic store + L3 cold archive), and **multi-agent coordination** (cross-session bus + Edge CDP 9222 bridge).

The canonical open-source repo is **MDMAtk/TormentNexus**. This repository (under the HyperNexusLLC org on GitLab and GitHub; Go module path `gitlab.com/HyperNexusLLC/HyperNexus`) is its commercial mirror. `robertpelloni/HyperNexus` is an empty private placeholder — this is the real repo.

## 🚀 Quick Start

### One-Command Install
## Status

- **Alpha, under active development.** Current version is tracked in [`VERSION`](VERSION) (`1.0.89` as of 2026-12-01). Backwards compatibility is not guaranteed; APIs and config formats change without notice.
- **Engine state (verified 2026-12-01):** kernel v1.0.89 healthy, dashboard smoke 102/102 routes (LOCAL sweep; the production estate is audited separately in docs/ops/PRODUCTION_INVENTORY_2026-12-06.md), 85 MCP tools / 22 servers, 40 harness integrations with every battery green, semantic memory search live, secure enclave (VRL-1) + enforce-mode auth proven.
- **Proof surface live (2026-12-01):** the Session Replay flight recorder (`/dashboard/session-replay`, `GET /api/replay/*`) replays persisted tool calls, prompts and session summaries with the time-to-first-observation onboarding metric.
- Live proof of the routing/latency claims is **not yet closed** — see the TormentNexus README for the honest state of the benchmark work. Outreach is held until live proof and end-to-end Stripe billing settlement/webhook verification are complete.

## Pricing (internal source of truth: `docs/PRICING.md`, confirmed by Robert 2026-10-25)

> **Epistemic note (2026-12-01, resolved):** the conflict flagged earlier is closed by owner ground truth — `docs/PRICING.md` (git `25050770ad`, 2026-10-25) records these terms as **FINALIZED and confirmed by Robert (principal)**. The later "$500/seat/yr re-finalization" was a lane artifact and is superseded. Remaining gates from PRICING.md's own guardrails: (1) customer-facing quotes still get Robert's sign-off in his own voice, (2) the Stripe checkout key must be fixed (last check 2026-10-09: expired key, buyers cannot pay). Older pricing docs (`docs/pricing-strategy.md` $50/seat/yr, `docs/MASTER_TRACKER.md` $9/mo) are **superseded** — do not quote them.

Finalized terms (trial → subscription → founding upsell):

- **Trial:** \$1.99 per team, up to 5 seats, 14 days, one trial per team, charged at trial start.
- **After trial:** \$5 per seat per month, per named user, from day 15.
- **Founding fee:** \$200 one-time per team, non-refundable, locking \$5/seat for 12 months. Founding window: 90 days or 25 teams, whichever first.
- Setup is self-serve plus a 1-hour founding onboarding call. Full export for 30 days after cancellation, then deleted.

| Platform | Link |
|----------|------|
| **Windows** | [hypernexus.exe](https://releases.hypernexus.site/latest/hypernexus.exe) |
| **macOS** | [Install Script](https://releases.hypernexus.site/latest/install.sh) |
| **Linux** | [Install Script](https://releases.hypernexus.site/latest/install.sh) |
| **All Downloads** | [hypernexus.site/download](https://hypernexus.site/download.html) |

### Start
*Note:* Marketing copy must NOT ship until Robert signs off on customer-facing quotes (PRICING.md guardrail #1); real-charge settlement, webhook state, and refund/cancel verification remain tracked in `TODO.md`. The single hard blocker to collecting money is the **expired Stripe key** (`docs/PRICING.md` open items).

## Layout

```text
go/             Go sidecar — the authoritative kernel (:7778)
  cmd/            tormentnexus (main hypernexus binary) and cloud server entry points
  internal/       httpapi, mcpimpl, memorystore (MiniLM + LRU cache), systray, mesh, controlplane
apps/
  web/            Consolidated single-page Next.js dashboard (:7779, @hypernexus/web)
  vscode/ jetbrains/ native-ui/ tormentnexus-extension/   editor, desktop & browser surfaces
addons/
  shared/         hypernexus.manifest.json, session-bus.mjs, cdp-bridge.mjs (muse/gemini/chatgpt)
  pi/ codex/ codex-gui/ mimo/ freebuff/ hax/ ...          per-harness extensions & launchers
packages/       Shared TypeScript/UI packages (pnpm workspace)
vendor/         Submodules (deepseek-harness, grok-build) + lumbros.me
scripts/        Build, version sync (sync-versions.mjs), priority (set-llm-priority.ps1), ops scripts
```

Open <http://localhost:7779/dashboard>

---

## 💰 Pricing

| Plan | Price | Includes |
|------|-------|----------|
| **Community** | Free | Local binary, open source |
| **Professional** | $5/seat/month | Local license + cloud hosting (canonical terms: docs/PRICING.md) |

- **Cloud Dashboard**: <https://cloud.hypernexus.site>
- **Product Hunt**: <https://www.producthunt.com/products/hypernexus?launch=hypernexus>

---

## 🤖 Supported AI Clients (38+)

HyperNexus automatically configures MCP for all these tools:

### Tier 1: Major AI Tools

| Client | Config Location |
|--------|-----------------|
| Claude Desktop | `%APPDATA%/Claude/claude_desktop_config.json` |
| Claude Code | `~/.claude/settings.json` |
| Cursor | `%APPDATA%/Cursor/User/mcp.json` |
| VS Code | `%APPDATA%/Code/User/settings.json` |
| Windsurf | `%APPDATA%/Windsurf/User/mcp.json` |
| Gemini | `~/.gemini/settings.json` |
| GitHub Copilot | `%APPDATA%/GitHub Copilot/mcp.json` |

### Tier 2: Popular Coding Assistants

| Client | Config Location |
|--------|-----------------|
| Aider | `~/.aider/mcp.json` |
| Continue | `~/.continue/config.json` |
| Cline | VS Code extension storage |
| Roo | `~/.roo/mcp.json` |
| OpenHands | `~/.openhands/mcp.json` |
| Factory | `~/.factory/mcp.json` |
| CodeWhale | `~/.codewhale/mcp.json` |

### Tier 3: Emerging Tools

| Client | Config Location |
|--------|-----------------|
| Goose | `~/.goose/mcp.json` |
| IFlow | `~/.iflow/mcp.json` |
| OpenCode | `~/.opencode/mcp.json` |
| OpenClaw | `~/.openclaw/mcp.json` |
| Antigravity | `~/.antigravity/mcp.json` |
| Trae | `~/.trae/mcp.json` |
| Zed | `~/.config/zed/settings.json` |
| Kiro | `~/.kiro/mcp.json` |

### Tier 4: Specialized Tools

| Client | Config Location |
|--------|-----------------|
| Codex | `~/.codex/mcp.json` |
| Grok | `~/.grok/mcp.json` |
| Qwen | `~/.qwen/mcp.json` |
| Qwen Code | `~/.qwen-code/mcp.json` |
| Kimi Code | `~/.kimi-code/mcp.json` |
| Moonshot | `~/.moonshot/mcp.json` |
| Pi | `~/.pi/mcp.json` |
| Hermes | `~/.hermes/mcp.json` |

### Tier 5: Enterprise/Team Tools

| Client | Config Location |
|--------|-----------------|
| Omnigent | `~/.omnigent/mcp.json` |
| Citadel | `~/.citadel/mcp.json` |
| Agent Fusion | `~/.agent-fusion/mcp.json` |
| Herdr | `~/.herdr/mcp.json` |
| Claude Squad | `~/.claude-squad/mcp.json` |
| Cliproxyapi | `~/.cliproxyapi/mcp.json` |
| JetBrains | `%APPDATA%/JetBrains/mcp.json` |

---

## 🏢 Corporate Mode

HyperNexus supports corporate mode for commercial deployments:

```bash
# Enable corporate mode
export HN_EDITION=corporate
export HN_CLOUD_ENDPOINT=https://cloud.hypernexus.site

# Or set during install
npx @hypernexus/install@latest  # Auto-detects corporate mode
```

Corporate mode includes:

- **Branding**: HyperNexus Corp branding across all UI
- **Cloud Connection**: Automatic connection to cloud.hypernexus.site
- **Auto-Updates**: Daily update checks via scheduled tasks
- **SSO/OIDC**: Enterprise authentication support
- **Audit Trails**: Full activity logging

---

## 🔄 Auto-Updates

HyperNexus includes automatic update checking:

```bash
# Check for updates
hypernexus-update --check

# Force update
hypernexus-update --force
```

**Windows**: Scheduled task runs daily at 9 AM  
**Linux/macOS**: Cron job runs daily at 9 AM

Updates are pulled from: `https://releases.hypernexus.site/latest/version.json`

---

## 🏗️ Architecture
## Build & Run

Build paths use the neutral Nexus name. `HN_EDITION` selects the labels and kernel executable for a build. It accepts `hypernexus` (the default) or `tormentnexus`. Use the same setting for the kernel and dashboard.

```bash
HN_EDITION=hypernexus pnpm build:kernel
HN_EDITION=hypernexus pnpm -C apps/web build

HN_EDITION=tormentnexus pnpm build:kernel
HN_EDITION=tormentnexus pnpm -C apps/web build
```
┌─────────────────────────────────────────────────────────────┐
│  OPERATOR LAYER                                             │
│  ┌─────────────┐  ┌─────────────┐  ┌─────────────┐       │
│  │  Web Dash   │  │  CLI (TS)   │  │  VS Code    │       │
│  │  Port 7779  │  │  hypernexus │  │  Extension  │       │
│  └──────┬──────┘  └──────┬──────┘  └──────┬──────┘       │
│         │                │                │                 │
│         └────────────────┴────────────────┘                 │
│                          │                                │
│  ┌───────────────────────┴───────────────────────┐        │
│  │  GO SIDECAR (Port 7778) — The Authoritative Kernel    │
│  │  ┌─────────┐ ┌─────────┐ ┌─────────┐ ┌─────────┐     │
│  │  │ SkillStore│ │ EventBus │ │  Vault  │ │ Healer  │     │
│  │  │ (BM25)  │ │ (Swarm) │ │(sqlite) │ │(Immune) │     │
│  │  └─────────┘ └─────────┘ └─────────┘ └─────────┘     │
│  │  ┌─────────┐ ┌─────────┐ ┌─────────┐ ┌─────────┐     │
│  │  │  Router  │ │ PairOrchestrator│ │ CodeExecutor│ │ MCP Sync │     │
│  │  │(Progressive)│ │(Consensus) │ │(Sandbox) │ │(Registry)│     │
│  │  └─────────┘ └─────────┘ └─────────┘ └─────────┘     │
│  └──────────────────────────────────────────────────────┘
│                          │                                │
│  ┌───────────────────────┴───────────────────────┐        │
│  │  EXTERNAL MODELS & TOOLS                     │        │
│  │  OpenAI · Anthropic · Gemini · OpenRouter · Ollama  │
│  │  600+ MCP Servers · 3,900+ Native Go Tools          │
│  └──────────────────────────────────────────────────────┘
└─────────────────────────────────────────────────────────────┘
```

### Key Ports

| Service | Port | Purpose |
|---------|------|---------|
| Go Sidecar | 7778 | Authoritative native kernel |
| Next.js Dashboard | 7779 | Web observation deck |
| Cloud Server | 7780 | HyperNexus Cloud API |

---

## 🧠 Core Features

### 1. Progressive MCP Tool Routing

Models should never be overwhelmed with a 50,000-token tool dump. HyperNexus employs a multi-layered, progressive disclosure system:

- **Semantic Search**: Local vector embeddings match the active prompt against a global MCP directory of 14,250+ servers.
- **The Router**: Only the top highly relevant tool schemas are injected into the active LLM context.
- **Universal Parity**: Byte-for-byte identical tool signatures for Claude Code, Codex, Gemini CLI, Cursor, and Windsurf.

### 2. Dual-Tier Memory Architecture (L1 / L2)

Context is finite; memory must be infinite.

- **L1 — Session Scratchpad**: Ephemeral, lightning-fast memory tied directly to the active session.
- **L2 — The Vault**: Permanent semantic storage in SQLite with `sqlite-vec`. Saves exact transcripts and LLM-compressed heuristics.
- **Context Harvesting**: Every session autonomously queries the L2 Vault to pull in relevant historical heuristics.
- **Heat Mechanics**: Relevance increases heat, time causes decay — biological memory modeling.

### 3. The Resilient LLM Waterfall

Uptime is non-negotiable. HyperNexus's inference client natively catches 429s (Rate Limits) and 5xx (Server Errors), seamlessly cascading the exact payload down a prioritized chain without crashing:

1. **NVIDIA NIM** / Primary APIs
2. **OpenRouter** (Secondary aggregator fallback)
3. **Local LM Studio / Ollama** (Ultimate offline fallback)

### 4. Multi-Agent Swarm & P2P Mesh

HyperNexus coordinates specialized models inside shared chatrooms via the Agent-to-Agent (A2A) protocol.

- **Role Rotation**: Models take turns acting as Planner, Implementer, Tester, and Critic.
- **Consensus & Debate**: Agents autonomously bid on tasks, share context via a neural transcript, and debate implementations until consensus is reached.
- **PairOrchestrator**: Enforces a strict `Planner → Checker → Implementer → Critic` state machine with weighted consensus scoring.

### 5. Autonomous Immune System

Every failure is an opportunity for diagnosis, remediation, and verification.

- **HealerService**: Multi-turn `Diagnose → Fix → Verify → Retry` loop using the native `CodeExecutor`.
- **L2 Vault Persistence**: All healing events and extracted facts are saved as long-term memory for fleet-wide intelligence sharing.
- **Supervisor Nudge Protocol**: Autonomously maintains development momentum by re-engaging inactive agents through professional, context-aware directives.

On PowerShell, set `$env:HN_EDITION = 'tormentnexus'` before running the commands. A direct Go build selects that edition with `-tags tormentnexus`. The neutral build entry is `./cmd/nexus`.

## 📦 Monorepo Structure
Go sidecar (Go 1.25+):

```bash
# Windows: build.bat stamps VERSION into bin/hypernexus.exe
# Cross-platform / manual build:
cd go
go build -ldflags "-s -w -X gitlab.com/HyperNexusLLC/HyperNexus/internal/buildinfo.Version=$(cat ../VERSION)" -buildvcs=false -o ../bin/hypernexus ./cmd/nexus
```
HyperNexus/
├── go/                          # Go sidecar (the authoritative kernel)
│   ├── cmd/
│   │   ├── hypernexus/          # Main agent binary
│   │   └── cloud/               # Cloud server binary
│   ├── internal/
│   │   ├── config/              # Branding, discovery, config
│   │   ├── httpapi/             # HTTP API handlers
│   │   ├── mcp/                 # MCP client sync (38+ clients)
│   │   ├── memorystore/         # L2 vault implementation
│   │   └── ...
│   └── ...
├── apps/
│   └── web/                     # Next.js dashboard
├── packages/
│   ├── ui/                      # React components
│   ├── memory/                  # Memory services
│   ├── agents/                  # Agent orchestration
│   └── ...
├── npm/
│   └── @hypernexus/
│       └── install/             # npm installer
├── dist/
│   ├── install.ps1              # Windows installer
│   ├── install.sh               # Linux/macOS installer
│   ├── hypernexus-update        # Linux/macOS updater
│   └── hypernexus-update.ps1    # Windows updater
├── .gitlab-ci.yml               # CI/CD pipeline
└── README.md
```

---

## 🚀 Installation

### Option 1: One-Command Install (Recommended)

```bash
# Windows (PowerShell)
irm https://hypernexus.site/install.ps1 | iex

# macOS / Linux
curl -fsSL https://hypernexus.site/install.sh | bash

# npm
npx @hypernexus/install@latest
```

### Option 2: Download Binary

| Platform | Link |
|----------|------|
| **Windows** | [hypernexus.exe](https://releases.hypernexus.site/latest/hypernexus.exe) |
| **macOS (Intel)** | [hypernexus-darwin-amd64](https://releases.hypernexus.site/latest/hypernexus-darwin-amd64) |
| **macOS (Apple Silicon)** | [hypernexus-darwin-arm64](https://releases.hypernexus.site/latest/hypernexus-darwin-arm64) |
| **Linux (x64)** | [hypernexus-linux-amd64](https://releases.hypernexus.site/latest/hypernexus-linux-amd64) |
| **Linux (ARM64)** | [hypernexus-linux-arm64](https://releases.hypernexus.site/latest/hypernexus-linux-arm64) |

### Option 3: Build from Source

```bash
git clone https://gitlab.com/hypernexus-org/HyperNexus.git
cd HyperNexus/go
go build -o hypernexus ./cmd/hypernexus
```

---

## ⚙️ Configuration

Web dashboard (Node 20+ & pnpm 10+):

| Variable | Default | Description |
|----------|---------|-------------|
| `HN_EDITION` | `hypernexus` | Set to `corporate` for commercial mode |
| `HN_CLOUD_ENDPOINT` | `https://cloud.hypernexus.site` | Cloud API endpoint |
| `HN_CLOUD_AUTH` | (empty) | Cloud authentication token |
| `HN_UPDATE_URL` | `https://releases.hypernexus.site/latest/version.json` | Auto-update URL |

### Config Directory

```
~/.hypernexus/
├── branding.json        # Branding configuration
├── config.json          # Main configuration
├── mcp.json             # MCP server configuration
├── current_version      # Installed version
└── ...
```

### Corporate Branding

```json
{
  "edition": "hypernexus",
  "product_name": "HyperNexus",
  "company_name": "HyperNexus Corp",
  "tray_tooltip": "HyperNexus (Running)",
  "dashboard_title": "HyperNexus Dashboard",
  "cloud_endpoint": "https://cloud.hypernexus.site",
  "config_dir": ".hypernexus",
  "registry_key": "HyperNexus"
}
```

---

## 🌐 Cloud Deployment

### Hetzner Server

| Service | Port | Status |
|---------|------|--------|
| HyperNexus Agent | 7778 | ✅ Running |
| HyperNexus Cloud | 7780 | ✅ Running |
| Marketing Agent | - | ✅ Running |
| Umami Analytics | 3000 | ✅ Running |

### Endpoints

| URL | Purpose |
|-----|---------|
| <https://hypernexus.site> | Landing page |
| <https://cloud.hypernexus.site> | Cloud dashboard |
| <https://releases.hypernexus.site> | Binary releases |
| **Open Source** | <https://tormentnexus.site> |

---

## 🔧 CI/CD Pipeline

GitLab CI/CD automatically builds on every push to `main`:

| Stage | Builds | Platforms |
|-------|--------|-----------|
| **Build** | Go agent, Cloud server | Linux, Windows, macOS (Intel + ARM) |
| **Test** | Go vet + tests | - |
| **Package** | Installers | .exe, .zip, .tar.gz |
| **Deploy** | Hetzner services | Linux |
| **Release** | Versioned releases | All platforms |

### Triggering a Release

```bash
# Update version
echo "1.0.1" > VERSION

# Commit and push
git add VERSION
git commit -m "bump: v1.0.1"
git push origin main

# GitLab CI/CD will:
# 1. Build all platform binaries
# 2. Create versioned release on releases.hypernexus.site
# 3. Update version.json for auto-updater
# 4. Optionally deploy to Hetzner (manual trigger)
```bash
pnpm install
cd apps/web && npx next build
node node_modules/next/dist/bin/next start -p 7779
```

Or use `start.bat` (Windows, launches services at `BelowNormal` priority) / `start.sh` (Linux/macOS). The kernel runs on `http://127.0.0.1:7778` (`/health`, `/api/index`) with a Windows system tray helper, and the consolidated dashboard runs at `http://127.0.0.1:7779/dashboard`. Configuration lives in `~/.hypernexus/` (`config.json`, `mcp.json`); see `DEPLOY.md`.

## 📊 Current Capabilities (v1.0.0)

| Capability | Status | Details |
|------------|--------|---------|
| **MCP Registry** | Stable | 14,250+ tracked MCP servers, 11,024+ populated in SQLite catalog, 600+ verified servers, 11,000+ verified tools |
| **Native Go Tools** | Beta | 3,900+ native Go tool implementations replacing external MCP servers |
| **Progressive Tool Routing** | Stable | Semantic vector search + BM25 ranking injects only the most relevant tools into LLM context windows |
| **Dual-Tier Memory** | Stable | L1 (session scratchpad) + L2 (semantic SQLite vault) with heat-score lifecycle and autonomous context harvesting |
| **LLM Waterfall** | Stable | Cascading failover: NVIDIA NIM → OpenRouter → Local LM Studio / Ollama with 429/5xx handling |
| **Multi-Agent Swarm** | Beta | A2A protocol coordination, role rotation (Planner→Implementer→Tester→Critic), consensus engine |
| **Autonomous Healer** | Stable | `Diagnose → Fix → Verify → Retry` loop with native code execution and L2 vault persistence |
| **Browser Automation** | Beta | Native chromedp handlers: navigate, screenshot, evaluate, click, fill, get HTML |
| **Skill Registry** | Stable | 3,229+ assimilated skills from 7 harness ecosystems with Jaccard deduplication |
| **Dashboard** | Stable | Next.js 16 + React 19 + Tailwind CSS 4 with real-time telemetry, knowledge graph, healer view, swarm visualizer |
| **Session Import** | Beta | Automatic ingestion of Claude, Aider, and other harness session artifacts |
| **Enterprise Licensing** | Experimental | Ed25519-signed license token validation with offline verification |
| **Auto-Updates** | Stable | Daily update checks via scheduled tasks, version.json API |
| **Corporate Mode** | Stable | HyperNexus branding, cloud connection, SSO/OIDC support |
| **38+ AI Clients** | Stable | Automatic MCP configuration for all major AI tools |

---

## 🔗 Links

| Resource | URL |
|----------|-----|
| **Website** | <https://hypernexus.site> |
| **Cloud Dashboard** | <https://cloud.hypernexus.site> |
| **Downloads** | <https://hypernexus.site/download.html> |
| **Pricing** | <https://hypernexus.site/pricing.html> |
| **Product Hunt** | <https://www.producthunt.com/products/hypernexus?launch=hypernexus> |
| **GitLab** | <https://gitlab.com/HyperNexusLLC/HyperNexus> |
| **GitHub** | <https://github.com/HyperNexusLLC/HyperNexus> |
| **TormentNexus (OSS)** | <https://tormentnexus.site> |
## Known Gaps & Caveats

- Alpha software; expect breaking changes.
- Live routing/latency benchmark proof and end-to-end live Stripe charge/refund test remain open.
- HyperNexus LLC is not yet legally formed (United Beats LLC is the formed contracting entity).
- A legacy file named `go/NUL` or oversized runtime DBs (`data/tormentnexus.db`) can cause issues on Windows or GitHub pushes if staged blindly — use `commit-and-push.bat` or explicit staging per `AGENTS.md`.

## Documentation

## 📱 Social Media

| Platform | Handle |
|----------|--------|
| **Twitter/X** | [@hypernexus](https://x.com/hypernexus) |
| **Bluesky** | [@hypernexusllc.bsky.social](https://bsky.app/profile/hypernexusllc.bsky.social) |
| **LinkedIn** | [HyperNexus LLC](https://www.linkedin.com/company/hypernexusllc) |
| **Reddit** | [r/HyperNexusLLC](https://reddit.com/r/HyperNexusLLC) |

---

## 🤝 Contributing

1. Fork the repository
2. Create a feature branch
3. Make your changes
4. Submit a merge request

---

## 📄 License

- **Community Edition**: MIT License (open source)
- **Professional Edition**: Commercial license ($5/seat/month — canonical terms in docs/PRICING.md)
Core governance docs: `VISION.md`, `ROADMAP.md`, `TODO.md`, `DEPLOY.md`, `MEMORY.md`, `IDEAS.md`, `CHANGELOG.md`, `HANDOFF.md`, and `docs/SUBMODULES.md`. Where older assessment notes disagree with the code, believe the code.

**Root is canonical.** Stale same-named shadows that lived under `docs/` are archived (not deleted) in [`docs/archive/duplicate-root-shadows-2026-12-03/`](docs/archive/duplicate-root-shadows-2026-12-03/) — see [`docs/archive/README.md`](docs/archive/README.md) for the explicit index, which also points at the preserved large-patch decision records (router-cleanup history in `CHANGELOG.md`/`MEMORY.md`/`HANDOFF.md`, consolidation and escaped-artifact cleanup entries).

## License

## 🙏 Acknowledgments

Built with:

- [Go](https://golang.org/) — Backend kernel
- [Next.js](https://nextjs.org/) — Dashboard
- [React](https://react.dev/) — UI components
- [SQLite](https://sqlite.org/) — Local storage
- [MCP](https://modelcontextprotocol.io/) — Tool protocol

---

**HyperNexus** — Your AI finally remembers everything.
The underlying open-core code is AGPL-3.0 (see `LICENSE`); commercial licensing for hosted/enterprise deployment is the purpose of this repository.

## Links

- Canonical OSS repo: <https://github.com/MDMAtk/TormentNexus>
- Primary commercial mirror: <https://gitlab.com/HyperNexusLLC/HyperNexus>
- Site: <https://hypernexus.site>
- Author: <https://robertpelloni.com>

---

# Merged from main

- **Alpha, under active development.** Current version is tracked in [`VERSION`](VERSION) (`1.0.94` as of 2026-12-04). Backwards compatibility is not guaranteed; APIs and config formats change without notice.
- **Engine state (verified 2026-12-04):** kernel v1.0.94 healthy (supervisor-managed, wedge-aware), dashboard smoke 102/102 routes (LOCAL), Go suite 46/46 packages, vitest 162/162, release gate green, A2A kernel contract K1-K6 complete + cross-implementation conformance 7/7 vs the AngelAgent reference, harness addon batteries 42/43 green (one in-flight lane migration pending). Semantic memory search, secure enclave (VRL-1) + enforce-mode auth proven.
- **Proof surface live (2026-12-04):** the Session Replay flight recorder (`/dashboard/session-replay`, `GET /api/replay/*`, decision traces via trace-arm :7781) replays persisted tool calls, prompts and session summaries with the time-to-first-observation onboarding metric. Full verification record: `docs/ai/testing/2026-12-04-release-verification.md`.
- **Alpha, under active development.** Current version is tracked in [`VERSION`](VERSION) (`1.0.46` as of 2026-11-12). Backwards compatibility is not guaranteed; APIs and config formats change without notice.
## Pricing (finalized 2026-10-25)
*Note:* Marketing copy must match the finalized terms above; real-charge settlement, webhook state, and refund/cancel verification remain tracked in `TODO.md`.
**HyperNexus is the commercial face of TormentNexus — not a separate
codebase.** It is the same AI control plane (multi-agent orchestration, MCP
tooling, provider routing, session continuity) under a commercial name, plus
cloud hosting and a thin commercial facade for corporate licensing.
The canonical open-source repo is **MDMAtk/TormentNexus**. This repo is its
commercial mirror. An automated sync from TormentNexus to this repo is planned
but not yet in place; the two trees are currently synced by hand, so they can
drift.
**Alpha, under active development.** Version 1.0.0-alpha.254 as of the
2026-11-12 repo sync. Backwards compatibility is not guaranteed. Last commit:
**2026-11-12** (Go build repair after an upstream merge).
Live proof of the routing/latency claims is **not closed** — see the
TormentNexus README for the honest state of the benchmark work. No paying
customers yet; outreach is held until live proof and billing verification
exist.
## Pricing (finalized 2026-10-25)
- **Trial:** $1.99 per team, up to 5 seats, 14 days, one trial per team,
  charged at trial start.
- **After trial:** $5 per seat per month, per named user, from day 15.
- **Founding fee:** $200 one-time per team, non-refundable, locking $5/seat
  for 12 months. Founding window: 90 days or 25 teams, whichever first.
- Setup is self-serve plus a 1-hour founding onboarding call. Full export
  for 30 days after cancellation, then deleted.
Note: the marketing site has at various points shown prices that do not match
these terms. The terms above are the finalized ones; the site still needs to
be reconciled to them, and a real-charge test (charge, settle, subscription
state, refund/cancel path) is still undone.
go build -ldflags "-s -w -X gitlab.com/HyperNexusLLC/HyperNexus/internal/buildinfo.Version=$(cat ../VERSION)" -buildvcs=false -o ../bin/hypernexus ./cmd/tormentnexus
### Environment Variables
## What it is
Same system as TormentNexus:
- **MCP registry and catalog** — local SQLite catalog of MCP servers/tools,
  plus native Go tool implementations.
- **Provider routing** — fast router plus background queueing; router pinned
  to `qwen3:1.7b` (think off).
- **Multi-agent orchestration** — swarm launcher, task plane, session bus,
  CDP bridge, operator dashboard.
- **Memory & context** — persistent memory bank, context portal, LanceDB.
## What's not / known gaps
- Not production-ready. Alpha software; expect breaking changes and bugs.
- Live proof not closed; no spec benchmark has validated the performance
  claims.
- HyperNexus LLC is **not yet legally formed** — nothing is filed or signed
  under that name. (United Beats LLC is the formed contracting entity.)
- The repo is large and carries dead weight: stale docs, temp files, session
  archives, duplicate harness configs.
## Getting started
Same as TormentNexus: Go toolchain + Node.js; `start.bat` / `start.sh`
launchers. See `DEPLOY.md` and `docs/` for details. For the authoritative
description of the system, read the TormentNexus README.
The underlying code is AGPL-3.0 (open core, see `LICENSE`); commercial
licensing is the point of this repo's existence.
- Canonical OSS repo: https://github.com/MDMAtk/TormentNexus
- Primary commercial mirror: https://gitlab.com/HyperNexusLLC/HyperNexus
- Site: https://hypernexus.site
- Author: https://robertpelloni.com
