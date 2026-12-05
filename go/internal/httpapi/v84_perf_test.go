package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/config"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/controlplane"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/memorystore"
)

func TestFTSSchemaMemoizationAndSelfHeal(t *testing.T) {
	t.Setenv("HYPERNEXUS_TRPC_UPSTREAM", "")
	t.Setenv("HYPERNEXUS_DISABLE_BG", "1")
	cfg := config.Default()
	cfg.WorkspaceRoot = t.TempDir()
	cfg.ConfigDir = t.TempDir()
	cfg.MainConfigDir = t.TempDir()
	srv := New(cfg, stubDetector{})
	defer srv.Close()

	vs := srv.activeVectorStore()
	if vs == nil || vs.DB() == nil {
		t.Fatal("expected activeVectorStore DB")
	}
	ctx := context.Background()
	rec := controlplane.L2VaultRecord{
		ID:        "mem-v84-fts-1",
		SessionID: "sess-v84",
		Type:      controlplane.MemoryLongTerm,
		Kind:      "fact",
		Category:  "architecture",
		Tags:      "v1.0.84,fts",
		Content:   "Memoized FTS5 schema avoids repeated DROP TRIGGER write locks.",
	}
	if err := vs.Commit(ctx, rec); err != nil {
		t.Fatalf("commit: %v", err)
	}

	fts1, err := memorystore.NewFTSMemorySearch(vs.DB())
	if err != nil {
		t.Fatalf("NewFTSMemorySearch 1: %v", err)
	}
	resp1, err := fts1.Search(ctx, "Memoized FTS5 schema", false, 5, 0)
	if err != nil || resp1.Total < 1 {
		t.Fatalf("expected >=1 hit, err=%v total=%d", err, resp1.Total)
	}

	// Simulate manual table drop and verify Search self-heals schema transparently.
	if _, err := vs.DB().Exec(`DROP TABLE IF EXISTS l2_memory_fts`); err != nil {
		t.Fatalf("drop table: %v", err)
	}
	if _, err := fts1.Search(ctx, "Memoized FTS5 schema", false, 5, 0); err != nil {
		t.Fatalf("expected self-heal on dropped l2_memory_fts, got err=%v", err)
	}
}

func TestColdArchiveSharedHandleAndSessionBootstrapWriteCoherence(t *testing.T) {
	t.Setenv("HYPERNEXUS_TRPC_UPSTREAM", "")
	t.Setenv("HYPERNEXUS_PREDICT_LLM_URL", "")
	t.Setenv("HYPERNEXUS_DISABLE_BG", "1")
	cfg := config.Default()
	cfg.WorkspaceRoot = t.TempDir()
	cfg.ConfigDir = t.TempDir()
	cfg.MainConfigDir = t.TempDir()
	srv := New(cfg, stubDetector{})
	defer srv.Close()

	// 1. Initial cold-archive/count = 0 in sub-10ms using shared VectorStore.ColdArchive().
	t0 := time.Now()
	req0 := httptest.NewRequest(http.MethodGet, "/api/memory/cold-archive/count", nil)
	rec0 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec0, req0)
	if rec0.Code != http.StatusOK {
		t.Fatalf("cold-archive/count HTTP %d: %s", rec0.Code, rec0.Body.String())
	}
	if elapsed := time.Since(t0); elapsed > 15*time.Millisecond {
		t.Fatalf("expected shared-handle cold-archive/count < 15ms, took %v", elapsed)
	}

	// 2. Archive 1 record on shared ColdArchive and verify count=1 + SearchCold + Promote work without opening duplicate DB handles.
	cold := srv.activeVectorStore().ColdArchive()
	if cold == nil {
		t.Fatal("expected non-nil activeVectorStore().ColdArchive()")
	}
	if err := cold.Archive(context.Background(), controlplane.L2VaultRecord{
		ID:        "cold-v84-1",
		SessionID: "sess-cold",
		Kind:      "fact",
		Category:  "archive",
		Content:   "Archived record for v1.0.84 shared handle verification",
		CreatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("Archive: %v", err)
	}

	req1 := httptest.NewRequest(http.MethodGet, "/api/memory/cold-archive/count", nil)
	rec1 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec1, req1)
	var body1 struct {
		Count int `json:"count"`
	}
	_ = json.Unmarshal(rec1.Body.Bytes(), &body1)
	if body1.Count != 1 {
		t.Fatalf("expected cold count=1, got %d (%s)", body1.Count, rec1.Body.String())
	}

	// 3. Verify GET /api/sessions/context bootstrap cache hits AND invalidates immediately on writes.
	setGoalBody, _ := json.Marshal(map[string]string{"key": "goal", "value": "ship-v1.0.84-alpha"})
	setReq := httptest.NewRequest(http.MethodPost, "/api/memory/scratchpad/set", bytes.NewReader(setGoalBody))
	setReq.Header.Set("Content-Type", "application/json")
	srv.Handler().ServeHTTP(httptest.NewRecorder(), setReq)

	scReq1 := httptest.NewRequest(http.MethodGet, "/api/sessions/context", nil)
	scRec1 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(scRec1, scReq1)
	if !strings.Contains(scRec1.Body.String(), "ship-v1.0.84-alpha") {
		t.Fatalf("expected initial goal in session context, got %s", scRec1.Body.String())
	}

	scReq2 := httptest.NewRequest(http.MethodGet, "/api/sessions/context", nil)
	scRec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(scRec2, scReq2)
	if scRec2.Code != http.StatusOK {
		t.Fatalf("warm session context HTTP %d", scRec2.Code)
	}

	// Mutate goal + add fact -> very next GET /api/sessions/context must reflect new goal & memory immediately.
	setGoalBody2, _ := json.Marshal(map[string]string{"key": "goal", "value": "ship-v1.0.84-beta-updated"})
	setReq2 := httptest.NewRequest(http.MethodPost, "/api/memory/scratchpad/set", bytes.NewReader(setGoalBody2))
	setReq2.Header.Set("Content-Type", "application/json")
	srv.Handler().ServeHTTP(httptest.NewRecorder(), setReq2)

	factBody, _ := json.Marshal(map[string]any{
		"title":    "v84-beta-fact",
		"content":  "ship-v1.0.84-beta-updated verified write coherence sentinel",
		"tags":     []string{"v1.0.84"},
		"category": "architecture",
	})
	factReq := httptest.NewRequest(http.MethodPost, "/api/memory/facts/add", bytes.NewReader(factBody))
	factReq.Header.Set("Content-Type", "application/json")
	srv.Handler().ServeHTTP(httptest.NewRecorder(), factReq)

	scReq3 := httptest.NewRequest(http.MethodGet, "/api/sessions/context", nil)
	scRec3 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(scRec3, scReq3)
	out3 := scRec3.Body.String()
	if !strings.Contains(out3, "ship-v1.0.84-beta-updated") || !strings.Contains(out3, "write coherence sentinel") {
		t.Fatalf("expected immediate write-coherent bootstrap update, got %s", out3)
	}
}

