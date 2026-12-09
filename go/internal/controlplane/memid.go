package controlplane

// Canonical content-addressed memory identity (FNV-1a, mem- prefixed).
//
// This is THE implementation. httpapi.deriveMemID delegates here, and every
// vault write path mints through it — so one rule holds everywhere: same
// content => same id => upsert / INSERT OR IGNORE becomes a TRUE no-op.
// Before 2026-12-08 the write paths time-minted ids (mem-add-<unixnano>,
// mem-<unixnano>), so every re-store forked a fresh row and single facts
// accumulated 2-4 physical copies (surfacing as duplicate search hits).
//
// Why controlplane and not httpapi or memorystore: both are writers and
// neither may import the other (memorystore is the lower layer); controlplane
// is the shared root both already depend on.
//
// The mem- prefix is load-bearing: extract_relations recognizes it.

import (
	"fmt"
	"hash/fnv"
)

// DeriveMemID returns the stable identity for a memory's content. Callers
// must derive from the PLAINTEXT (before any at-rest encryption) so the same
// fact keeps the same id across key rotations.
func DeriveMemID(content string) string {
	h := fnv.New64a()
	_, _ = h.Write([]byte(content))
	return fmt.Sprintf("mem-%016x", h.Sum64())
}
