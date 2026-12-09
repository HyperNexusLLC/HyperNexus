package main

// `hypernexus export` / `hypernexus import` — the spec §8.3 CLI surface over
// the portability core (httpapi.ExportMemories / ImportMemories; see
// MEMORY_PORTABILITY.md §4-§6). The core is acceptance-tested; what THIS
// layer adds is flag parsing, vault resolution, and file I/O, which is why
// the smoke test here stays thin on purpose.
//
// Why a --db flag instead of only the kernel default: the acceptance shape
// of §6 is "import into an EMPTY instance" — pointing a second vault path at
// a fresh file must work without touching the live kernel's memory.db.

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/config"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/httpapi"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/memorystore"
)

// defaultVaultPath resolves the same vault the kernel opens: server.go builds
// it as <ConfigDir>/memory.db under the edition's branding dir (".hypernexus"
// / ".tormentnexus") — resolve identically so `hypernexus export` with no
// flags exports exactly what the kernel is serving from.
func defaultVaultPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "memory.db" // last resort: cwd (never silently "succeed" on a guessed home)
	}
	return filepath.Join(home, config.GetBranding().ConfigDir, "memory.db")
}

func runExport(args []string) int {
	fs := flag.NewFlagSet("export", flag.ContinueOnError)
	out := fs.String("out", "", "output file (default: stdout)")
	dbPath := fs.String("db", defaultVaultPath(), "vault db path")
	source := fs.String("source", "local", "manifest source label")
	if err := fs.Parse(args); err != nil {
		return 1
	}
	vs, err := memorystore.NewVectorStore(*dbPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "export: open vault:", err)
		return 1
	}
	defer vs.Close()

	data, err := httpapi.ExportMemories(context.Background(), vs.DB(), *source)
	if err != nil {
		fmt.Fprintln(os.Stderr, "export:", err)
		return 1
	}
	if *out == "" {
		if _, err := os.Stdout.Write(data); err != nil {
			fmt.Fprintln(os.Stderr, "export: write stdout:", err)
			return 1
		}
		return 0
	}
	if err := os.WriteFile(*out, data, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "export: write file:", err)
		return 1
	}
	fmt.Printf("exported %d bytes to %s\n", len(data), *out)
	return 0
}

func runImport(args []string) int {
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	dbPath := fs.String("db", defaultVaultPath(), "vault db path")
	if err := fs.Parse(args); err != nil {
		return 1
	}
	if fs.NArg() != 1 {
		// Go's flag stdlib parses flags BEFORE positionals only — the file
		// comes last (`import [--db path] <file.ndjson>`), not first.
		fmt.Fprintln(os.Stderr, "usage: hypernexus import [--db path] <file.ndjson>")
		return 1
	}
	data, err := os.ReadFile(fs.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, "import: read:", err)
		return 1
	}
	vs, err := memorystore.NewVectorStore(*dbPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "import: open vault:", err)
		return 1
	}
	defer vs.Close()

	res, err := httpapi.ImportMemories(context.Background(), vs.DB(), data)
	if err != nil {
		fmt.Fprintln(os.Stderr, "import:", err)
		return 1
	}
	// The result is the report: inserted/skipped/rejected counts (spec §5 —
	// rejection is the loud channel for malformed same-id-different-content).
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(res)
	if res.Rejected > 0 {
		return 2 // partial: some records were refused — nonzero so scripts notice
	}
	return 0
}