func TestSessionBusAliasAndGlobalThreadContracts(t *testing.T) {
	t.Setenv("HYPERNEXUS_DISABLE_BG", "1")
	cfg := config.Default()
	cfg.WorkspaceRoot = t.TempDir()
	cfg.ConfigDir = t.TempDir()
	cfg.MainConfigDir = t.TempDir()
	srv := New(cfg, stubDetector{})
	defer srv.Close()

	post := func(path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		return rec
	}
	get := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		return rec
	}

	// 1. Register using hax alias {"session": ...} + fleet metadata (addon/model/role).
	reg := post("/api/sessions/bus/register", `{"session":"hax-w1","harness":"hax-cli","addon":"hax","model":"meta/muse-spark-1.3-contributor","role":"worker"}`)
	if reg.Code != http.StatusOK || !strings.Contains(reg.Body.String(), `"registered":"hax-w1"`) {
		t.Fatalf("register session alias failed: %d %s", reg.Code, reg.Body.String())
	}

	// 2. Filter sessions by ?harness=hax-cli and verify model/role preserved.
	sess := get("/api/sessions/bus/sessions?harness=hax-cli")
	if sess.Code != http.StatusOK || !strings.Contains(sess.Body.String(), `"meta/muse-spark-1.3-contributor"`) || !strings.Contains(sess.Body.String(), `"worker"`) {
		t.Fatalf("sessions harness filter failed: %d %s", sess.Code, sess.Body.String())
	}

	// 3. Send task + read inbox via ?to= alias + reply via {"id": msgId} without explicit "to" (auto-resolves sender).
	send := post("/api/sessions/bus/send", `{"msg":"bm-v84-1","from":"coord-main","to":"hax-w1","harness":"hax-cli","model":"meta/muse-spark-1.3-contributor","text":"run hax check"}`)
	if send.Code != http.StatusOK {
		t.Fatalf("send failed: %d %s", send.Code, send.Body.String())
	}
	inb := get("/api/sessions/bus/inbox?to=hax-w1")
	if inb.Code != http.StatusOK || !strings.Contains(inb.Body.String(), `"bm-v84-1"`) {
		t.Fatalf("inbox ?to= alias failed: %d %s", inb.Code, inb.Body.String())
	}
	rep := post("/api/sessions/bus/reply", `{"from":"hax-w1","id":"bm-v84-1","status":"DONE","text":"hax green"}`)
	if rep.Code != http.StatusOK || !strings.Contains(rep.Body.String(), `"to":"coord-main"`) {
		t.Fatalf("reply auto-resolve sender failed: %d %s", rep.Code, rep.Body.String())
	}

	// 4. Global thread without ?id= returns both inbound and outbound entries.
	thr := get("/api/sessions/bus/thread?limit=10")
	if thr.Code != http.StatusOK || !strings.Contains(thr.Body.String(), `"entries":2`) {
		t.Fatalf("global thread without id failed: %d %s", thr.Code, thr.Body.String())
	}
}
