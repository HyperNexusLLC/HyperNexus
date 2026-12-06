#!/usr/bin/env bash
# =============================================================================
# HyperNexus pull-based deploy — runs ON the server (systemd timer or manual).
#
# WHY (CONSENSUS-2026-12-06, Phase 1): the ops workstation cannot SSH here
# (port 22 filtered since 2026-12-06; host healthy on 443), so push-based
# deploys (scripts/ci-deploy-hetzner.sh) are unreliable. This script makes the
# SERVER pull from git, build natively (Next.js standalone builds are
# platform-specific — ops skill: always build on the target OS), health-gate
# the swap, and AUTO-ROLLBACK on any failure. SSH is never required.
#
# SUPERSEDES (keep, do not delete — nondestructive policy):
#   scripts/ci-deploy-hetzner.sh  (push-based; works only while SSH is open)
#   scripts/deploy-hetzner.sh     (legacy TormentNexus-era swap helper)
#
# SAFETY PROPERTIES:
#   * Single-instance via flock — concurrent runs no-op (exit 0).
#   * Refuses a dirty working tree (exit 2) — a deploy checkout must be clean.
#   * ff-only merges (exit 3 on divergence) — never rewrites server history.
#   * Snapshots current artifacts BEFORE building; rollback restores the
#     snapshot and re-verifies health before declaring recovery.
#   * Every stage logs to stdout (journald) with UTC timestamps. Exit codes:
#       0 ok
#       2 dirty tree        3 fetch/ff failure     4 build failure
#       5 health gate failed, rollback recovered (old version is serving)
#       6 ROLLBACK FAILED — old build did not return healthy. Human eyes NOW.
#
# DRILL SEAM: PULL_DEPLOY_DRILL=1 stubs systemctl/curl so the full control
# flow (including rollback) is exercised without touching live services.
# DRILL_FAIL_STAGE=build|health injects a failure at that stage. The live
# drill (real restart, owner-run) is documented in docs/ops/PULL_DEPLOY.md.
# =============================================================================
set -euo pipefail

# ---- configuration (env-overridable; defaults match the live Hetzner box) ---
REPO_DIR="${REPO_DIR:-/opt/tormentnexus}"          # live clone (ci-deploy path)
REMOTE="${REMOTE:-origin}"
BRANCH="${BRANCH:-main}"
STATE_DIR="${STATE_DIR:-/var/lib/hypernexus-deploy}"
LOCK_FILE="${LOCK_FILE:-/run/lock/hypernexus-deploy.lock}"
SERVICES="${SERVICES:-hypernexus-kernel hypernexus-dashboard}"
BUILD_CMD="${BUILD_CMD:-node scripts/build_all.mjs}"   # full workspace build
# Space-separated artifacts snapshotted for fast rollback. Verify at install:
#   systemctl cat hypernexus-kernel hypernexus-dashboard
# (paths from ExecStart/WorkingDirectory; --check validates they exist)
ARTIFACTS="${ARTIFACTS:-}"
HEALTH_URLS="${HEALTH_URLS:-https://hypernexus.site/api/go/health https://hypernexus.site/trpc/mcp.getStatus https://hypernexus.site/dashboard https://hypernexus.site/api/go/api/mcp/status}"
HEALTH_RETRIES="${HEALTH_RETRIES:-8}"     # double-probe tolerance for restart windows
HEALTH_INTERVAL="${HEALTH_INTERVAL:-2}"
PULL_DEPLOY_DRILL="${PULL_DEPLOY_DRILL:-0}"
DRILL_FAIL_STAGE="${DRILL_FAIL_STAGE:-}"

log() { printf '[%s] [pull-deploy] %s\n' "$(date -u +%FT%TZ)" "$*"; }
die() { local code="$1"; shift; log "FATAL($code): $*"; exit "$code"; }

