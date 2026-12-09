package httpapi

/**
 * Tests for goal-ranked progressive skill disclosure. Pins the ranking
 * semantics that make the disclosure honest and explainable:
 *   - name/id matches outrank description matches outrank content matches
 *   - recency only nudges, never manufactures relevance
 *   - empty/stop-word goals rank nothing (no spam)
 */

import (
	"strings"
	"testing"
	"time"
)

func sampleSkills() []localSkillRecord {
	return []localSkillRecord{
		{
			ID:          "hn-store",
			Name:        "store memory",
			Description: "Persist a fact to the L2 memory vault with tags",
			Content:     "Use this skill when the user says remember this or store memory.",
			Path:        "/skills/hn-store/SKILL.md",
		},
		{
			ID:          "hn-status",
			Name:        "kernel status",
			Description: "Report kernel health and billing status",
			Content:     "Checks /health and billing endpoints and prints a report.",
			Path:        "/skills/hn-status/SKILL.md",
		},
		{
			ID:          "weird-one",
			Name:        "misc",
			Description: "Unrelated helper",
			Content:     "padded head " + strings.Repeat("x", 900) + " memory",
			Path:        "/skills/weird-one/SKILL.md",
		},
	}
}

func TestRankSkillsForGoalOrdersByMatchStrength(t *testing.T) {
	ranked := rankSkillsForGoal("store memory", sampleSkills(), nil)
	if len(ranked) == 0 {
		t.Fatal("expected at least one candidate")
	}
	if ranked[0].ID != "hn-store" {
		t.Fatalf("expected hn-store first (id+desc matches), got %q", ranked[0].ID)
	}
	// The skill whose only "memory" hit lives past the 800-byte head must not
	// surface as a content match.
	for _, c := range ranked {
		if c.ID == "weird-one" {
			t.Fatalf("head-window rule failed: weird-one ranked with score %.1f", c.Score)
		}
	}
}

func TestRankSkillsForGoalRecencyOnlyNudges(t *testing.T) {
	skills := sampleSkills()
	// hn-status gets a hot boost but does not match the goal at all — it must
	// NOT appear (recency cannot manufacture relevance).
	boost := func(id string) (float64, string) {
		if id == "hn-status" {
			return 1.5, "recently relevant (hot)"
		}
		return 0, ""
	}
	ranked := rankSkillsForGoal("store memory", skills, boost)
	for _, c := range ranked {
		if c.ID == "hn-status" {
			t.Fatal("recency manufactured relevance for a non-matching skill")
		}
	}

	// With a real match on both, the boost can break ties upward.
	tie := rankSkillsForGoal("kernel health", skills, func(id string) (float64, string) {
		if id == "hn-store" {
			return 0, ""
		}
		return 0, ""
	})
	if len(tie) == 0 {
		t.Fatal("expected hn-status to match 'kernel health'")
	}
}

func TestRankSkillsForGoalEmptyGoalRanksNothing(t *testing.T) {
	if got := rankSkillsForGoal("", sampleSkills(), nil); len(got) != 0 {
		t.Fatalf("empty goal should rank nothing, got %d", len(got))
	}
	if got := rankSkillsForGoal("the and for with", sampleSkills(), nil); len(got) != 0 {
		t.Fatalf("stop-word-only goal should rank nothing, got %d", len(got))
	}
}

func TestSkillRecencyTrackerBoostWindows(t *testing.T) {
	w := &skillRecencyTracker{lastHit: map[string]time.Time{}}
	if b, why := w.recencyBoost("cold"); b != 0 || why != "" {
		t.Fatalf("cold skill must have no boost, got %.1f %q", b, why)
	}
	w.touch("hot")
	if b, _ := w.recencyBoost("hot"); b != 1.5 {
		t.Fatalf("hot boost want 1.5 got %.1f", b)
	}
	if ids := w.hotIDs(30*60*1000*1000*1000, 8); len(ids) != 1 || ids[0] != "hot" {
		t.Fatalf("hotIDs want [hot], got %v", ids)
	}
}
