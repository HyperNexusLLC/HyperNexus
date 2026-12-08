package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/config"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/controlplane"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/memorystore"
)

// TN-native memory tool handlers.
// These use GlobalVectorStore directly — same backend as the pi extension's tn_memory_store tool
// and the /api/memory/add HTTP endpoint, plus lightweight merge of the Nexus state directory
// so offline scripts/memory_local.py entries are visible in search_memory.

type localScriptMemoryEntry struct {
	ID        string `json:"id"`
	Content   string `json:"content"`
	Namespace string `json:"namespace"`
	CreatedAt string `json:"createdAt"`
	Metadata  struct {
		Title      string   `json:"title"`
		Tags       []string `json:"tags"`
		MemoryKind string   `json:"memoryKind"`
	} `json:"metadata"`
}

type localScriptMemCacheSlot struct {
	mtime time.Time
	size  int64
	items []localScriptMemoryEntry
}

var (
	localScriptMemMu    sync.Mutex
	localScriptMemSlots = map[string]localScriptMemCacheSlot{}
)

func loadSingleLocalMemoriesFile(p string) []localScriptMemoryEntry {
	st, statErr := os.Stat(p)
	if statErr != nil || st.Size() > 16*1024*1024 {
		return nil
	}

	localScriptMemMu.Lock()
	if slot, ok := localScriptMemSlots[p]; ok && st.Size() == slot.size && st.ModTime().Equal(slot.mtime) && slot.items != nil {
		out := make([]localScriptMemoryEntry, len(slot.items))
		copy(out, slot.items)
		localScriptMemMu.Unlock()
		return out
	}
	localScriptMemMu.Unlock()

	raw, readErr := os.ReadFile(p)
	if readErr != nil {
		return nil
	}
	var snap struct {
		Memories []localScriptMemoryEntry `json:"memories"`
	}
	if json.Unmarshal(raw, &snap) != nil {
		return nil
	}

	localScriptMemMu.Lock()
	localScriptMemSlots[p] = localScriptMemCacheSlot{
		mtime: st.ModTime(),
		size:  st.Size(),
		items: snap.Memories,
	}
	localScriptMemMu.Unlock()

	out := make([]localScriptMemoryEntry, len(snap.Memories))
	copy(out, snap.Memories)
	return out
}

func loadLocalScriptMemories() []localScriptMemoryEntry {
	root := strings.TrimSpace(os.Getenv("HYPERNEXUS_WORKSPACE_ROOT"))
	if root == "" {
		root = strings.TrimSpace(config.NexusEnv("WORKSPACE_ROOT"))
	}
	if root == "" {
		if cwd, cwdErr := os.Getwd(); cwdErr == nil {
			root = cwd
		}
	}
	if root == "" {
		return nil
	}
	primary := loadSingleLocalMemoriesFile(filepath.Join(root, ".hypernexus", "agent_memory", "memories.json"))
	legacy := loadSingleLocalMemoriesFile(filepath.Join(config.NexusStateDir(root), "agent_memory", "memories.json"))
	if len(primary) == 0 {
		return legacy
	}
	if len(legacy) == 0 {
		return primary
	}
	merged := make([]localScriptMemoryEntry, 0, len(primary)+len(legacy))
	merged = append(merged, primary...)
	merged = append(merged, legacy...)
	return merged
}

// unwrapMemoryEnvelope peels up to two levels of JSON envelope (the
// pre-2026-12-08 writer AND the turn harvester both persist content wrapped
// as {content, title, tags, source, ...}) and returns the inner content plus
// the outermost title, if any.
func unwrapMemoryEnvelope(raw string) (string, string) {
	cur := strings.TrimSpace(raw)
	var outerTitle string
	for depth := 0; depth < 2; depth++ {
		if !strings.HasPrefix(cur, "{") {
			break
		}
		var wrapped map[string]interface{}
		if json.Unmarshal([]byte(cur), &wrapped) != nil {
			break
		}
		if t, ok := wrapped["title"].(string); ok && strings.TrimSpace(t) != "" && outerTitle == "" {
			outerTitle = strings.TrimSpace(t)
		}
		c, ok := wrapped["content"].(string)
		if !ok || strings.TrimSpace(c) == "" {
			break
		}
		cur = strings.TrimSpace(c)
	}
	return cur, outerTitle
}

