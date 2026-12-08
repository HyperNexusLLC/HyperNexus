package httpapi

import (
	"strings"
	"testing"
)

// TestDeriveMemID_Stable pins the 2026-12-08 fix for the broken
// "idempotent by record id" promise: the append path used to time-mint a
// fresh id when the client sent none, so re-storing one memory kept adding
// rows and the dual-source search showed the same fact 2-4 times. The id
// must now be a pure function of the content: same content => same id =>
// INSERT OR IGNORE is a true no-op.
func TestDeriveMemID_Stable(t *testing.T) {
	a := deriveMemID("same content")
	b := deriveMemID("same content")
	c := deriveMemID("different content")
	if a != b {
		t.Fatalf("identical content must derive identical ids, got %s vs %s", a, b)
	}
	if a == c {
		t.Fatalf("different content must derive different ids, both %s", a)
	}
	if !strings.HasPrefix(a, "mem-") {
		t.Fatalf("id must keep the mem- prefix (extract_relations depends on it), got %s", a)
	}
}

// TestMergeMemoryResults_ContentDedup pins the 2026-12-08 fix: two writers
// (explicit mem-add-* vs the turn harvester's mem-*) persist identical
// content under DIFFERENT ids, so id-only dedup surfaced every fact twice -
// twice in the tool view, four times in the HTTP fallback view where
// local+vector each contributed both copies. The merge must collapse
// content-identical records and keep the RICHER (tagged) copy.
func TestMergeMemoryResults_ContentDedup(t *testing.T) {
	tagged := map[string]any{"id": "mem-add-1", "content": "AngelAgent v0.43.37 live", "tags": "project:AngelAgent,pattern:verification"}
	untagged := map[string]any{"id": "mem-1", "content": "AngelAgent v0.43.37 live", "tags": ""}
	other := map[string]any{"id": "mem-2", "content": "unrelated fact", "tags": []any{"k"}}

	// untagged FIRST: the richer record must still win the collision.
	got := mergeMemoryResults([]map[string]any{untagged}, []map[string]any{tagged, other}, 0)
	if len(got) != 2 {
		t.Fatalf("want 2 records after content dedup, got %d: %+v", len(got), got)
	}
	if got[0]["id"] != "mem-add-1" {
		t.Fatalf("richer tagged record should win the content collision, got id %v", got[0]["id"])
	}
	if got[1]["id"] != "mem-2" {
		t.Fatalf("distinct content must survive, got id %v", got[1]["id"])
	}
}

// Id dedup must keep working alongside the content rule (the upstream+local
// fold relies on it when the same record arrives from two sources).
func TestMergeMemoryResults_IdDedup(t *testing.T) {
	a := map[string]any{"id": "mem-1", "content": "x", "tags": "t1,t2"}
	b := map[string]any{"id": "mem-1", "content": "x", "tags": "t1,t2"}
	got := mergeMemoryResults([]map[string]any{a}, []map[string]any{b}, 0)
	if len(got) != 1 {
		t.Fatalf("same id must collapse to 1, got %d", len(got))
	}
}

// countTags must accept every shape memory records actually carry (CSV
// strings from the kernel writer, arrays from legacy envelopes, empty and
// absent) - the 2026-12-08 "tags.some is not a function" lesson, Go side.
func TestCountTags_Shapes(t *testing.T) {
	cases := []struct {
		in   any
		want int
	}{
		{"a,b,c", 3},
		{"", 0},
		{"  ", 0},
		{[]any{"a", "b"}, 2},
		{[]string{"a"}, 1},
		{nil, 0},
		{42, 0},
	}
	for _, c := range cases {
		if got := countTags(c.in); got != c.want {
			t.Errorf("countTags(%+v) = %d, want %d", c.in, got, c.want)
		}
	}
}

// Limit truncation must survive the rewrite (the request's limit governs).
func TestMergeMemoryResults_Limit(t *testing.T) {
	items := []map[string]any{
		{"id": "1", "content": "a"},
		{"id": "2", "content": "b"},
		{"id": "3", "content": "c"},
	}
	got := mergeMemoryResults(items, nil, 2)
	if len(got) != 2 {
		t.Fatalf("limit 2 must truncate, got %d", len(got))
	}
}
