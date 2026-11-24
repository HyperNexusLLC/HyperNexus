package mcp

import (
	"path/filepath"
	"testing"
)

func TestToolSelectionStoreRecordPersistsAndCaps(t *testing.T) {
	store := NewToolSelectionStore(t.TempDir(), 3)
	if got := len(store.GetAll()); got != 0 {
		t.Fatalf("new store events = %d, want 0", got)
	}
	for i := 0; i < 5; i++ {
		store.Record(ToolSelectionEvent{ToolName: "search_memory", ServerName: "go-native", Selected: i%2 == 0})
	}
	events := store.GetAll()
	if len(events) != 3 {
		t.Fatalf("capped events = %d, want 3", len(events))
	}
	if events[0].Timestamp == 0 {
		t.Fatal("Record did not stamp timestamp")
	}
	stats := store.GetStats()
	if stats["totalEvents"] != 3 {
		t.Fatalf("stats totalEvents = %v, want 3", stats["totalEvents"])
	}

	reloaded := NewToolSelectionStore(storeDirOf(t, store), 3)
	if len(reloaded.GetAll()) != 3 {
		t.Fatalf("reloaded events = %d, want 3 (persistence)", len(reloaded.GetAll()))
	}
}

func storeDirOf(t *testing.T, store *ToolSelectionStore) string {
	t.Helper()
	// filePath is <dir>/mcp/tool_selection_telemetry.json
	return filepath.Dir(filepath.Dir(store.filePath))
}
