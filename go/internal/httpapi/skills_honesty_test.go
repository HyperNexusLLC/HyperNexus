package httpapi

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/config"
)

// TestSkillsHonestyValidationAndReadMiss verifies that invalid SKILL.md
// files (empty, whitespace-only, binary) are excluded from the local skill
// registry, and that reading a missing or excluded skill is an honest 404
// instead of a false-green 200 carrying a "not found" text payload.
func TestSkillsHonestyValidationAndReadMiss(t *testing.T) {
	workspaceRoot := t.TempDir()
	skillsRoot := filepath.Join(workspaceRoot, ".hypernexus", "skills")

	seed := func(folder string, content []byte) {
		t.Helper()
		dir := filepath.Join(skillsRoot, folder)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("failed to create skill dir %s: %v", folder, err)
		}
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), content, 0o644); err != nil {
			t.Fatalf("failed to seed skill %s: %v", folder, err)
		}
	}

	seed("honesty-valid", []byte("---\nname: honesty-valid\ndescription: Valid skill\n---\n\n# Honesty Valid\n\nValid skill body content\n"))
	seed("honesty-empty", []byte{})
	seed("honesty-binary", []byte{0x00, 0x01, 0xff, 0xfe, 'S', 'K', 'I', 'L', 'L', 0x00})
	seed("honesty-whitespace", []byte("  \n\t\n   \n"))

	// Force the local fallback path: the upstream bridge is unconfigured /
	// unreachable, as in TestSkillsFallBackToLocalSkillRegistry.
	t.Setenv("HYPERNEXUS_TRPC_UPSTREAM", "http://127.0.0.1:1/trpc")
	cfg := config.Default()
	cfg.WorkspaceRoot = workspaceRoot
	cfg.ConfigDir = t.TempDir()
	cfg.MainConfigDir = t.TempDir()
	server := New(cfg, stubDetector{})
	defer server.Close()

	// Summary: only the valid skill is listed.
	summaryRecorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(summaryRecorder, httptest.NewRequest(http.MethodGet, "/api/skills/summary?query=honesty", nil))
	if summaryRecorder.Code != http.StatusOK {
		t.Fatalf("expected skills summary 200, got %d %s", summaryRecorder.Code, summaryRecorder.Body.String())
	}
	summaryBody := summaryRecorder.Body.String()
	if !strings.Contains(summaryBody, `"name":"honesty-valid"`) {
		t.Fatalf("expected valid skill in summary, got %s", summaryBody)
	}
	for _, excluded := range []string{"honesty-empty", "honesty-binary", "honesty-whitespace"} {
		if strings.Contains(summaryBody, excluded) {
			t.Fatalf("expected %s excluded from summary, got %s", excluded, summaryBody)
		}
	}

	// Read of the valid skill succeeds.
	readRecorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(readRecorder, httptest.NewRequest(http.MethodGet, "/api/skills/read?name=honesty-valid", nil))
	if readRecorder.Code != http.StatusOK || !strings.Contains(readRecorder.Body.String(), `"success":true`) || !strings.Contains(readRecorder.Body.String(), `Valid skill body content`) {
		t.Fatalf("expected local read of valid skill to succeed, got %d %s", readRecorder.Code, readRecorder.Body.String())
	}

	// Read of a nonexistent skill is 404 success:false, not a false-green 200.
	missRecorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(missRecorder, httptest.NewRequest(http.MethodGet, "/api/skills/read?name=does-not-exist", nil))
	if missRecorder.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing skill, got %d %s", missRecorder.Code, missRecorder.Body.String())
	}
	if !strings.Contains(missRecorder.Body.String(), `"success":false`) || !strings.Contains(missRecorder.Body.String(), `skill 'does-not-exist' not found`) {
		t.Fatalf("expected success:false not-found error for missing skill, got %s", missRecorder.Body.String())
	}

	// Read of an excluded (empty) skill is likewise a 404: it never entered
	// the registry at scan time.
	emptyRecorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(emptyRecorder, httptest.NewRequest(http.MethodGet, "/api/skills/read?name=honesty-empty", nil))
	if emptyRecorder.Code != http.StatusNotFound || !strings.Contains(emptyRecorder.Body.String(), `"success":false`) {
		t.Fatalf("expected 404 for excluded empty skill, got %d %s", emptyRecorder.Code, emptyRecorder.Body.String())
	}
}
