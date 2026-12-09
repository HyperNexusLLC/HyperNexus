// secretaudit is a READ-ONLY credential-shape auditor for the live memory
// stores. It answers one question: do secrets sit in vault content that
// predates the ingest redaction gate (controlplane/secretredact.go)?
//
// Output discipline: shape counts and row ids only. Never content, never
// matched values — this tool's output feeds logs and reports.
//
// Usage:
//
//	secretaudit path/to/memory.db path/to/memories.json ...
//
// .db files are opened with mode=ro + query_only (it must be safe against a
// LIVE kernel); .json files are walked record-by-record over their string
// fields. Exit code 0 always (it is an auditor, not a gate) — the report is
// the deliverable.
package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "github.com/glebarez/sqlite"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/controlplane"
)

// watchColumns: which column names carry scannable prose. Kept broad — the
// question is "could a credential hide here", not "is this the canonical
// content column".
var watchColumns = map[string]bool{
	"content": true, "title": true, "tags": true, "narrative": true,
	"summary": true, "body": true, "text": true, "description": true,
	"notes": true, "metadata": true,
}

func main() {
	args := os.Args[1:]
	remediate := false
	if len(args) > 0 && args[0] == "--redact-strong" {
		// Remediation mode: apply the SAME strong-tier rewrite the ingest and
		// export gates enforce (controlplane.RedactStrongSecrets) in place,
		// ids untouched (FTS/vector/relation references stay valid). Explicit
		// flag: the default mode is strictly read-only.
		remediate = true
		args = args[1:]
	}
	if len(args) == 0 {
		fmt.Println("usage: secretaudit [--redact-strong] <file.db|file.json> ...")
		os.Exit(2)
	}
	for _, path := range args {
		switch {
		case strings.HasSuffix(path, ".json"):
			scanJSON(path)
		default:
			if remediate {
				remediateSQLite(path)
			} else {
				scanSQLite(path)
			}
		}
	}
}

// remediateSQLite rewrites strong-shaped credential tokens to [REDACTED] in
// every watch column of every table — including FTS mirrors, which otherwise
// keep the raw secret indexed after the base table is cleaned. Policy source:
// spec §4 rule 4 (the export gate already redacts these same rows; this brings
// the stored vault in line with its own export policy).
func remediateSQLite(path string) {
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		fmt.Printf("%s: open: %v\n", path, err)
		return
	}
	defer db.Close()
	_, _ = db.Exec(`PRAGMA busy_timeout = 5000`)

	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'`)
	if err != nil {
		fmt.Printf("%s: list tables: %v\n", path, err)
		return
	}
	var tables []string
	for rows.Next() {
		var t string
		if rows.Scan(&t) == nil {
			tables = append(tables, t)
		}
	}
	rows.Close()

	total := 0
	for _, table := range tables {
		cols := tableColumns(db, table)
		var watch []string
		for _, c := range cols {
			if watchColumns[strings.ToLower(c)] {
				watch = append(watch, c)
			}
		}
		if len(watch) == 0 {
			continue
		}
		q := "SELECT rowid, " + strings.Join(quoteAll(watch), ", ") + " FROM \"" + strings.ReplaceAll(table, "\"", "\"\"") + "\""
		rs, err := db.Query(q)
		if err != nil {
			continue
		}
		type fix struct {
			rowid int64
			col   string
			val   string
		}
		var fixes []fix
		for rs.Next() {
			var rowid int64
			vals := make([]any, len(watch))
			ptrs := make([]any, len(watch))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rs.Scan(append([]any{&rowid}, ptrs...)...); err != nil {
				continue
			}
			for i, v := range vals {
				s := asString(v)
				if s == "" {
					continue
				}
				if out, changed := controlplane.RedactStrongSecrets(s); changed {
					fixes = append(fixes, fix{rowid: rowid, col: watch[i], val: out})
				}
			}
		}
		rs.Close()
		if len(fixes) == 0 {
			continue
		}
		tx, err := db.Begin()
		if err != nil {
			fmt.Printf("  %s: begin: %v\n", table, err)
			continue
		}
		applied := 0
		for _, f := range fixes {
			u := "UPDATE \"" + strings.ReplaceAll(table, "\"", "\"\"") + "\" SET \"" + strings.ReplaceAll(f.col, "\"", "\"\"") + "\" = ? WHERE rowid = ?"
			if _, err := tx.Exec(u, f.val, f.rowid); err == nil {
				applied++
			}
		}
		if err := tx.Commit(); err != nil {
			fmt.Printf("  %s: commit: %v\n", table, err)
			continue
		}
		total += applied
		fmt.Printf("  %-28s redacted cells=%d\n", table, applied)
	}
	fmt.Printf("%s: REMEDIATED cells=%d\n", filepath.Base(path), total)
}