func unwrapMemoryDisplayContent(raw string) string {
	cur, outerTitle := unwrapMemoryEnvelope(raw)
	if outerTitle != "" && !strings.Contains(cur, outerTitle) {
		return outerTitle + ": " + cur
	}
	if cur != "" {
		return cur
	}
	return raw
}

// MemoryContentKey is THE dedup key for memory records: envelope-unwrapped,
// case-folded, whitespace-collapsed content. The same fact is persisted by
// multiple writers under DIFFERENT ids (the explicit mem-add-*, the turn
// harvester's envelope-wrapped mem-*, the .memdb sync re-import), and one
// copy is a plain string while another is a JSON envelope - so neither
// id-keyed nor raw-content-keyed dedup can collapse them. Only this key can.
// Shared with httpapi.mergeMemoryResults.
func MemoryContentKey(raw string) string {
	cur, _ := unwrapMemoryEnvelope(raw)
	return strings.Join(strings.Fields(strings.ToLower(cur)), " ")
}

// titleFromTags extracts the writer's folded title: the 2026-12-08
// HandleAddMemory fix stores the title as a `title=<title>` CSV tag instead
// of an envelope field (the old envelope made every read unwrap JSON).
func titleFromTags(tags string) string {
	for _, part := range strings.Split(tags, ",") {
		p := strings.TrimSpace(part)
		if strings.HasPrefix(p, "title=") {
			return strings.TrimSpace(strings.TrimPrefix(p, "title="))
		}
	}
	return ""
}

// displayMemoryRecord renders a record as "title: content" regardless of
// which writer generation stored it: legacy envelope rows fuse from the
// embedded title (unwrapMemoryDisplayContent), post-fix rows fuse from the
// title= tag. The v81 search contract test pins this rendering.
func displayMemoryRecord(rec controlplane.L2VaultRecord) string {
	content := unwrapMemoryDisplayContent(rec.Content)
	title := titleFromTags(rec.Tags)
	if title != "" && !strings.Contains(content, title) {
		return title + ": " + content
	}
	return content
}

// csvTagCount counts tags in the kernel's CSV-string tag shape (the
// heterogeneous-tags lesson: L2VaultRecord.Tags is CSV here, arrays elsewhere).
func csvTagCount(s string) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	return len(strings.Split(s, ","))
}

func truncatePreview(s string, maxChars int) string {
	if maxChars <= 0 {
		maxChars = 500
	}
	if len(s) > maxChars {
		return s[:maxChars] + "..."
	}
	return s
}

func coerceTagsString(raw interface{}) string {
	switch v := raw.(type) {
	case string:
		return strings.TrimSpace(v)
	case []string:
		parts := make([]string, 0, len(v))
		for _, item := range v {
			if s := strings.TrimSpace(item); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, ",")
	case []interface{}:
		parts := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				if trimmed := strings.TrimSpace(s); trimmed != "" {
					parts = append(parts, trimmed)
				}
			}
		}
		return strings.Join(parts, ",")
	default:
		return ""
	}
}

