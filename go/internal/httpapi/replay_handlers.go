package httpapi

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Session Replay — the "flight recorder" read model.
//
// Composes the activity the kernel already persists (tool-call observations,
// user prompts, session summaries) into one chronological timeline so a human
// can watch what agents actually did: who ran what, with which tools, what it
// touched, when, and whether it succeeded. This is the proof surface: the
// demo, the audit trail, and the dogfood test in one read path.
//
// Honesty rules (the "truth pass" convention):
//   - Empty is a first-class answer: activation reports zero with guidance.
//   - Counts beyond the scan cap are reported as "capped", never estimated.

const replayScanCap = 10000

// replayEventFromObservation normalizes a persisted observation record.
func replayEventFromObservation(rec map[string]any) map[string]any {
	meta, _ := rec["metadata"].(map[string]any)
	so, _ := meta["structuredObservation"].(map[string]any)
	title, _ := so["title"].(string)
	narrative, _ := so["narrative"].(string)
	tool, _ := so["toolName"].(string)
	if title == "" {
		title, _ = rec["content"].(string)
	}
	if narrative == "" {
		narrative, _ = rec["content"].(string)
	}
	var success any
	if strings.Contains(strings.ToLower(title+" "+narrative), "(succeeded)") {
		success = true
	} else if strings.Contains(strings.ToLower(title+" "+narrative), "(failed)") {
		success = false
	}
	return map[string]any{
		"kind":          "tool_call",
		"ts":            replayTimestamp(so["recordedAt"], rec["createdAt"]),
		"id":            rec["id"],
		"title":         title,
		"detail":        narrative,
		"tool":          tool,
		"success":       success,
		"filesModified": replayStringSlice(so["filesModified"]),
		"filesRead":     replayStringSlice(so["filesRead"]),
		"session":       meta["sessionId"],
		"occurrences":   so["occurrences"],
		"obsType":       so["type"],
	}
}

// replayEventFromUserPrompt normalizes a persisted user-prompt record.
func replayEventFromUserPrompt(rec map[string]any) map[string]any {
	meta, _ := rec["metadata"].(map[string]any)
	sp, _ := meta["structuredUserPrompt"].(map[string]any)
	content, _ := sp["content"].(string)
	if content == "" {
		content, _ = rec["content"].(string)
	}
	title := "User prompt"
	if n, ok := sp["promptNumber"].(float64); ok {
		title = "User prompt #" + strconv.Itoa(int(n))
	}
	return map[string]any{
		"kind":       "user_prompt",
		"ts":         replayTimestamp(sp["recordedAt"], rec["createdAt"]),
		"id":         rec["id"],
		"title":      title,
		"detail":     content,
		"session":    meta["sessionId"],
		"promptRole": sp["role"],
	}
}

// replayEventFromSessionSummary normalizes a persisted session-summary record.
func replayEventFromSessionSummary(rec map[string]any) map[string]any {
	meta, _ := rec["metadata"].(map[string]any)
	ss, _ := meta["structuredSessionSummary"].(map[string]any)
	content, _ := ss["content"].(string)
	if content == "" {
		content, _ = rec["content"].(string)
	}
	session, _ := ss["sessionId"].(string)
	if session == "" {
		session, _ = meta["sessionId"].(string)
	}
	title := "Session summary"
	if session != "" {
		title = "Session: " + session
	}
	return map[string]any{
		"kind":    "session_summary",
		"ts":      replayTimestamp(ss["recordedAt"], rec["createdAt"]),
		"id":      rec["id"],
		"title":   title,
		"detail":  content,
		"session": session,
		"cliType": ss["cliType"],
	}
}

