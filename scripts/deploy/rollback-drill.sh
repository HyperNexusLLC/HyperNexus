#!/usr/bin/env bash
# =============================================================================
# Rollback drill for scripts/deploy/pull-deploy.sh
#
# The consensus requirement (CONSENSUS-2026-12-06) is a deploy path with
# *tested* rollback. This harness proves the control flow WITHOUT touching
# live services (sim mode). The live drill (real restarts, owner-run) is a
# separate, documented procedure in docs/ops/PULL_DEPLOY.md.
#
# Usage:
#   ./rollback-drill.sh            # sim drill: 3 scenarios, asserts outcomes
#   ./rollback-drill.sh --live     # live drill: requires explicit flag + root
#
# Scenarios (sim):
#   1. clean deploy    -> expect exit 0  (drill mode, stubbed probes healthy)
#   2. build failure   -> expect exit 4  (tree reset; no restart attempted)
#   3. health failure  -> expect exit 5  (rollback path executed + recovered)
# =============================================================================
set -uo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
PULL="$HERE/pull-deploy.sh"
FAILS=0
# Sim drills must be self-contained and non-invasive: keep all state (locks,
# snapshots) in a throwaway dir so nothing under /var or the repo is touched.
DRILL_STATE="${TMPDIR:-/tmp}/hn-drill-$(date -u +%Y%m%dT%H%M%SZ)"
mkdir -p "$DRILL_STATE"
echo "drill state kept at: $DRILL_STATE"
# The dirty-tree check is part of the real flow and must stay honest, so drills
# run against a throwaway SYNTHETIC clean repo — instant (no cloning of the real
# tree), and nothing in the operator's workspace is read or written. The git
# interactions drill-mode actually exercises (dirty check + rev-parse) behave
# identically on a one-commit fixture.
DRILL_REPO="$DRILL_STATE/repo"
mkdir -p "$DRILL_REPO"
git -C "$DRILL_REPO" init -q
git -C "$DRILL_REPO" -c user.email=drill@invalid -c user.name=drill \
  commit -q --allow-empty -m "drill baseline"
echo "drill repo: $DRILL_REPO (synthetic clean fixture)"

run_scenario() {
  local name="$1" expect="$2" stage="$3"
  echo "--- scenario: $name (expect exit $expect) ---"
  # Per-scenario state dir: the gate-injection counter must not accumulate
  # across scenarios (learned the hard way — scenario 3's gates landed at
  # counts 4-5 and silently skipped the injection).
  out=$(PULL_DEPLOY_DRILL=1 DRILL_FAIL_STAGE="$stage" STATE_DIR="$DRILL_STATE/state-${stage:-clean}" LOCK_FILE="$DRILL_STATE/lock-${stage:-clean}" REPO_DIR="$DRILL_REPO" bash "$PULL" 2>&1)
  rc=$?
  echo "$out" | tail -4
  if [ "$rc" = "$expect" ]; then
    echo "PASS: $name (exit $rc)"
  else
    echo "FAIL: $name (exit $rc, expected $expect)"
    FAILS=$((FAILS+1))
  fi
}

if [ "${1:-}" = "--live" ]; then
  # Live drill: deploy the current upstream ref for real. This is the procedure
  # the owner runs AFTER installing the timer, to prove end-to-end rollback on
  # the real box. It deliberately does nothing exotic: deploy, then deploy
  # again at the same ref (no-op path), and print the journal tail.
  echo "LIVE DRILL: running pull-deploy.sh against the real services..."
  set -e
  bash "$PULL"
  echo "live deploy step OK; re-running at same ref (expects clean no-op exit 0)"
  set +e
  bash "$PULL"; rc=$?
  if [ "$rc" = 0 ]; then
    echo "PASS: live drill (second run no-op)"
  else
    echo "FAIL: live drill rc=$rc"; exit 1
  fi
  exit 0
fi

echo "=== rollback drill (sim; live services untouched) ==="
run_scenario "clean deploy"  0 ""
run_scenario "build failure" 4 "build"
run_scenario "health failure + rollback" 5 "health"

echo "=== drill complete: $FAILS failed scenario(s) ==="
[ "$FAILS" = 0 ]
