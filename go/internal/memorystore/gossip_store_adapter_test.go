package memorystore

import "testing"

// Regression lock for the 2026-12-09 kernel death loop.
//
// NewGossipStoreAdapter used to deref vs.db unconditionally. When memory.db
// failed to open (transient SQLite lock contention - stale/zombie instances
// were observed on this box), httpapi.New passed a nil *VectorStore and the
// constructor panicked with a nil-pointer dereference, killing the kernel
// BEFORE it could bind :7778. The supervisor then revived it, it panicked
// again while contention lasted, and users saw "the kernel keeps dying".
// Evidence: .hypernexus/kernel-crash.log (gossip_store_adapter.go:38 via
// httpapi.New at go/cmd/nexus/main.go:359).
//
// The contract now: a nil store yields a nil adapter, and callers gate
// gossip setup on it (see the memoryVS == nil branch in httpapi.New).
func TestNewGossipStoreAdapterNilStore(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("NewGossipStoreAdapter(nil) panicked: %v", r)
		}
	}()
	if adapter := NewGossipStoreAdapter(nil); adapter != nil {
		t.Fatalf("expected nil adapter for a nil store, got %#v", adapter)
	}
}
