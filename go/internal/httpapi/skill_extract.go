package httpapi

/**
 * @file skill_extract.go
 * @module go/internal/httpapi
 *
 * WHAT: Skill-mining integration hooks (follow-on 8b).
 *
 *   Hook 1 (import/ingest leg): runSkillExtractionAfterScan runs a
 *   skill-extraction pass over the chunks harvested from an imported
 *   session, with the house rubric — a candidate needs a repeated or
 *   repeatable multi-step process AND a verified outcome. CLEARS
 *   candidates are staged as draft SKILL.md files in a skills-drafts
 *   directory (sibling of a served skill root, never inside it);
 *   THIN/REJECT candidates go to the candidate log only. Promotion
 *   out of DRAFT stays review-gated — nothing here promotes.
 *
 *   Hook 2 (context-mining leg): wireSkillMiningHarvesterSink installs
 *   a ctxharvester.CandidateSink on the server's ContextHarvester so
 *   the material Compact() merges also feeds the same extraction
 *   pipeline and lands in the same candidate log. No new scheduler —
 *   it rides the harvester's auto-compaction cadence.
 *
 *   Candidate log: <workspace>/.hypernexus/skills-candidates/
 *   candidates.jsonl — one JSON object per candidate, the
 *   machine-readable twin of the human CANDIDATE-LOG.md.
 *
 * WHY: Robert's Dec 18 directive: skill mining belongs in the normal
 * import/ingest and context-mining processes, not in campaigns.
 *
 * Failure isolation is the design constraint: every entry point here
 * logs and swallows errors. A broken extractor, a malformed LLM reply,
 * or an unwritable drafts dir must NEVER fail a session scan or a
 * compaction cycle.
 */

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/ai"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/ctxharvester"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/harnesses"
)

// --- Candidate model -------------------------------------------------------

// SkillCandidate is one candidate emitted by a SkillExtractor.
type SkillCandidate struct {
	Name     string   `json:"name"`
	Steps    []string `json:"steps"`
	Evidence string   `json:"evidence"`
	Verdict  string   `json:"verdict"` // CLEARS | THIN | REJECT
	Reason   string   `json:"reason"`
}

// SkillCandidateRecord is one line of candidates.jsonl: the audit
// record for a candidate, whatever its verdict.
type SkillCandidateRecord struct {
	Name            string `json:"name"`
	SourceSessionID string `json:"sourceSessionId"`
	Evidence        string `json:"evidence"`
	Verdict         string `json:"verdict"`
	Reason          string `json:"reason"`
	Timestamp       string `json:"timestamp"` // RFC3339, UTC
	DraftPath       string `json:"draftPath,omitempty"`
}

// SkillExtractor mines skill candidates from harvested session chunks.
// Implementations must return candidates only; all staging/logging is
// the pipeline's job.
type SkillExtractor interface {
	Extract(ctx context.Context, sessionID string, chunks []string) ([]SkillCandidate, error)
}

// --- Production extractor (ai.AutoRoute) -----------------------------------

// skillMiningRubric is the house rubric from the Dec 18 mining program:
// a candidate needs a repeated/repeatable multi-step process AND a
// verified outcome in the material.
const skillMiningRubric = `You are the HyperNexus skill miner. Read the session material and extract SKILL candidates.

A candidate is a procedure worth turning into a reusable SKILL.md runbook. It CLEARS the bar only if BOTH hold in the material:
1. a repeated or clearly repeatable multi-step process (at least 2 concrete steps), AND
2. a verified outcome (the material shows the process was actually carried out and its result checked — a test passed, a read-back succeeded, a deploy was verified, etc.)

Verdicts:
- CLEARS: both conditions are demonstrably met.
- THIN: a plausible repeatable process, but the outcome is unverified or the steps are vague.
- REJECT: one-off chatter, a single trivial step, speculation, or no process at all. When in doubt between THIN and REJECT, choose REJECT; when in doubt between CLEARS and THIN, choose THIN.

Return JSON ONLY, no prose, no code fences, in exactly this shape:
{"candidates":[{"name":"kebab-case-skill-name","steps":["step one","step two"],"evidence":"short pointer to where in the material the process and its verified outcome appear","verdict":"CLEARS|THIN|REJECT","reason":"one line"}]}
If there are no candidates, return {"candidates":[]}.`