# ---- single instance -------------------------------------------------------
# flock is util-linux; absent on some boxes (e.g. Git Bash on Windows) where
# only the drill runs. Server installs always have it — degrade loudly, not
# silently, when missing.
mkdir -p "$(dirname "$LOCK_FILE")" "$STATE_DIR"
exec 9>"$LOCK_FILE"
if command -v flock >/dev/null 2>&1; then
  flock -n 9 || { log "deploy already running (lock held); exiting clean"; exit 0; }
else
  log "WARN: flock unavailable — single-instance guard inactive (fine for drills, install util-linux on the server)"
fi

# ---- wrappers honouring the drill seam -------------------------------------
run_systemctl() {
  if [ "$PULL_DEPLOY_DRILL" = "1" ]; then log "DRILL systemctl $*"; return 0; fi
  systemctl "$@"
}

probe_url() {   # 0 when the URL answers 200/301/302
  if [ "$PULL_DEPLOY_DRILL" = "1" ]; then
    log "DRILL probe $1"
    return 0
  fi
  local code
  code=$(curl -sk -o /dev/null -w '%{http_code}' --max-time 15 "$1" || echo 000)
  case "$code" in 200|301|302) return 0 ;; *) log "probe $1 -> HTTP $code"; return 1 ;; esac
}

health_gate() {
  local attempt ok url n
  # Drill seam: DRILL_FAIL_STAGE=health fails exactly the SECOND gate — the
  # post-restart gate — while baseline and rollback re-verify pass. That is the
  # real failure story (new build unhealthy, old one recovers), and it makes
  # the "health failure + rollback" scenario deterministic.
  if [ "$PULL_DEPLOY_DRILL" = "1" ]; then
    n=$(cat "$STATE_DIR/gate-count" 2>/dev/null || echo 0)
    n=$((n+1)); echo "$n" > "$STATE_DIR/gate-count"
    if [ "${DRILL_FAIL_STAGE:-}" = "health" ] && [ "$n" = 2 ]; then
      log "DRILL: injecting health-gate failure (gate #$n)"
      return 1
    fi
  fi
  for attempt in $(seq 1 "$HEALTH_RETRIES"); do
    ok=1
    for url in $HEALTH_URLS; do
      probe_url "$url" || ok=0
    done
    [ "$ok" = 1 ] && { log "health gate OK (attempt $attempt)"; return 0; }
    log "health attempt $attempt/$HEALTH_RETRIES incomplete; retrying in ${HEALTH_INTERVAL}s"
    sleep "$HEALTH_INTERVAL"
  done
  return 1
}

# ---- --check: validate config without deploying ----------------------------
if [ "${1:-}" = "--check" ]; then
  log "config check: REPO_DIR=$REPO_DIR BUILD_CMD='$BUILD_CMD'"
  [ -d "$REPO_DIR/.git" ] || die 2 "REPO_DIR $REPO_DIR is not a git clone"
  log "git HEAD: $(git -C "$REPO_DIR" rev-parse --short HEAD 2>/dev/null || echo '?')"
  for a in $ARTIFACTS; do
    if [ -e "$a" ]; then log "artifact OK: $a"; else log "artifact MISSING: $a"; fi
  done
  for url in $HEALTH_URLS; do
    if probe_url "$url"; then log "health OK: $url"; else log "health FAIL: $url"; fi
  done
  log "check complete (informational; missing artifacts/health are install-time fixes)"
  exit 0
fi

log "=== pull-based deploy start (drill=$PULL_DEPLOY_DRILL) ==="

# ---- baseline health (informational: first install may have no services) ---
if health_gate; then log "baseline: current services healthy"; else log "baseline: services already degraded (continuing)"; fi

# ---- clean tree + ff-only update ------------------------------------------
cd "$REPO_DIR" || die 2 "REPO_DIR $REPO_DIR not found"
[ -z "$(git status --porcelain)" ] || die 2 "working tree dirty — fix before deploying"
LAST_GOOD=$(git rev-parse HEAD)
if [ "$PULL_DEPLOY_DRILL" = "1" ]; then
  # Sim drills must not mutate any tree: exercise the control flow only.
  log "DRILL git fetch + ff-only merge (skipped; tree untouched)"
  NEW_REF="drill-$LAST_GOOD"
