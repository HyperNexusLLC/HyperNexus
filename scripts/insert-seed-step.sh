#!/usr/bin/env bash
# Insert the registry-seed step into start.sh before the "3. Install
# Dependencies" section. Kept as a script file because the harness wraps
# one-liners in bash -c "..." and the nested quotes in shell blocks get
# mangled on the way through.
set -eu

TARGET=~/workspace/HyperNexus2old/start.sh
MARKER='# ── 3. Install Dependencies'

# Guard against double-insertion if this is ever re-run.
if grep -q 'Seeding registry databases' "$TARGET"; then
  echo "seed step already present - nothing to do"
  exit 0
fi

SEED_FILE=/tmp/seed_block.sh
cat > "$SEED_FILE" <<'BLOCK'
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

BLOCK

# Splice: everything before the marker, then the seed block, then the rest.
awk -v marker="$MARKER" '
  index($0, marker) == 1 && !done {
    while ((getline line < "/tmp/seed_block.sh") > 0) print line
    close("/tmp/seed_block.sh")
    done = 1
  }
  { print }
' "$TARGET" > /tmp/start_new.sh

mv /tmp/start_new.sh "$TARGET"
chmod +x "$TARGET"

echo "inserted"
echo "--- step order now ---"
grep -n '^\s*echo "\[' "$TARGET" | sed 's/^/  /'
echo "--- syntax check ---"
bash -n "$TARGET" && echo "  bash -n: OK" || echo "  bash -n: FAILED"