// autoRouteExtractor is the production SkillExtractor. It mirrors the
// ai.AutoRoute call site in internal/hsync/high_value.go
// (HighValueIngestor.deepDive): ai.AutoRoute is a package-level
// function over env-configured providers, so no server-side router
// plumbing is needed from httpapi. When no LLM provider is configured
// AutoRoute returns "no LLM provider configured"; Extract surfaces
// that as an error and the pipeline logs it and moves on — the
// extractor is effectively a no-op on an unconfigured server, and it
// can never fabricate candidates.
type autoRouteExtractor struct{}

// maxSkillMiningBatchChars bounds one AutoRoute call's material.
const maxSkillMiningBatchChars = 12000

func (autoRouteExtractor) Extract(ctx context.Context, sessionID string, chunks []string) ([]SkillCandidate, error) {
	var all []SkillCandidate
	for _, batch := range batchChunksForMining(chunks, maxSkillMiningBatchChars) {
		prompt := "Session ID: " + sessionID + "\n\nSession material (harvested chunks):\n\n" + strings.Join(batch, "\n\n---\n\n")
		resp, err := ai.AutoRoute(ctx, []ai.Message{
			{Role: "system", Content: skillMiningRubric},
			{Role: "user", Content: prompt},
		})
		if err != nil {
			return nil, fmt.Errorf("skill mining AutoRoute: %w", err)
		}
		cands, err := parseSkillCandidates(resp.Content)
		if err != nil {
			return nil, err
		}
		all = append(all, cands...)
	}
	return all, nil
}

// batchChunksForMining groups chunks into batches whose joined size
// stays under maxChars (a single oversized chunk forms its own batch,
// truncated).
func batchChunksForMining(chunks []string, maxChars int) [][]string {
	var batches [][]string
	var cur []string
	size := 0
	flush := func() {
		if len(cur) > 0 {
			batches = append(batches, cur)
			cur = nil
			size = 0
		}
	}
	for _, c := range chunks {
		if len(c) > maxChars {
			c = c[:maxChars]
		}
		if size+len(c) > maxChars && len(cur) > 0 {
			flush()
		}
		cur = append(cur, c)
		size += len(c)
	}
	flush()
	return batches
}

// parseSkillCandidates defensively parses an LLM reply into candidates.
// It tolerates code fences and surrounding prose by extracting the
// outermost JSON object; anything unparseable is an error (the caller
// logs it and treats the pass as yielding zero candidates).
func parseSkillCandidates(raw string) ([]SkillCandidate, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	s = strings.TrimSpace(s)
	if start := strings.Index(s, "{"); start > 0 {
		s = s[start:]
	}
	if end := strings.LastIndex(s, "}"); end >= 0 && end < len(s)-1 {
		s = s[:end+1]
	}
	var parsed struct {
		Candidates []SkillCandidate `json:"candidates"`
	}
	if err := json.Unmarshal([]byte(s), &parsed); err != nil {
		return nil, fmt.Errorf("skill mining: malformed extractor reply: %w", err)
	}
	return parsed.Candidates, nil
}

// skillExtractorFactory builds the production extractor. It is a
// package-level variable so tests can substitute a fake extractor
// without a live LLM provider.
var skillExtractorFactory = func() SkillExtractor { return autoRouteExtractor{} }

// --- Candidate log ---------------------------------------------------------

// candidateLogAppendMu serializes appends to candidates.jsonl across
// pipelines (a fresh pipeline is built per hook invocation).
var candidateLogAppendMu sync.Mutex

// appendSkillCandidateRecord appends one JSON line to the candidate
// log at path, creating the directory on demand.
func appendSkillCandidateRecord(path string, rec SkillCandidateRecord) error {
	if path == "" {
		return fmt.Errorf("skill mining: empty candidate log path")
	}
	line, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	candidateLogAppendMu.Lock()
	defer candidateLogAppendMu.Unlock()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(line, '\n'))
	return err
}

