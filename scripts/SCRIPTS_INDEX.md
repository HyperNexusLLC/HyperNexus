# Scripts Index — HyperNexus

Organized by category. Archived scripts are in `archive/2026-10-cleanup/`.

> **2026-11-16 archive (Muse, nondestructive — moves only, nothing deleted):** one-off outreach data artifacts with no code references (`reddit_threads.json`, `reddit_target_threads.json`, `reddit_reply_queue.json`, `response_tracking.json`, and the 10 generated `linkedin_article_*.json` files) moved to `scripts/archive/data-2026-11/`. Kept in place because live scripts read them: `atlas.db` (`bobbybookmarks_sync.py`, `ingest_bobbybookmarks.py`), `content_calendar.json` (`content_calendar.py`, `daily_status.py`), `x_dm_targets.json` (`x_dm_outreach.py`), `incoming_resources.txt` (ingest scripts). One-off `bin/` scratch helpers (extract/patch/peek/scan/read/probe one-shots with no external references) moved to `bin/archive/2026-11/`; all `bin/test-*.mjs` batteries, kernel binaries, CDP and swap/restart scripts stay in `bin/` because harnesses and docs reference those paths.

## Build & Deploy
| Script | Purpose |
|--------|---------|
| `build.cjs` | Main build orchestrator |
| `build_all.mjs` | Full workspace build |
| `build_startup.mjs` | Startup build (stale) |
| `ci-deploy-hetzner.sh` | CI/CD Hetzner deployment |
| `create-deploy-package.sh` | Create deployment package |
| `deploy-hetzner.sh` | Deploy to Hetzner |
| `deploy/pull-deploy.sh` | **CANONICAL** server-side pull deploy: git pull → native build → health gate → auto-rollback (SSH-independent; see `docs/ops/PULL_DEPLOY.md`) |
| `deploy/rollback-drill.sh` | Rollback drill harness (sim: 3 scenarios, non-invasive; `--live` for the owner-run live drill) |
| `deploy/hypernexus-deploy.{service,timer}` | systemd units for the pull deploy (10m poll, Nice=10) |
| `archive/2026-11/deploy-restart-kernel.sh` | ARCHIVED 2026-11-16: server-side restart helper; superseded by `bin/swap-kernel.ps1` + watchdog (its `pkill -9 -f hypernexus` contradicts exact-swap discipline — do not resurrect as-is) |
| `archive/2026-11/deploy-v1011.sh` | ARCHIVED 2026-11-16: one-off v1.0.11 Hetzner deploy; superseded by `deploy-hetzner.sh` / `ci-deploy-hetzner.sh` |
| `hetzner-setup.sh` | Hetzner server setup |
| `hetzner-rename.sh` | Hetzner hostname rename |
| `sync-versions.mjs` | Sync versions across packages |

## Install & Setup
| Script | Purpose |
|--------|---------|
| `install.bat` | Windows installer |
| `install.sh` | Linux installer |
| `install_all.bat` | Full Windows install |
| `install_all.ps1` | Full PowerShell install |
| `install_codewhale.bat` | CodeWhale integration |
| `install_services.bat` | Windows services |
| `install-client-support.py` | Client support setup |
| `install-gui.py` | GUI installer |
| `install-watchdog.ps1` | Watchdog installer |
| `setup.bat` | Basic setup |
| `setup.py` | Python setup |
| `setup-api-key.sh` | API key setup |

## Testing & Verification
| Script | Purpose |
|--------|---------|
| `test-all.sh` | Run all tests |
| `run_all_tests.sh` | Test runner |
| `test-final.sh` | Final verification |
| `test-billing-deployment.sh` | Billing tests |
| `test-l2-roundtrip.ps1` | L2 memory roundtrip |
| `test_marketing_cdp.py` | Marketing CDP test |
| `e2e_integration_verify.py` | E2E integration |
| `check_release_gate.mjs` | Release gate check |
| `check_extensions.ps1` | Extension check |
| `dashboard-smoke.cjs` | Dashboard smoke test |
| `benchmark.py` | Performance benchmark |
| `fix_and_test_go_tools.py` | Go tools test |

