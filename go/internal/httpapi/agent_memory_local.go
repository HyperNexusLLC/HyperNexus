package httpapi

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/controlplane"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/memorystore"
)

const localAgentMemorySessionTTLMilliseconds = 30 * 60 * 1000

type localAgentMemorySearchOptions struct {
	Limit     int
	Type      string
	Namespace string
	Tags      []string
}

type scoredLocalAgentMemory struct {
	record localAgentMemoryRecord
	score  int
}

func (s *Server) localAgentMemoryFilePath() string {
	return filepath.Join(s.cfg.WorkspaceRoot, ".hypernexus", "agent_memory", "memories.json")
}

// salvageAgentMemorySnapshot extracts every balanced top-level JSON object from
// potentially torn/concatenated bytes and merges their memory arrays.
func salvageAgentMemorySnapshot(raw []byte) (localAgentMemorySnapshot, error) {
	merged := localAgentMemorySnapshot{Memories: []localAgentMemoryRecord{}}
	seen := map[string]bool{}
	docs := 0
	depth := 0
	start := -1
	inStr := false
	esc := false
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if inStr {
			if esc {
				esc = false
			} else if c == '\\' {
				esc = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '{':
			if depth == 0 {
				start = i
			}
			depth++
		case '}':
			depth--
			if depth == 0 && start >= 0 {
				var snap localAgentMemorySnapshot
				if json.Unmarshal(raw[start:i+1], &snap) == nil {
					docs++
					for _, m := range snap.Memories {
						if m.ID != "" && seen[m.ID] {
							continue
						}
						if m.ID != "" {
							seen[m.ID] = true
						}
						merged.Memories = append(merged.Memories, m)
					}
				}
				start = -1
			}
		}
	}
	if docs == 0 {
		return merged, fmt.Errorf("no salvageable documents")
	}
	return merged, nil
}

// agentMemoryMu serializes in-process read-modify-write cycles on memories.json.
// Cross-process safety comes from the atomic temp+rename write below (readers only
// ever observe a complete document; a torn read can no longer corrupt the store).
var agentMemoryMu sync.Mutex

// Parsed-snapshot cache for memories.json (44MB+): re-reading and
// unmarshalling it on every request cost 1-2s per memory call. Keyed by
// path+mtime+size, so in-process rewrites and external writers (sibling
// kernels, importers) invalidate naturally on their next write.
var agentMemoryCacheMu sync.RWMutex
var agentMemoryCache struct {
	path    string
	modTime time.Time
	size    int64
	records []localAgentMemoryRecord
	stats   map[string]any
}
var (
	agentMemCacheHits   atomic.Uint64
	agentMemCacheMisses atomic.Uint64
	agentMemCacheWrites atomic.Uint64
)

// AgentMemoryCacheStats reports hit/miss/write telemetry for the memories.json snapshot cache.
func AgentMemoryCacheStats() map[string]any {
	agentMemoryCacheMu.RLock()
	entries := len(agentMemoryCache.records)
	sizeBytes := agentMemoryCache.size
	modTime := agentMemoryCache.modTime
	agentMemoryCacheMu.RUnlock()
	out := map[string]any{
		"entries":   entries,
		"sizeBytes": sizeBytes,
		"hits":      agentMemCacheHits.Load(),
		"misses":    agentMemCacheMisses.Load(),
		"writes":    agentMemCacheWrites.Load(),
	}
	if !modTime.IsZero() {
		out["modTime"] = modTime.UTC().Format(time.RFC3339)
	}
	return out
}

func appendAnyLower(sb *strings.Builder, v any) {
	switch val := v.(type) {
	case nil:
		return
	case string:
		if val != "" {
			sb.WriteByte(' ')
			sb.WriteString(strings.ToLower(val))
		}
	case []string:
		for _, s := range val {
			if s != "" {
				sb.WriteByte(' ')
				sb.WriteString(strings.ToLower(s))
			}
		}
	case []any:
		for _, elem := range val {
			appendAnyLower(sb, elem)
		}
	case map[string]any:
		for k, mv := range val {
			sb.WriteByte(' ')
			sb.WriteString(strings.ToLower(k))
			appendAnyLower(sb, mv)
		}
	case float64:
		sb.WriteByte(' ')
		sb.WriteString(strconv.FormatFloat(val, 'f', -1, 64))
	case int:
		sb.WriteByte(' ')
		sb.WriteString(strconv.Itoa(val))
	case bool:
		if val {
			sb.WriteString(" true")
		} else {
			sb.WriteString(" false")
		}
	}
}

func buildAgentMemoryLowerDoc(rec localAgentMemoryRecord) string {
	var sb strings.Builder
	sb.Grow(len(rec.Content) + 128)
	sb.WriteString(strings.ToLower(rec.Content))
	if rec.Type != "" {
		sb.WriteByte(' ')
		sb.WriteString(strings.ToLower(rec.Type))
	}
	if rec.Namespace != "" {
		sb.WriteByte(' ')
		sb.WriteString(strings.ToLower(rec.Namespace))
	}
	if len(rec.Metadata) > 0 {
		appendAnyLower(&sb, rec.Metadata)
	}
	return sb.String()
}

func computeAgentMemoryRawSig(rec localAgentMemoryRecord) string {
	return rec.ID + "\x00" + rec.AccessedAt + "\x00" + rec.CreatedAt + "\x00" + rec.Type + "\x00" + rec.Namespace + "\x00" + strconv.Itoa(rec.AccessCount) + "\x00" + strconv.Itoa(len(rec.Content)) + "\x00" + strconv.Itoa(len(rec.Metadata))
}

