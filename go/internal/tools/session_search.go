package tools

// hypernexus_session_search — native Go implementation (follow-on 9,
// drafted Dec 18, 2026 under Robert's direct order).
//
// The Pi extension advertises hypernexus_session_search, but the Go
// registry never implemented it: calls fell through to the retired TS
// upstream and 503'd. This handler backs the tool with the same
// session-import archive the /api/sessions/imported/* HTTP handlers
// use on their go-local path:
//
//	<workspace>/.hypernexus/imported_sessions/archive/
//	  <name>.meta.json.gz   metadata (title, excerpt, tags, source)
//	  <name>.txt.gz         transcript
//
// Search tiers, in rank order: title, excerpt, memoryTags, source
// fields, then transcript text (read lazily, scan-capped). Metadata is
// cached in-process and invalidated on archive-dir mtime change —
// the same shape as the httpapi server's "imported:archive:records"
// cache, kept local to this package because registry handlers are
// standalone functions without Server access.

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type sessionArchiveMeta struct {
	SessionID        string   `json:"sessionId"`
	SourceTool       string   `json:"sourceTool"`
	SourcePath       string   `json:"sourcePath"`
	SessionFormat    string   `json:"sessionFormat"`
	TranscriptHash   string   `json:"transcriptHash"`
	Title            *string  `json:"title"`
	WorkingDirectory *string  `json:"workingDirectory"`
	TranscriptLength int      `json:"transcriptLength"`
	Excerpt          *string  `json:"excerpt"`
	MemoryTags       []string `json:"memoryTags"`
	ArchivedAt       int64    `json:"archivedAt"`
	MetaPath         string   `json:"-"`
}

type sessionSearchCache struct {
	mu      sync.Mutex
	root    string
	dirMod  time.Time
	records []sessionArchiveMeta
}

var sessCache sessionSearchCache

// sessionArchiveRoot resolves the archive directory:
//  1. HYPERNEXUS_WORKSPACE_ROOT env override, when set.
//  2. The process working directory, when it contains
//     .hypernexus/imported_sessions/archive (the serve process runs
//     with working directory = workspace root on pink).
//  3. /opt/tormentnexus fallback (the box deployment).
func sessionArchiveRoot() string {
	if root := os.Getenv("HYPERNEXUS_WORKSPACE_ROOT"); root != "" {
		return filepath.Join(root, ".hypernexus", "imported_sessions", "archive")
	}
	if wd, werr := os.Getwd(); werr == nil {
		candidate := filepath.Join(wd, ".hypernexus", "imported_sessions", "archive")
		if info, serr := os.Stat(candidate); serr == nil && info.IsDir() {
			return candidate
		}
	}
	return filepath.Join("/opt/tormentnexus", ".hypernexus", "imported_sessions", "archive")
}

func readSessionMetaFile(path string) (sessionArchiveMeta, error) {
	var meta sessionArchiveMeta
	f, err := os.Open(path)
	if err != nil {
		return meta, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return meta, err
	}
	defer gz.Close()
	raw, err := io.ReadAll(gz)
	if err != nil {
		return meta, err
	}
	if err := json.Unmarshal(raw, &meta); err != nil {
		return meta, err
	}
	meta.MetaPath = path
	return meta, nil
}

func loadSessionMetas() ([]sessionArchiveMeta, error) {
	root := sessionArchiveRoot()
	info, err := os.Stat(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	sessCache.mu.Lock()
	defer sessCache.mu.Unlock()
	if sessCache.root == root && sessCache.dirMod.Equal(info.ModTime()) && sessCache.records != nil {
		return sessCache.records, nil
	}
	records := make([]sessionArchiveMeta, 0, 256)
	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() || !strings.HasSuffix(strings.ToLower(path), ".meta.json.gz") {
			return nil
		}
		meta, merr := readSessionMetaFile(path)
		if merr != nil {
			return nil
		}
		records = append(records, meta)
		return nil
	})
	sessCache.root = root
	sessCache.dirMod = info.ModTime()
	sessCache.records = records
	return records, nil
}

