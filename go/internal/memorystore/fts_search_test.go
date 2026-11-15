package memorystore

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/controlplane"
)

func TestFTSMemorySearchIdentifierAndPunctuationQueries(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "fts_test.db")
	vs, err := NewVectorStore(dbPath)
	if err != nil {
		t.Fatalf("NewVectorStore: %v", err)
	}
	defer vs.Close()

	fts, err := NewFTSMemorySearch(vs.DB())
	if err != nil {
		t.Fatalf("NewFTSMemorySearch: %v", err)
	}

	records := []controlplane.L2VaultRecord{
		{
			ID:         "mem-v73",
			SessionID:  "s1",
			Type:       controlplane.MemoryLongTerm,
			Kind:       "fact",
			Category:   "release",
			Tags:       "v1.0.73,meta-oauth,session-bus",
			Content:    "Shipped v1.0.73 with meta/muse-spark-1.3-contributor OAuth auto-mint on http://127.0.0.1:7778/v1 and mcp_server.go parity.",
			Importance: 0.9,
			HeatScore:  100,
			CreatedAt:  time.Now(),
		},
		{
			ID:         "mem-bus",
			SessionID:  "s1",
			Type:       controlplane.MemoryLongTerm,
			Kind:       "fact",
			Category:   "architecture",
			Tags:       "session-bus,fleet-ctl",
			Content:    "Cross-harness coordination uses addons/shared/session-bus.mjs and cdp-bridge.mjs.",
			Importance: 0.8,
			HeatScore:  80,
			CreatedAt:  time.Now(),
		},
	}
	for _, r := range records {
		if err := vs.Commit(ctx, r); err != nil {
			t.Fatalf("Commit(%s): %v", r.ID, err)
		}
	}

	cases := []struct {
		name    string
		query   string
		wantMin int
		wantID  string
	}{
		{"dotted version", "v1.0.73", 1, "mem-v73"},
		{"hyphenated session-bus", "session-bus", 2, ""},
		{"slash+dot+hyphen model id", "meta/muse-spark-1.3-contributor", 1, "mem-v73"},
		{"url with colon and slashes", "http://127.0.0.1:7778/v1", 1, "mem-v73"},
		{"filename with dot", "mcp_server.go", 1, "mem-v73"},
		{"natural question with arrow and punctuation", "how does session-bus -> fleet-ctl work?", 1, "mem-bus"},
		{"partial multi-word OR fallback", "v1.0.73 nonexistenttokenxyz", 1, "mem-v73"},
		{"explicit prefix wildcard", "ship*", 1, "mem-v73"},
		{"explicit NOT operator", "session-bus NOT v1.0.73", 1, "mem-bus"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := fts.Search(ctx, tc.query, false, 10, 0)
			if err != nil {
				t.Fatalf("Search(%q) returned error: %v", tc.query, err)
			}
			if len(resp.Results) < tc.wantMin {
				t.Fatalf("Search(%q): got %d results (total=%d), want >= %d (norm=%q)", tc.query, len(resp.Results), resp.Total, tc.wantMin, NormalizeFTS5Query(tc.query))
			}
			if tc.wantID != "" && resp.Results[0].Record.ID != tc.wantID {
				t.Fatalf("Search(%q): top hit = %q, want %q", tc.query, resp.Results[0].Record.ID, tc.wantID)
			}
		})
	}
}

func TestScratchpadPrefixScan(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "scratch_prefix.db")
	vs, err := NewVectorStore(dbPath)
	if err != nil {
		t.Fatalf("NewVectorStore: %v", err)
	}
	defer vs.Close()

	_ = vs.SetScratchpadValue(ctx, "bus:reg:s1", `{"id":"s1"}`)
	_ = vs.SetScratchpadValue(ctx, "bus:reg:s2", `{"id":"s2"}`)
	_ = vs.SetScratchpadValue(ctx, "bus:msg:m1", `{"msg":"m1"}`)
	_ = vs.SetScratchpadValue(ctx, "goal", "ship v1.0.74")

	regs, err := vs.GetScratchpadPrefix(ctx, "bus:reg:")
	if err != nil {
		t.Fatalf("GetScratchpadPrefix: %v", err)
	}
	if len(regs) != 2 || regs["bus:reg:s1"] == "" || regs["bus:reg:s2"] == "" {
		t.Fatalf("unexpected prefix map: %#v", regs)
	}
	if err := vs.DeleteScratchpadKey(ctx, "bus:reg:s1"); err != nil {
		t.Fatalf("DeleteScratchpadKey: %v", err)
	}
	regsAfter, _ := vs.GetScratchpadPrefix(ctx, "bus:reg:")
	if len(regsAfter) != 1 {
		t.Fatalf("expected 1 remaining reg, got %#v", regsAfter)
	}
}

