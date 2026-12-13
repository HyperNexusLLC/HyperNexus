package memorystore

import (
	"testing"
	"time"
)

func TestMemoryReactorCloseStopsDecayLoop(t *testing.T) {
	r := NewMemoryReactor(t.TempDir(), nil)
	r.Close()
	select {
	case <-r.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("decay loop did not exit after Close")
	}
	// Close must be idempotent.
	r.Close()
	r.Close()
}
