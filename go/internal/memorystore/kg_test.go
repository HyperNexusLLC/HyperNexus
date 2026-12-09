package memorystore

import (
	"path/filepath"
	"strings"
	"testing"
)

func kgSeed(t *testing.T) *KGStore {
	t.Helper()
	vs, err := NewVectorStore(filepath.Join(t.TempDir(), "memory.db"))
	if err != nil {
		t.Fatalf("NewVectorStore: %v", err)
	}
	t.Cleanup(func() { _ = vs.Close() })
	kg, err := OpenKGStore(vs.DB())
	if err != nil {
		t.Fatalf("OpenKGStore: %v", err)
	}
	return kg
}

// Idempotence is the contract (deriveMemID philosophy applied to the graph):
// re-committing a graph must be a row-level no-op.
func TestKGCommitIdempotent(t *testing.T) {
	kg := kgSeed(t)
	ents := []KGEntity{{Name: "hypernexus", Type: "project"}, {Name: "robert", Type: "person"}}
	obs := []KGObservation{{Entity: "hypernexus", Content: "memory-first pivot is active"}}
	rels := []KGRelation{{From: "robert", To: "hypernexus", Type: "maintains"}}

	added, err := kg.AddEntities(ents)
	if err != nil || added != 2 {
		t.Fatalf("first AddEntities = %d, %v; want 2", added, err)
	}
	if added, err = kg.AddEntities(ents); err != nil || added != 0 {
		t.Fatalf("re-commit entities added %d rows (%v), want 0", added, err)
	}
	if added, err = kg.AddObservations(obs); err != nil || added != 1 {
		t.Fatalf("first AddObservations = %d, %v; want 1", added, err)
	}
	if added, err = kg.AddObservations(obs); err != nil || added != 0 {
		t.Fatalf("re-commit observations added %d (%v), want 0", added, err)
	}
	if added, err = kg.AddRelations(rels); err != nil || added != 1 {
		t.Fatalf("first AddRelations = %d, %v; want 1", added, err)
	}
	if added, err = kg.AddRelations(rels); err != nil || added != 0 {
		t.Fatalf("re-commit relations added %d (%v), want 0", added, err)
	}
	e, r, o, err := kg.Stats()
	if err != nil || e != 2 || r != 1 || o != 1 {
		t.Fatalf("stats = %d/%d/%d (%v), want 2/1/1", e, r, o, err)
	}
}

// The ingest redaction gate applies to graph content too (the
// derive-over-redacted invariant family).
func TestKGRedactsAtCommit(t *testing.T) {
	kg := kgSeed(t)
	awsID := "AKIA" + strings.Repeat("0", 12) + "ABCD"
	if _, err := kg.AddObservations([]KGObservation{{
		Entity: "deploy-notes", Content: "rotated the key " + awsID + " today",
	}}); err != nil {
		t.Fatalf("AddObservations: %v", err)
	}
	nodes, _, err := kg.Graph("deploy-notes", 0)
	if err != nil || len(nodes) != 1 {
		t.Fatalf("Graph = %d nodes (%v), want 1", len(nodes), err)
	}
	joined := strings.Join(nodes[0].Observations, "\n")
	if strings.Contains(joined, awsID) {
		t.Fatalf("credential persisted into the graph: %q", joined)
	}
	if !strings.Contains(joined, "[REDACTED]") {
		t.Fatalf("no redaction marker in stored observation: %q", joined)
	}
}

// Graph read shape: query filtering + relation-based depth expansion.
func TestKGGraphQueryAndDepth(t *testing.T) {
	kg := kgSeed(t)
	if _, err := kg.AddEntities([]KGEntity{
		{Name: "hypernexus", Type: "project"},
		{Name: "memory-pivot", Type: "initiative"},
		{Name: "garden", Type: "hobby"},
	}); err != nil {
		t.Fatalf("AddEntities: %v", err)
	}
	if _, err := kg.AddRelations([]KGRelation{
		{From: "hypernexus", To: "memory-pivot", Type: "pursues"},
		{From: "memory-pivot", To: "garden", Type: "unrelated-to"},
	}); err != nil {
		t.Fatalf("AddRelations: %v", err)
	}

	// depth 0: only the matched seed.
	nodes, edges, err := kg.Graph("hypernexus", 0)
	if err != nil || len(nodes) != 1 || len(edges) != 0 {
		t.Fatalf("depth0 = %d nodes %d edges (%v), want 1/0", len(nodes), len(edges), err)
	}
	// depth 1: seed + neighbor, one edge.
	nodes, edges, err = kg.Graph("hypernexus", 1)
	if err != nil || len(nodes) != 2 || len(edges) != 1 {
		t.Fatalf("depth1 = %d nodes %d edges (%v), want 2/1", len(nodes), len(edges), err)
	}
	// depth 2: all three, both edges.
	nodes, edges, err = kg.Graph("hypernexus", 2)
	if err != nil || len(nodes) != 3 || len(edges) != 2 {
		t.Fatalf("depth2 = %d nodes %d edges (%v), want 3/2", len(nodes), len(edges), err)
	}
	// observation-content matching seeds too.
	if _, _, err := kg.Graph("pivot is active", 0); err != nil {
		t.Fatalf("observation query: %v", err)
	}
}
