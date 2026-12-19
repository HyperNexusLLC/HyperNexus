package httpapi

// Handler-level tests for the /api/registry/* endpoints (hub H1/H4).
// The store-level behavior is covered in internal/registry; this file pins
// the HTTP contract: envelope shape, status codes, the local-node rule,
// and the upsert semantics proven against the live kernel on Dec 15, 2026
// (a re-register PRESERVES registeredAt and refreshes only lastHeartbeat
// and status — see ACTOR-REGISTRATION-RESTORE-SPEC-2026-12-15.md §3.1,
// CORRECTION Dec 18, 2026).

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/config"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/registry"
)

type registryRecordEnvelope struct {
	Success bool            `json:"success"`
	Data    registry.Record `json:"data"`
	Error   string          `json:"error"`
}

type registryListEnvelope struct {
	Success bool              `json:"success"`
	Data    []registry.Record `json:"data"`
	Error   string            `json:"error"`
}

// newRegistryHandlerTestServer builds a full server on temp dirs (the
// session-bus test pattern) and returns it with this kernel's local node
// id, which register calls must present to pass the local-node rule.
func newRegistryHandlerTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	cfg := config.Default()
	cfg.WorkspaceRoot = t.TempDir()
	cfg.ConfigDir = t.TempDir()
	cfg.MainConfigDir = t.TempDir()
	server := New(cfg, stubDetector{})
	t.Cleanup(func() { _ = server.Close() })
	if server.registry == nil {
		t.Fatal("registry service unavailable in test server")
	}
	return server, server.mesh.LocalNodeID()
}

func registryDo(t *testing.T, server *Server, method, path string, payload any) *httptest.ResponseRecorder {
	t.Helper()
	var body *strings.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal payload: %v", err)
		}
		body = strings.NewReader(string(raw))
	} else {
		body = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)
	return rec
}

func decodeRecordEnvelope(t *testing.T, rec *httptest.ResponseRecorder) registryRecordEnvelope {
	t.Helper()
	var env registryRecordEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode record envelope: %v (body %s)", err, rec.Body.String())
	}
	return env
}

func decodeListEnvelope(t *testing.T, rec *httptest.ResponseRecorder) registryListEnvelope {
	t.Helper()
	var env registryListEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode list envelope: %v (body %s)", err, rec.Body.String())
	}
	return env
}

func findRecord(recs []registry.Record, id string) *registry.Record {
	for i := range recs {
		if recs[i].ID == id {
			return &recs[i]
		}
	}
	return nil
}

func registerViaHandler(t *testing.T, server *Server, req registry.RegisterRequest) registry.Record {
	t.Helper()
	rec := registryDo(t, server, http.MethodPost, "/api/registry/register", req)
	if rec.Code != http.StatusOK {
		t.Fatalf("register %s: expected 200, got %d %s", req.ID, rec.Code, rec.Body.String())
	}
	env := decodeRecordEnvelope(t, rec)
	if !env.Success {
		t.Fatalf("register %s: success=false (%s)", req.ID, env.Error)
	}
	return env.Data
}

func TestRegistryHandlersRegisterHappyPath(t *testing.T) {
	server, nodeID := newRegistryHandlerTestServer(t)

	got := registerViaHandler(t, server, registry.RegisterRequest{
		ID: "session-handler-1", Kind: "session", Name: "Handler One",
		NodeID: nodeID, Owner: "test", Capabilities: []string{"memory", "tools"},
		Build: "test-build", TTLSec: 90,
	})
	if got.ID != "session-handler-1" || got.Kind != "session" || got.Name != "Handler One" {
		t.Fatalf("register response record mismatch: %+v", got)
	}
	if got.NodeID != nodeID || got.Owner != "test" || got.Build != "test-build" {
		t.Fatalf("register response identity fields mismatch: %+v", got)
	}
	if len(got.Capabilities) != 2 {
		t.Fatalf("expected 2 capabilities persisted, got %+v", got)
	}
	if got.Status != "active" {
		t.Fatalf("expected status active, got %q", got.Status)
	}
	if got.TTLSec != 90 {
		t.Fatalf("expected ttlSec 90, got %d", got.TTLSec)
	}
	if got.RegisteredAt <= 0 || got.LastHeartbeat < got.RegisteredAt {
		t.Fatalf("expected sane timestamps, got registeredAt=%d lastHeartbeat=%d", got.RegisteredAt, got.LastHeartbeat)
	}

	// The record is persisted: a get roundtrip returns the same record.
	rec := registryDo(t, server, http.MethodGet, "/api/registry/get?id=session-handler-1", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get after register: expected 200, got %d %s", rec.Code, rec.Body.String())
	}
	fetched := decodeRecordEnvelope(t, rec).Data
	if !reflect.DeepEqual(fetched, got) {
		t.Fatalf("get roundtrip mismatch:\nregistered %+v\nfetched    %+v", got, fetched)
	}
}

