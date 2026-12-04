package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/repograph"
)

func TestRepoGraphHTTPHandlers(t *testing.T) {
	tempDir := t.TempDir()
	src := `package sample

type KernelRouter struct{}

func NewKernelRouter() *KernelRouter {
	return &KernelRouter{}
}

func helperKernelRouterPing() {}
`
	if err := os.WriteFile(filepath.Join(tempDir, "router.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	rgs := repograph.NewRepoGraphService(tempDir)
	s := &Server{
		mux:       http.NewServeMux(),
		repoGraph: rgs,
	}
	s.mux.HandleFunc("/api/repograph/stats", s.handleRepoGraphStats)
	s.mux.HandleFunc("/api/repograph/definitions", s.handleRepoGraphDefinitions)
	s.mux.HandleFunc("/api/repograph/search", s.handleRepoGraphSearch)

	// 1. Stats before build reports ready=false.
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/repograph/stats", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("stats status = %d, want 200", rec.Code)
	}
	var statsBefore struct {
		Success bool                   `json:"success"`
		Data    repograph.GraphSummary `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &statsBefore); err != nil {
		t.Fatal(err)
	}
	if !statsBefore.Success || statsBefore.Data.Ready {
		t.Fatalf("expected ready=false before build, got %+v", statsBefore)
	}

	// Build graph and verify stats + search (?q= and ?query=) + definitions.
	if _, err := rgs.Build(context.Background()); err != nil {
		t.Fatalf("build: %v", err)
	}

	rec = httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/repograph/stats", nil))
	var statsAfter struct {
		Success bool                   `json:"success"`
		Data    repograph.GraphSummary `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &statsAfter); err != nil {
		t.Fatal(err)
	}
	if !statsAfter.Data.Ready || statsAfter.Data.Stats.TotalFiles != 1 || statsAfter.Data.Stats.TotalFunctions != 2 || statsAfter.Data.Stats.TotalTypes != 1 {
		t.Fatalf("unexpected stats after build: %+v", statsAfter.Data)
	}

	// 2. Both ?q= and ?query= return ranked matches (exact match KernelRouter first).
	for _, url := range []string{
		"/api/repograph/search?q=KernelRouter&limit=1",
		"/api/repograph/search?query=KernelRouter&limit=1",
	} {
		rec = httptest.NewRecorder()
		s.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", url, rec.Code)
		}
		var searchResp struct {
			Success bool              `json:"success"`
			Query   string            `json:"query"`
			Count   int               `json:"count"`
			Data    []*repograph.Node `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &searchResp); err != nil {
			t.Fatalf("%s unmarshal: %v", url, err)
		}
		if !searchResp.Success || searchResp.Query != "KernelRouter" || searchResp.Count != 1 || searchResp.Data[0].Name != "KernelRouter" {
			t.Fatalf("%s unexpected response: %+v", url, searchResp)
		}
	}

	// 3. Definitions endpoint resolves exact symbol and rejects empty symbol with 400.
	rec = httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/repograph/definitions?symbol=NewKernelRouter", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("definitions status = %d, want 200", rec.Code)
	}
	var defResp struct {
		Success bool              `json:"success"`
		Count   int               `json:"count"`
		Data    []*repograph.Node `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &defResp); err != nil {
		t.Fatal(err)
	}
	if !defResp.Success || defResp.Count != 1 || defResp.Data[0].Name != "NewKernelRouter" {
		t.Fatalf("unexpected definitions response: %+v", defResp)
	}

	rec = httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/repograph/definitions", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty definitions status = %d, want 400", rec.Code)
	}
}
