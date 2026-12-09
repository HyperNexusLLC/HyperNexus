package orchestration

import "testing"

// The HTTP server constructs the pair orchestrator before its consensus
// engine; SetConsensus must wire the real engine afterwards instead of
// leaving the nil that RunTask would panic on.
func TestPairOrchestratorSetConsensus(t *testing.T) {
	orchestrator := NewPairOrchestrator(nil)
	if orchestrator.Consensus != nil {
		t.Fatal("expected nil consensus before wiring")
	}
	engine := &ConsensusEngine{}
	orchestrator.SetConsensus(engine)
	if orchestrator.Consensus != engine {
		t.Fatal("SetConsensus did not wire the engine")
	}
}