func TestRegistryHandlersRegisterUpsertPreservesRegisteredAt(t *testing.T) {
	server, nodeID := newRegistryHandlerTestServer(t)

	first := registerViaHandler(t, server, registry.RegisterRequest{
		ID: "session-upsert-1", Kind: "session", Name: "Before", NodeID: nodeID,
	})

	// Cross a wall-clock second boundary so that a registeredAt reset
	// would be observable as a strictly later timestamp. This waits at
	// most one second; it is not a TTL sleep.
	sec := time.Now().Unix()
	for time.Now().Unix() == sec {
		time.Sleep(2 * time.Millisecond)
	}

	second := registerViaHandler(t, server, registry.RegisterRequest{
		ID: "session-upsert-1", Kind: "session", Name: "After", NodeID: nodeID,
	})
	if second.RegisteredAt != first.RegisteredAt {
		t.Fatalf("upsert must preserve registeredAt (spec §3.1 correction, Dec 18 2026): first=%d second=%d",
			first.RegisteredAt, second.RegisteredAt)
	}
	if second.LastHeartbeat <= first.LastHeartbeat {
		t.Fatalf("upsert must refresh lastHeartbeat: first=%d second=%d", first.LastHeartbeat, second.LastHeartbeat)
	}
	if second.Name != "After" {
		t.Fatalf("upsert must refresh mutable fields: name=%q", second.Name)
	}
	if second.Status != "active" {
		t.Fatalf("upsert must leave the record active, got %q", second.Status)
	}

	// No duplicate: the id appears exactly once in the list.
	rec := registryDo(t, server, http.MethodGet, "/api/registry/list", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: expected 200, got %d %s", rec.Code, rec.Body.String())
	}
	count := 0
	for _, r := range decodeListEnvelope(t, rec).Data {
		if r.ID == "session-upsert-1" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected exactly 1 record for upserted id, got %d", count)
	}
}

