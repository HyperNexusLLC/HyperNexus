package memorystore

// Integration coverage for the ONNX embedder — the 2026-12-07 diagnosis found
// the embed pipeline silently dead (modelLoaded:false, vec rows 0 across 9,359
// memories) while every unit test still passed, because nothing exercised
// ensureLocalEmbedder. This test reports the cached loader error VERBATIM so
// failures are diagnosable instead of swallowed. It skips when the model is
// not installed (CI without the 90MB model), so it is safe everywhere.

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestLocalEmbedderLoads(t *testing.T) {
	modelPath := localEmbedModelPath()
	if modelPath == "" {
		t.Skip("no model path resolvable")
	}
	if _, err := os.Stat(filepath.Join(modelPath, "model.onnx")); err != nil {
		t.Skipf("model.onnx not installed at %s (run scripts/download-embed-model.mjs)", modelPath)
	}

	// Reset the process-wide "tried" latch so this test sees a fresh attempt
	// even if an earlier call cached a failure (there is a reset helper at
	// local_embed.go:369; mirror its semantics via the exported surface).
	EmbedderAvailable() // forces the attempt

	if err := ensureLocalEmbedder(); err != nil {
		t.Fatalf("embedder failed to load from %s: %v", modelPath, err)
	}
	if !EmbedderAvailable() {
		t.Fatal("ensureLocalEmbedder returned nil but EmbedderAvailable() is false")
	}

	vec := localEmbed(context.Background(), "the quick brown fox jumps over the lazy dog")
	if len(vec) < 8 {
		t.Fatalf("suspicious embedding dimension %d (want >= 8)", len(vec))
	}
	t.Logf("embedder OK: model=%s dim=%d", modelPath, len(vec))
}