// HandleAddMemory stores a memory in the L2 vault with full structured fields.
// Supports: title, content, tags (CSV string or string array), category, importance, session_id.
func HandleAddMemory(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	content, _ := getString(args, "content")
	if content == "" {
		return err("content is required")
	}

	if GlobalVectorStore == nil {
		return err("vector store not initialized")
	}

	title, _ := getString(args, "title")
	tags := coerceTagsString(args["tags"])
	category, _ := getString(args, "category")
	importance, _ := getFloat(args, "importance")
	sessionID, _ := getString(args, "session_id")

	if category == "" {
		category = "general"
	}
	if importance <= 0 {
		importance = 0.5
	}
	if sessionID == "" {
		sessionID = "manual"
	}

	// FIXED (2026-12-08): this used to JSON-marshal {content,tags,category,
	// timestamp} INTO the Content field, storing every memory as a JSON blob
	// of its own wrapper — inconsistent with the HTTP path (memory_handlers.go)
	// which stores content PLAIN. The record fields below already carry the
	// category/tags/timestamp, so the wrapper was pure corruption: search
	// consumers printed raw JSON and the pi-side reader crashed on the
	// resulting record shapes. Match the HTTP path's contract exactly.
	if strings.TrimSpace(title) != "" {
		titleTag := "title=" + strings.TrimSpace(title)
		if strings.TrimSpace(tags) == "" {
			tags = titleTag
		} else {
			tags = tags + "," + titleTag
		}
	}

	record := controlplane.L2VaultRecord{
		ID:             fmt.Sprintf("mem-%s-%d", strings.ReplaceAll(category, " ", "_"), time.Now().UnixNano()),
		SessionID:      sessionID,
		Type:           controlplane.MemoryLongTerm,
		Kind:           "fact",
		Category:       category,
		Tags:           tags,
		Content:        content,
		Importance:     importance,
		HeatScore:      50.0,
		LastAccessedAt: time.Now(),
		CreatedAt:      time.Now(),
	}

	if storeErr := GlobalVectorStore.Commit(ctx, record); storeErr != nil {
		return err(fmt.Sprintf("store failed: %v", storeErr))
	}

	return ok(fmt.Sprintf("Memory stored (id: %s, category: %s, tags: %s)", record.ID, category, tags))
}

