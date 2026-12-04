package memorystore

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/controlplane"
)

// FTSMemorySearch provides full-text search across L2 and L3 memory tiers
// using SQLite FTS5 virtual tables.  Content, tags, kind, and category are
// indexed for fast keyword and phrase queries.
type FTSMemorySearch struct {
	db *sql.DB
}

const ftsSchemaSQL = `
-- FTS5 virtual table for L2 (hot/warm) memories
CREATE VIRTUAL TABLE IF NOT EXISTS l2_memory_fts USING fts5(
    memory_id UNINDEXED,
    content,
    tags,
    kind,
    category,
    source_url,
    tokenize='porter unicode61'
);

-- Triggers to keep FTS index in sync with L2 vault table
CREATE TRIGGER IF NOT EXISTS l2_vault_ai AFTER INSERT ON l2_vault BEGIN
    INSERT INTO l2_memory_fts(memory_id, content, tags, kind, category, source_url)
    VALUES (new.id, new.content, new.tags, new.memory_kind, new.category, new.source_url);
END;

CREATE TRIGGER IF NOT EXISTS l2_vault_ad AFTER DELETE ON l2_vault BEGIN
    DELETE FROM l2_memory_fts WHERE memory_id = old.id;
END;

DROP TRIGGER IF EXISTS l2_vault_au;
CREATE TRIGGER IF NOT EXISTS l2_vault_au AFTER UPDATE OF id, content, tags, memory_kind, category, source_url ON l2_vault BEGIN
    DELETE FROM l2_memory_fts WHERE memory_id = old.id;
    INSERT INTO l2_memory_fts(memory_id, content, tags, kind, category, source_url)
    VALUES (new.id, new.content, new.tags, new.memory_kind, new.category, new.source_url);
END;
`

var (
	ftsSchemaReady sync.Map // map[*sql.DB]struct{}
	ftsSchemaMu    sync.Mutex
)

func ensureFTSSchema(db *sql.DB, force bool) error {
	if db == nil {
		return fmt.Errorf("fts schema: nil database")
	}
	if !force {
		if _, ok := ftsSchemaReady.Load(db); ok {
			return nil
		}
	}
	ftsSchemaMu.Lock()
	defer ftsSchemaMu.Unlock()
	if !force {
		if _, ok := ftsSchemaReady.Load(db); ok {
			return nil
		}
	}
	if _, err := db.Exec(ftsSchemaSQL); err != nil {
		ftsSchemaReady.Delete(db)
		return fmt.Errorf("fts schema: %w", err)
	}
	ftsSchemaReady.Store(db, struct{}{})
	return nil
}

// NewFTSMemorySearch initialises the FTS5 search index on the memory DB once
// per *sql.DB handle so read-only FTS queries never re-execute DDL write locks.
func NewFTSMemorySearch(db *sql.DB) (*FTSMemorySearch, error) {
	if err := ensureFTSSchema(db, false); err != nil {
		return nil, err
	}
	return &FTSMemorySearch{db: db}, nil
}

// FTSMemorySearchResult combines a memory record with its BM25 relevance score.
type FTSMemorySearchResult struct {
	Record controlplane.L2VaultRecord `json:"record"`
	Score  float64                    `json:"score"`
	Tier   string                     `json:"tier"` // "l2" or "l3"
}

type SearchResponse struct {
	Results []FTSMemorySearchResult `json:"results"`
	Total   int                     `json:"total"`
	Offset  int                     `json:"offset"`
	Limit   int                     `json:"limit"`
}

func isPlainFTSWord(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
			return false
		}
	}
	return true
}

