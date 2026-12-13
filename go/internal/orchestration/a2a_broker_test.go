package orchestration

import (
	"testing"
	"time"
)

func TestA2ABrokerCloseStopsHeartbeatMonitor(t *testing.T) {
	b := NewA2ABroker(nil)
	b.Close()
	select {
	case <-b.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("heartbeat monitor did not exit after Close")
	}
	// Close must be idempotent.
	b.Close()
	b.Close()
}
