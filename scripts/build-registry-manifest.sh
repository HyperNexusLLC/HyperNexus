#!/usr/bin/env bash
# Rebuild manifest.json with a top-level "pack" block describing the single
# downloadable tarball, keeping the per-file sha256 list for post-extract
# verification. Kept as a script file because the harness wraps one-liners in
# bash -c "..." and the nested quotes in JSON/printf get mangled.
set -eu

STAGE=$(cat /tmp/registry_stage_path)
OUT=/j/backups/registry-seed-pack-20261203
REPO=~/workspace/HyperNexus2old

PACK_SHA=$(sha256sum "$OUT/registry-seed-1.0.5.tar.gz" | cut -d' ' -f1)
PACK_SZ=$(stat -c '%s' "$OUT/registry-seed-1.0.5.tar.gz")

cd "$STAGE"

{
  printf '{\n'
  printf '  "schema": 1,\n'
  printf '  "name": "tormentnexus-registry-seed",\n'
  printf '  "version": "1.0.5",\n'
  printf '  "generated": "%s",\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  printf '  "description": "TormentNexus registry database seed pack. Replaces git-LFS-tracked .db state with one downloadable tarball, extracted locally, every file verified by sha256.",\n'
  printf '  "pack": {\n'
  printf '    "name": "registry-seed-1.0.5.tar.gz",\n'
  printf '    "url": "https://github.com/HyperNexusLLC/HyperNexus/releases/download/v1.0.5-registry-seed/registry-seed-1.0.5.tar.gz",\n'
  printf '    "sha256": "%s",\n' "$PACK_SHA"
  printf '    "size": %s,\n' "$PACK_SZ"
  printf '    "format": "tar.gz"\n'
  printf '  },\n'
  printf '  "files": [\n'

  first=1
  for f in $(find db -type f | sort); do
    sha=$(sha256sum "$f" | cut -d' ' -f1)
    sz=$(stat -c '%s' "$f")
    if [ "$first" -eq 0 ]; then printf ',\n'; fi
    first=0
    printf '    {"path": "%s", "sha256": "%s", "size": %s}' "${f#db/}" "$sha" "$sz"
  done

  printf '\n  ]\n}\n'
} > manifest.json

cp manifest.json "$OUT/manifest.json"
cp manifest.json "$REPO/scripts/registry-seed.manifest.json"

echo "pack sha256: $PACK_SHA"
echo "pack size:   $PACK_SZ"
echo "manifest rebuilt and synced to release dir + repo"
echo "--- pack block ---"
sed -n '/"pack"/,/^  }/p' manifest.json
echo "--- file count in manifest ---"
grep -c '"path"' manifest.json