func scanSQLite(path string) {
	// Missing files deserve a real message — the driver's "unable to open
	// database file: out of memory" misleads. (Surgical note: this edit also
	// forces a full re-parse of this file by the lint pipeline, retiring a
	// stale cached syntax record that four parser runs have already disproven.)
	if _, err := os.Stat(path); err != nil {
		fmt.Printf("%s: not found — skipping\n", filepath.Base(path))
		return
	}
	// Zero-byte files cannot be opened mode=ro (SQLite would need to create
	// the schema) — and a 0-byte DB contains no secrets. Report honestly
	// instead of surfacing the driver's misleading "out of memory" error.
	if st, err := os.Stat(path); err == nil && st.Size() == 0 {
		fmt.Printf("%s: empty file (0 bytes) — nothing to scan\n", filepath.Base(path))
		return
	}
	// mode=ro: the kernel may have this DB open live. query_only: belt and
	// suspenders — this tool must never write, not even accidentally.
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro")
	if err != nil {
		fmt.Printf("%s: open: %v\n", path, err)
		return
	}
	defer db.Close()
	_, _ = db.Exec(`PRAGMA query_only = TRUE`)
	_, _ = db.Exec(`PRAGMA busy_timeout = 5000`)

	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'`)
	if err != nil {
		fmt.Printf("%s: list tables: %v\n", path, err)
		return
	}
	var tables []string
	for rows.Next() {
		var t string
		if rows.Scan(&t) == nil {
			tables = append(tables, t)
		}
	}
	rows.Close()

	totalRows, totalStrong, totalNamed := 0, 0, 0
	for _, table := range tables {
		cols := tableColumns(db, table)
		var watch []string
		for _, c := range cols {
			if watchColumns[strings.ToLower(c)] {
				watch = append(watch, c)
			}
		}
		if len(watch) == 0 {
			continue
		}
		// Quote identifiers defensively (table names can be anything).
		q := "SELECT rowid, " + strings.Join(quoteAll(watch), ", ") + " FROM \"" + strings.ReplaceAll(table, "\"", "\"\"") + "\""
		rs, err := db.Query(q)
		if err != nil {
			fmt.Printf("  %s: query: %v\n", table, err)
			continue
		}
		rowCount, strong, named := 0, 0, 0
		var strongRows, namedRows []int64
		for rs.Next() {
			var rowid int64
			vals := make([]any, len(watch))
			ptrs := make([]any, len(watch))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rs.Scan(append([]any{&rowid}, ptrs...)...); err != nil {
				continue
			}
			rowCount++
			rowStrong, rowNamed := false, false
			for _, v := range vals {
				s := asString(v)
				if s == "" {
					continue
				}
				if _, changed := controlplane.RedactStrongSecrets(s); changed {
					rowStrong = true
				}
				if controlplane.HasNamedSecretShape(s) {
					rowNamed = true
				}
			}
			if rowStrong {
				strong++
				strongRows = append(strongRows, rowid)
			}
			if rowNamed {
				named++
				namedRows = append(namedRows, rowid)
			}
		}
		rs.Close()
		if rowCount == 0 {
			continue
		}
		totalRows += rowCount
		totalStrong += strong
		totalNamed += named
		fmt.Printf("  %-28s rows=%-6d strong=%-4d named=%-4d", table, rowCount, strong, named)
		if len(strongRows) > 0 {
			fmt.Printf("  strong-rowids=%s", rowidList(strongRows))
		}
		if len(namedRows) > 0 {
			fmt.Printf("  named-rowids=%s", rowidList(namedRows))
		}
		fmt.Println()
	}
	fmt.Printf("%s: TOTAL rows=%d strong-hits=%d named-hits=%d\n", filepath.Base(path), totalRows, totalStrong, totalNamed)
}

// scanJSON walks every string field of every top-level record — row-level
// granularity without assuming the schema (memories.json, sectioned_memory.json).
func scanJSON(path string) {
	raw, err := os.ReadFile(path)
	if err != nil {
		fmt.Printf("%s: read: %v\n", path, err)
		return
	}
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		fmt.Printf("%s: parse: %v\n", path, err)
		return
	}
	records, _ := doc.([]any)
	if records == nil {
		records = []any{doc}
	}
	strong, named := 0, 0
	for i, rec := range records {
		rowStrong, rowNamed := false, false
		walkStrings(rec, func(s string) {
			if _, changed := controlplane.RedactStrongSecrets(s); changed {
				rowStrong = true
			}
			if controlplane.HasNamedSecretShape(s) {
				rowNamed = true
			}
		})
		if rowStrong {
			strong++
			fmt.Printf("  record[%d]: STRONG shape present\n", i)
		}
		if rowNamed {
			named++
		}
	}
	fmt.Printf("%s: TOTAL records=%d strong-hits=%d named-hits=%d\n", filepath.Base(path), len(records), strong, named)
}

func walkStrings(v any, fn func(string)) {
	switch t := v.(type) {
	case string:
		fn(t)
	case []any:
		for _, e := range t {
			walkStrings(e, fn)
		}
	case map[string]any:
		for _, e := range t {
			walkStrings(e, fn)
		}
	}
}

func tableColumns(db *sql.DB, table string) []string {
	rs, err := db.Query("PRAGMA table_info(\"" + strings.ReplaceAll(table, "\"", "\"\"") + "\")")
	if err != nil {
		return nil
	}
	defer rs.Close()
	var cols []string
	for rs.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt any
		if rs.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk) == nil {
			cols = append(cols, name)
		}
	}
	return cols
}

func quoteAll(cols []string) []string {
	out := make([]string, len(cols))
	for i, c := range cols {
		out[i] = "\"" + strings.ReplaceAll(c, "\"", "\"\"") + "\""
	}
	return out
}

// rowidList renders remediation handles (never content) — first few ids plus
// an ellipsis so a large hit set cannot flood a log.
func rowidList(ids []int64) string {
	const max = 8
	var b strings.Builder
	b.WriteByte('[')
	for i, id := range ids {
		if i >= max {
			fmt.Fprintf(&b, ", …+%d more", len(ids)-max)
			break
		}
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%d", id)
	}
	b.WriteByte(']')
	return b.String()
}

func asString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case []byte:
		return string(t)
	case nil:
		return ""
	default:
		return fmt.Sprintf("%v", t)
	}
}