// --- Pipeline ---------------------------------------------------------------

// skillMiningPipeline is the shared post-extraction pipeline for both
// hooks: validate → log every candidate → stage CLEARS as drafts.
type skillMiningPipeline struct {
	extractor     SkillExtractor
	candidateLog  string // path to candidates.jsonl
	workspaceRoot string
	servedRoots   []string // localSkillRoots(): [0]=packages/core/src/skills, [1]=.hypernexus/skills
	now           func() time.Time
	logf          func(format string, args ...any)
}

func (p *skillMiningPipeline) logError(format string, args ...any) {
	if p.logf != nil {
		p.logf(format, args...)
	}
}

// processSession runs extraction over one session's chunks and applies
// the validate/log/stage pipeline. It never returns an error: every
// failure is logged and swallowed so callers (scan handler, compaction
// sink) can fire-and-forget.
func (p *skillMiningPipeline) processSession(ctx context.Context, sessionID, sourcePath string, chunks []string) {
	defer func() {
		if r := recover(); r != nil {
			p.logError("[SkillMining] panic mining session %s (swallowed): %v", sessionID, r)
		}
	}()
	if p.extractor == nil {
		p.logError("[SkillMining] no extractor configured; skipping session %s", sessionID)
		return
	}
	if len(chunks) == 0 {
		return
	}
	candidates, err := p.extractor.Extract(ctx, sessionID, chunks)
	if err != nil {
		// Includes "extractor not configured" (no LLM provider) and
		// malformed-reply errors: zero candidates, logged, never fatal.
		p.logError("[SkillMining] extraction failed for session %s (no candidates recorded): %v", sessionID, err)
		return
	}
	for _, cand := range candidates {
		p.recordCandidate(sessionID, sourcePath, cand, chunks)
	}
}

// recordCandidate validates one candidate, appends its audit record,
// and stages a draft when it CLEARS.
func (p *skillMiningPipeline) recordCandidate(sessionID, sourcePath string, cand SkillCandidate, chunks []string) {
	rec := SkillCandidateRecord{
		Name:            strings.TrimSpace(cand.Name),
		SourceSessionID: sessionID,
		Evidence:        strings.TrimSpace(cand.Evidence),
		Verdict:         strings.ToUpper(strings.TrimSpace(cand.Verdict)),
		Reason:          strings.TrimSpace(cand.Reason),
		Timestamp:       p.now().UTC().Format(time.RFC3339),
	}
	if rec.Evidence == "" && len(chunks) > 0 {
		rec.Evidence = fmt.Sprintf("chunks[0..%d] of session %s", len(chunks)-1, sessionID)
	}

	// Validation gate: a CLEARS verdict is only stageable with a name,
	// at least 2 steps, and evidence. Anything else is downgraded to
	// REJECT (log only) with the reason recorded — a malformed CLEARS
	// must never reach the drafts area.
	if rec.Verdict == "CLEARS" {
		if why := validateClearableCandidate(cand); why != "" {
			rec.Verdict = "REJECT"
			rec.Reason = strings.TrimSpace(rec.Reason + " [validation: " + why + "]")
			p.logError("[SkillMining] candidate %q from session %s failed CLEARS validation (%s); logged as REJECT", rec.Name, sessionID, why)
		}
	}
	switch rec.Verdict {
	case "CLEARS", "THIN", "REJECT":
	default:
		p.logError("[SkillMining] candidate %q from session %s has unknown verdict %q; logged as REJECT", rec.Name, sessionID, rec.Verdict)
		rec.Verdict = "REJECT"
	}

	if rec.Verdict == "CLEARS" {
		draftPath, err := p.stageDraft(sessionID, sourcePath, cand)
		if err != nil {
			p.logError("[SkillMining] staging draft for candidate %q from session %s failed: %v", rec.Name, sessionID, err)
		} else {
			rec.DraftPath = draftPath
		}
	}

	if err := appendSkillCandidateRecord(p.candidateLog, rec); err != nil {
		p.logError("[SkillMining] writing candidate log for %q from session %s failed: %v", rec.Name, sessionID, err)
	}
}

