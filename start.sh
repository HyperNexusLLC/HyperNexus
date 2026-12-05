#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$SCRIPT_DIR"

VER=$(cat VERSION 2>/dev/null || echo "dev")

echo "╔════════════════════════════════════════════════╗"
echo "║         HyperNexus v${VER}                                  ║"
echo "║         TormentNexus TORMENTNEXUS v${VER}                   ║"
echo "║         The Neural Operating System            ║"
echo "╚════════════════════════════════════════════════╝"
echo ""

# ── 1. Build Go Sidecar ──────────────────────────
if command -v go &>/dev/null; then
	echo "[1/6] Building Go sidecar..."
	(cd go && go build -ldflags "-s -w -X gitlab.com/HyperNexusLLC/HyperNexus/internal/buildinfo.Version=${VER}" -buildvcs=false -o ../bin/hypernexus ./cmd/nexus 2>/dev/null) && echo "      ✓ bin/hypernexus built" || echo "      [WARN] Go build failed"
	echo "[1/4] Building Go kernel..."
	(cd go && go build -ldflags "-s -w -X gitlab.com/HyperNexusLLC/HyperNexus/internal/buildinfo.Version=${VER}" -buildvcs=false -o ../bin/hypernexus ./cmd/tormentnexus 2>/dev/null) && echo "      ✓ bin/hypernexus built" || echo "      [WARN] Go build failed"
else
	echo "[1/6] Go not found — skipping sidecar build."
fi

# ── 2. Seed Registry Databases ───────────────────────────────────────
# WHY: the registry .db files are runtime state and are no longer tracked in
# git (see .gitignore "Database runtime"). They ship as the registry-seed
# addon pack instead, so a fresh clone has none on disk. Fetch them here,
# before anything tries to open a connection. Idempotent: a verified cache is
# a no-op, so repeat runs cost almost nothing.
# Set HYPERNEXUS_SKIP_SEED=1 to bypass (offline use, or when the app is
# expected to bootstrap an empty registry itself).
echo "[2/6] Seeding registry databases..."
HYPERNEXUS_SKIP_SEED="${HYPERNEXUS_SKIP_SEED:-0}"
if [ "$HYPERNEXUS_SKIP_SEED" = "1" ]; then
	echo "      Skipping (HYPERNEXUS_SKIP_SEED=1)"
elif command -v node &>/dev/null && [ -f scripts/fetch-registry-seed.mjs ]; then
	# Non-fatal by design: a network outage or a rate limit must not stop the
	# app from starting. The registry is regenerable - FTS5 is initialised at
	# startup and state is re-ingested - so a missing seed degrades to an empty
	# registry rather than a hard failure.
	node scripts/fetch-registry-seed.mjs 2>&1 | sed 's/^/      /' ||
		echo "      [WARN] registry seed unavailable - starting with an empty registry"
else
	echo "      node or fetch-registry-seed.mjs not found - skipping"
fi

# ── 3. Install Dependencies ──────────────────────
echo "[3/6] Installing dependencies..."
HYPERNEXUS_SKIP_INSTALL="${HYPERNEXUS_SKIP_INSTALL:-0}"
if [ "$HYPERNEXUS_SKIP_INSTALL" = "1" ]; then
	echo "      Skipping (HYPERNEXUS_SKIP_INSTALL=1)"
# ── 2. Install Dependencies ──────────────────────
echo "[2/5] Installing dependencies..."
TORMENTNEXUS_SKIP_INSTALL="${TORMENTNEXUS_SKIP_INSTALL:-0}"
if [ "$TORMENTNEXUS_SKIP_INSTALL" = "1" ]; then
	echo "      Skipping (TORMENTNEXUS_SKIP_INSTALL=1)"
else
	pnpm install --frozen-lockfile 2>/dev/null || pnpm install
fi

# ── 4. Rebuild native modules ────────────────────
echo "[4/6] Rebuilding native modules..."
HYPERNEXUS_SKIP_NATIVE="${HYPERNEXUS_SKIP_NATIVE:-0}"
if [ "$HYPERNEXUS_SKIP_NATIVE" != "1" ]; then
# ── 3. Rebuild native modules ────────────────────
echo "[3/5] Rebuilding native modules..."
TORMENTNEXUS_SKIP_NATIVE="${TORMENTNEXUS_SKIP_NATIVE:-0}"
if [ "$TORMENTNEXUS_SKIP_NATIVE" != "1" ]; then
	pnpm rebuild better-sqlite3 2>/dev/null || true
fi

# ── 5. Build TypeScript ───────────────────────────
echo "[5/6] Building TypeScript..."
HYPERNEXUS_SKIP_BUILD="${HYPERNEXUS_SKIP_BUILD:-0}"
if [ "$HYPERNEXUS_SKIP_BUILD" != "1" ]; then
	pnpm run build:workspace 2>/dev/null || {
		pnpm -C packages/core exec tsc
		pnpm -C packages/cli exec tsc
	} || true
fi

# ── 6. Launch Services ────────────────────────────
echo "[6/6] Starting services..."

HYPERNEXUS_PORT="${HYPERNEXUS_PORT:-4000}"

# Start Go sidecar in background
if [ -x bin/hypernexus ]; then
	echo "      Starting Go sidecar on port 4300..."
	bin/hypernexus -port 4300 &>/dev/null &
	GO_PID=$!
fi

echo "      Starting TS control plane on port ${HYPERNEXUS_PORT}..."
echo ""
echo "  ✓ tRPC:     http://0.0.0.0:${HYPERNEXUS_PORT}/trpc"
echo "  ✓ REST:     http://0.0.0.0:${HYPERNEXUS_PORT}/api"
echo "  ✓ Go:       http://127.0.0.1:4300/api/index"
echo "  ✓ Dashboard: http://localhost:7779/dashboard"
echo ""
echo "  Press Ctrl+C to stop all services."
echo ""

cleanup() {
	echo ""
	echo "Shutting down..."
	[ -n "${GO_PID:-}" ] && kill "$GO_PID" 2>/dev/null
	exit 0
}
trap cleanup SIGINT SIGTERM

node packages/cli/dist/cli/src/index.js start --port "$HYPERNEXUS_PORT" "$@"
node packages/cli/dist/cli/src/index.js start --port "$TORMENTNEXUS_PORT" "$@"