func TestRegistryHandlersRegisterForeignNodeIDForbidden(t *testing.T) {
	server, _ := newRegistryHandlerTestServer(t)

	rec := registryDo(t, server, http.MethodPost, "/api/registry/register", registry.RegisterRequest{
		ID: "session-foreign-1", Kind: "session", Name: "Foreign", NodeID: "some-other-node",
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("foreign nodeId register: expected 403, got %d %s", rec.Code, rec.Body.String())
	}
	if env := decodeRecordEnvelope(t, rec); env.Success {
		t.Fatalf("foreign nodeId register: success=true in %s", rec.Body.String())
	}

	// The rejected registration must not be persisted.
	listRec := registryDo(t, server, http.MethodGet, "/api/registry/list", nil)
	if found := findRecord(decodeListEnvelope(t, listRec).Data, "session-foreign-1"); found != nil {
		t.Fatalf("foreign registration was persisted: %+v", found)
	}
}

func TestRegistryHandlersRegisterValidation(t *testing.T) {
	server, nodeID := newRegistryHandlerTestServer(t)

	// Missing name -> store validation -> 400.
	rec := registryDo(t, server, http.MethodPost, "/api/registry/register", registry.RegisterRequest{
		ID: "session-invalid-1", Kind: "session", NodeID: nodeID,
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("register missing name: expected 400, got %d %s", rec.Code, rec.Body.String())
	}

	// Wrong method -> 405.
	rec = registryDo(t, server, http.MethodGet, "/api/registry/register", nil)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET register: expected 405, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestRegistryHandlersHeartbeat(t *testing.T) {
	server, nodeID := newRegistryHandlerTestServer(t)
	registerViaHandler(t, server, registry.RegisterRequest{
		ID: "session-heartbeat-1", Kind: "session", Name: "HB", NodeID: nodeID,
	})

	rec := registryDo(t, server, http.MethodPost, "/api/registry/heartbeat", map[string]string{"id": "session-heartbeat-1"})
	if rec.Code != http.StatusOK {
		t.Fatalf("heartbeat: expected 200, got %d %s", rec.Code, rec.Body.String())
	}
	env := decodeRecordEnvelope(t, rec)
	if !env.Success || env.Data.ID != "session-heartbeat-1" || env.Data.Status != "active" {
		t.Fatalf("heartbeat response mismatch: %s", rec.Body.String())
	}

	// Unknown id -> 404 (the Pi client re-registers once on this signal).
	rec = registryDo(t, server, http.MethodPost, "/api/registry/heartbeat", map[string]string{"id": "session-nope"})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("heartbeat unknown id: expected 404, got %d %s", rec.Code, rec.Body.String())
	}

	// Missing id -> 400.
	rec = registryDo(t, server, http.MethodPost, "/api/registry/heartbeat", map[string]string{})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("heartbeat missing id: expected 400, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestRegistryHandlersDeregister(t *testing.T) {
	server, nodeID := newRegistryHandlerTestServer(t)
	registerViaHandler(t, server, registry.RegisterRequest{
		ID: "session-dereg-1", Kind: "session", Name: "Dereg", NodeID: nodeID,
	})

	rec := registryDo(t, server, http.MethodPost, "/api/registry/deregister", map[string]string{"id": "session-dereg-1"})
	if rec.Code != http.StatusOK {
		t.Fatalf("deregister: expected 200, got %d %s", rec.Code, rec.Body.String())
	}
	if env := decodeRecordEnvelope(t, rec); env.Data.Status != "deregistered" {
		t.Fatalf("deregister response status = %q, want deregistered", env.Data.Status)
	}

	// Deregistration is a status flip, never a deletion (spec §3.1: the
	// record is kept as an audit corpse). It must vanish from the ACTIVE
	// list while remaining visible, marked deregistered, via get and the
	// unfiltered list.
	activeRec := registryDo(t, server, http.MethodGet, "/api/registry/list?status=active", nil)
	if found := findRecord(decodeListEnvelope(t, activeRec).Data, "session-dereg-1"); found != nil {
		t.Fatalf("deregistered record still in active list: %+v", found)
	}
	getRec := registryDo(t, server, http.MethodGet, "/api/registry/get?id=session-dereg-1", nil)
	if getRec.Code != http.StatusOK {
		t.Fatalf("get deregistered record: expected 200 (corpse kept), got %d %s", getRec.Code, getRec.Body.String())
	}
	if env := decodeRecordEnvelope(t, getRec); env.Data.Status != "deregistered" {
		t.Fatalf("get deregistered record: status = %q, want deregistered", env.Data.Status)
	}

	// A heartbeat must NOT revive a deregistered record.
	hbRec := registryDo(t, server, http.MethodPost, "/api/registry/heartbeat", map[string]string{"id": "session-dereg-1"})
	if hbRec.Code != http.StatusNotFound {
		t.Fatalf("heartbeat after deregister: expected 404, got %d %s", hbRec.Code, hbRec.Body.String())
	}
	getRec = registryDo(t, server, http.MethodGet, "/api/registry/get?id=session-dereg-1", nil)
	if env := decodeRecordEnvelope(t, getRec); env.Data.Status != "deregistered" {
		t.Fatalf("heartbeat revived a deregistered record: status = %q", env.Data.Status)
	}

	// Unknown id -> 404.
	rec = registryDo(t, server, http.MethodPost, "/api/registry/deregister", map[string]string{"id": "session-nope"})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("deregister unknown id: expected 404, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestRegistryHandlersListAndGet(t *testing.T) {
	server, nodeID := newRegistryHandlerTestServer(t)
	registerViaHandler(t, server, registry.RegisterRequest{
		ID: "session-list-1", Kind: "session", Name: "List One", NodeID: nodeID,
	})
	registerViaHandler(t, server, registry.RegisterRequest{
		ID: "service-list-1", Kind: "service", Name: "List Svc", NodeID: nodeID,
	})

	rec := registryDo(t, server, http.MethodGet, "/api/registry/list", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: expected 200, got %d %s", rec.Code, rec.Body.String())
	}
	all := decodeListEnvelope(t, rec).Data
	if findRecord(all, "session-list-1") == nil || findRecord(all, "service-list-1") == nil {
		t.Fatalf("list missing registered records: %s", rec.Body.String())
	}
	// The kernel's own node record is in the list (list includes the
	// caller's own node).
	if findRecord(all, "node-"+nodeID) == nil {
		t.Fatalf("list missing kernel node self-record (node-%s): %s", nodeID, rec.Body.String())
	}

	// Kind filter narrows the result.
	rec = registryDo(t, server, http.MethodGet, "/api/registry/list?kind=service", nil)
	filtered := decodeListEnvelope(t, rec).Data
	if findRecord(filtered, "service-list-1") == nil {
		t.Fatalf("kind=service list missing the service record: %s", rec.Body.String())
	}
	if findRecord(filtered, "session-list-1") != nil {
		t.Fatalf("kind=service list leaked a session record: %s", rec.Body.String())
	}

	// Get: unknown id -> 404; missing id param -> 400.
	rec = registryDo(t, server, http.MethodGet, "/api/registry/get?id=session-nope", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("get unknown id: expected 404, got %d %s", rec.Code, rec.Body.String())
	}
	rec = registryDo(t, server, http.MethodGet, "/api/registry/get", nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("get without id: expected 400, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestRegistryHandlersFederated(t *testing.T) {
	server, nodeID := newRegistryHandlerTestServer(t)
	registerViaHandler(t, server, registry.RegisterRequest{
		ID: "session-fed-1", Kind: "session", Name: "Fed", NodeID: nodeID,
	})

	rec := registryDo(t, server, http.MethodGet, "/api/registry/federated", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("federated: expected 200, got %d %s", rec.Code, rec.Body.String())
	}
	var env struct {
		Success bool `json:"success"`
		Data    struct {
			Local []registry.Record `json:"local"`
			Peers map[string]any    `json:"peers"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode federated envelope: %v (body %s)", err, rec.Body.String())
	}
	if !env.Success {
		t.Fatalf("federated: success=false in %s", rec.Body.String())
	}
	if findRecord(env.Data.Local, "session-fed-1") == nil {
		t.Fatalf("federated local view missing registered record: %s", rec.Body.String())
	}
	if env.Data.Peers == nil {
		t.Fatalf("federated: peers must be present (empty map when no peers configured): %s", rec.Body.String())
	}
}

func TestRegistryHandlersStaleSweep(t *testing.T) {
	server, nodeID := newRegistryHandlerTestServer(t)
	registerViaHandler(t, server, registry.RegisterRequest{
		ID: "session-stale-1", Kind: "session", Name: "Stale", NodeID: nodeID, TTLSec: 1,
	})

	// Drive the same sweep the kernel loop runs, until the 1-second TTL
	// lapses (bounded ~5s; no 90s default-TTL sleep). The handler surface
	// under test is the stale list/get below; the sweep call itself is
	// the store entry point the kernel ticker invokes.
	deadline := time.Now().Add(5 * time.Second)
	for {
		n, err := server.registry.SweepExpired()
		if err != nil {
			t.Fatalf("sweep: %v", err)
		}
		if n > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("record with ttlSec=1 never swept to stale within 5s")
		}
		time.Sleep(100 * time.Millisecond)
	}

	rec := registryDo(t, server, http.MethodGet, "/api/registry/list?status=stale", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list?status=stale: expected 200, got %d %s", rec.Code, rec.Body.String())
	}
	found := findRecord(decodeListEnvelope(t, rec).Data, "session-stale-1")
	if found == nil {
		t.Fatalf("stale list missing swept record: %s", rec.Body.String())
	}
	if found.Status != "stale" {
		t.Fatalf("swept record status = %q, want stale", found.Status)
	}

	// Stale is a mark, never a deletion: the record is still gettable.
	getRec := registryDo(t, server, http.MethodGet, "/api/registry/get?id=session-stale-1", nil)
	if getRec.Code != http.StatusOK {
		t.Fatalf("get stale record: expected 200, got %d %s", getRec.Code, getRec.Body.String())
	}
}
