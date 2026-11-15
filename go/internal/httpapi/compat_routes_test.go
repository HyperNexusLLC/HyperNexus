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
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/controlplane"
)

func TestCompatRoutesLifecycleAndObservabilitySummary(t *testing.T) {
	t.Setenv("HYPERNEXUS_TRPC_UPSTREAM", "http://127.0.0.1:1/trpc")
	t.Setenv("HYPERNEXUS_DISABLE_BG", "1")
	tmp := t.TempDir()
	goSample := filepath.Join(tmp, "sample.go")
	if err := os.WriteFile(goSample, []byte("package sample\n\nfunc HelloCompatSymbol() string { return \"ok\" }\n"), 0o644); err != nil {
		t.Fatalf("write sample.go: %v", err)
	}
	cfg := config.Config{
		Host:          "127.0.0.1",
		Port:          0,
		WorkspaceRoot: tmp,
		ConfigDir:     filepath.Join(tmp, ".hypernexus"),
		MainConfigDir: filepath.Join(tmp, ".hypernexus"),
	}
	srv := New(cfg, controlplane.NewDetector(0, 0))
	defer srv.Close()
	h := srv.Handler()

	// 1. GET /api/routes (unfiltered + category=memory)
	routesRec := httptest.NewRecorder()
	h.ServeHTTP(routesRec, httptest.NewRequest(http.MethodGet, "/api/routes?category=memory", nil))
	if routesRec.Code != http.StatusOK {
		t.Fatalf("GET /api/routes status = %d: %s", routesRec.Code, routesRec.Body.String())
	}
	if !strings.Contains(routesRec.Body.String(), "/api/memory/update") || !strings.Contains(routesRec.Body.String(), "/api/memory/delete") {
		t.Fatalf("expected /api/memory/update and /api/memory/delete in /api/routes?category=memory: %s", routesRec.Body.String())
	}

	// 2. Store via /api/memory/add -> update via /api/memory/update -> search via /api/memory/fts-search -> delete via /api/memory/delete
	addRec := httptest.NewRecorder()
	h.ServeHTTP(addRec, httptest.NewRequest(http.MethodPost, "/api/memory/add", strings.NewReader(`{"content":"initial compat fact alpha111","tags":["v1.0.76","compat-tag"],"category":"fact"}`)))
	if addRec.Code != http.StatusCreated {
		t.Fatalf("POST /api/memory/add status = %d: %s", addRec.Code, addRec.Body.String())
	}
	var addOut struct {
		OK   bool   `json:"ok"`
		L2ID string `json:"l2Id"`
	}
	if err := json.Unmarshal(addRec.Body.Bytes(), &addOut); err != nil || addOut.L2ID == "" {
		t.Fatalf("expected l2Id from /api/memory/add: %s (err=%v)", addRec.Body.String(), err)
	}

	updRec := httptest.NewRecorder()
	h.ServeHTTP(updRec, httptest.NewRequest(http.MethodPost, "/api/memory/update", strings.NewReader(`{"id":"`+addOut.L2ID+`","content":"updated compat fact omega999","tags":["v1.0.76","updated-tag"]}`)))
	if updRec.Code != http.StatusOK {
		t.Fatalf("POST /api/memory/update status = %d: %s", updRec.Code, updRec.Body.String())
	}

	ftsRec := httptest.NewRecorder()
	h.ServeHTTP(ftsRec, httptest.NewRequest(http.MethodGet, "/api/memory/fts-search?q=omega999&limit=5", nil))
	if ftsRec.Code != http.StatusOK || !strings.Contains(ftsRec.Body.String(), "omega999") {
		t.Fatalf("expected updated text omega999 in FTS5: code=%d body=%s", ftsRec.Code, ftsRec.Body.String())
	}

	delRec := httptest.NewRecorder()
	h.ServeHTTP(delRec, httptest.NewRequest(http.MethodDelete, "/api/memory/delete?id="+addOut.L2ID, nil))
	if delRec.Code != http.StatusOK {
		t.Fatalf("DELETE /api/memory/delete status = %d: %s", delRec.Code, delRec.Body.String())
	}

	ftsAfterDel := httptest.NewRecorder()
	h.ServeHTTP(ftsAfterDel, httptest.NewRequest(http.MethodGet, "/api/memory/fts-search?q=omega999&limit=5", nil))
	if strings.Contains(ftsAfterDel.Body.String(), "omega999") {
		t.Fatalf("expected omega999 removed from FTS5 after delete: %s", ftsAfterDel.Body.String())
	}

	// 3. GET /api/memory/stats + GET /api/observability/summary + GET /api/system/overview
	statsRec := httptest.NewRecorder()
	h.ServeHTTP(statsRec, httptest.NewRequest(http.MethodGet, "/api/memory/stats", nil))
	if statsRec.Code != http.StatusOK || !strings.Contains(statsRec.Body.String(), `"l2Vault"`) {
		t.Fatalf("GET /api/memory/stats unexpected: code=%d body=%s", statsRec.Code, statsRec.Body.String())
	}

	obsRec := httptest.NewRecorder()
	h.ServeHTTP(obsRec, httptest.NewRequest(http.MethodGet, "/api/observability/summary", nil))
	if obsRec.Code != http.StatusOK ||
		!strings.Contains(obsRec.Body.String(), `"repograph"`) ||
		!strings.Contains(obsRec.Body.String(), `"latency"`) ||
		!strings.Contains(obsRec.Body.String(), `"catalogSearch"`) ||
		!strings.Contains(obsRec.Body.String(), `"symbolCount"`) ||
		!strings.Contains(obsRec.Body.String(), `"data":{`) {
		t.Fatalf("GET /api/observability/summary unexpected: code=%d body=%s", obsRec.Code, obsRec.Body.String())
	}

	ovRec := httptest.NewRecorder()
	h.ServeHTTP(ovRec, httptest.NewRequest(http.MethodGet, "/api/system/overview", nil))
	if ovRec.Code != http.StatusOK || !strings.Contains(ovRec.Body.String(), `"caches"`) || !strings.Contains(ovRec.Body.String(), `"latency"`) {
		t.Fatalf("GET /api/system/overview unexpected: code=%d body=%s", ovRec.Code, ovRec.Body.String())
	}

	// 4. POST /api/memory/extract-relations + GET /api/code/repomap + POST /GET /api/memory/handoff
	relRec := httptest.NewRecorder()
	h.ServeHTTP(relRec, httptest.NewRequest(http.MethodPost, "/api/memory/extract-relations", strings.NewReader(`{"content":"HyperNexus uses SQLite FTS5 for L2 memory search."}`)))
	if relRec.Code != http.StatusOK || !strings.Contains(relRec.Body.String(), `"ok":true`) {
		t.Fatalf("POST /api/memory/extract-relations unexpected: code=%d body=%s", relRec.Code, relRec.Body.String())
	}

	rmRec := httptest.NewRecorder()
	h.ServeHTTP(rmRec, httptest.NewRequest(http.MethodPost, "/api/code/repomap", strings.NewReader(`{"dir":"."}`)))
	if rmRec.Code != http.StatusOK || !strings.Contains(rmRec.Body.String(), "HelloCompatSymbol") {
		t.Fatalf("POST /api/code/repomap unexpected: code=%d body=%s", rmRec.Code, rmRec.Body.String())
	}

	hoRec := httptest.NewRecorder()
	h.ServeHTTP(hoRec, httptest.NewRequest(http.MethodPost, "/api/memory/handoff", strings.NewReader(`{"notes":"v1.0.76 compat handoff"}`)))
	if hoRec.Code != http.StatusOK {
		t.Fatalf("POST /api/memory/handoff status = %d: %s", hoRec.Code, hoRec.Body.String())
	}

	hoGetRec := httptest.NewRecorder()
	h.ServeHTTP(hoGetRec, httptest.NewRequest(http.MethodGet, "/api/memory/handoff", nil))
	if hoGetRec.Code != http.StatusOK || !strings.Contains(hoGetRec.Body.String(), "v1.0.76 compat handoff") {
		t.Fatalf("GET /api/memory/handoff unexpected: code=%d body=%s", hoGetRec.Code, hoGetRec.Body.String())
	}

	// 5. v1.0.77 routes: /api/memory/scratchpad, /api/memory/store, /api/memory/status, /api/tasks, /api/workflows/run, /api/agent/session/context
	spPost := httptest.NewRecorder()
	h.ServeHTTP(spPost, httptest.NewRequest(http.MethodPost, "/api/memory/scratchpad", strings.NewReader(`{"key":"v77_probe","value":"hello-sp"}`)))
	if spPost.Code != http.StatusOK {
		t.Fatalf("POST /api/memory/scratchpad status = %d: %s", spPost.Code, spPost.Body.String())
	}
	spGet := httptest.NewRecorder()
	h.ServeHTTP(spGet, httptest.NewRequest(http.MethodGet, "/api/memory/scratchpad?key=v77_probe", nil))
	if spGet.Code != http.StatusOK || !strings.Contains(spGet.Body.String(), "hello-sp") {
		t.Fatalf("GET /api/memory/scratchpad unexpected: %d %s", spGet.Code, spGet.Body.String())
	}
	spDel := httptest.NewRecorder()
	h.ServeHTTP(spDel, httptest.NewRequest(http.MethodDelete, "/api/memory/scratchpad?key=v77_probe", nil))
	if spDel.Code != http.StatusOK {
		t.Fatalf("DELETE /api/memory/scratchpad status = %d", spDel.Code)
	}

	mstore := httptest.NewRecorder()
	h.ServeHTTP(mstore, httptest.NewRequest(http.MethodPost, "/api/memory/store", strings.NewReader(`{"title":"VSCodeStore","content":"vscode store compat v1.0.77","tags":["vscode"]}`)))
	if mstore.Code != http.StatusOK {
		t.Fatalf("POST /api/memory/store status = %d: %s", mstore.Code, mstore.Body.String())
	}

	mstatus := httptest.NewRecorder()
	h.ServeHTTP(mstatus, httptest.NewRequest(http.MethodGet, "/api/memory/status", nil))
	if mstatus.Code != http.StatusOK || !strings.Contains(mstatus.Body.String(), `"l2Count"`) {
		t.Fatalf("GET /api/memory/status unexpected: %d %s", mstatus.Code, mstatus.Body.String())
	}

	taskPost := httptest.NewRecorder()
	h.ServeHTTP(taskPost, httptest.NewRequest(http.MethodPost, "/api/tasks", strings.NewReader(`{"id":"t77","title":"Verify v1.0.77 tasks endpoint"}`)))
	if taskPost.Code != http.StatusOK {
		t.Fatalf("POST /api/tasks status = %d: %s", taskPost.Code, taskPost.Body.String())
	}
	taskGet := httptest.NewRecorder()
	h.ServeHTTP(taskGet, httptest.NewRequest(http.MethodGet, "/api/tasks?status=open", nil))
	if taskGet.Code != http.StatusOK || !strings.Contains(taskGet.Body.String(), "Verify v1.0.77 tasks endpoint") {
		t.Fatalf("GET /api/tasks unexpected: %d %s", taskGet.Code, taskGet.Body.String())
	}

	wfRun := httptest.NewRecorder()
	h.ServeHTTP(wfRun, httptest.NewRequest(http.MethodPost, "/api/workflows/run", strings.NewReader(`{"name":"demo-wf"}`)))
	if wfRun.Code != http.StatusNotFound || strings.Contains(wfRun.Body.String(), "<nil>") || !strings.Contains(wfRun.Body.String(), "demo-wf") {
		t.Fatalf("POST /api/workflows/run expected clean 'workflow not found: demo-wf', got %d %s", wfRun.Code, wfRun.Body.String())
	}

	sessCtx := httptest.NewRecorder()
	h.ServeHTTP(sessCtx, httptest.NewRequest(http.MethodGet, "/api/agent/session/context", nil))
	if sessCtx.Code == http.StatusNotFound {
		t.Fatalf("GET /api/agent/session/context returned 404")
	}
}
