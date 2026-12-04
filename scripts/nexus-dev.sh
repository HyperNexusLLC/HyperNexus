#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

case "${HN_EDITION:-hypernexus}" in
    hypernexus|corporate) edition=hypernexus ;;
    tormentnexus) edition=tormentnexus ;;
    *)
        echo "HN_EDITION must select hypernexus or tormentnexus" >&2
        exit 2
        ;;
esac

skip_go=false
skip_install=false
for arg in "$@"; do
    case "$arg" in
        --skip-go) skip_go=true ;;
        --skip-install) skip_install=true ;;
        *) echo "Usage: $0 [--skip-go] [--skip-install]" >&2; exit 2 ;;
    esac
done

if ! $skip_install; then
    pnpm install --frozen-lockfile
    pnpm rebuild better-sqlite3
fi

if ! $skip_go; then
    node scripts/build-kernel.mjs
fi

if [ -x "bin/$edition" ]; then
    "bin/$edition" serve &
    kernel_pid=$!
    trap 'kill "$kernel_pid" 2>/dev/null || true' EXIT
fi

node apps/web/scripts/dev.mjs --port 7779