## Memory & Data
| Script | Purpose |
|--------|---------|
| `memory_local.py` | Local memory storage |
| `memory-consolidation.sh` | Memory consolidation |
| `extract-memories.py` | Extract memories |
| `migrate-memories.py` | Migrate memories |
| `rebuild-vectors.py` | Rebuild vectors |

## Marketing & Outreach
| Script | Purpose |
|--------|---------|
| `campaign_scheduler.py` | Campaign scheduling |
| `outreach_automation.py` | Outreach automation |
| `outreach_followup.py` | Follow-up emails |
| `outreach_smtp.py` | SMTP outreach |
| `outreach_targeted.py` | Targeted outreach |
| `outreach_top100.py` | Top 100 outreach |
| `autonomous_marketing.py` | Auto marketing |
| `linkedin-posts.md` | LinkedIn content |
| `post_linkedin_article.py` | Post to LinkedIn |
| `reddit_outreach.py` | Reddit outreach |
| `x_dm_outreach.py` | X/Twitter DMs |
| `daily_status.py` | Daily status report |

## Monitoring & Health
| Script | Purpose |
|--------|---------|
| `monitor.sh` | System monitoring |
| `health-monitor.sh` | Health monitoring |
| `health-dashboard.ps1` | Health dashboard |
| `kernel-watchdog.ps1` | Kernel watchdog |
| `watchdog.py` | Python watchdog |
| `catalog-status.sh` | Catalog status |
| `check-mcp-tools.sh` | MCP tools check |
| `check-search-bridge.sh` | Search bridge check |

## Content & Blog
| Script | Purpose |
|--------|---------|
| `gen-blog.py` | Generate blog |
| `gen-catalog-page.py` | Generate catalog |
| `content_calendar.py` | Content calendar |
| `directory_submissions.py` | Directory submissions |
| `find-relevant-threads.py` | Thread finder |
| `enrich-catalog.py` | Enrich catalog |
| `enrich-mimo.py` | Enrich MiMo |
| `scrape-all-registries.py` | Scrape registries |
| `scrape-mcp-servers.py` | Scrape MCP servers |
| `scrape-mega.py` | Mega scrape |
| `scrape-more.py` | Additional scrape |

## Utilities
| Script | Purpose |
|--------|---------|
| `tn.py` | TN CLI utility |
| `template-loader.py` | Template loader |
| `check_responses.py` | Response checker |
| `check-placeholder-regressions.mjs` | Placeholder check |
| `verify_dev_readiness.mjs` | Dev readiness |
| `embedder-healthcheck.mjs` | Embedder health |
| `dev_tabby_ready.mjs` | Tabby readiness |
| `publish-all-npm.js` | NPM publisher |
| `cleanup_repo.sh` | Repo cleanup |
| `add-stripe-checkout.py` | Stripe checkout |
| `update_stripe_keys.py` | Stripe keys |
| `update-stripe-key.sh` | Stripe key update |
| `bobbybookmarks_sync.py` | Bookmarks sync |
| `ingest_bobbybookmarks.py` | Ingest bookmarks |
| `swarm_v7.py` | Swarm v7 |
| `llm_reply.py` | LLM reply |
| `assimilate_all_resources.py` | Resource assimilation |
| `scan_ai_tools.ps1` | AI tools scan |
| `referral-status.sh` | Referral status |
| `growth-dashboard.sh` | Growth dashboard |

## Archive note (2026-11-16, v1.0.84)

Archived nondestructively to `bin/archive/2026-11/`: `kernel-live.err.log`, `kernel-live.out.log` (superseded Nov-12 kernel logs), `hypernexus-new.exe~` / `hypernexus.exe~` (editor binary backups), `_muse-coord.log`. All untracked, unreferenced (`bin/_syntax_check.js` kept: referenced by `bin/test-syntax.mjs`).
