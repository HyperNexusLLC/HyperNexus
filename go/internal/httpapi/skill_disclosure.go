package httpapi

/**
 * @file skill_disclosure.go
 * @module go/internal/httpapi
 *
 * WHAT: Goal-ranked progressive skill disclosure. GET /api/skills/disclose?goal=...&k=5
 * ranks the local skill corpus against a natural-language goal and returns the
 * top-K with human-readable reasons, plus the hot "working set" of recently
 * relevant skills.
 *
 * WHY: The gap analysis (docs/ANALYSIS_MISSING_FEATURES.md) called out that
 * tools got progressive disclosure (ranked, on-demand, LRU) while skills still
 * flood context wholesale. A model should see the 3-5 skills that matter for
 * its current goal, not 5,000. This is the "skills as a curated portfolio"
 * mechanic: curation is the product.
 *
 * HOW: Deterministic BM25-lite — goal tokens are scored against each skill's
 * name/id (3x), description (2x), and content head (1x), then blended with a
 * recency boost (recently relevant skills are likely still relevant; cold
 * skills must earn their way back in). No LLM in the loop: the ranking is
 * inspectable and every score carries its reasons (the audit-shaped promise).
 *
 * Note: this recency tracker is deliberately SEPARATE from skillWorkingSet
 * (skill_handlers.go), which means "loaded into the active set". Disclosure
 * relevance is not loading — conflating them would make list-loaded lie.
 */

import (
	"fmt"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// skillRecencyTracker remembers when a skill was last relevant (disclosed for
// a goal). Package-level by design: the kernel is a single process and this is
// a cache, not state to persist or migrate.
type skillRecencyTracker struct {
	mu      sync.Mutex
	lastHit map[string]time.Time
}

var globalSkillRecency = &skillRecencyTracker{lastHit: map[string]time.Time{}}

func (w *skillRecencyTracker) touch(id string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.lastHit[id] = time.Now()
}

// hotIDs returns recently relevant ids, most recent first. The 30-minute
// window keeps the set honest: a skill that has not been relevant this half
// hour is not "hot" just because it once was.
func (w *skillRecencyTracker) hotIDs(window time.Duration, max int) []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	type pair struct {
		id string
		at time.Time
	}
	pairs := make([]pair, 0, len(w.lastHit))
	cutoff := time.Now().Add(-window)
	for id, at := range w.lastHit {
		if at.After(cutoff) {
			pairs = append(pairs, pair{id, at})
		}
	}
	sort.Slice(pairs, func(i, j int) bool { return pairs[i].at.After(pairs[j].at) })
	out := make([]string, 0, len(pairs))
	for _, p := range pairs {
		out = append(out, p.id)
		if len(out) >= max {
			break
		}
	}
	return out
}

// recencyBoost returns the relevance bonus for a skill id: hot (touched within
// 10 min) beats warm (within 30 min) beats cold (no boost). The values are
// small on purpose — recency nudges ties, it never outranks a real goal match.
func (w *skillRecencyTracker) recencyBoost(id string) (float64, string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	at, ok := w.lastHit[id]
	if !ok {
		return 0, ""
	}
	age := time.Since(at)
	switch {
	case age < 10*time.Minute:
		return 1.5, "recently relevant (hot)"
	case age < 30*time.Minute:
		return 0.5, "recently relevant (warm)"
	default:
		return 0, ""
	}
}

// disclosureCandidate is one ranked result. Reasons are user-facing strings —
// every point of score must be explainable.
type disclosureCandidate struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Folder      string   `json:"folder"`
	Description string   `json:"description"`
	Score       float64  `json:"score"`
	Reasons     []string `json:"reasons"`
}