func hydrateAgentMemoryRecord(rec *localAgentMemoryRecord) {
	if !rec.sortTimeSet {
		if parsed, ok := localAgentMemoryTime(rec.CreatedAt); ok {
			rec.sortTime = parsed
		}
		rec.sortTimeSet = true
	}
	if rec.lowerDoc == "" {
		rec.lowerDoc = buildAgentMemoryLowerDoc(*rec)
	}
}

func invalidateAgentMemoryRecordCache(rec *localAgentMemoryRecord) {
	rec.lowerDoc = ""
	rec.sortTimeSet = false
	rec.rawJSON = nil
	rec.rawJSONSig = ""
}

func localAgentMemoryLowerDoc(rec localAgentMemoryRecord) string {
	if rec.lowerDoc != "" {
		return rec.lowerDoc
	}
	return buildAgentMemoryLowerDoc(rec)
}

func cachedAgentMemoriesView(path string) ([]localAgentMemoryRecord, bool) {
	st, err := os.Stat(path)
	if err != nil {
		agentMemCacheMisses.Add(1)
		return nil, false
	}
	agentMemoryCacheMu.RLock()
	defer agentMemoryCacheMu.RUnlock()
	c := agentMemoryCache
	if c.path != path || c.size != st.Size() || !c.modTime.Equal(st.ModTime()) || c.records == nil {
		agentMemCacheMisses.Add(1)
		return nil, false
	}
	agentMemCacheHits.Add(1)
	return c.records, true
}

func cachedAgentMemories(path string) ([]localAgentMemoryRecord, bool) {
	view, ok := cachedAgentMemoriesView(path)
	if !ok {
		return nil, false
	}
	out := make([]localAgentMemoryRecord, len(view))
	copy(out, view)
	return out, true
}

func cachedAgentMemoryStats(path string) (map[string]any, bool) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, false
	}
	agentMemoryCacheMu.RLock()
	defer agentMemoryCacheMu.RUnlock()
	c := agentMemoryCache
	if c.path != path || c.size != st.Size() || !c.modTime.Equal(st.ModTime()) || c.stats == nil {
		return nil, false
	}
	return cloneMap(c.stats), true
}

func storeAgentMemoryStatsCache(path string, stats map[string]any) {
	st, err := os.Stat(path)
	if err != nil {
		return
	}
	cp := cloneMap(stats)
	agentMemoryCacheMu.Lock()
	if agentMemoryCache.path == path && agentMemoryCache.size == st.Size() && agentMemoryCache.modTime.Equal(st.ModTime()) {
		agentMemoryCache.stats = cp
	}
	agentMemoryCacheMu.Unlock()
}

func storeAgentMemoriesCache(path string, records []localAgentMemoryRecord) {
	st, err := os.Stat(path)
	if err != nil {
		return
	}
	cp := make([]localAgentMemoryRecord, len(records))
	copy(cp, records)
	for i := range cp {
		hydrateAgentMemoryRecord(&cp[i])
	}
	agentMemoryCacheMu.Lock()
	agentMemoryCache.path = path
	agentMemoryCache.modTime = st.ModTime()
	agentMemoryCache.size = st.Size()
	agentMemoryCache.records = cp
	agentMemoryCache.stats = nil
	agentMemoryCacheMu.Unlock()
	agentMemCacheWrites.Add(1)
}