func readSessionTranscript(metaPath string) (string, error) {
	transcriptPath := strings.TrimSuffix(metaPath, ".meta.json.gz") + ".txt.gz"
	f, err := os.Open(transcriptPath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return "", err
	}
	defer gz.Close()
	raw, err := io.ReadAll(gz)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func strPtr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func snippetAround(text, query string, radius int) string {
	idx := strings.Index(strings.ToLower(text), query)
	if idx < 0 {
		if len(text) > 2*radius {
			return text[:2*radius]
		}
		return text
	}
	start := idx - radius
	if start < 0 {
		start = 0
	}
	end := idx + len(query) + radius
	if end > len(text) {
		end = len(text)
	}
	return text[start:end]
}

// HandleSessionSearch implements hypernexus_session_search.
// Args: query (string), limit (int, default 5, max 100), offset (int).
func HandleSessionSearch(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	query, _ := getString(args, "query")
	query = strings.ToLower(strings.TrimSpace(query))
	limit, _ := getInt(args, "limit")
	if limit <= 0 || limit > 100 {
		limit = 5
	}
	offset, _ := getInt(args, "offset")
	if offset < 0 {
		offset = 0
	}

	metas, lerr := loadSessionMetas()
	if lerr != nil {
		return err(fmt.Sprintf("session archive unavailable: %v", lerr))
	}

	type hit struct {
		meta  sessionArchiveMeta
		tier  int // 0 title, 1 excerpt, 2 tags/source, 3 transcript, 4 recent (empty query)
		match string
	}
	var hits []hit
	const transcriptScanCap = 2000
	transcriptScanned := 0

	for _, m := range metas {
		if query == "" {
			hits = append(hits, hit{meta: m, tier: 4, match: strPtr(m.Excerpt)})
			continue
		}
		title := strings.ToLower(strPtr(m.Title))
		excerpt := strings.ToLower(strPtr(m.Excerpt))
		switch {
		case strings.Contains(title, query):
			hits = append(hits, hit{meta: m, tier: 0, match: strPtr(m.Title)})
		case strings.Contains(excerpt, query):
			hits = append(hits, hit{meta: m, tier: 1, match: snippetAround(strPtr(m.Excerpt), query, 120)})
		case strings.Contains(strings.ToLower(strings.Join(m.MemoryTags, " ")), query) ||
			strings.Contains(strings.ToLower(m.SourceTool+" "+m.SourcePath), query):
			hits = append(hits, hit{meta: m, tier: 2, match: strPtr(m.Excerpt)})
		default:
			if transcriptScanned < transcriptScanCap {
				transcriptScanned++
				if text, terr := readSessionTranscript(m.MetaPath); terr == nil &&
					strings.Contains(strings.ToLower(text), query) {
					hits = append(hits, hit{meta: m, tier: 3, match: snippetAround(text, query, 120)})
				}
			}
		}
	}

	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].tier != hits[j].tier {
			return hits[i].tier < hits[j].tier
		}
		return hits[i].meta.ArchivedAt > hits[j].meta.ArchivedAt
	})

	total := len(hits)
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	page := hits[offset:end]

	results := make([]map[string]any, 0, len(page))
	for _, h := range page {
		results = append(results, map[string]any{
			"id":               h.meta.SessionID,
			"title":            strPtr(h.meta.Title),
			"sourceTool":       h.meta.SourceTool,
			"sourcePath":       h.meta.SourcePath,
			"excerpt":          h.match,
			"matchTier":        h.tier,
			"archivedAt":       h.meta.ArchivedAt,
			"transcriptLength": h.meta.TranscriptLength,
		})
	}
	payload, _ := json.Marshal(map[string]any{
		"query":             query,
		"total":             total,
		"returned":          len(results),
		"transcriptScanned": transcriptScanned,
		"results":           results,
	})
	return ToolResponse{Content: []TextContent{{Type: "text", Text: string(payload)}}}, nil
}