func TestSemanticSearchAndColdArchivePunctuatedQueriesAndEmbedStats(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "vault_reopen.db")

	vs1, err := NewVectorStore(dbPath)
	if err != nil {
		t.Fatalf("NewVectorStore(1): %v", err)
	}
	now := time.Now().UTC()
	if err := vs1.Commit(ctx, controlplane.L2VaultRecord{
		ID:             "v78-1",
		SessionID:      "s1",
		Type:           controlplane.MemoryLongTerm,
		Kind:           "fact",
		Category:       "project",
		Tags:           "v1.0.78,session-bus",
		Content:        "Shipped v1.0.78 session-bus optimization for meta/muse-spark-1.3-contributor on 127.0.0.1:7778",
		Importance:     0.9,
		HeatScore:      50,
		LastAccessedAt: now,
		CreatedAt:      now,
	}); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	_ = vs1.Close()

	// Reopen DB so l1Cache is empty and SemanticSearch exercises l2_vault_fts directly.
	vs2, err := NewVectorStore(dbPath)
	if err != nil {
		t.Fatalf("NewVectorStore(2): %v", err)
	}
	defer vs2.Close()

	_, _, _, missesBefore := EmbedCacheStats()
	for _, q := range []string{
		"v1.0.78",
		"session-bus",
		"meta/muse-spark-1.3-contributor",
		"127.0.0.1:7778",
		"v1.0.78 nonexistenttokenxyz",
	} {
		hits, sErr := vs2.SemanticSearch(ctx, q, 5)
		if sErr != nil {
			t.Fatalf("SemanticSearch(%q) error: %v", q, sErr)
		}
		if len(hits) == 0 || hits[0].ID != "v78-1" {
			t.Fatalf("SemanticSearch(%q) got %#v, want top hit v78-1", q, hits)
		}
	}
	if !EmbedderAvailable() {
		_, _, _, missesAfter := EmbedCacheStats()
		if missesAfter != missesBefore {
			t.Fatalf("expected 0 fake embedCache misses when model.onnx unavailable, got before=%d after=%d", missesBefore, missesAfter)
		}
	}

	// Verify L3 ColdArchive SearchCold handles punctuated/OR-fallback queries too.
	cold, err := NewColdArchive(filepath.Join(tmpDir, "cold.db"))
	if err != nil {
		t.Fatalf("NewColdArchive: %v", err)
	}
	defer cold.Close()
	if err := cold.Archive(ctx, controlplane.L2VaultRecord{
		ID:         "cold-78",
		SessionID:  "s1",
		Kind:       "fact",
		Category:   "project",
		Tags:       "v1.0.78,cold-archive",
		Content:    "Archived v1.0.78 cold-archive record on 127.0.0.1:7778",
		Importance: 0.5,
		HeatScore:  10,
		CreatedAt:  now,
	}); err != nil {
		t.Fatalf("Archive: %v", err)
	}
	for _, q := range []string{"v1.0.78", "cold-archive", "127.0.0.1:7778", "v1.0.78 missingwordxyz"} {
		cHits, cErr := cold.SearchCold(ctx, q, 5)
		if cErr != nil {
			t.Fatalf("SearchCold(%q) error: %v", q, cErr)
		}
		if len(cHits) == 0 || cHits[0].ID != "cold-78" {
			t.Fatalf("SearchCold(%q) got %#v, want cold-78", q, cHits)
		}
	}
}
