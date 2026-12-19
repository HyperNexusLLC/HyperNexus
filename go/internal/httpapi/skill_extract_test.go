package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/config"
)

// fakeSkillExtractor returns canned candidates or an error.
type fakeSkillExtractor struct {
	candidates []SkillCandidate
	err        error
}

func (f fakeSkillExtractor) Extract(ctx context.Context, sessionID string, chunks []string) ([]SkillCandidate, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.candidates, nil
}

func newTestSkillMiningPipeline(t *testing.T, extractor SkillExtractor) (*skillMiningPipeline, string) {
	t.Helper()
	ws := t.TempDir()
	// Served roots, mirroring localSkillRoots()' shape.
	coreSkills := filepath.Join(ws, "packages", "core", "src", "skills")
	globalSkills := filepath.Join(ws, ".hypernexus", "skills")
	for _, d := range []string{coreSkills, globalSkills} {
		if err := os.MkdirAll(d, 0755); err != nil {
			t.Fatal(err)
		}
	}
	pipe := &skillMiningPipeline{
		extractor:     extractor,
		candidateLog:  filepath.Join(ws, ".hypernexus", "skills-candidates", "candidates.jsonl"),
		workspaceRoot: ws,
		servedRoots:   []string{coreSkills, globalSkills},
		now:           func() time.Time { return time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC) },
		logf:          func(format string, args ...any) { t.Logf(format, args...) },
	}
	return pipe, ws
}

func readCandidateLog(t *testing.T, path string) []SkillCandidateRecord {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read candidate log: %v", err)
	}
	var records []SkillCandidateRecord
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var rec SkillCandidateRecord
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("candidate log line is not JSON: %v (%q)", err, line)
		}
		records = append(records, rec)
	}
	return records
}

func TestSkillExtractPipelineClearsThinReject(t *testing.T) {
	extractor := fakeSkillExtractor{candidates: []SkillCandidate{
		{
			Name:     "verify-then-ship",
			Steps:    []string{"run the full test suite", "read back the deployed artifact", "only then announce"},
			Evidence: "chunk[1]: tests passed, read-back verified",
			Verdict:  "CLEARS",
			Reason:   "repeated process with verified outcome",
		},
		{
			Name:     "maybe-a-process",
			Steps:    []string{"do a thing", "do another thing"},
			Evidence: "chunk[0]",
			Verdict:  "THIN",
			Reason:   "outcome not verified",
		},
		{
			Name:     "one-off-chat",
			Steps:    []string{"chatted once"},
			Evidence: "chunk[2]",
			Verdict:  "REJECT",
			Reason:   "not repeatable",
		},
	}}
	pipe, ws := newTestSkillMiningPipeline(t, extractor)

	pipe.processSession(context.Background(), "sess-1", "", []string{"alpha chunk", "beta chunk", "gamma chunk"})

	records := readCandidateLog(t, pipe.candidateLog)
	if len(records) != 3 {
		t.Fatalf("expected 3 candidate records, got %d", len(records))
	}
	verdicts := map[string]string{}
	for _, rec := range records {
		verdicts[rec.Name] = rec.Verdict
		if rec.SourceSessionID != "sess-1" {
			t.Errorf("record %q has wrong sourceSessionId %q", rec.Name, rec.SourceSessionID)
		}
		if rec.Timestamp == "" {
			t.Errorf("record %q missing timestamp", rec.Name)
		}
	}
	if verdicts["verify-then-ship"] != "CLEARS" || verdicts["maybe-a-process"] != "THIN" || verdicts["one-off-chat"] != "REJECT" {
		t.Fatalf("verdicts wrong: %v", verdicts)
	}

	// Exactly one draft staged, in the GLOBAL drafts dir
	// (.hypernexus/skills-drafts — sibling of the global served root).
	draftPath := filepath.Join(ws, ".hypernexus", "skills-drafts", "verify-then-ship", "SKILL.md")
	data, err := os.ReadFile(draftPath)
	if err != nil {
		t.Fatalf("expected staged draft at %s: %v", draftPath, err)
	}
	if !strings.Contains(string(data), "name: verify-then-ship") || !strings.Contains(string(data), "DRAFT") {
		t.Errorf("draft SKILL.md malformed:\n%s", string(data))
	}
	if records[0].DraftPath != draftPath {
		t.Errorf("CLEARS record draftPath = %q, want %q", records[0].DraftPath, draftPath)
	}

	// Served roots untouched: no skill dirs appeared inside them.
	for _, root := range pipe.servedRoots {
		entries, err := os.ReadDir(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Errorf("served root %s was modified by staging: %v", root, entries)
		}
	}
}

