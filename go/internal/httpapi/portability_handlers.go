package httpapi

// HTTP surface for the portability dashboard button (MEMORY_PORTABILITY.md
// §8.4). Layering, deliberately thin: the core (ExportMemories /
// ImportMemories) is acceptance-tested under -tags portability, the CLI
// (go/cmd/nexus/export_import.go) is smoke-tested, and THIS layer adds only
// transport — NDJSON-as-attachment out, size-capped NDJSON body in.

import (
	"errors"
	"io"
	"net/http"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/tools"
)

// importBodyCap bounds an import POST. A legitimate export is MB-scale; a
// hostile or buggy client must not OOM the kernel. 32 MiB is well past any
// real vault export and small enough to refuse comfortably.
const importBodyCap = 32 << 20

// vectorStoreOr503 centralizes the nil case: NewVectorStore's error is
// swallowed at boot (server.go), so the global can legitimately be nil and
// every portability route must fail closed rather than panic.
func vectorStoreOr503(w http.ResponseWriter) bool {
	if tools.GlobalVectorStore == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"error": "vector store unavailable (vault failed to open at boot)",
		})
		return false
	}
	return true
}

// handlePortabilityExport streams the MOVE set as hn-memory-export/1 NDJSON.
// Read route — unguarded like /api/memory/list (the neighborhood's read
// convention). The redaction gate (spec §4 rule 4) runs before any byte
// leaves, but redaction is a leak-reducer, not an auth line: if the kernel
// surface ever becomes network-exposed, re-evaluate this route first.
func (s *Server) handlePortabilityExport(w http.ResponseWriter, r *http.Request) {
	if !vectorStoreOr503(w) {
		return
	}
	source := r.URL.Query().Get("source")
	if source == "" {
		source = "hypernexus"
	}
	data, err := ExportMemories(r.Context(), tools.GlobalVectorStore.DB(), source)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="hn-memory-export.ndjson"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// handlePortabilityImport applies hn-memory-export/1 NDJSON (spec §5 merge
// semantics — idempotent, content-deduped, loud on same-id-different-content).
// Mutating: registered behind guard() (requireWriteAuth) like the other
// write routes. HTTP 207 signals "completed with rejections" — the same
// partial contract the CLI reports as exit code 2.
func (s *Server) handlePortabilityImport(w http.ResponseWriter, r *http.Request) {
	if !vectorStoreOr503(w) {
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, importBodyCap))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{
				"error": "import body exceeds the 32MiB cap",
			})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "import body unreadable: " + err.Error()})
		return
	}
	res, err := ImportMemories(r.Context(), tools.GlobalVectorStore.DB(), body)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if res.Rejected > 0 {
		status = http.StatusMultiStatus // partial: some records refused
	}
	writeJSON(w, status, map[string]any{
		"inserted": res.Inserted,
		"skipped":  res.Skipped,
		"rejected": res.Rejected,
	})
}