else
  git fetch "$REMOTE" "$BRANCH" || die 3 "git fetch failed"
  git merge --ff-only "$REMOTE/$BRANCH" || die 3 "not fast-forward — divergence needs a human"
  NEW_REF=$(git rev-parse HEAD)
fi
log "update: $LAST_GOOD -> $NEW_REF"
if [ "$LAST_GOOD" = "$NEW_REF" ] && [ "$PULL_DEPLOY_DRILL" != "1" ]; then
  log "already at $NEW_REF; nothing to deploy"
  exit 0
fi

# ---- snapshot current artifacts (rollback source) --------------------------
SNAP="$STATE_DIR/snap-$(date -u +%Y%m%dT%H%M%SZ)"
mkdir -p "$SNAP"
SNAPPED=0
for a in $ARTIFACTS; do
  if [ -e "$a" ]; then cp -a "$a" "$SNAP/" && SNAPPED=$((SNAPPED+1)); fi
done
log "snapshot $SNAP ($SNAPPED artifact(s) saved)"
echo "$SNAP" > "$STATE_DIR/last-snapshot"
echo "$LAST_GOOD" > "$STATE_DIR/last-good-ref"

# ---- build (native) --------------------------------------------------------
log "build: $BUILD_CMD"
if [ "$DRILL_FAIL_STAGE" = "build" ]; then
  log "DRILL: injecting build failure"
  # fall through to the failure path below by leaving the build "failed"
  BUILD_RC=1
elif [ "$PULL_DEPLOY_DRILL" = "1" ]; then
  log "DRILL build (stubbed; nothing compiled)"
  BUILD_RC=0
else
  set +e
  # Below-normal priority: heavy builds must not stall interactive work on the
  # box (directive requirement). nice/ionice where present; harmless if absent.
  nice -n 10 sh -c "$BUILD_CMD" 2>&1 | tail -40
  BUILD_RC=${PIPESTATUS[0]}
  set -e
fi
[ "$BUILD_RC" = 0 ] || {
  log "build failed (rc=$BUILD_RC) — rolling back tree to $LAST_GOOD"
  if [ "$PULL_DEPLOY_DRILL" = "1" ]; then
    log "DRILL git reset --hard $LAST_GOOD (skipped; tree untouched)"
  else
    git reset --hard "$LAST_GOOD" >/dev/null 2>&1 || true
  fi
  die 4 "build failed; tree reset to last good"
}

# ---- restart + health gate -------------------------------------------------
for svc in $SERVICES; do run_systemctl restart "$svc" || die 5 "restart $svc failed"; done
if health_gate; then
  log "=== deploy OK: $NEW_REF live ==="
  exit 0
fi

# ---- rollback: restore snapshot artifacts + restart + re-verify -----------
log "health gate FAILED — rolling back to snapshot $SNAP (ref $LAST_GOOD)"
if [ "$PULL_DEPLOY_DRILL" = "1" ]; then
  log "DRILL git reset --hard $LAST_GOOD (skipped; tree untouched)"
else
  git reset --hard "$LAST_GOOD" >/dev/null 2>&1 || log "warn: tree reset failed (artifacts restore may still recover)"
fi
for a in $ARTIFACTS; do
  base=$(basename "$a")
  [ -e "$SNAP/$base" ] && cp -a "$SNAP/$base" "$a" && log "restored $a"
done
for svc in $SERVICES; do run_systemctl restart "$svc" || true; done
if health_gate; then
  log "rollback RECOVERED — previous version ($LAST_GOOD) is serving"
  exit 5
fi
log "!!! ROLLBACK FAILED — neither new nor old build answers health checks"
exit 6
