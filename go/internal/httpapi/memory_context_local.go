package httpapi

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

func (s *Server) localMemoryContextsPath() string {
	return filepath.Join(s.cfg.WorkspaceRoot, ".hypernexus", "memory", "contexts.json")
}

func (s *Server) localWriteMemoryContexts(contexts []map[string]any) error {
	path := s.localMemoryContextsPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(contexts, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}

func localMemoryContextID(context map[string]any, fallbackIndex int) string {
	id := strings.TrimSpace(stringValue(context["id"]))
	if id != "" {
		return id
	}
	uuid := strings.TrimSpace(stringValue(context["uuid"]))
	if uuid != "" {
		return uuid
	}
	if fallbackIndex > 0 {
		return "context-" + strconv.Itoa(fallbackIndex)
	}
	return ""
}

func localMemoryContextCreatedAt(context map[string]any) string {
	raw := context["createdAt"]
	switch value := raw.(type) {
	case string:
		if strings.TrimSpace(value) != "" {
			return value
		}
	case float64:
		return time.UnixMilli(int64(value)).UTC().Format(time.RFC3339)
	case int64:
		return time.UnixMilli(value).UTC().Format(time.RFC3339)
	case int:
		return time.UnixMilli(int64(value)).UTC().Format(time.RFC3339)
	}
	return time.Now().UTC().Format(time.RFC3339)
}

func localMemorySearchDocument(record map[string]any) string {
	parts := []string{
		stringValue(record["content"]),
		stringValue(record["title"]),
		stringValue(record["source"]),
		stringValue(record["url"]),
	}
	if metadata, ok := record["metadata"].(map[string]any); ok {
		if raw, err := json.Marshal(metadata); err == nil {
			parts = append(parts, string(raw))
		}
	}
	return strings.Join(localUniqueStrings(nil, parts...), " ")
}

func (s *Server) localFindMemoryContext(id string) (map[string]any, bool, error) {
	contexts, err := s.localMemoryContexts()
	if err != nil {
		return nil, false, err
	}
	target := strings.TrimSpace(id)
	if target == "" {
		return nil, false, nil
	}
	for index, context := range contexts {
		candidateID := localMemoryContextID(context, index+1)
		if candidateID == target {
			copy := cloneMap(context)
			if _, exists := copy["id"]; !exists {
				copy["id"] = candidateID
			}
			return copy, true, nil
		}
	}
	return nil, false, nil
}

func (s *Server) localDeleteMemoryContext(id string) (bool, error) {
	contexts, err := s.localMemoryContexts()
	if err != nil {
		return false, err
	}
	target := strings.TrimSpace(id)
	if target == "" {
		return false, nil
	}
	updated := make([]map[string]any, 0, len(contexts))
	deleted := false
	for index, context := range contexts {
		if localMemoryContextID(context, index+1) == target {
			deleted = true
			continue
		}
		updated = append(updated, context)
	}
	if !deleted {
		return false, nil
	}
	if err := s.localWriteMemoryContexts(updated); err != nil {
		return false, err
	}
	return true, nil
}

// localMemoryQueryResults is the legacy two-value wrapper around
// localMemoryQueryResultsDetailed; callers that cannot act on a degraded
// agent-memory leg (session/tool context builders) keep compiling and
// behaving exactly as before.
func (s *Server) localMemoryQueryResults(query string, limit int) ([]map[string]any, error) {
	items, _, err := s.localMemoryQueryResultsDetailed(query, limit)
	return items, err
}

// localMemoryQueryResultsDetailed is localMemoryQueryResults plus honesty
// about the agent-memory leg: degraded is non-nil when the persisted
// agent-memory store (.hypernexus/agent_memory/memories.json) could not be
// read OR, for an initialized store (agent_memory directory present), its
// file is absent from the workspace. The contexts/export leg
// treats a missing store as a clean empty, and localAgentMemoriesView does
// the same for a missing file - but a missing/unreadable agent-memory store
// means "no results" cannot be asserted, so the search handler needs the
// failure surfaced instead of swallowed. err keeps its previous meaning
// (the contexts/export read failure).
func (s *Server) localMemoryQueryResultsDetailed(query string, limit int) (items []map[string]any, degraded error, err error) {
	memories, err := s.localMemoryExportRecords("default")
	if err != nil {
		return nil, nil, err
	}
	seenIDs := map[string]struct{}{}
	for _, m := range memories {
		if id := stringValue(m["uuid"]); id != "" {
			seenIDs[id] = struct{}{}
		}
		if id := stringValue(m["id"]); id != "" {
			seenIDs[id] = struct{}{}
		}
	}

	// One canonical query tokenizer (stopword-filtered, shared with the
	// agent-memory search) — this used to be an inline duplicate of
	// localAgentMemoryTokens with its own unfiltered Fields() call, which
	// re-introduced the stopword ranking noise the shared tokenizer removes.
	tokens := localAgentMemoryTokens(query)
	hasQuery := strings.TrimSpace(query) != ""

	type scoredCandidate struct {
		isAgent  bool
		agentIdx int
		ctxMap   map[string]any
		ctxID    string
		score    int
		time     time.Time
	}
	scored := make([]scoredCandidate, 0, 64)

	// 1. Score explicit memory contexts (small list)
	for index, memory := range memories {
		id := localMemoryContextID(memory, index+1)
		score := localScoreText(localMemorySearchDocument(memory), tokens)
		if hasQuery && score <= 0 {
			continue
		}
		createdAt, _ := time.Parse(time.RFC3339, localMemoryContextCreatedAt(memory))
		scored = append(scored, scoredCandidate{
			isAgent: false,
			ctxMap:  memory,
			ctxID:   id,
			score:   score,
			time:    createdAt,
		})
	}

	// 2. Zero-allocation scan over cached agent_memory records (85k+ records)
	var agentRecords []localAgentMemoryRecord
	var agentDegraded error
	if ar, agentErr := s.localAgentMemoriesView(); agentErr != nil {
		agentDegraded = agentErr
	} else {
		if _, statErr := os.Stat(s.localAgentMemoryFilePath()); statErr != nil {
			if os.IsNotExist(statErr) {
				// Absence-as-degraded is scoped to an INITIALIZED store:
				// the agent_memory directory exists (the store was set up
				// for this workspace) but memories.json itself is gone.
				// A workspace with no agent_memory directory at all has
				// simply never had the store written - a clean empty, not
				// a failure (fresh installs and bare test workspaces must
				// keep answering honest empty results).
				if _, dirErr := os.Stat(filepath.Dir(s.localAgentMemoryFilePath())); dirErr == nil {
					agentDegraded = fmt.Errorf("agent memory store file missing (%s): %w", s.localAgentMemoryFilePath(), statErr)
				}
			} else {
				agentDegraded = statErr
			}
		}
		agentRecords = ar
		for idx, rec := range agentRecords {
			if rec.ID != "" {
				if _, dup := seenIDs[rec.ID]; dup {
					continue
				}
			}
			score := localScorePrelowered(localAgentMemoryLowerDoc(rec), tokens)
			if hasQuery && score <= 0 {
				continue
			}
			if rec.ID != "" {
				seenIDs[rec.ID] = struct{}{}
			}
			scored = append(scored, scoredCandidate{
				isAgent:  true,
				agentIdx: idx,
				score:    score,
				time:     localAgentMemorySortTime(rec),
			})
		}
	}

	sort.Slice(scored, func(i, j int) bool {
		if scored[i].score == scored[j].score {
			return scored[i].time.After(scored[j].time)
		}
		return scored[i].score > scored[j].score
	})
	if limit <= 0 || limit > len(scored) {
		limit = len(scored)
	}

	// 3. Clone maps ONLY for the top `limit` matching winners
	results := make([]map[string]any, 0, limit)
	for _, item := range scored[:limit] {
		if item.isAgent {
			rec := agentRecords[item.agentIdx]
			meta := cloneMap(rec.Metadata)
			if meta == nil {
				meta = map[string]any{}
			}
			if _, ok := meta["memoryKind"]; !ok {
				meta["memoryKind"] = "agent_memory"
			}
			title := stringValue(meta["title"])
			source := stringValue(meta["source"])
			meta["title"] = title
			meta["source"] = source
			meta["url"] = ""
			meta["createdAt"] = rec.CreatedAt
			meta["userId"] = "default"
			meta["agentId"] = rec.Namespace
			results = append(results, map[string]any{
				"id":       rec.ID,
				"title":    title,
				"content":  rec.Content,
				"metadata": meta,
				"score":    item.score,
			})
			continue
		}
		record := cloneMap(item.ctxMap)
		metadata, _ := record["metadata"].(map[string]any)
		resultMetadata := cloneMap(metadata)
		resultMetadata["title"] = stringValue(record["title"])
		resultMetadata["source"] = stringValue(record["source"])
		resultMetadata["url"] = stringValue(record["url"])
		resultMetadata["createdAt"] = localMemoryContextCreatedAt(record)
		resultMetadata["userId"] = stringValue(record["userId"])
		resultMetadata["agentId"] = stringValue(record["agentId"])
		results = append(results, map[string]any{
			"id":       item.ctxID,
			"title":    stringValue(record["title"]),
			"content":  stringValue(record["content"]),
			"metadata": resultMetadata,
			"score":    item.score,
		})
	}
	return results, agentDegraded, nil
}

// localUpsertMemoryContext persists one context body through the local store so
// memory.saveContext and knowledge.ingest keep working without the tRPC upstream.
// The record keeps the same shape localFindMemoryContext returns (id, content,
// title, source, metadata, createdAt), so the get-side fallback reads it back.
func (s *Server) localUpsertMemoryContext(payload map[string]any) (map[string]any, error) {
	content := strings.TrimSpace(stringValue(payload["content"]))
	goal := strings.TrimSpace(stringValue(firstNonEmptyString(payload["goal"], payload["activeGoal"])))
	objective := strings.TrimSpace(stringValue(firstNonEmptyString(payload["objective"], payload["lastObjective"])))
	if content == "" && (goal != "" || objective != "") {
		parts := make([]string, 0, 2)
		if goal != "" {
			parts = append(parts, "Goal: "+goal)
		}
		if objective != "" {
			parts = append(parts, "Objective: "+objective)
		}
		content = strings.Join(parts, "\n")
	}
	if content == "" {
		return nil, os.ErrInvalid
	}
	id := strings.TrimSpace(stringValue(payload["id"]))
	if id == "" {
		id = strings.TrimSpace(stringValue(payload["key"]))
	}
	if id == "" {
		id = strings.TrimSpace(stringValue(payload["uuid"]))
	}
	if id == "" && (goal != "" || objective != "") && strings.TrimSpace(stringValue(payload["content"])) == "" {
		id = "session-context"
	}
	contexts, err := s.localMemoryContexts()
	if err != nil {
		contexts = nil
	}
	record := map[string]any{
		"content":   content,
		"title":     stringValue(payload["title"]),
		"source":    stringValue(payload["source"]),
		"createdAt": time.Now().UTC().Format(time.RFC3339),
	}
	if metadata, ok := payload["metadata"].(map[string]any); ok {
		record["metadata"] = cloneMap(metadata)
	}
	if id == "" {
		id = "context-" + strconv.FormatInt(time.Now().UnixMilli(), 10)
	}
	record["id"] = id
	updated := make([]map[string]any, 0, len(contexts)+1)
	replaced := false
	for index, context := range contexts {
		if localMemoryContextID(context, index+1) == id {
			updated = append(updated, record)
			replaced = true
			continue
		}
		updated = append(updated, context)
	}
	if !replaced {
		updated = append(updated, record)
	}
	if err := s.localWriteMemoryContexts(updated); err != nil {
		return nil, err
	}
	return record, nil
}
