package memorystore

import (
	"context"
	"sync"
	"time"
)

type MemoryReactor struct {
	workspaceRoot string
	vectorStore   *VectorStore
	stop          chan struct{}
	done          chan struct{}
	closeOnce     sync.Once
}

func NewMemoryReactor(workspaceRoot string, vs *VectorStore) *MemoryReactor {
	r := &MemoryReactor{
		workspaceRoot: workspaceRoot,
		vectorStore:   vs,
		stop:          make(chan struct{}),
		done:          make(chan struct{}),
	}
	go r.startDecayLoop()
	return r
}

// Close stops the decay loop. Safe to call multiple times.
func (r *MemoryReactor) Close() {
	r.closeOnce.Do(func() {
		close(r.stop)
	})
}

// Done is closed once the decay-loop goroutine has exited.
func (r *MemoryReactor) Done() <-chan struct{} {
	return r.done
}

func (r *MemoryReactor) startDecayLoop() {
	defer close(r.done)
	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-r.stop:
			return
		case <-ticker.C:
			if r.vectorStore != nil {
				_ = r.vectorStore.ApplyDecay(context.Background())
			}
		}
	}
}

func (r *MemoryReactor) HandleFileChange(ctx context.Context, path string, content string) error {
	return nil
}

func (r *MemoryReactor) VectorStore() *VectorStore {
	return r.vectorStore
}