func (s *Server) localWriteAgentMemories(records []localAgentMemoryRecord) error {
	path := s.localAgentMemoryFilePath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	var buf bytes.Buffer
	buf.Grow(len(records)*512 + 128)
	buf.WriteString(`{"memories":[`)
	for i := range records {
		hydrateAgentMemoryRecord(&records[i])
		sig := computeAgentMemoryRawSig(records[i])
		if len(records[i].rawJSON) == 0 || records[i].rawJSONSig != sig {
			b, err := json.Marshal(records[i])
			if err != nil {
				return err
			}
			records[i].rawJSON = b
			records[i].rawJSONSig = sig
		}
		if i > 0 {
			buf.WriteByte(',')
		}
		buf.Write(records[i].rawJSON)
	}
	buf.WriteString(`],"savedAt":"`)
	buf.WriteString(time.Now().UTC().Format(time.RFC3339Nano))
	buf.WriteString(`","version":1}`)
	raw := buf.Bytes()

	// Atomic replace: write a temp file in the same directory, then rename.
	// Compact JSON (not indented): this store is rewritten on every mutation and
	// under multi-agent load the indent whitespace is pure CPU/IO waste.
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	// Windows refuses rename while any process holds the destination open
	// (concurrent kernel readers, scanners). Retry briefly: the holder is
	// always transient, and a 503 here fails handoff pickup + observation
	// writes that users see as data loss.
	var renameErr error
	for i := 0; i < 10; i++ {
		if renameErr = os.Rename(tmp, path); renameErr == nil {
			storeAgentMemoriesCache(path, records)
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return renameErr
}

func localNewAgentMemoryID() string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err == nil {
		return hex.EncodeToString(buf)
	}
	return fmt.Sprintf("mem-%d", time.Now().UTC().UnixNano())
}

func localNormalizeAgentMemoryType(value string, defaultValue string) string {
	switch strings.TrimSpace(value) {
	case "session", "working", "long_term":
		return strings.TrimSpace(value)
	default:
		return defaultValue
	}
}

func localNormalizeAgentMemoryNamespace(value string, defaultValue string) string {
	switch strings.TrimSpace(value) {
	case "user", "agent", "project":
		return strings.TrimSpace(value)
	default:
		return defaultValue
	}
}

func localAgentMemoryMetadata(value any) map[string]any {
	metadata, _ := value.(map[string]any)
	if metadata == nil {
		return map[string]any{}
	}
	return cloneMap(metadata)
}

func localAgentMemoryHash(value any) string {
	raw, err := json.Marshal(value)
	if err != nil {
		raw = []byte(fmt.Sprintf("%v", value))
	}
	hash := sha256.Sum256(raw)
	return hex.EncodeToString(hash[:])
}

func localAgentMemoryTags(metadata map[string]any) []string {
	return localUniqueStrings(nil, stringArray(metadata["tags"])...)
}

func localAgentMemoryHasAnyTag(record localAgentMemoryRecord, tags []string) bool {
	if len(tags) == 0 {
		return true
	}
	recordTags := map[string]struct{}{}
	for _, tag := range localAgentMemoryTags(record.Metadata) {
		recordTags[strings.ToLower(strings.TrimSpace(tag))] = struct{}{}
	}
	for _, tag := range tags {
		if _, ok := recordTags[strings.ToLower(strings.TrimSpace(tag))]; ok {
			return true
		}
	}
	return false
}

func localAgentMemorySearchDocument(record localAgentMemoryRecord) string {
	parts := []string{record.Content, record.Type, record.Namespace}
	if len(record.Metadata) > 0 {
		if raw, err := json.Marshal(record.Metadata); err == nil {
			parts = append(parts, string(raw))
		}
	}
	return strings.Join(localUniqueStrings(nil, parts...), " ")
}

// localAgentMemoryTokens is the canonical query tokenizer for the lightweight
// memory scorer (shared with the memory-context picker). Stopwords are
// dropped here — see localAgentMemoryStopWords for why. Query tokens keep
// short meaningful words ("go", "db"): with whole-word matching they are
// safe; only the function words need filtering.
func localAgentMemoryTokens(query string) []string {
	fields := strings.Fields(strings.ToLower(query))
	filtered := make([]string, 0, len(fields))
	for _, field := range fields {
		if _, stop := localAgentMemoryStopWords[field]; stop {
			continue
		}
		filtered = append(filtered, field)
	}
	// Fallback: a non-empty query that was ALL stopwords gets one phrase token
	// (matches almost nothing — honest emptiness instead of stopword flooding).
	if len(filtered) == 0 && strings.TrimSpace(query) != "" {
		return []string{strings.ToLower(strings.TrimSpace(query))}
	}
	return localUniqueStrings(nil, filtered...)
}

func (s *Server) localFilteredAgentMemoryRecords(memoryType, namespace string, tags []string) ([]localAgentMemoryRecord, error) {
	records, err := s.localAgentMemoriesView()
	if err != nil {
		return nil, err
	}
	if memoryType == "" && namespace == "" && len(tags) == 0 {
		out := make([]localAgentMemoryRecord, len(records))
		copy(out, records)
		return out, nil
	}

	filtered := make([]localAgentMemoryRecord, 0, len(records))
	for _, record := range records {
		if memoryType != "" && record.Type != memoryType {
			continue
		}
		if namespace != "" && record.Namespace != namespace {
			continue
		}
		if !localAgentMemoryHasAnyTag(record, tags) {
			continue
		}
		filtered = append(filtered, record)
	}
	return filtered, nil
}

func (s *Server) localRecentAgentMemoryRecords(limit int, options localAgentMemorySearchOptions) ([]localAgentMemoryRecord, error) {
	records, err := s.localFilteredAgentMemoryRecords(options.Type, options.Namespace, options.Tags)
	if err != nil {
		return nil, err
	}

	sort.Slice(records, func(i, j int) bool {
		return localAgentMemorySortTime(records[i]).After(localAgentMemorySortTime(records[j]))
	})
	if limit <= 0 || limit > len(records) {
		limit = len(records)
	}
	return append([]localAgentMemoryRecord(nil), records[:limit]...), nil
}

func (s *Server) localSearchAgentMemoryRecords(query string, options localAgentMemorySearchOptions) ([]localAgentMemoryRecord, error) {
	records, err := s.localAgentMemoriesView()
	if err != nil {
		return nil, err
	}

	tokens := localAgentMemoryTokens(query)
	hasQuery := strings.TrimSpace(query) != ""
	scored := make([]scoredLocalAgentMemory, 0, 64)
	for _, record := range records {
		if options.Type != "" && record.Type != options.Type {
			continue
		}
		if options.Namespace != "" && record.Namespace != options.Namespace {
			continue
		}
		if !localAgentMemoryHasAnyTag(record, options.Tags) {
			continue
		}
		score := localScorePrelowered(localAgentMemoryLowerDoc(record), tokens)
		if hasQuery && score <= 0 {
			continue
		}
		scored = append(scored, scoredLocalAgentMemory{record: record, score: score})
	}

	sort.Slice(scored, func(i, j int) bool {
		if scored[i].score == scored[j].score {
			return localAgentMemorySortTime(scored[i].record).After(localAgentMemorySortTime(scored[j].record))
		}
		return scored[i].score > scored[j].score
	})

	limit := options.Limit
	if limit <= 0 || limit > len(scored) {
		limit = len(scored)
	}
	results := make([]localAgentMemoryRecord, 0, limit)
	for _, item := range scored[:limit] {
		results = append(results, item.record)
	}
	return results, nil
}

func localAgentMemoryMaps(records []localAgentMemoryRecord) []map[string]any {
	mapped := make([]map[string]any, 0, len(records))
	for _, record := range records {
		mapped = append(mapped, localAgentMemoryMap(record))
	}
	return mapped
}

var readOnlyLifecycleNoiseTools = map[string]struct{}{
	"submit_reminder_decision":               {},
	"read_file":                              {},
	"read_skill":                             {},
	"view_file":                              {},
	"search":                                 {},
	"grep_search":                            {},
	"find_by_name":                           {},
	"list_dir":                               {},
	"glob":                                   {},
	"ls":                                     {},
	"mcp__hypernexus__system_status":         {},
	"mcp__hypernexus__search_memory":         {},
	"mcp__hypernexus__memory_stats":          {},
	"mcp__hypernexus__mcp_list_tools":        {},
	"mcp__hypernexus__memory_scratchpad_get": {},
}

// isPureTelemetryNoiseMemory identifies zero-information lifecycle/streaming
// spam that previously flooded memories.json (e.g. 41,380 "Muse Code hook event: event.",
// "Tool about to run via ...", and raw streaming delta events).
func isPureTelemetryNoiseMemory(content, memoryType string) bool {
	if memoryType == "long_term" {
		return false
	}
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return true
	}
	switch trimmed {
	case "Muse Code hook event: event.", "Claude Code hook event: event.",
		"type=message.updated", "type=heartbeat", "type=ping", "type=pong":
		return true
	}
	if strings.HasPrefix(trimmed, "type=message.part.") {
		return true
	}
	if strings.HasPrefix(trimmed, "Tool about to run via ") {
		return true
	}
	if strings.HasPrefix(trimmed, "Tool finished via ") {
		tool := strings.TrimSuffix(strings.TrimPrefix(trimmed, "Tool finished via "), ".")
		tool = strings.ToLower(strings.TrimSpace(tool))
		if _, ok := readOnlyLifecycleNoiseTools[tool]; ok {
			return true
		}
	}
	return false
}

