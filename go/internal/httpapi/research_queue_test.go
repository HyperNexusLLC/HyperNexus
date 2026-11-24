package httpapi

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/config"
)

func writeIngestionStatus(t *testing.T, root string) {
	t.Helper()
	dir := filepath.Join(root, "scripts")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	doc := map[string]any{
		"processed": []string{},
		"pending":   []string{"https://example.com/pending"},
		"failed": []map[string]any{
			{"url": "https://example.com/a", "error": "boom", "attempts": 2, "custom": "keep-me"},
			{"url": "https://example.com/b", "error": "bang", "attempts": 1},
		},
		"unknownTop": "preserve",
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ingestion-status.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

func readIngestionStatus(t *testing.T, root string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, "scripts", "ingestion-status.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestLocalResearchMoveFailedSingleAndAll(t *testing.T) {
	root := t.TempDir()
	writeIngestionStatus(t, root)
	server := &Server{cfg: config.Config{WorkspaceRoot: root}}

	moved, err := server.localResearchMoveFailed("https://example.com/a", false)
	if err != nil {
		t.Fatal(err)
	}
	if moved != 1 {
		t.Fatalf("moved = %d, want 1", moved)
	}
	doc := readIngestionStatus(t, root)
	if got := len(doc["failed"].([]any)); got != 1 {
		t.Fatalf("failed remaining = %d, want 1", got)
	}
	if got := len(doc["pending"].([]any)); got != 2 {
		t.Fatalf("pending = %d, want 2", got)
	}
	if doc["unknownTop"] != "preserve" {
		t.Fatal("unknown top-level field was not preserved")
	}

	moved, err = server.localResearchMoveFailed("", true)
	if err != nil {
		t.Fatal(err)
	}
	if moved != 1 {
		t.Fatalf("retry-all moved = %d, want 1", moved)
	}
	doc = readIngestionStatus(t, root)
	if got := len(doc["failed"].([]any)); got != 0 {
		t.Fatalf("failed after all = %d, want 0", got)
	}

	moved, err = server.localResearchMoveFailed("https://example.com/missing", false)
	if err != nil {
		t.Fatal(err)
	}
	if moved != 0 {
		t.Fatalf("missing-url moved = %d, want 0", moved)
	}
}

func TestLocalResearchMoveFailedMissingFile(t *testing.T) {
	server := &Server{cfg: config.Config{WorkspaceRoot: t.TempDir()}}
	moved, err := server.localResearchMoveFailed("https://example.com/a", false)
	if err != nil {
		t.Fatal(err)
	}
	if moved != 0 {
		t.Fatalf("moved = %d, want 0 for missing file", moved)
	}
}
