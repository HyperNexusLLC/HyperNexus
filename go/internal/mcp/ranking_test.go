package mcp

import "testing"

// Regression: scoring counted every duplicate token occurrence, so a
// generic tool whose long description repeats "search"/"memory" many
// times (find/grep) outranked the exact name match (search_memory).
func TestRankToolsExactNameBeatsVerboseDescription(t *testing.T) {
	verbose := "search search search memory memory memory files search memory search memory"
	tools := []ToolEntry{
		{Name: "find", Description: verbose},
		{Name: "grep", Description: verbose},
		{Name: "search_memory", Description: "Search L2 vault memories by keyword"},
	}
	ranked := RankTools("search memory", tools, 10)
	if len(ranked) == 0 {
		t.Fatal("no results")
	}
	if ranked[0].Name != "search_memory" {
		t.Fatalf("top hit = %q (score %.1f), want search_memory; all: %v", ranked[0].Name, ranked[0].Score, ranked)
	}
}

func TestCalculateBM25ScoreCountsQueryTokenOncePerField(t *testing.T) {
	tool := ToolEntry{Name: "find", Description: "search search search search search"}
	score, _, _ := CalculateBM25Score([]string{"search"}, tool)
	// One substring name hit is impossible here (name "find"), so the
	// description contributes its 3.0 exactly once despite 5 occurrences.
	if score != 3.0 {
		t.Fatalf("score = %.1f, want 3.0 (once per query token per field)", score)
	}
}