// isHookOrTelemetryMetadata reports whether a memory write originates from an
// automated lifecycle hook, observation observer, or plugin telemetry batcher
// (as opposed to an explicit user/agent fact write).
func isHookOrTelemetryMetadata(metadata map[string]any) bool {
	if len(metadata) == 0 {
		return false
	}
	if _, ok := metadata["structuredObservation"]; ok {
		return true
	}
	src := strings.ToLower(strings.TrimSpace(stringValue(metadata["source"])))
	if src != "" && src != "memory_fact" && src != "user_prompt" && src != "session_summary" {
		if strings.Contains(src, "hook") || strings.Contains(src, "plugin") ||
			strings.Contains(src, "observation") || strings.Contains(src, "telemetry") ||
			strings.Contains(src, "opencode") || strings.Contains(src, "muse-code") ||
			strings.Contains(src, "claude-code") || strings.Contains(src, "mimo") {
			return true
		}
	}
	for _, tag := range localAgentMemoryTags(metadata) {
		lt := strings.ToLower(strings.TrimSpace(tag))
		if lt == "telemetry" || strings.HasPrefix(lt, "hook:") || strings.HasPrefix(lt, "tool:pre-") || strings.HasPrefix(lt, "tool:post-") {
			return true
		}
	}
	return false
}

func metadataOccurrences(metadata map[string]any) int {
	if len(metadata) == 0 {
		return 1
	}
	if n := int(localNumericValue(metadata["occurrences"])); n >= 1 {
		return n
	}
	return 1
}

func mergeDuplicateAgentMemoryRecord(dst *localAgentMemoryRecord, incomingMeta map[string]any, addOccurrences int, nowStr string) {
	if dst.Metadata == nil {
		dst.Metadata = map[string]any{}
	}
	prevOcc := metadataOccurrences(dst.Metadata)
	if addOccurrences < 1 {
		addOccurrences = 1
	}
	firstSeen := strings.TrimSpace(stringValue(dst.Metadata["firstSeenAt"]))
	if firstSeen == "" {
		firstSeen = dst.CreatedAt
	}
	mergedTags := localUniqueStrings(localAgentMemoryTags(dst.Metadata), localAgentMemoryTags(incomingMeta)...)
	for k, v := range incomingMeta {
		if k == "tags" || k == "occurrences" || k == "firstSeenAt" {
			continue
		}
		if v != nil {
			dst.Metadata[k] = v
		}
	}
	if len(mergedTags) > 0 {
		dst.Metadata["tags"] = mergedTags
	}
	dst.Metadata["occurrences"] = prevOcc + addOccurrences
	if firstSeen != "" {
		dst.Metadata["firstSeenAt"] = firstSeen
	}
	if nowStr != "" {
		dst.CreatedAt = nowStr
		dst.AccessedAt = nowStr
	}
	invalidateAgentMemoryRecordCache(dst)
}

