package httpapi

import (
	"os"
	"path/filepath"
	"testing"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/config"
)

// e2e audit 2026-12-08 F1: one POST /api/memory/facts/add piled FIVE identical
// store records. localAddAgentMemoryEntry coalesced duplicates only for
// hook/telemetry metadata, so ordinary fact writes forked a fresh record per
// call. Identity is (type, namespace, content) for EVERY write now — the
// content-addressed contract of MEMORY_PORTABILITY.md / deriveMemID: repeats
// merge into the existing record instead of forking a copy.
func TestLocalAddAgentMemoryEntry_CoalescesIdenticalContent(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".hypernexus", "agent_memory"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	s := &Server{cfg: config.Config{WorkspaceRoot: root}}
	meta := map[string]any{"source": "memory_fact", "title": "t"}

	for i := 0; i < 5; i++ {
		rec, err := s.localAddAgentMemoryEntry("identical fact body", "working", "project", meta)
		if err != nil {
			t.Fatalf("add %d: %v", i, err)
		}
		if rec.Content != "identical fact body" {
			t.Fatalf("add %d returned wrong content %q", i, rec.Content)
		}
	}

	records, err := s.localAgentMemories()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("5 identical adds -> %d records, want 1 (audit F1: one POST's writes piled 5 copies)", len(records))
	}
}

// Different content must still create distinct records — coalescing is an
// identity contract, not a catch-all.
func TestLocalAddAgentMemoryEntry_DistinctContentStaysDistinct(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".hypernexus", "agent_memory"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	s := &Server{cfg: config.Config{WorkspaceRoot: root}}

	for _, body := range []string{"fact one", "fact two", "fact three"} {
		if _, err := s.localAddAgentMemoryEntry(body, "working", "project", nil); err != nil {
			t.Fatalf("add %q: %v", body, err)
		}
	}
	records, err := s.localAgentMemories()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(records) != 3 {
		t.Fatalf("3 distinct adds -> %d records, want 3", len(records))
	}
}