func hasWordRune(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

func quoteFTSPhrase(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

type ftsLexToken struct {
	raw    string
	quoted bool
	isOp   bool
}

func lexFTSQuery(raw string) []ftsLexToken {
	var out []ftsLexToken
	i := 0
	n := len(raw)
	for i < n {
		for i < n && unicode.IsSpace(rune(raw[i])) {
			i++
		}
		if i >= n {
			break
		}
		if raw[i] == '"' {
			i++
			start := i
			for i < n && raw[i] != '"' {
				i++
			}
			phrase := strings.TrimSpace(raw[start:i])
			if i < n && raw[i] == '"' {
				i++
			}
			if hasWordRune(phrase) {
				out = append(out, ftsLexToken{raw: phrase, quoted: true})
			}
			continue
		}
		start := i
		for i < n && !unicode.IsSpace(rune(raw[i])) && raw[i] != '"' {
			i++
		}
		tok := raw[start:i]
		if tok == "AND" || tok == "OR" || tok == "NOT" {
			out = append(out, ftsLexToken{raw: tok, isOp: true})
			continue
		}
		trimmed := strings.Trim(tok, ",;?!()[]{}")
		if strings.HasSuffix(tok, "*") && !strings.HasSuffix(trimmed, "*") {
			trimmed += "*"
		}
		if !hasWordRune(trimmed) {
			continue
		}
		out = append(out, ftsLexToken{raw: trimmed})
	}
	return out
}

func formatFTSTerm(tok ftsLexToken) string {
	if tok.quoted {
		return quoteFTSPhrase(tok.raw)
	}
	if strings.HasSuffix(tok.raw, "*") && len(tok.raw) >= 2 && isPlainFTSWord(tok.raw[:len(tok.raw)-1]) {
		return tok.raw
	}
	if isPlainFTSWord(tok.raw) {
		return tok.raw
	}
	return quoteFTSPhrase(tok.raw)
}

// NormalizeFTS5Query sanitizes natural-language and code/identifier queries for
// SQLite FTS5 MATCH while preserving explicit quoted phrases, prefix wildcards
// (term*), and valid infix boolean operators (AND / OR / NOT). Hyphenated names
// (session-bus, muse-spark), versions (v1.0.73), file paths (mcp_server.go),
// and URLs (127.0.0.1:7778) are automatically quoted as FTS5 phrases instead of
// triggering FTS5 syntax errors or accidental NOT exclusions.
func NormalizeFTS5Query(raw string) string {
	tokens := lexFTSQuery(raw)
	if len(tokens) == 0 {
		return ""
	}
	parts := make([]string, 0, len(tokens))
	prevTerm := false
	for idx, tok := range tokens {
		if tok.isOp {
			hasNextTerm := false
			for j := idx + 1; j < len(tokens); j++ {
				if !tokens[j].isOp {
					hasNextTerm = true
					break
				}
			}
			if prevTerm && hasNextTerm {
				parts = append(parts, tok.raw)
				prevTerm = false
			}
			continue
		}
		parts = append(parts, formatFTSTerm(tok))
		prevTerm = true
	}
	return strings.Join(parts, " ")
}

func safeQuoteAllTokens(raw string) string {
	fields := strings.Fields(raw)
	parts := make([]string, 0, len(fields))
	for _, f := range fields {
		clean := strings.ReplaceAll(f, `"`, "")
		if hasWordRune(clean) {
			parts = append(parts, quoteFTSPhrase(clean))
		}
	}
	return strings.Join(parts, " ")
}

func buildORFallbackFTS5Query(raw string) string {
	tokens := lexFTSQuery(raw)
	terms := make([]string, 0, len(tokens))
	for _, tok := range tokens {
		if tok.isOp {
			if tok.raw == "AND" || tok.raw == "NOT" {
				return ""
			}
			continue
		}
		terms = append(terms, formatFTSTerm(tok))
	}
	if len(terms) < 2 {
		return ""
	}
	return strings.Join(terms, " OR ")
}

func (f *FTSMemorySearch) queryL2FTS(ctx context.Context, matchExpr string, limit int, offset int) ([]FTSMemorySearchResult, int, error) {
	if strings.TrimSpace(matchExpr) == "" {
		return nil, 0, nil
	}
	var total int
	if err := f.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM l2_memory_fts WHERE l2_memory_fts MATCH ?
	`, matchExpr).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := f.db.QueryContext(ctx, `
		SELECT f.memory_id, v.session_id, v.memory_type, v.memory_kind, v.category,
		       v.tags, v.source_url, v.content, v.importance, v.heat_score,
		       v.last_accessed_at, v.created_at,
		       bm25(l2_memory_fts, 0, 5.0, 2.0, 1.0, 1.0, 0.5) AS score
		FROM l2_memory_fts f
		JOIN l2_vault v ON v.id = f.memory_id
		WHERE l2_memory_fts MATCH ?
		ORDER BY score
		LIMIT ? OFFSET ?
	`, matchExpr, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var results []FTSMemorySearchResult
	for rows.Next() {
		var r controlplane.L2VaultRecord
		var lastAccessed, createdAt sql.NullString
		var score float64
		if err := rows.Scan(&r.ID, &r.SessionID, &r.Type, &r.Kind, &r.Category,
			&r.Tags, &r.SourceURL, &r.Content, &r.Importance, &r.HeatScore,
			&lastAccessed, &createdAt, &score); err != nil {
			continue
		}
		if lastAccessed.Valid {
			if t, pErr := time.Parse(time.RFC3339, lastAccessed.String); pErr == nil {
				r.LastAccessedAt = t
			} else if t2, pErr2 := time.Parse("2006-01-02 15:04:05", lastAccessed.String); pErr2 == nil {
				r.LastAccessedAt = t2
			}
		}
		if createdAt.Valid {
			if t, pErr := time.Parse(time.RFC3339, createdAt.String); pErr == nil {
				r.CreatedAt = t
			} else if t2, pErr2 := time.Parse("2006-01-02 15:04:05", createdAt.String); pErr2 == nil {
				r.CreatedAt = t2
			}
		}
		results = append(results, FTSMemorySearchResult{Record: r, Score: score, Tier: "l2"})
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return results, total, nil
}

// Search executes a full-text query across L2 and (optionally) L3 memories.
// Query syntax supports natural-language identifiers (v1.0.73, session-bus,
// 127.0.0.1:7778, mcp_server.go) as well as FTS5 phrases ("in quotes"),
// prefix (term*), and AND/OR/NOT operators.
func (f *FTSMemorySearch) Search(ctx context.Context, query string, includeCold bool, limit int, offset int) (*SearchResponse, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}

	matchExpr := NormalizeFTS5Query(query)
	if matchExpr == "" {
		return &SearchResponse{Results: []FTSMemorySearchResult{}, Total: 0, Offset: offset, Limit: limit}, nil
	}

	results, total, err := f.queryL2FTS(ctx, matchExpr, limit, offset)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "no such table: l2_memory_fts") {
		if ensureFTSSchema(f.db, true) == nil {
			results, total, err = f.queryL2FTS(ctx, matchExpr, limit, offset)
		}
	}
	if err != nil {
		fallbackExpr := safeQuoteAllTokens(query)
		if fallbackExpr == "" {
			return &SearchResponse{Results: []FTSMemorySearchResult{}, Total: 0, Offset: offset, Limit: limit}, nil
		}
		results, total, err = f.queryL2FTS(ctx, fallbackExpr, limit, offset)
		if err != nil {
			return nil, fmt.Errorf("fts l2 search: %w", err)
		}
	}

	// If strict multi-token AND yielded 0 hits and caller did not explicitly
	// request AND/NOT, fall back to BM25-ranked OR recall across terms.
	if total == 0 {
		if orExpr := buildORFallbackFTS5Query(query); orExpr != "" && orExpr != matchExpr {
			if orResults, orTotal, orErr := f.queryL2FTS(ctx, orExpr, limit, offset); orErr == nil && orTotal > 0 {
				results = orResults
				total = orTotal
			}
		}
	}

	// Optionally search L3 cold archive (keyword fallback since FTS5 not on L3)
	if includeCold {
		coldRows, err := f.db.QueryContext(ctx, `
			SELECT id, session_id, kind, category, tags, source_url,
			       content, importance, heat_score, created_at
			FROM l3_cold_archive
			WHERE content LIKE ? OR tags LIKE ? OR kind LIKE ?
			ORDER BY heat_score DESC, importance DESC
			LIMIT ? OFFSET ?
		`, "%"+query+"%", "%"+query+"%", "%"+query+"%", limit, offset)
		if err == nil {
			defer coldRows.Close()
			for coldRows.Next() {
				var r controlplane.L2VaultRecord
				var createdAtStr string
				if err := coldRows.Scan(&r.ID, &r.SessionID, &r.Kind, &r.Category,
					&r.Tags, &r.SourceURL, &r.Content, &r.Importance, &r.HeatScore, &createdAtStr); err != nil {
					continue
				}
				r.CreatedAt, _ = time.Parse(time.RFC3339, createdAtStr)
				r.LastAccessedAt = time.Now()
				r.Type = controlplane.MemoryArchive
				results = append(results, FTSMemorySearchResult{Record: r, Score: 0, Tier: "l3"})
			}
		}
	}

	return &SearchResponse{Results: results, Total: total, Offset: offset, Limit: limit}, nil
}

// RebuildIndex drops and re-creates the FTS index from scratch.
// Call this after bulk imports or schema migrations.
func (f *FTSMemorySearch) RebuildIndex(ctx context.Context) error {
	if _, err := f.db.ExecContext(ctx, `INSERT INTO l2_memory_fts(l2_memory_fts) VALUES('rebuild')`); err != nil {
		return fmt.Errorf("fts rebuild: %w", err)
	}
	return nil
}

// Optimize merges FTS5 index segments for better performance.
func (f *FTSMemorySearch) Optimize(ctx context.Context) error {
	if _, err := f.db.ExecContext(ctx, `INSERT INTO l2_memory_fts(l2_memory_fts) VALUES('optimize')`); err != nil {
		return fmt.Errorf("fts optimize: %w", err)
	}
	return nil
}

// rebuildFTSIndex truncates and re-populates the FTS index from the l2_vault table.
func rebuildFTSIndex(db *sql.DB) {
	// Use a single INSERT FROM SELECT (much faster than row-by-row)
	_, err := db.Exec(`
		INSERT OR IGNORE INTO l2_memory_fts(memory_id, content, tags, kind, category, source_url)
		SELECT id, content, COALESCE(tags, ''), memory_kind, COALESCE(category, 'general'), COALESCE(source_url, '')
		FROM l2_vault
		WHERE id NOT IN (SELECT memory_id FROM l2_memory_fts)
	`)
	if err != nil {
		fmt.Printf("FTS5: bulk rebuild error: %v\n", err)
	}
}