// HandleSearchMemory searches the L2 vault by keyword, with optional tag/category filter.
// Supports: query, tag, category, limit, offset, include_cold, max_chars.
func HandleSearchMemory(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	query, _ := getString(args, "query")
	if GlobalVectorStore == nil {
		return err("vector store not initialized")
	}

	limit, _ := getInt(args, "limit")
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	offset, _ := getInt(args, "offset")
	if offset < 0 {
		offset = 0
	}
	maxChars, _ := getInt(args, "max_chars")
	if maxChars <= 0 {
		maxChars = 500
	}
	tagFilter, _ := getString(args, "tag")
	categoryFilter, _ := getString(args, "category")
	includeCold, _ := getBool(args, "include_cold")

	// Empty query returns recent memories (schema contract) — the FTS path
	// returns nothing for an empty term.
	if query == "" {
		recs, listErr := GlobalVectorStore.ListVault(ctx, limit+offset)
		if listErr != nil {
			return err(fmt.Sprintf("search failed: %v", listErr))
		}
		if offset > len(recs) {
			recs = nil
		} else {
			recs = recs[offset:]
		}
		if len(recs) > limit {
			recs = recs[:limit]
		}
		filteredRecs := make([]controlplane.L2VaultRecord, 0, len(recs))
		seenContent := make(map[string]int, len(recs))
		for _, rec := range recs {
			if tagFilter != "" && !strings.Contains(rec.Tags, tagFilter) {
				continue
			}
			if categoryFilter != "" && rec.Category != categoryFilter {
				continue
			}
			// Collapse writer-side duplicates (see MemoryContentKey): keep the
			// richer (more tagged) copy at the first copy's position.
			key := MemoryContentKey(rec.Content)
			if key != "" {
				if idx, dup := seenContent[key]; dup {
					if csvTagCount(rec.Tags) > csvTagCount(filteredRecs[idx].Tags) {
						filteredRecs[idx] = rec
					}
					continue
				}
				seenContent[key] = len(filteredRecs)
			}
			filteredRecs = append(filteredRecs, rec)
		}
		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("Found %d memories (showing %d)\n", len(filteredRecs), len(filteredRecs)))
		for i, rec := range filteredRecs {
			contentStr := truncatePreview(displayMemoryRecord(rec), maxChars)
			sb.WriteString(fmt.Sprintf("%d. [%s] (id: %s) %s\n", i+1, rec.Category, rec.ID, contentStr))
			if rec.Tags != "" {
				sb.WriteString(fmt.Sprintf("   Tags: %s\n", rec.Tags))
			}
		}
		return ok(sb.String())
	}

	// Use FTS search via the memory store
	db := GlobalVectorStore.DB()
	ftsSearcher, ftsErr := memorystore.NewFTSMemorySearch(db)
	if ftsErr != nil {
		return err(fmt.Sprintf("search init failed: %v", ftsErr))
	}

	results, searchErr := ftsSearcher.Search(ctx, query, includeCold, limit, offset)
	if searchErr != nil {
		return err(fmt.Sprintf("search failed: %v", searchErr))
	}

	filtered := make([]memorystore.FTSMemorySearchResult, 0, len(results.Results))
	seenSig := make(map[string]int, len(results.Results))
	for _, r := range results.Results {
		if tagFilter != "" && !strings.Contains(r.Record.Tags, tagFilter) {
			continue
		}
		if categoryFilter != "" && r.Record.Category != categoryFilter {
			continue
		}
		// DEDUP (2026-12-08): seenSig was populated here but only consulted in
		// the local-script merge below - a half-finished wiring - so every
		// writer duplicate in the vault (plain mem-add-* + envelope mem-*
		// copies of the same fact) surfaced. Key on the shared content key and
		// keep the richer (more tagged) copy at the first copy's rank position.
		sigKey := MemoryContentKey(r.Record.Content)
		if sigKey != "" {
			if idx, dup := seenSig[sigKey]; dup {
				if csvTagCount(r.Record.Tags) > csvTagCount(filtered[idx].Record.Tags) {
					filtered[idx] = r
				}
				continue
			}
			seenSig[sigKey] = len(filtered)
		}
		filtered = append(filtered, r)
	}

	// Merge matching local script memories (the Nexus state directory) if space remains
	total := results.Total
	if offset == 0 && len(filtered) < limit {
		qLower := strings.ToLower(strings.TrimSpace(query))
		qTokens := strings.Fields(qLower)
		for _, lm := range loadLocalScriptMemories() {
			if len(filtered) >= limit {
				break
			}
			joinedTags := strings.Join(lm.Metadata.Tags, ",")
			if tagFilter != "" && !strings.Contains(joinedTags, tagFilter) {
				continue
			}
			cat := lm.Namespace
			if cat == "" {
				cat = "project"
			}
			if categoryFilter != "" && cat != categoryFilter {
				continue
			}
			doc := strings.ToLower(lm.Metadata.Title + " " + lm.Content + " " + joinedTags)
			matched := strings.Contains(doc, qLower)
			if !matched && len(qTokens) > 0 {
				matchedAll := true
				for _, qt := range qTokens {
					if !strings.Contains(doc, qt) {
						matchedAll = false
						break
					}
				}
				matched = matchedAll
			}
			if !matched {
				continue
			}
			disp := lm.Content
			if lm.Metadata.Title != "" && !strings.Contains(lm.Content, lm.Metadata.Title) {
				disp = lm.Metadata.Title + ": " + lm.Content
			}
			// Same content key as the vault rows so a local entry duplicating a
			// vault fact collapses (key on the INNER content, not the
			// title-fused display form).
			sigKey := MemoryContentKey(lm.Content)
			if sigKey != "" {
				if _, dup := seenSig[sigKey]; dup {
					continue
				}
				seenSig[sigKey] = len(filtered)
			}
			total++
			filtered = append(filtered, memorystore.FTSMemorySearchResult{
				Record: controlplane.L2VaultRecord{
					ID:       "local-" + lm.ID,
					Category: cat,
					Tags:     joinedTags,
					Content:  disp,
				},
				Tier: "local",
			})
		}
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Found %d memories (showing %d)\n", total, len(filtered)))
	for i, r := range filtered {
		rec := r.Record
		contentStr := truncatePreview(displayMemoryRecord(rec), maxChars)
		sb.WriteString(fmt.Sprintf("%d. [%s] (id: %s) %s\n", i+1, rec.Category, rec.ID, contentStr))
		if rec.Tags != "" {
			sb.WriteString(fmt.Sprintf("   Tags: %s\n", rec.Tags))
		}
	}

	return ok(sb.String())
}

