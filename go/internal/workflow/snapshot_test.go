package workflow

import (
	"context"
	"testing"
)

func TestSnapshotAndCurrentNode(t *testing.T) {
	wf := NewWorkflow("wf-1", "Demo", "", []*Step{
		{ID: "a", Name: "Alpha", Execute: func(ctx context.Context, in map[string]any) (map[string]any, error) { return map[string]any{"ok": true}, nil }},
		{ID: "b", Name: "Beta", DependsOn: []string{"a"}, Execute: func(ctx context.Context, in map[string]any) (map[string]any, error) { return nil, nil }},
	})
	snap := wf.Snapshot()
	if snap.Status != StatusPending || snap.CurrentNode() != "pending" {
		t.Fatalf("initial snapshot: status=%s node=%s", snap.Status, snap.CurrentNode())
	}
	if err := wf.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	snap = wf.Snapshot()
	if snap.Status != StatusCompleted {
		t.Fatalf("post-run status = %s, want completed", snap.Status)
	}
	if snap.CurrentNode() != "Beta" {
		t.Fatalf("post-run current node = %s, want Beta (last completed)", snap.CurrentNode())
	}
	if len(snap.Steps) != 2 || snap.Steps[0].Status != StatusCompleted {
		t.Fatalf("step snapshots wrong: %+v", snap.Steps)
	}
	// Snapshot is a copy: mutating it must not affect the workflow.
	snap.Steps[0].Status = StatusFailed
	if wf.Snapshot().Steps[0].Status != StatusCompleted {
		t.Fatal("snapshot mutation leaked into workflow state")
	}
}
