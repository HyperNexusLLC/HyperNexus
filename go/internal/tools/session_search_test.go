package tools

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func writeGzipFile(t *testing.T, path string, data []byte) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	defer f.Close()
	gz := gzip.NewWriter(f)
	if _, err := gz.Write(data); err != nil {
		t.Fatalf("gzip write %s: %v", path, err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("gzip close %s: %v", path, err)
	}
}

func writeArchiveRecord(t *testing.T, archiveDir, name string, meta sessionArchiveMeta, transcript string) {
	t.Helper()
	raw, err := json.Marshal(meta)
	if err != nil {
		t.Fatalf("marshal meta: %v", err)
	}
	writeGzipFile(t, filepath.Join(archiveDir, name+".meta.json.gz"), raw)
	writeGzipFile(t, filepath.Join(archiveDir, name+".txt.gz"), []byte(transcript))
}

func strPtrOf(s string) *string { return &s }

type sessionSearchPayload struct {
	Query   string `json:"query"`
	Total   int    `json:"total"`
	Results []struct {
		ID        string `json:"id"`
		MatchTier int    `json:"matchTier"`
	} `json:"results"`
}

func runSessionSearch(t *testing.T, args map[string]interface{}) sessionSearchPayload {
	t.Helper()
	resp, err := HandleSessionSearch(context.Background(), args)
	if err != nil {
		t.Fatalf("HandleSessionSearch(%v) error: %v", args, err)
	}
	if len(resp.Content) != 1 {
		t.Fatalf("expected 1 content block, got %d", len(resp.Content))
	}
	var payload sessionSearchPayload
	if err := json.Unmarshal([]byte(resp.Content[0].Text), &payload); err != nil {
		t.Fatalf("unmarshal payload: %v (text=%q)", err, resp.Content[0].Text)
	}
	return payload
}

// setupSessionArchive builds a temp workspace with three archive
// records: one titled with "Autonomous", one matching only in its
// transcript, and one unrelated.
func setupSessionArchive(t *testing.T) string {
	t.Helper()
	workspace := t.TempDir()
	archiveDir := filepath.Join(workspace, ".hypernexus", "imported_sessions", "archive")
	if err := os.MkdirAll(archiveDir, 0o755); err != nil {
		t.Fatalf("mkdir archive: %v", err)
	}
	writeArchiveRecord(t, archiveDir, "title-hit", sessionArchiveMeta{
		SessionID:  "sess-title",
		SourceTool: "pi",
		Title:      strPtrOf("Autonomous Agents Deep Dive"),
		Excerpt:    strPtrOf("planning notes"),
		ArchivedAt: 100,
	}, "nothing relevant in this transcript")
	writeArchiveRecord(t, archiveDir, "transcript-hit", sessionArchiveMeta{
		SessionID:  "sess-transcript",
		SourceTool: "pi",
		Title:      strPtrOf("Weekly Notes"),
		Excerpt:    strPtrOf("misc scratch"),
		ArchivedAt: 200,
	}, "we discussed autonomous planning at length today")
	writeArchiveRecord(t, archiveDir, "unrelated", sessionArchiveMeta{
		SessionID:  "sess-unrelated",
		SourceTool: "pi",
		Title:      strPtrOf("Cooking Pasta"),
		Excerpt:    strPtrOf("recipes"),
		ArchivedAt: 300,
	}, "boil water, add salt")
	t.Setenv("HYPERNEXUS_WORKSPACE_ROOT", workspace)
	return workspace
}

func TestSessionSearchTitleRankedBeforeTranscript(t *testing.T) {
	setupSessionArchive(t)
	payload := runSessionSearch(t, map[string]interface{}{"query": "autonomous", "limit": 10})
	if payload.Total != 2 {
		t.Fatalf("total = %d, want 2", payload.Total)
	}
	if len(payload.Results) != 2 {
		t.Fatalf("returned %d results, want 2", len(payload.Results))
	}
	if payload.Results[0].ID != "sess-title" {
		t.Errorf("first result = %q, want sess-title (title tier ranks first)", payload.Results[0].ID)
	}
	if payload.Results[1].ID != "sess-transcript" {
		t.Errorf("second result = %q, want sess-transcript", payload.Results[1].ID)
	}
	if payload.Results[0].MatchTier != 0 || payload.Results[1].MatchTier != 3 {
		t.Errorf("tiers = %d, %d; want 0 (title), 3 (transcript)",
			payload.Results[0].MatchTier, payload.Results[1].MatchTier)
	}
}

func TestSessionSearchEmptyQueryListsRecent(t *testing.T) {
	setupSessionArchive(t)
	payload := runSessionSearch(t, map[string]interface{}{"query": "", "limit": 10})
	if payload.Total != 3 {
		t.Fatalf("total = %d, want 3 for empty query", payload.Total)
	}
	// Recent listing is ordered by archivedAt descending.
	if payload.Results[0].ID != "sess-unrelated" {
		t.Errorf("first recent result = %q, want sess-unrelated (newest)", payload.Results[0].ID)
	}
}

func TestSessionSearchMissingArchiveDir(t *testing.T) {
	// Workspace with no archive directory at all.
	t.Setenv("HYPERNEXUS_WORKSPACE_ROOT", t.TempDir())
	payload := runSessionSearch(t, map[string]interface{}{"query": "autonomous"})
	if payload.Total != 0 {
		t.Fatalf("total = %d, want 0 for missing archive dir", payload.Total)
	}
}