// HandleMemoryFTSSearch executes fast ~5ms BM25 FTS5 search and returns structured JSON.
func HandleMemoryFTSSearch(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	query, _ := getString(args, "query")
	if query == "" {
		query, _ = getString(args, "q")
	}
	if strings.TrimSpace(query) == "" {
		return err("query is required")
	}
	if GlobalVectorStore == nil {
		return err("vector store not initialized")
	}
	limit, _ := getInt(args, "limit")
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	offset, _ := getInt(args, "offset")
	if offset < 0 {
		offset = 0
	}
	includeCold, _ := getBool(args, "include_cold")

	ftsSearcher, ftsErr := memorystore.NewFTSMemorySearch(GlobalVectorStore.DB())
	if ftsErr != nil {
		return err(fmt.Sprintf("fts init failed: %v", ftsErr))
	}
	resp, sErr := ftsSearcher.Search(ctx, query, includeCold, limit, offset)
	if sErr != nil {
		return err(fmt.Sprintf("fts search failed: %v", sErr))
	}
	items := make([]map[string]any, 0, len(resp.Results))
	for _, r := range resp.Results {
		items = append(items, map[string]any{
			"id":        r.Record.ID,
			"category":  r.Record.Category,
			"kind":      r.Record.Kind,
			"tags":      r.Record.Tags,
			"content":   unwrapMemoryDisplayContent(r.Record.Content),
			"score":     r.Score,
			"tier":      r.Tier,
			"createdAt": r.Record.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	raw, _ := json.Marshal(map[string]any{
		"total":   resp.Total,
		"count":   len(items),
		"offset":  resp.Offset,
		"limit":   resp.Limit,
		"results": items,
	})
	return ok(string(raw))
}

// HandleDeleteMemory removes a memory from the L2 vault by ID.
func HandleDeleteMemory(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	id, _ := getString(args, "id")
	if id == "" {
		return err("id is required")
	}

	if GlobalVectorStore == nil {
		return err("vector store not initialized")
	}

	db := GlobalVectorStore.DB()
	delErr := GlobalVectorStore.DeleteMemory(ctx, id)
	if delErr != nil {
		return err(fmt.Sprintf("delete failed: %v", delErr))
	}
	_ = db // rows + caches already handled by DeleteMemory
	// (vec + fts cleanup included in DeleteMemory)

	return ok(fmt.Sprintf("Memory %s deleted", id))
}

// HandleMemoryStats returns counts across all memory tiers.
func HandleMemoryStats(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	if GlobalVectorStore == nil {
		return err("vector store not initialized")
	}

	db := GlobalVectorStore.DB()
	var vaultCount int
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM l2_vault`).Scan(&vaultCount)

	var ftsCount int
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM l2_memory_fts`).Scan(&ftsCount)

	var srCount int
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM spaced_repetition_metadata`).Scan(&srCount)

	var scratchCount int
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM core_memory_scratchpad`).Scan(&scratchCount)

	vcLoaded, vcRows, _ := GlobalVectorStore.VecCacheStats()
	_, _, embHits, embMisses := memorystore.EmbedCacheStats()
	vcTel := GlobalVectorStore.VecCacheTelemetry()
	return ok(fmt.Sprintf(
		"L2 Vault: %d | FTS indexed: %d | Scratchpad keys: %d | Spaced repetition: %d | VecCache: loaded=%v rows=%d hits=%v misses=%v | EmbedCache: hits=%d misses=%d",
		vaultCount, ftsCount, scratchCount, srCount, vcLoaded, vcRows, vcTel["hits"], vcTel["misses"], embHits, embMisses,
	))
}