// tokenizeGoal splits a goal into significant lowercase tokens. Short and stop
// words carry no ranking signal, so they are dropped rather than scored.
func tokenizeGoal(goal string) []string {
	stop := map[string]bool{
		"the": true, "and": true, "for": true, "with": true, "that": true,
		"this": true, "from": true, "you": true, "your": true, "can": true,
		"how": true, "what": true, "when": true, "into": true, "want": true,
		"need": true, "like": true, "use": true, "using": true, "help": true,
	}
	seen := map[string]bool{}
	tokens := []string{}
	for _, raw := range strings.FieldsFunc(strings.ToLower(goal), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '#' || r == '.' || r == '_')
	}) {
		tok := strings.Trim(raw, ".-_")
		if len(tok) < 3 || stop[tok] || seen[tok] {
			continue
		}
		seen[tok] = true
		tokens = append(tokens, tok)
	}
	return tokens
}

// rankSkillsForGoal is the pure ranking core (unit-tested). Content is scored
// only from its head (first 800 bytes): a skill whose only match is buried on
// page nine is not "about" the goal.
func rankSkillsForGoal(goal string, skills []localSkillRecord, boost func(id string) (float64, string)) []disclosureCandidate {
	tokens := tokenizeGoal(goal)
	out := make([]disclosureCandidate, 0, 8)
	for _, skill := range skills {
		idName := strings.ToLower(skill.ID + " " + skill.Name + " " + filepath.Base(skill.Path))
		desc := strings.ToLower(skill.Description)
		head := strings.ToLower(skill.Content)
		if len(head) > 800 {
			head = head[:800]
		}
		score := 0.0
		reasons := []string{}
		matched := 0
		for _, tok := range tokens {
			points := 0.0
			if strings.Contains(idName, tok) {
				points += 3
			}
			if strings.Contains(desc, tok) {
				points += 2
			}
			if points == 0 && strings.Contains(head, tok) {
				points += 1
			}
			if points > 0 {
				matched++
				score += points
				reasons = append(reasons, fmt.Sprintf("goal token %q matched (%.0f)", tok, points))
			}
		}
		// Require at least one real token match before recency can rescue a
		// candidate: the recency boost is a nudge engine, not a spam vector.
		if matched == 0 {
			continue
		}
		if boost != nil {
			if b, why := boost(skill.ID); b > 0 {
				score += b
				reasons = append(reasons, why)
			}
		}
		out = append(out, disclosureCandidate{
			ID:          skill.ID,
			Name:        skill.Name,
			Folder:      filepath.Base(filepath.Dir(skill.Path)),
			Description: skill.Description,
			Score:       score,
			Reasons:     reasons,
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	return out
}

// handleSkillsDisclose: GET /api/skills/disclose?goal=<text>&k=<n>
func (s *Server) handleSkillsDisclose(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	goal := strings.TrimSpace(r.URL.Query().Get("goal"))
	if goal == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"success": false,
			"error":   "missing 'goal' query parameter — describe what you are trying to do",
		})
		return
	}
	k := 5
	if raw := strings.TrimSpace(r.URL.Query().Get("k")); raw != "" {
		if n, err := fmt.Sscanf(raw, "%d", &k); n != 1 || err != nil || k <= 0 || k > 50 {
			k = 5
		}
	}

	skills, err := s.scanLocalSkills()
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": err.Error()})
		return
	}

	ranked := rankSkillsForGoal(goal, skills, globalSkillRecency.recencyBoost)
	matched := len(ranked)
	if len(ranked) > k {
		ranked = ranked[:k]
	}
	for _, c := range ranked {
		globalSkillRecency.touch(c.ID)
	}

	note := ""
	if matched == 0 {
		// Honest empty: "no skill matched" is a valid, actionable answer —
		// it tells the operator their corpus has a gap for this goal.
		note = "no skill matched this goal — the corpus may have a gap here"
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"goal":           goal,
			"candidates":     ranked,
			"total":          len(skills),
			"matched":        matched,
			"workingSet":     globalSkillRecency.hotIDs(30*time.Minute, 8),
			"loadedSetCount": len(globalSkillWorkingSet.loaded),
			"note":           note,
		},
	})
}