func (s *Server) localAddAgentMemoryEntry(content, memoryType, namespace string, metadata map[string]any) (localAgentMemoryRecord, error) {
	content = strings.TrimSpace(content)
	if content == "" {
		return localAgentMemoryRecord{}, fmt.Errorf("missing memory content")
	}
	// Ingest tier (controlplane/secretredact.go): strip credential shapes
	// BEFORE the content-identity hash below — the coalescing key and the
	// stored content must both see the redacted text or identical secrets
	// fork duplicate rows (and the secret lands in memories.json on disk).
	content, _ = controlplane.RedactForIngest(content)

	normType := localNormalizeAgentMemoryType(memoryType, "working")
	normNamespace := localNormalizeAgentMemoryNamespace(namespace, "project")
	now := time.Now().UTC()
	nowStr := now.Format(time.RFC3339Nano)

	// Short-circuit pure zero-information lifecycle/streaming spam before
	// acquiring agentMemoryMu or rewriting memories.json on disk.
	if isPureTelemetryNoiseMemory(content, normType) {
		metaCopy := cloneMap(metadata)
		if metaCopy == nil {
			metaCopy = map[string]any{}
		}
		metaCopy["ephemeralNoiseSkipped"] = true
		return localAgentMemoryRecord{
			ID:          "ephemeral-" + localNewAgentMemoryID(),
			Content:     content,
			Type:        normType,
			Namespace:   normNamespace,
			Metadata:    metaCopy,
			CreatedAt:   nowStr,
			AccessedAt:  nowStr,
			AccessCount: 0,
		}, nil
	}

	agentMemoryMu.Lock()
	defer agentMemoryMu.Unlock()
	records, err := s.localAgentMemories()
	if err != nil {
		return localAgentMemoryRecord{}, err
	}

	// Coalesce repeated records in-place so identical content NEVER bloats
	// memories.json. This used to run only for hook/telemetry metadata, which
	// left ordinary facts/add writes piling a fresh copy per call (e2e audit
	// 2026-12-08 F1: 5 identical store records from one POST's retries).
	// Identity is (type, namespace, content) — the same content-addressed
	// contract as MEMORY_PORTABILITY.md and deriveMemID: same content IS the
	// same memory; repeats bump the merged record instead of forking it.
	{
		for i := len(records) - 1; i >= 0; i-- {
			if records[i].Type == normType && records[i].Namespace == normNamespace && strings.TrimSpace(records[i].Content) == content {
				mergeDuplicateAgentMemoryRecord(&records[i], metadata, 1, nowStr)
				if err := s.localWriteAgentMemories(records); err != nil {
					return localAgentMemoryRecord{}, err
				}
				return records[i], nil
			}
		}
	}

	record := localAgentMemoryRecord{
		ID:          localNewAgentMemoryID(),
		Content:     content,
		Type:        normType,
		Namespace:   normNamespace,
		Metadata:    cloneMap(metadata),
		CreatedAt:   nowStr,
		AccessedAt:  nowStr,
		AccessCount: 0,
	}
	if record.Metadata == nil {
		record.Metadata = map[string]any{}
	}
	if record.Type == "session" {
		ttl := float64(localAgentMemorySessionTTLMilliseconds)
		record.TTL = &ttl
	}

	records = append(records, record)
	if err := s.localWriteAgentMemories(records); err != nil {
		return localAgentMemoryRecord{}, err
	}
	return record, nil
}

// localCompactAgentMemories performs lossless exact-duplicate collapsing across
// (Type, Namespace, trimmed Content) — retaining 100% of unique knowledge, newest
// timestamps, merged tags, summed AccessCount, firstSeenAt, and occurrence counts —
// while optionally pruning pure zero-information hook/streaming spam.
func (s *Server) localCompactAgentMemories(pruneNoise bool) (map[string]any, error) {
	agentMemoryMu.Lock()
	defer agentMemoryMu.Unlock()

	path := s.localAgentMemoryFilePath()
	var beforeBytes int64
	if st, err := os.Stat(path); err == nil {
		beforeBytes = st.Size()
	}

	records, err := s.localAgentMemories()
	if err != nil {
		return nil, err
	}
	beforeCount := len(records)

	type dedupGroup struct {
		canonical localAgentMemoryRecord
		earliest  string
		tags      []string
		totalOcc  int
		totalAcc  int
	}

	order := make([]string, 0, len(records))
	groups := make(map[string]*dedupGroup, len(records))
	noisePruned := 0
	duplicatesCollapsed := 0

	for _, rec := range records {
		trimmed := strings.TrimSpace(rec.Content)
		normType := localNormalizeAgentMemoryType(rec.Type, "working")
		normNS := localNormalizeAgentMemoryNamespace(rec.Namespace, "project")
		if pruneNoise && isPureTelemetryNoiseMemory(trimmed, normType) {
			noisePruned++
			continue
		}
		rec.Content = trimmed
		rec.Type = normType
		rec.Namespace = normNS
		key := normType + "\x00" + normNS + "\x00" + trimmed

		occ := metadataOccurrences(rec.Metadata)
		firstCand := strings.TrimSpace(stringValue(rec.Metadata["firstSeenAt"]))
		if firstCand == "" {
			firstCand = rec.CreatedAt
		}

		existing, ok := groups[key]
		if !ok {
			cp := rec
			cp.Metadata = cloneMap(rec.Metadata)
			if cp.Metadata == nil {
				cp.Metadata = map[string]any{}
			}
			groups[key] = &dedupGroup{
				canonical: cp,
				earliest:  firstCand,
				tags:      localAgentMemoryTags(cp.Metadata),
				totalOcc:  occ,
				totalAcc:  cp.AccessCount,
			}
			order = append(order, key)
			continue
		}

		duplicatesCollapsed++
		existing.totalOcc += occ
		existing.totalAcc += rec.AccessCount
		existing.tags = localUniqueStrings(existing.tags, localAgentMemoryTags(rec.Metadata)...)
		if firstCand != "" && (existing.earliest == "" || firstCand < existing.earliest) {
			existing.earliest = firstCand
		}

		// Keep whichever record has the newer timestamp as canonical metadata/ID.
		existingTime := localAgentMemorySortTime(existing.canonical)
		candTime := localAgentMemorySortTime(rec)
		if !candTime.Before(existingTime) {
			mergedMeta := cloneMap(existing.canonical.Metadata)
			if mergedMeta == nil {
				mergedMeta = map[string]any{}
			}
			for k, v := range rec.Metadata {
				if v != nil {
					mergedMeta[k] = v
				}
			}
			cp := rec
			cp.Metadata = mergedMeta
			existing.canonical = cp
		} else {
			for k, v := range rec.Metadata {
				if _, present := existing.canonical.Metadata[k]; !present && v != nil {
					existing.canonical.Metadata[k] = v
				}
			}
		}
	}

	compacted := make([]localAgentMemoryRecord, 0, len(order))
	for _, key := range order {
		g := groups[key]
		rec := g.canonical
		rec.AccessCount = g.totalAcc
		if len(g.tags) > 0 {
			rec.Metadata["tags"] = g.tags
		}
		if g.totalOcc > 1 {
			rec.Metadata["occurrences"] = g.totalOcc
			if g.earliest != "" {
				rec.Metadata["firstSeenAt"] = g.earliest
			}
			invalidateAgentMemoryRecordCache(&rec)
		}
		compacted = append(compacted, rec)
	}

	rewrote := noisePruned > 0 || duplicatesCollapsed > 0
	if rewrote {
		if err := s.localWriteAgentMemories(compacted); err != nil {
			return nil, err
		}
	}

	var afterBytes int64
	if st, err := os.Stat(path); err == nil {
		afterBytes = st.Size()
	}

	return map[string]any{
		"beforeCount":         beforeCount,
		"afterCount":          len(compacted),
		"uniqueRetained":      len(compacted),
		"noisePruned":         noisePruned,
		"duplicatesCollapsed": duplicatesCollapsed,
		"beforeBytes":         beforeBytes,
		"afterBytes":          afterBytes,
		"rewrote":             rewrote,
	}, nil
}

