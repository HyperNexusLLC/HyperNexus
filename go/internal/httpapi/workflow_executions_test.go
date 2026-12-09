package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/workflow"
)

func newWorkflowTestServer() *Server {
	engine := workflow.NewEngine()
	engine.Register(workflow.NewWorkflow("demo-flow", "Demo Flow", "", []*workflow.Step{
		{ID: "step-a", Name: "Extract"},
		{ID: "step-b", Name: "Load", DependsOn: []string{"step-a"}},
	}))
	return &Server{workflowEngine: engine}
}

func TestWorkflowExecutionsLocalFallback(t *testing.T) {
	server := newWorkflowTestServer()
	rec := httptest.NewRecorder()
	server.handleWorkflowExecutions(rec, httptest.NewRequest(http.MethodGet, "/api/workflows/executions", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("executions status = %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"demo-flow"`) || !strings.Contains(rec.Body.String(), `"currentNode"`) {
		t.Fatalf("executions payload missing local run state: %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "not initialized") {
		t.Fatalf("executions still claims engine uninitialized: %s", rec.Body.String())
	}
}

func TestWorkflowGraphLocalFallback(t *testing.T) {
	server := newWorkflowTestServer()
	rec := httptest.NewRecorder()
	server.handleWorkflowGraph(rec, httptest.NewRequest(http.MethodGet, "/api/workflows/graph?workflowId=demo-flow", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("graph status = %d: %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Data struct {
			Nodes []map[string]any `json:"nodes"`
			Edges []map[string]any `json:"edges"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Data.Nodes) != 2 || len(payload.Data.Edges) != 1 {
		t.Fatalf("graph nodes/edges = %d/%d, want 2/1", len(payload.Data.Nodes), len(payload.Data.Edges))
	}

	missing := httptest.NewRecorder()
	server.handleWorkflowGraph(missing, httptest.NewRequest(http.MethodGet, "/api/workflows/graph?workflowId=nope", nil))
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing workflow graph status = %d, want 404", missing.Code)
	}
}

func TestWorkflowExecutionAndHistoryLocalFallback(t *testing.T) {
	server := newWorkflowTestServer()
	rec := httptest.NewRecorder()
	server.handleWorkflowExecution(rec, httptest.NewRequest(http.MethodGet, "/api/workflows/execution?executionId=demo-flow", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"Demo Flow"`) {
		t.Fatalf("execution fallback failed: %d %s", rec.Code, rec.Body.String())
	}
	hist := httptest.NewRecorder()
	server.handleWorkflowHistory(hist, httptest.NewRequest(http.MethodGet, "/api/workflows/history?executionId=demo-flow", nil))
	if hist.Code != http.StatusOK || !strings.Contains(hist.Body.String(), `"Extract"`) {
		t.Fatalf("history fallback failed: %d %s", hist.Code, hist.Body.String())
	}
}
