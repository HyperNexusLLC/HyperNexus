package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/config"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/tools"
)

// memorySearchHonestyServer builds a server with NO reachable upstream
// (unreachable tRPC URL, temp-dir lock/config roots) and no vector store,
// so /api/memory/search can only be answered by the local persisted leg.
func memorySearchHonestyServer(t *testing.T, workspaceRoot string) *Server {
	t.Helper()
	t.Setenv("HYPERNEXUS_TRPC_UPSTREAM", "http://127.0.0.1:1/trpc")
	t.Setenv("HYPERNEXUS_DISABLE_BG", "1")

	prevVector := tools.GlobalVectorStore
	tools.GlobalVectorStore = nil
	t.Cleanup(func() { tools.GlobalVectorStore = prevVector })

	cfg := config.Default()
	cfg.WorkspaceRoot = workspaceRoot
	cfg.ConfigDir = t.TempDir()
	cfg.MainConfigDir = t.TempDir()
	srv := New(cfg, stubDetector{})
	t.Cleanup(func() { _ = srv.Close() })
	return srv
}

type memorySearchEnvelope struct {
	Success bool             `json:"success"`
	Data    []map[string]any `json:"data"`
	Error   string           `json:"error"`
}

func doMemorySearch(t *testing.T, srv *Server, rawURL string) (*httptest.ResponseRecorder, memorySearchEnvelope) {
	t.Helper()
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, rawURL, nil))
	var env memorySearchEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("GET %s: invalid JSON %v: %s", rawURL, err, rec.Body.String())
	}
	return rec, env
}

func seedAgentMemories(t *testing.T, srv *Server, entries []localAgentMemoryEntryInput) {
	t.Helper()
	if _, err := srv.localAddAgentMemoryEntries(entries, "working", "project"); err != nil {
		t.Fatalf("localAddAgentMemoryEntries: %v", err)
	}
}

// Bridge down + local store seeded with a matching record: the local leg
// must answer honestly with the record, not an error and not an empty 200.
func TestMemorySearchHonestyBridgeDownLocalHit(t *testing.T) {
	srv := memorySearchHonestyServer(t, t.TempDir())
	seedAgentMemories(t, srv, []localAgentMemoryEntryInput{{
		Content:  "zzhonestyneedle payload proving local search honesty",
		Metadata: map[string]any{"title": "HonestyNeedleTitle", "tags": []string{"honesty"}, "source": "unit-test"},
	}})

	rec, env := doMemorySearch(t, srv, "/api/memory/search?query=zzhonestyneedle&limit=5")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 from local leg, got %d: %s", rec.Code, rec.Body.String())
	}
	if !env.Success {
		t.Fatalf("expected success=true, got %s", rec.Body.String())
	}
	if len(env.Data) != 1 {
		t.Fatalf("expected exactly the seeded record, got %d: %s", len(env.Data), rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "HonestyNeedleTitle") {
		t.Fatalf("expected seeded record in data, got %s", rec.Body.String())
	}
}

// The q= spelling must return the same hit as query= (bridge consumers
// such as tn_mcp_sse_bridge.py use q=).
func TestMemorySearchHonestyQParamMatchesQueryParam(t *testing.T) {
	srv := memorySearchHonestyServer(t, t.TempDir())
	seedAgentMemories(t, srv, []localAgentMemoryEntryInput{{
		Content:  "zzqparamneedle payload for spelling parity",
		Metadata: map[string]any{"title": "QParamNeedleTitle", "tags": []string{"honesty"}, "source": "unit-test"},
	}})

	recQ, envQ := doMemorySearch(t, srv, "/api/memory/search?q=zzqparamneedle&limit=5")
	recQuery, envQuery := doMemorySearch(t, srv, "/api/memory/search?query=zzqparamneedle&limit=5")
	if recQ.Code != http.StatusOK || recQuery.Code != http.StatusOK {
		t.Fatalf("expected 200 for both spellings, got q=%d query=%d", recQ.Code, recQuery.Code)
	}
	if len(envQ.Data) != 1 || len(envQuery.Data) != 1 {
		t.Fatalf("expected one hit for both spellings, got q=%d query=%d", len(envQ.Data), len(envQuery.Data))
	}
	if envQ.Data[0]["id"] != envQuery.Data[0]["id"] {
		t.Fatalf("q= and query= returned different records: %v vs %v", envQ.Data[0]["id"], envQuery.Data[0]["id"])
	}
}