func TestSkillExtractPipelineExtractorErrorIsSwallowed(t *testing.T) {
	extractor := fakeSkillExtractor{err: errors.New("no LLM provider configured")}
	pipe, _ := newTestSkillMiningPipeline(t, extractor)

	// Must complete without panic and stage/log nothing.
	pipe.processSession(context.Background(), "sess-err", "", []string{"some chunk"})

	if _, err := os.Stat(pipe.candidateLog); !os.IsNotExist(err) {
		t.Fatalf("expected no candidate log after extractor error, stat err = %v", err)
	}
}

func TestSkillExtractPipelineClearsValidationGate(t *testing.T) {
	extractor := fakeSkillExtractor{candidates: []SkillCandidate{
		{
			Name:     "no-steps-skill",
			Steps:    nil, // CLEARS without steps must not stage
			Evidence: "chunk[0]",
			Verdict:  "CLEARS",
			Reason:   "claims to clear",
		},
	}}
	pipe, ws := newTestSkillMiningPipeline(t, extractor)

	pipe.processSession(context.Background(), "sess-2", "", []string{"chunk"})

	records := readCandidateLog(t, pipe.candidateLog)
	if len(records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(records))
	}
	if records[0].Verdict != "REJECT" {
		t.Fatalf("invalid CLEARS must be downgraded to REJECT, got %q", records[0].Verdict)
	}
	if !strings.Contains(records[0].Reason, "validation") {
		t.Errorf("downgrade reason should name the validation failure, got %q", records[0].Reason)
	}
	draftsDir := filepath.Join(ws, ".hypernexus", "skills-drafts")
	if _, err := os.Stat(draftsDir); !os.IsNotExist(err) {
		t.Fatalf("no draft may be staged for a validation-failed candidate; stat err = %v", err)
	}
}

func TestSkillExtractProjectBoundCandidateStagesUnderProject(t *testing.T) {
	extractor := fakeSkillExtractor{candidates: []SkillCandidate{
		{
			Name:     "project-ritual",
			Steps:    []string{"step one", "step two"},
			Evidence: "chunk[0]",
			Verdict:  "CLEARS",
			Reason:   "ok",
		},
	}}
	pipe, ws := newTestSkillMiningPipeline(t, extractor)
	// A project dir with an existing skills root.
	projSkills := filepath.Join(ws, "fwber", "skills")
	if err := os.MkdirAll(projSkills, 0755); err != nil {
		t.Fatal(err)
	}
	sourcePath := filepath.Join(ws, "fwber", "sessions", "s1.jsonl")

	pipe.processSession(context.Background(), "sess-3", sourcePath, []string{"chunk"})

	draftPath := filepath.Join(ws, "fwber", "skills-drafts", "project-ritual", "SKILL.md")
	if _, err := os.Stat(draftPath); err != nil {
		t.Fatalf("expected project-bound draft at %s: %v", draftPath, err)
	}
}

// TestSkillCandidateServerHookUsesFactory exercises the actual Hook 1
// server entry point with the extractor factory swapped for a fake.
func TestSkillCandidateServerHookUsesFactory(t *testing.T) {
	orig := skillExtractorFactory
	skillExtractorFactory = func() SkillExtractor {
		return fakeSkillExtractor{candidates: []SkillCandidate{
			{
				Name:     "hook-skill",
				Steps:    []string{"one", "two"},
				Evidence: "chunk[0]",
				Verdict:  "CLEARS",
				Reason:   "ok",
			},
		}}
	}
	defer func() { skillExtractorFactory = orig }()

	ws := t.TempDir()
	srv := &Server{cfg: config.Config{WorkspaceRoot: ws}}
	srv.runSkillExtractionAfterScan(context.Background(), "sess-hook", []string{"chunk content"})

	logPath := filepath.Join(ws, ".hypernexus", "skills-candidates", "candidates.jsonl")
	records := readCandidateLog(t, logPath)
	if len(records) != 1 || records[0].Verdict != "CLEARS" || records[0].Name != "hook-skill" {
		t.Fatalf("unexpected records from server hook: %+v", records)
	}
	draftPath := filepath.Join(ws, ".hypernexus", "skills-drafts", "hook-skill", "SKILL.md")
	if _, err := os.Stat(draftPath); err != nil {
		t.Fatalf("expected draft staged via server hook at %s: %v", draftPath, err)
	}
}

func TestSkillCandidateParseMalformed(t *testing.T) {
	if _, err := parseSkillCandidates("not json at all"); err == nil {
		t.Fatal("expected error for malformed extractor reply")
	}
	cands, err := parseSkillCandidates("```json\n{\"candidates\":[{\"name\":\"x\",\"steps\":[\"a\",\"b\"],\"evidence\":\"e\",\"verdict\":\"THIN\",\"reason\":\"r\"}]}\n```")
	if err != nil {
		t.Fatalf("fenced JSON should parse: %v", err)
	}
	if len(cands) != 1 || cands[0].Name != "x" {
		t.Fatalf("unexpected parse result: %+v", cands)
	}
}
