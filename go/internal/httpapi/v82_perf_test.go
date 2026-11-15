package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/config"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/tools"
)

func TestLazyArchivedTranscriptHydrationAndListFiltering(t *testing.T) {
	workspaceRoot := t.TempDir()
	sessionID := seedArchivedImportedSession(t, workspaceRoot)
	t.Setenv("HYPERNEXUS_TRPC_UPSTREAM", "http://127.0.0.1:1/trpc")

	cfg := config.Default()
	cfg.WorkspaceRoot = workspaceRoot
	cfg.MainConfigDir = t.TempDir()
	server := New(cfg, stubDetector{})
	defer server.Close()

	// Bulk archive index load should NOT retain full transcript body in memory.
	records, err := server.loadArchivedImportedSessionRecords()
	if err != nil || len(records) != 1 {
		t.Fatalf("expected 1 archived record, got %d (err=%v)", len(records), err)
	}
	if records[0].Transcript != "" {
		t.Fatalf("expected lazy index record to omit full transcript in RAM, got %q", records[0].Transcript)
	}
	if records[0].Excerpt == nil || *records[0].Excerpt != "Archived imported transcript" {
		t.Fatalf("expected excerpt preserved from meta sidecar, got %#v", records[0].Excerpt)
	}

	// List filter matching query + sourceTool should find the record.
	reqMatch := httptest.NewRequest(http.MethodGet, "/api/sessions/imported/list?query=Archived+Session&sourceTool=claude", nil)
	recMatch := httptest.NewRecorder()
	server.Handler().ServeHTTP(recMatch, reqMatch)
	if recMatch.Code != http.StatusOK || !strings.Contains(recMatch.Body.String(), sessionID) {
		t.Fatalf("expected filtered list to return %s, got %d %s", sessionID, recMatch.Code, recMatch.Body.String())
	}

	// List filter with non-matching query should return empty slice.
	reqMiss := httptest.NewRequest(http.MethodGet, "/api/sessions/imported/list?query=nonexistent-xyz-token", nil)
	recMiss := httptest.NewRecorder()
	server.Handler().ServeHTTP(recMiss, reqMiss)
	if recMiss.Code != http.StatusOK || strings.Contains(recMiss.Body.String(), sessionID) {
		t.Fatalf("expected non-matching query to exclude %s, got %d %s", sessionID, recMiss.Code, recMiss.Body.String())
	}

	// Single-session get must lazily hydrate the full .txt.gz transcript.
	reqGet := httptest.NewRequest(http.MethodGet, "/api/sessions/imported/get?id="+sessionID, nil)
	recGet := httptest.NewRecorder()
	server.Handler().ServeHTTP(recGet, reqGet)
	if recGet.Code != http.StatusOK || !strings.Contains(recGet.Body.String(), "important context") {
		t.Fatalf("expected lazy transcript hydration on get, got %d %s", recGet.Code, recGet.Body.String())
	}
}

func TestObservabilityLatencyDualEnvelopeAndImportedSessionsTool(t *testing.T) {
	workspaceRoot := t.TempDir()
	sessionID := seedArchivedImportedSession(t, workspaceRoot)
	t.Setenv("HYPERNEXUS_TRPC_UPSTREAM", "http://127.0.0.1:1/trpc")

	cfg := config.Default()
	cfg.WorkspaceRoot = workspaceRoot
	cfg.MainConfigDir = t.TempDir()
	server := New(cfg, stubDetector{})
	defer server.Close()

	ts := httptest.NewServer(server.wrapLatencyHandler(server.Handler()))
	defer ts.Close()
	t.Setenv("HYPERNEXUS_URL", ts.URL)

	// Trigger a request so latency tracker has at least 1 route recorded.
	resp0, err := http.Get(ts.URL + "/health")
	if err != nil {
		t.Fatalf("health GET failed: %v", err)
	}
	_ = resp0.Body.Close()

	latResp, err := http.Get(ts.URL + "/api/observability/latency")
	if err != nil {
		t.Fatalf("latency GET failed: %v", err)
	}
	defer latResp.Body.Close()
	var latPayload map[string]any
	if err := json.NewDecoder(latResp.Body).Decode(&latPayload); err != nil {
		t.Fatalf("decode latency payload failed: %v", err)
	}
	if _, hasTopRoutes := latPayload["routes"]; !hasTopRoutes {
		t.Fatalf("expected top-level routes in dual-envelope latency response, got %#v", latPayload)
	}
	if _, hasTopReqs := latPayload["totalRequests"]; !hasTopReqs {
		t.Fatalf("expected top-level totalRequests in dual-envelope latency response, got %#v", latPayload)
	}
	dataMap, _ := latPayload["data"].(map[string]any)
	if dataMap == nil || dataMap["routes"] == nil {
		t.Fatalf("expected nested data.routes preserved, got %#v", latPayload)
	}

	// Exercise HandleImportedSessions native tool (list, get, stats).
	reg := tools.NewRegistry()
	listRes, err := reg.Execute(context.Background(), "imported_sessions", map[string]any{"action": "list", "query": "Archived"})
	if err != nil || listRes.IsError || len(listRes.Content) == 0 || !strings.Contains(listRes.Content[0].Text, sessionID) {
		t.Fatalf("imported_sessions list failed: %#v err=%v", listRes, err)
	}
	getRes, err := reg.Execute(context.Background(), "imported_sessions", map[string]any{"action": "get", "id": sessionID})
	if err != nil || getRes.IsError || len(getRes.Content) == 0 || !strings.Contains(getRes.Content[0].Text, "important context") {
		t.Fatalf("imported_sessions get failed: %#v err=%v", getRes, err)
	}
	statsRes, err := reg.Execute(context.Background(), "imported_sessions", map[string]any{"action": "stats"})
	if err != nil || statsRes.IsError || len(statsRes.Content) == 0 || !strings.Contains(statsRes.Content[0].Text, `"archivedTranscriptCount":1`) {
		t.Fatalf("imported_sessions stats failed: %#v err=%v", statsRes, err)
	}
}