// limit=1 must cap the merged result set.
func TestMemorySearchHonestyLimitCaps(t *testing.T) {
	srv := memorySearchHonestyServer(t, t.TempDir())
	seedAgentMemories(t, srv, []localAgentMemoryEntryInput{
		{Content: "zzlimitneedle first matching record", Metadata: map[string]any{"title": "LimitTitleOne", "source": "unit-test"}},
		{Content: "zzlimitneedle second matching record", Metadata: map[string]any{"title": "LimitTitleTwo", "source": "unit-test"}},
		{Content: "zzlimitneedle third matching record", Metadata: map[string]any{"title": "LimitTitleThree", "source": "unit-test"}},
	})

	rec, env := doMemorySearch(t, srv, "/api/memory/search?query=zzlimitneedle&limit=1")
	if rec.Code != http.StatusOK || !env.Success {
		t.Fatalf("expected 200 success, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(env.Data) != 1 {
		t.Fatalf("limit=1 must cap results to 1, got %d: %s", len(env.Data), rec.Body.String())
	}
}

// All legs down: temp workspace whose agent-memory store was initialized
// (agent_memory directory exists) but whose memories.json is missing,
// bridge unreachable, vector store nil. The old handler answered
// 200 success with empty data - a "no memories" claim it cannot make.
// The detailed local leg treats the absent store file of an initialized
// store as degraded, so the handler must answer non-200 success:false
// naming the local leg. (A workspace with no agent_memory directory at
// all is a never-written store - a clean empty, by design.)
func TestMemorySearchHonestyAllLegsDown(t *testing.T) {
	workspace := t.TempDir()
	if err := os.MkdirAll(filepath.Join(workspace, ".hypernexus", "agent_memory"), 0o755); err != nil {
		t.Fatal(err)
	}
	srv := memorySearchHonestyServer(t, workspace)

	rec, env := doMemorySearch(t, srv, "/api/memory/search?query=anythingatall&limit=5")
	if rec.Code == http.StatusOK {
		t.Fatalf("expected non-200 when no leg can vouch for an empty result, got 200: %s", rec.Body.String())
	}
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("expected 502, got %d: %s", rec.Code, rec.Body.String())
	}
	if env.Success {
		t.Fatalf("expected success=false, got %s", rec.Body.String())
	}
	if !strings.Contains(env.Error, "local") {
		t.Fatalf("expected error naming the local store leg, got %q", env.Error)
	}
}

// Upstream answers (or not) with zero hits while the agent-memory store is
// CORRUPT: localAgentMemoriesView returns a real error for unparseable,
// unsalvageable bytes. That degraded local leg must not be masked by an
// upstream empty success - the answer must be non-200 success:false.
// (If the fake upstream is not reached by the interop layer, the upstream
// leg errors instead and the same honesty rule fires on the fallback path;
// either way a fake-empty 200 is the failure this test pins.)
func TestMemorySearchHonestyUpstreamEmptyLocalCorrupt(t *testing.T) {
	workspace := t.TempDir()
	storeDir := filepath.Join(workspace, ".hypernexus", "agent_memory")
	if err := os.MkdirAll(storeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(storeDir, "memories.json"), []byte("{this is not json at all"), 0o644); err != nil {
		t.Fatal(err)
	}

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("content-type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"data": map[string]any{"json": []map[string]any{}}}})
	}))
	defer upstream.Close()

	srv := memorySearchHonestyServer(t, workspace)
	// Point the upstream at the fake AFTER the helper set the unreachable
	// URL (t.Setenv restores both at cleanup).
	t.Setenv("HYPERNEXUS_TRPC_UPSTREAM", upstream.URL+"/trpc")

	rec, env := doMemorySearch(t, srv, "/api/memory/search?query=anythingatall&limit=5")
	if rec.Code == http.StatusOK || env.Success {
		t.Fatalf("expected non-200 success:false when local store is corrupt, got %d: %s", rec.Code, rec.Body.String())
	}
	if env.Error == "" {
		t.Fatalf("expected an error message, got %s", rec.Body.String())
	}
}