// localAgentMemoryEntryInput is one entry for the batch writer below.
type localAgentMemoryEntryInput struct {
	Content  string
	Metadata map[string]any
}

// localAddAgentMemoryEntries appends many entries with a single
// read-modify-write cycle. Pickup replay previously persisted each entry
// separately (one full store rewrite per entry), which blew past client
// timeouts once the store grew; behavior (records, count) is identical.
func (s *Server) localAddAgentMemoryEntries(items []localAgentMemoryEntryInput, memoryType, namespace string) (int, error) {
	agentMemoryMu.Lock()
	defer agentMemoryMu.Unlock()
	records, err := s.localAgentMemories()
	if err != nil {
		return 0, err
	}
	now := time.Now().UTC()
	count := 0
	for _, it := range items {
		content := strings.TrimSpace(it.Content)
		if content == "" {
			continue
		}
		record := localAgentMemoryRecord{
			ID:          localNewAgentMemoryID(),
			Content:     content,
			Type:        localNormalizeAgentMemoryType(memoryType, "working"),
			Namespace:   localNormalizeAgentMemoryNamespace(namespace, "project"),
			Metadata:    cloneMap(it.Metadata),
			CreatedAt:   now.Format(time.RFC3339Nano),
			AccessedAt:  now.Format(time.RFC3339Nano),
			AccessCount: 0,
		}
		if record.Metadata == nil {
			record.Metadata = map[string]any{}
		}
		if record.Type == "session" {
			ttl := float64(localAgentMemorySessionTTLMilliseconds)
			record.TTL = &ttl
		}
		records = append(records, record)
		count++
	}
	if err := s.localWriteAgentMemories(records); err != nil {
		return 0, err
	}
	return count, nil
}

func (s *Server) localDeleteAgentMemory(id string) (bool, error) {
	targetID := strings.TrimSpace(id)
	if targetID == "" {
		return false, fmt.Errorf("missing memory id")
	}

	agentMemoryMu.Lock()
	defer agentMemoryMu.Unlock()
	records, err := s.localAgentMemories()
	if err != nil {
		return false, err
	}

	updated := make([]localAgentMemoryRecord, 0, len(records))
	deleted := false
	for _, record := range records {
		if record.ID == targetID {
			deleted = true
			continue
		}
		updated = append(updated, record)
	}
	if !deleted {
		return false, nil
	}
	if err := s.localWriteAgentMemories(updated); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Server) localClearSessionAgentMemories() (int, error) {
	agentMemoryMu.Lock()
	defer agentMemoryMu.Unlock()
	records, err := s.localAgentMemories()
	if err != nil {
		return 0, err
	}

	updated := make([]localAgentMemoryRecord, 0, len(records))
	cleared := 0
	for _, record := range records {
		if record.Type == "session" {
			cleared++
			continue
		}
		updated = append(updated, record)
	}
	if err := s.localWriteAgentMemories(updated); err != nil {
		return 0, err
	}
	return cleared, nil
}

