package httpapi

import (
	"strings"
	"testing"
)

// 2026-12-09 ranking-quirk regressions. The keyword leg used
// strings.Contains against unfiltered query tokens, so (a) in-word substrings
// scored ("cat" matched "concatenate"), and (b) stopwords scored (+2 per
// common word), letting stale docs stuffed with function words outrank the
// fresh memory that actually carried the rare query words. These tests pin
// the fixed behavior on all three consumer paths (they share the scorer).

func TestLocalScoreWordBoundaries(t *testing.T) {
	// Substring non-words must not score at all.
	if got := localScorePrelowered("the concatenation of locations", []string{"cat", "locat"}); got != 0 {
		t.Fatalf("substring non-words scored %d, want 0", got)
	}
	// Whole words plus simple plural/singular variants must score.
	// "exports" -> "export" fallback, "plans" -> "plan" fallback.
	if got := localScorePrelowered("merge the export plan", []string{"merge", "exports", "plans"}); got != 6 {
		t.Fatalf("whole-word matches scored %d, want 6", got)
	}
	// A word that only appears as a prefix of a longer word must not score:
	// "merge" is not a whole word inside "submerged"? It IS at the tail...
	// pick the clean case: "art" inside "start" has no left boundary.
	if got := localScorePrelowered("the project start", []string{"art"}); got != 0 {
		t.Fatalf("in-word token scored %d, want 0", got)
	}
}

func TestLocalScoreCJKRecallPreserved(t *testing.T) {
	// Non-ASCII counts as boundaries, so space-free scripts keep
	// substring-level recall — boundary-as-word-byte would make a whole CJK
	// sentence one "word" and reject every in-run query token.
	if got := localScorePrelowered("永続メモリのエクスポート形式", []string{"メモリ"}); got != 2 {
		t.Fatalf("CJK in-run token scored %d, want 2", got)
	}
	if got := localScorePrelowered("メモリ検索の品質", []string{"検索", "存在しない"}); got != 2 {
		t.Fatalf("CJK multi-token scored %d, want 2", got)
	}
}

func TestLocalAgentMemoryTokensFiltersStopwords(t *testing.T) {
	tokens := localAgentMemoryTokens("the plan for the merge")
	want := []string{"plan", "merge"}
	if len(tokens) != len(want) {
		t.Fatalf("tokens = %v, want %v", tokens, want)
	}
	for i := range want {
		if tokens[i] != want[i] {
			t.Fatalf("tokens = %v, want %v", tokens, want)
		}
	}
	// Short meaningful words survive (boundaries make them safe).
	tokens = localAgentMemoryTokens("go db")
	if len(tokens) != 2 {
		t.Fatalf("short tokens dropped: %v", tokens)
	}
	// A pure-stopword query falls back to the phrase (matches ~nothing),
	// never floods results via common-word scoring.
	tokens = localAgentMemoryTokens("the and for")
	if len(tokens) != 1 || tokens[0] != "the and for" {
		t.Fatalf("stopword-only query tokens = %v, want [the and for]", tokens)
	}
}

// TestLocalSearchFreshRelevantOutranksStaleKeyword is the reported symptom
// as an executable spec: a stale doc packed with common words used to score
// 6 (the/plan/for all substring-matched) against the fresh doc's 4, so the
// stale memory ranked above the genuinely relevant one.
func TestLocalSearchFreshRelevantOutranksStaleKeyword(t *testing.T) {
	queryTokens := localAgentMemoryTokens("the plan for the cutover decision")
	stale := strings.ToLower("the plan for the plan and the plan of the plan")
	fresh := strings.ToLower("embedder cutover decision: flip on dec 13")
	staleScore := localScorePrelowered(stale, queryTokens)
	freshScore := localScorePrelowered(fresh, queryTokens)
	if freshScore <= staleScore {
		t.Fatalf("fresh relevant doc scored %d <= stale stopword doc %d (tokens %v)", freshScore, staleScore, queryTokens)
	}
	if staleScore != 2 { // only "plan" is a real token left
		t.Fatalf("stale doc score %d, want 2 (stopwords must not score)", staleScore)
	}
	if freshScore != 4 { // "cutover" + "decision"
		t.Fatalf("fresh doc score %d, want 4", freshScore)
	}
}

// Regression guard: plain multi-token queries still rank the right doc first
// (the fix must not break the common case).
func TestLocalSearchMultiTokenRankingIntact(t *testing.T) {
	tokens := localAgentMemoryTokens("embedder cutover runbook")
	right := strings.ToLower("embedder cutover runbook: flip the flag then restart")
	wrong := strings.ToLower("the runbook binder on the shelf")
	if localScorePrelowered(right, tokens) <= localScorePrelowered(wrong, tokens) {
		t.Fatalf("correct doc did not outrank wrong doc: right=%d wrong=%d",
			localScorePrelowered(right, tokens), localScorePrelowered(wrong, tokens))
	}
}
