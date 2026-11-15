package tools

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHandleRepomapCacheAndWriteInvalidation(t *testing.T) {
	dir := t.TempDir()
	fileA := filepath.Join(dir, "alpha.go")

	if _, err := HandleWriteFile(context.Background(), map[string]interface{}{
		"path":    fileA,
		"content": "package demo\n\nfunc AlphaSymbol() {}\n",
	}); err != nil {
		t.Fatalf("write alpha.go: %v", err)
	}

	resp1, err := HandleRepomap(context.Background(), map[string]interface{}{
		"dir":       dir,
		"max_files": 10,
	})
	if err != nil || len(resp1.Content) == 0 || !strings.Contains(resp1.Content[0].Text, "AlphaSymbol") {
		t.Fatalf("unexpected initial repomap: err=%v resp=%#v", err, resp1)
	}

	// Warm cache hit should execute in well under 5ms.
	start := time.Now()
	respWarm, err := HandleRepomap(context.Background(), map[string]interface{}{
		"dir":       dir,
		"max_files": 10,
	})
	elapsed := time.Since(start)
	if err != nil || respWarm.Content[0].Text != resp1.Content[0].Text {
		t.Fatalf("warm repomap mismatch: err=%v", err)
	}
	if elapsed > 10*time.Millisecond {
		t.Fatalf("expected cached repomap hit <10ms, took %v", elapsed)
	}

	// Editing via HandleApplySearchReplace must invalidate the cache so new symbol appears immediately.
	if _, err := HandleApplySearchReplace(context.Background(), map[string]interface{}{
		"file_path":     fileA,
		"search_block":  "func AlphaSymbol() {}",
		"replace_block": "func AlphaSymbol() {}\n\nfunc BetaInvalidatedSymbol() {}",
	}); err != nil {
		t.Fatalf("apply_search_replace: %v", err)
	}

	respAfter, err := HandleRepomap(context.Background(), map[string]interface{}{
		"dir":       dir,
		"max_files": 10,
	})
	if err != nil || !strings.Contains(respAfter.Content[0].Text, "BetaInvalidatedSymbol") {
		t.Fatalf("expected invalidated repomap to include BetaInvalidatedSymbol, got: %v", respAfter)
	}
}