func (s *Server) localAgentMemoryExport() (string, error) {
	records, err := s.localAgentMemories()
	if err != nil {
		return "", err
	}
	raw, err := json.MarshalIndent(map[string]any{
		"exportedAt": time.Now().UTC().Format(time.RFC3339Nano),
		"memories":   records,
	}, "", "  ")
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (s *Server) localAgentMemoryStatsCompact() (map[string]any, error) {
	stats, err := s.localAgentMemoryStats()
	if err != nil {
		return nil, err
	}
	embEntries, embMax, embHits, embMisses := memorystore.EmbedCacheStats()
	caches := map[string]any{
		"memoriesJson": AgentMemoryCacheStats(),
		"embedCache": map[string]any{
			"entries":     embEntries,
			"maxEntries":  embMax,
			"hits":        embHits,
			"misses":      embMisses,
			"modelLoaded": memorystore.EmbedderAvailable(),
			"embedError":  memorystore.EmbedderError(),
		},
	}
	if s.memoryReactor != nil && s.memoryReactor.VectorStore() != nil {
		caches["vecCache"] = s.memoryReactor.VectorStore().VecCacheTelemetry()
	}
	return map[string]any{
		"session":  stats["session"],
		"working":  stats["working"],
		"longTerm": stats["long_term"],
		"total":    stats["totalCount"],
		"caches":   caches,
		"latency":  s.latencySummary(10),
	}, nil
}

func (s *Server) localAddFactMemory(payload map[string]any) (map[string]any, error) {
	metadata := localAgentMemoryMetadata(payload["metadata"])
	tags := localUniqueStrings(localAgentMemoryTags(metadata), stringArray(payload["tags"])...)
	metadata["source"] = firstNonEmptyString(stringValue(metadata["source"]), "memory_fact")
	metadata["tags"] = tags
	metadata["memoryKind"] = "fact"
	if title := strings.TrimSpace(stringValue(payload["title"])); title != "" {
		metadata["title"] = title
	}

	record, err := s.localAddAgentMemoryEntry(
		stringValue(payload["content"]),
		localNormalizeAgentMemoryType(stringValue(payload["type"]), "working"),
		localNormalizeAgentMemoryNamespace(stringValue(payload["namespace"]), "project"),
		metadata,
	)
	if err != nil {
		return nil, err
	}
	return localAgentMemoryMap(record), nil
}

func localNormalizeObservationType(value string) string {
	switch strings.TrimSpace(value) {
	case "discovery", "decision", "progress", "warning", "fix":
		return strings.TrimSpace(value)
	case "fact":
		return "discovery"
	default:
		return "discovery"
	}
}

func (s *Server) localRecordObservationMemory(payload map[string]any) (map[string]any, error) {
	content := strings.TrimSpace(stringValue(payload["content"]))
	if content == "" {
		content = strings.TrimSpace(stringValue(payload["narrative"]))
	}
	if content == "" {
		return nil, fmt.Errorf("missing observation content")
	}

	metadata := localAgentMemoryMetadata(payload["metadata"])
	observationType := localNormalizeObservationType(stringValue(payload["type"]))
	toolName := strings.TrimSpace(stringValue(payload["toolName"]))
	title := localTrimLine(stringValue(firstNonEmptyString(payload["title"], payload["narrative"], content)), 160)
	narrative := localTrimLine(stringValue(firstNonEmptyString(payload["narrative"], content, title)), 600)
	concepts := localUniqueStrings(nil, stringArray(payload["concepts"])...)
	filesRead := localUniqueStrings(nil, stringArray(payload["filesRead"])...)
	filesModified := localUniqueStrings(nil, stringArray(payload["filesModified"])...)
	recordedAt := float64(time.Now().UTC().UnixMilli())
	contentHash := localAgentMemoryHash(map[string]any{
		"content":       content,
		"title":         title,
		"narrative":     narrative,
		"toolName":      toolName,
		"type":          observationType,
		"concepts":      concepts,
		"filesRead":     filesRead,
		"filesModified": filesModified,
		"rawInput":      stringValue(payload["rawInput"]),
		"rawOutput":     stringValue(payload["rawOutput"]),
	})

	metadata["source"] = firstNonEmptyString(stringValue(metadata["source"]), firstNonEmptyString(toolName, "observation"))
	metadata["tags"] = localUniqueStrings(localAgentMemoryTags(metadata), append([]string{observationType, toolName}, concepts...)...)
	// Session attribution (trace-arm fix, 2026-12-08): stamp the caller's
	// session onto BOTH probe surfaces (metadata.sessionId — the field the
	// trace arm's sessionOf reads — and structuredObservation.sessionId) so
	// the two shapes never disagree. Effective value: payload first, then a
	// metadata passthrough; empty never clobbers (the session-summary
	// writer's unconditional overwrite is a known wart — do not copy it).
	sessionID := strings.TrimSpace(stringValue(firstNonEmptyString(stringValue(payload["sessionId"]), stringValue(metadata["sessionId"]))))
	metadata["structuredObservation"] = map[string]any{
		"type":          observationType,
		"title":         title,
		"subtitle":      nullableString(payload["subtitle"]),
		"narrative":     narrative,
		"facts":         localUniqueStrings(nil, stringArray(payload["facts"])...),
		"concepts":      concepts,
		"filesRead":     filesRead,
		"filesModified": filesModified,
		"toolName":      nullableString(toolName),
		"contentHash":   contentHash,
		"recordedAt":    recordedAt,
		"sessionId":     nullableString(sessionID),
	}
	if sessionID != "" {
		metadata["sessionId"] = sessionID
	}
	metadata["observationType"] = observationType
	metadata["observationHash"] = contentHash
	metadata["toolName"] = nullableString(toolName)
	metadata["filesRead"] = filesRead
	metadata["filesModified"] = filesModified
	if rawInput := strings.TrimSpace(stringValue(payload["rawInput"])); rawInput != "" {
		metadata["rawInput"] = rawInput
	}
	if rawOutput := strings.TrimSpace(stringValue(payload["rawOutput"])); rawOutput != "" {
		metadata["rawOutput"] = rawOutput
	}

	record, err := s.localAddAgentMemoryEntry(content, "working", localNormalizeAgentMemoryNamespace(stringValue(payload["namespace"]), "project"), metadata)
	if err != nil {
		return nil, err
	}
	return localAgentMemoryMap(record), nil
}

func (s *Server) localCaptureUserPromptMemory(payload map[string]any) (map[string]any, error) {
	content := localTrimLine(stringValue(payload["content"]), 400)
	if content == "" {
		return nil, fmt.Errorf("missing user prompt content")
	}
	role := strings.TrimSpace(stringValue(payload["role"]))
	if role == "" {
		role = "prompt"
	}
	metadata := localAgentMemoryMetadata(payload["metadata"])
	recordedAt := float64(time.Now().UTC().UnixMilli())
	contentHash := localAgentMemoryHash(map[string]any{
		"content":       content,
		"role":          role,
		"sessionId":     nullableString(payload["sessionId"]),
		"activeGoal":    nullableString(payload["activeGoal"]),
		"lastObjective": nullableString(payload["lastObjective"]),
	})
	recentPrompts, err := s.localRecentUserPrompts(100, "")
	if err != nil {
		return nil, err
	}
	promptNumber := len(recentPrompts) + 1

	metadata["source"] = firstNonEmptyString(stringValue(metadata["source"]), "user_prompt")
	metadata["sessionId"] = nullableString(payload["sessionId"])
	metadata["tags"] = localUniqueStrings(localAgentMemoryTags(metadata), "user-prompt", role)
	metadata["structuredUserPrompt"] = map[string]any{
		"role":          role,
		"content":       content,
		"sessionId":     nullableString(payload["sessionId"]),
		"activeGoal":    nullableString(payload["activeGoal"]),
		"lastObjective": nullableString(payload["lastObjective"]),
		"promptNumber":  promptNumber,
		"recordedAt":    recordedAt,
		"contentHash":   contentHash,
	}
	metadata["memoryKind"] = "user_prompt"
	metadata["promptRole"] = role

	record, err := s.localAddAgentMemoryEntry(content, "long_term", "project", metadata)
	if err != nil {
		return nil, err
	}
	return localAgentMemoryMap(record), nil
}

func (s *Server) localCaptureSessionSummaryMemory(payload map[string]any) (map[string]any, error) {
	sessionID := strings.TrimSpace(stringValue(payload["sessionId"]))
	status := strings.TrimSpace(stringValue(payload["status"]))
	if sessionID == "" || status == "" {
		return nil, fmt.Errorf("missing sessionId or status")
	}

	metadata := localAgentMemoryMetadata(payload["metadata"])
	name := strings.TrimSpace(stringValue(payload["name"]))
	cliType := strings.TrimSpace(stringValue(payload["cliType"]))
	activeGoal := strings.TrimSpace(stringValue(payload["activeGoal"]))
	lastObjective := strings.TrimSpace(stringValue(payload["lastObjective"]))
	logTail := localUniqueStrings(nil, stringArray(payload["logTail"])...)
	recordedAt := float64(time.Now().UTC().UnixMilli())
	stoppedAt := localNumericValue(payload["stoppedAt"])
	if stoppedAt <= 0 {
		stoppedAt = recordedAt
	}
	contentHash := localAgentMemoryHash(map[string]any{
		"sessionId":     sessionID,
		"name":          name,
		"cliType":       cliType,
		"status":        status,
		"activeGoal":    activeGoal,
		"lastObjective": lastObjective,
		"logTail":       logTail,
	})
	content := strings.TrimSpace(stringValue(payload["summary"]))
	if content == "" {
		label := sessionID
		if name != "" {
			label = name
		}
		content = localTrimLine(label+" ended with status "+status+".", 240)
	}

	metadata["source"] = firstNonEmptyString(stringValue(metadata["source"]), "session_summary")
	metadata["section"] = firstNonEmptyString(stringValue(metadata["section"]), "general")
	metadata["tags"] = localUniqueStrings(localAgentMemoryTags(metadata), "session-summary", cliType, status)
	metadata["sessionId"] = sessionID
	metadata["structuredSessionSummary"] = map[string]any{
		"sessionId":     sessionID,
		"name":          nullableString(name),
		"cliType":       nullableString(cliType),
		"status":        status,
		"activeGoal":    nullableString(activeGoal),
		"lastObjective": nullableString(lastObjective),
		"contentHash":   contentHash,
		"recordedAt":    recordedAt,
		"stoppedAt":     stoppedAt,
		"logTail":       logTail,
	}
	metadata["memoryKind"] = "session_summary"

	record, err := s.localAddAgentMemoryEntry(content, "long_term", "project", metadata)
	if err != nil {
		return nil, err
	}
	return localAgentMemoryMap(record), nil
}

func (s *Server) localSearchObservationMemories(query string, limit int, namespace, observationType string) ([]map[string]any, error) {
	records, err := s.localSearchAgentMemoryRecords(query, localAgentMemorySearchOptions{Limit: limit, Type: "working", Namespace: namespace})
	if err != nil {
		return nil, err
	}
	filtered := make([]localAgentMemoryRecord, 0, len(records))
	for _, record := range records {
		observation, ok := localStructuredObservation(record.Metadata)
		if !ok {
			continue
		}
		if observationType != "" && stringValue(observation["type"]) != observationType {
			continue
		}
		filtered = append(filtered, record)
	}
	return localAgentMemoryMaps(filtered), nil
}

func (s *Server) localSearchUserPromptMemories(query string, limit int, role string) ([]map[string]any, error) {
	records, err := s.localSearchAgentMemoryRecords(query, localAgentMemorySearchOptions{Limit: limit, Type: "long_term", Namespace: "project", Tags: []string{"user-prompt"}})
	if err != nil {
		return nil, err
	}
	filtered := make([]localAgentMemoryRecord, 0, len(records))
	for _, record := range records {
		prompt, ok := localStructuredUserPrompt(record.Metadata)
		if !ok {
			continue
		}
		if role != "" && stringValue(prompt["role"]) != role {
			continue
		}
		filtered = append(filtered, record)
	}
	return localAgentMemoryMaps(filtered), nil
}

func (s *Server) localSearchSessionSummaryMemories(query string, limit int) ([]map[string]any, error) {
	records, err := s.localSearchAgentMemoryRecords(query, localAgentMemorySearchOptions{Limit: limit, Type: "long_term", Namespace: "project", Tags: []string{"session-summary"}})
	if err != nil {
		return nil, err
	}
	filtered := make([]localAgentMemoryRecord, 0, len(records))
	for _, record := range records {
		if _, ok := localStructuredSessionSummary(record.Metadata); !ok {
			continue
		}
		filtered = append(filtered, record)
	}
	return localAgentMemoryMaps(filtered), nil
}
