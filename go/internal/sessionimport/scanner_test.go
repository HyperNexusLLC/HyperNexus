package sessionimport

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestScanWithCandidatesAndLargeJSONLSampling(t *testing.T) {
	workspace := t.TempDir()
	home := t.TempDir()

	piDir := filepath.Join(home, ".pi", "agent", "sessions")
	if err := os.MkdirAll(piDir, 0o755); err != nil {
		t.Fatalf("mkdir pi sessions failed: %v", err)
	}

	// Create a >4MB JSONL session file (> maxFullValidateBytes) to exercise bounded 256KB sample validation.
	line := []byte(`{"role":"assistant","model":"muse-spark-1.3","content":"hello from pi session"}` + "\n")
	repeatCount := (maxFullValidateBytes / len(line)) + 100
	largePayload := bytes.Repeat(line, repeatCount)
	largeFile := filepath.Join(piDir, "session-large.jsonl")
	if err := os.WriteFile(largeFile, largePayload, 0o644); err != nil {
		t.Fatalf("write large jsonl failed: %v", err)
	}

	scanner := NewScanner(workspace, home, 20)
	candidates, results, err := scanner.ScanWithCandidates()
	if err != nil {
		t.Fatalf("ScanWithCandidates failed: %v", err)
	}
	if len(candidates) != 1 || len(results) != 1 {
		t.Fatalf("expected 1 candidate and 1 validation result, got %d / %d", len(candidates), len(results))
	}
	if !results[0].Valid || results[0].SourceTool != "pi" {
		t.Fatalf("expected valid pi session result, got %#v", results[0])
	}
	foundMuse := false
	for _, m := range results[0].DetectedModels {
		if m == "muse" {
			foundMuse = true
		}
	}
	if !foundMuse {
		t.Fatalf("expected muse model hint detected in sampled prefix, got %#v", results[0].DetectedModels)
	}
}