// validateClearableCandidate returns "" when a CLEARS candidate is
// stageable, else the reason it is not.
func validateClearableCandidate(cand SkillCandidate) string {
	if strings.TrimSpace(cand.Name) == "" {
		return "missing name"
	}
	steps := 0
	for _, s := range cand.Steps {
		if strings.TrimSpace(s) != "" {
			steps++
		}
	}
	if steps < 2 {
		return "fewer than 2 steps"
	}
	if strings.TrimSpace(cand.Evidence) == "" {
		return "missing evidence"
	}
	return ""
}

// stageDraft renders the house-format draft SKILL.md for a validated
// CLEARS candidate and stages it via harnesses.StageSkillDraft.
func (p *skillMiningPipeline) stageDraft(sessionID, sourcePath string, cand SkillCandidate) (string, error) {
	id := skillNameSlug(cand.Name)
	if id == "" {
		return "", fmt.Errorf("candidate name %q does not slugify", cand.Name)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", strings.TrimSpace(cand.Name))
	b.WriteString("_Status: DRAFT — mined by the skill-mining integration (follow-on 8b); not reviewed, not promoted._\n\n")
	fmt.Fprintf(&b, "Source session: %s\n", sessionID)
	if sourcePath != "" {
		fmt.Fprintf(&b, "Source path: %s\n", sourcePath)
	}
	b.WriteString("\n## Steps\n\n")
	n := 0
	for _, s := range cand.Steps {
		if strings.TrimSpace(s) == "" {
			continue
		}
		n++
		fmt.Fprintf(&b, "%d. %s\n", n, strings.TrimSpace(s))
	}
	fmt.Fprintf(&b, "\n## Evidence\n\n%s\n", strings.TrimSpace(cand.Evidence))
	if r := strings.TrimSpace(cand.Reason); r != "" {
		fmt.Fprintf(&b, "\n## Why this cleared the rubric\n\n%s\n", r)
	}
	desc := fmt.Sprintf("Draft mined skill from session %s (CLEARS, unreviewed)", sessionID)
	return harnesses.StageSkillDraft(p.draftsRootFor(sourcePath), id, strings.TrimSpace(cand.Name), desc, b.String())
}

// draftsRootFor resolves where a candidate's draft is staged.
//
// Storage rule (Robert, Dec 18): a candidate whose evidence is bound
// to one project stages under that project's skill root; cross-project
// procedures stage under the global root (.hypernexus/skills). Drafts
// always live in the sibling skills-drafts dir of the chosen root:
// <root>/../skills-drafts/<name>/SKILL.md.
//
// Heuristic (deliberately simple; the audit trail in candidates.jsonl
// matters more than perfect placement, and promotion is human-gated):
//   - sourcePath under <workspace>/packages/core/... → the core served
//     root (servedRoots[0]).
//   - sourcePath under <workspace>/<project>/... where <project>/skills
//     already exists on disk → that project's skill root.
//   - anything else (no source path, outside the workspace, or no
//     identifiable project) → the global root (servedRoots[1],
//     .hypernexus/skills).
func (p *skillMiningPipeline) draftsRootFor(sourcePath string) string {
	globalRoot := ""
	if len(p.servedRoots) > 1 {
		globalRoot = p.servedRoots[1]
	} else if len(p.servedRoots) == 1 {
		globalRoot = p.servedRoots[0]
	}
	chosen := globalRoot

	if sourcePath != "" && p.workspaceRoot != "" && len(p.servedRoots) > 0 {
		if rel, err := filepath.Rel(p.workspaceRoot, sourcePath); err == nil && !strings.HasPrefix(rel, "..") {
			parts := strings.Split(filepath.ToSlash(rel), "/")
			switch {
			case len(parts) >= 2 && parts[0] == "packages" && parts[1] == "core":
				chosen = p.servedRoots[0]
			case len(parts) >= 1 && parts[0] != "" && parts[0] != ".hypernexus":
				projectSkills := filepath.Join(p.workspaceRoot, parts[0], "skills")
				if info, statErr := os.Stat(projectSkills); statErr == nil && info.IsDir() {
					chosen = projectSkills
				}
			}
		}
	}
	if chosen == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(chosen), "skills-drafts")
}