func replayStringSlice(v any) []string {
	switch t := v.(type) {
	case []string:
		return t
	case []any:
		out := make([]string, 0, len(t))
		for _, e := range t {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return []string{}
}

// replayTimestamp prefers the structured epoch-ms field, falling back to the
// record's RFC3339 createdAt string. Returns epoch ms (int64) or 0.
func replayTimestamp(preferred any, createdAt any) int64 {
	switch t := preferred.(type) {
	case float64:
		return int64(t)
	case int64:
		return t
	case int:
		return int64(t)
	}
	if s, ok := createdAt.(string); ok {
		if parsed, err := time.Parse(time.RFC3339, s); err == nil {
			return parsed.UnixMilli()
		}
	}
	return 0
}

// collectReplayEvents gathers normalized events from all three persisted
// sources. The scan is capped at replayScanCap per source; capped is set when
// a source hit the cap so callers can report it honestly.
func (s *Server) collectReplayEvents() (events []map[string]any, capped bool) {
	events = make([]map[string]any, 0, 256)
	if obs, err := s.localRecentObservations(replayScanCap, "", ""); err == nil {
		if len(obs) >= replayScanCap {
			capped = true
		}
		for _, rec := range obs {
			events = append(events, replayEventFromObservation(rec))
		}
	}
	if prompts, err := s.localRecentUserPrompts(replayScanCap, ""); err == nil {
		if len(prompts) >= replayScanCap {
			capped = true
		}
		for _, rec := range prompts {
			events = append(events, replayEventFromUserPrompt(rec))
		}
	}
	if summaries, err := s.localRecentSessionSummaries(replayScanCap); err == nil {
		if len(summaries) >= replayScanCap {
			capped = true
		}
		for _, rec := range summaries {
			events = append(events, replayEventFromSessionSummary(rec))
		}
	}
	sort.SliceStable(events, func(i, j int) bool {
		return replayTsOf(events[i]) > replayTsOf(events[j])
	})
	return events, capped
}

func replayTsOf(ev map[string]any) int64 {
	switch t := ev["ts"].(type) {
	case int64:
		return t
	case float64:
		return int64(t)
	}
	return 0
}

// handleReplayTimeline: GET /api/replay/timeline?limit=&since=&kind=
// kind is a comma list of tool_call|user_prompt|session_summary.
func (s *Server) handleReplayTimeline(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	limit := 100
	if limitParam := strings.TrimSpace(r.URL.Query().Get("limit")); limitParam != "" {
		if parsed, err := strconv.Atoi(limitParam); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	var sinceMs int64
	if sinceParam := strings.TrimSpace(r.URL.Query().Get("since")); sinceParam != "" {
		if parsed, err := strconv.ParseInt(sinceParam, 10, 64); err == nil {
			sinceMs = parsed
		}
	}
	kindFilter := map[string]bool{}
	for _, k := range strings.Split(r.URL.Query().Get("kind"), ",") {
		if k = strings.TrimSpace(k); k != "" {
			kindFilter[k] = true
		}
	}

	events, capped := s.collectReplayEvents()
	filtered := make([]map[string]any, 0, len(events))
	for _, ev := range events {
		if sinceMs > 0 && replayTsOf(ev) < sinceMs {
			continue
		}
		if len(kindFilter) > 0 && !kindFilter[ev["kind"].(string)] {
			continue
		}
		filtered = append(filtered, ev)
	}
	total := len(filtered)
	if len(filtered) > limit {
		filtered = filtered[:limit]
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"events": filtered,
			"total":  total,
			"capped": capped,
		},
	})
}

// handleReplayActivation: GET /api/replay/activation
// The onboarding metric: does the recorder have data, and how long did the
// first observation take to appear? Reports honestly at zero.
func (s *Server) handleReplayActivation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	events, capped := s.collectReplayEvents()
	var obsCount, promptCount, summaryCount int
	var firstObsMs, firstPromptMs, lastMs int64
	tools := map[string]bool{}
	for _, ev := range events {
		switch ev["kind"].(string) {
		case "tool_call":
			obsCount++
			ts := replayTsOf(ev)
			if ts > 0 && (firstObsMs == 0 || ts < firstObsMs) {
				firstObsMs = ts
			}
			if tool, ok := ev["tool"].(string); ok && tool != "" {
				tools[tool] = true
			}
		case "user_prompt":
			promptCount++
			ts := replayTsOf(ev)
			if ts > 0 && (firstPromptMs == 0 || ts < firstPromptMs) {
				firstPromptMs = ts
			}
		case "session_summary":
			summaryCount++
		}
		if ts := replayTsOf(ev); ts > lastMs {
			lastMs = ts
		}
	}
	var ttfoMs any
	if firstObsMs > 0 && firstPromptMs > 0 && firstObsMs >= firstPromptMs {
		ttfoMs = firstObsMs - firstPromptMs
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"captured":                 obsCount > 0 || promptCount > 0 || summaryCount > 0,
			"observationCount":         obsCount,
			"userPromptCount":          promptCount,
			"sessionSummaryCount":      summaryCount,
			"distinctTools":            len(tools),
			"firstObservationAt":       firstObsMs,
			"firstPromptAt":            firstPromptMs,
			"lastActivityAt":           lastMs,
			"timeToFirstObservationMs": ttfoMs,
			"capped":                   capped,
			"scanCapPerSource":         replayScanCap,
		},
	})
}