// skillNameSlug converts a candidate name to a directory-safe id.
func skillNameSlug(name string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		default:
			if !lastDash && b.Len() > 0 {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

// --- Server glue -------------------------------------------------------------

// newSkillMiningPipeline builds the pipeline from live server state.
func (s *Server) newSkillMiningPipeline() *skillMiningPipeline {
	return &skillMiningPipeline{
		extractor:     skillExtractorFactory(),
		candidateLog:  filepath.Join(s.cfg.WorkspaceRoot, ".hypernexus", "skills-candidates", "candidates.jsonl"),
		workspaceRoot: s.cfg.WorkspaceRoot,
		servedRoots:   s.localSkillRoots(),
		now:           time.Now,
		logf:          log.Printf,
	}
}

// runSkillExtractionAfterScan is the Hook 1 entry point, wired by the
// coordinator into handleImportedSessionScan (see the follow-on 8b
// report for the exact snippet). It runs the skill-extraction pass
// over the SAME chunks the scan harvested for one session. It is
// fire-and-forget safe: it never returns an error and never panics —
// a mining failure can not fail the scan.
func (s *Server) runSkillExtractionAfterScan(ctx context.Context, sessionID string, chunks []string) {
	if s == nil {
		return
	}
	s.newSkillMiningPipeline().processSession(ctx, sessionID, "", chunks)
}

// runSkillExtractionForImportedRecords is the record-shaped variant of
// Hook 1 for the scan handler's Go-native fallback paths, where the
// material in hand is archived ImportedSessionRecords rather than
// chunk slices: each record's transcript is harvested through the
// server's ContextHarvester (the same chunking the context pipeline
// uses) and the resulting chunks feed the extraction pass, with the
// record's SourcePath driving the project-vs-global staging rule.
// Records without transcripts are skipped. Never fails the caller.
func (s *Server) runSkillExtractionForImportedRecords(ctx context.Context, records []ImportedSessionRecord) {
	if s == nil {
		return
	}
	pipe := s.newSkillMiningPipeline()
	for _, rec := range records {
		transcript := strings.TrimSpace(rec.Transcript)
		if transcript == "" {
			continue
		}
		var chunks []string
		if s.contextHarvester != nil {
			harvested := s.contextHarvester.Harvest(ctxharvester.SourceConversation, transcript, map[string]interface{}{
				"path":      rec.SourcePath,
				"sessionId": rec.ID,
			})
			for _, c := range harvested {
				chunks = append(chunks, c.Content)
			}
		} else {
			for _, batch := range batchChunksForMining([]string{transcript}, maxSkillMiningBatchChars) {
				chunks = append(chunks, batch...)
			}
		}
		pipe.processSession(ctx, rec.ID, rec.SourcePath, chunks)
	}
}

// --- Hook 2: harvester candidate sink ---------------------------------------

// harvesterCandidateSink adapts ctxharvester.CandidateRecords to the
// mining pipeline: each compacted batch becomes one extraction pass
// whose session id is "ctxharvester:<source>".
type harvesterCandidateSink struct {
	pipeline *skillMiningPipeline
}

func (h harvesterCandidateSink) OnCompactCandidates(records []ctxharvester.CandidateRecord) {
	if h.pipeline == nil {
		return
	}
	for _, rec := range records {
		if strings.TrimSpace(rec.Content) == "" {
			continue
		}
		sessionID := "ctxharvester:" + rec.Source
		h.pipeline.processSession(context.Background(), sessionID, "", []string{rec.Content})
	}
}

// wireSkillMiningHarvesterSink installs the Hook 2 sink on the
// server's ContextHarvester. The coordinator calls this once, right
// after server.contextHarvester is constructed in New(). Nil-safe.
func (s *Server) wireSkillMiningHarvesterSink() {
	if s == nil || s.contextHarvester == nil {
		return
	}
	s.contextHarvester.SetCandidateSink(harvesterCandidateSink{pipeline: s.newSkillMiningPipeline()})
}
