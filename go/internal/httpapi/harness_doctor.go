package httpapi

import (
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/cache"
)

// harnessReport is one addon's integration surface as found on disk.
// It mirrors what the per-harness batteries assert hermetically: layout only,
// no battery execution and no kernel calls, so the endpoint stays fast.
type harnessReport struct {
	Name       string   `json:"name"`
	Aliases    []string `json:"aliases,omitempty"`
	Install    bool     `json:"install"`
	Battery    bool     `json:"battery"`
	MetaDoc    bool     `json:"metaDoc"`
	McpConfig  bool     `json:"mcpConfig"`
	Swarm      bool     `json:"swarm"`
	Connection bool     `json:"connection"`
	Status     string   `json:"status"` // ok | partial
}

var harnessAddonAliases = map[string][]string{
	"pi":               {"pi-cli"},
	"opencode":         {"opencode-cli"},
	"claude-code":      {"claude-cli"},
	"muse-code":        {"muse-cli"},
	"codewhale":        {"codewhale-cli"},
	"mini-swe-agent":   {"mini-swe-agent-cli"},
	"jcode":            {"jcode-cli"},
	"maki":             {"maki-cli"},
	"prime-agent":      {"prime-agent-cli"},
	"freebuff":         {"freebuff-cli"},
	"crush":            {"crush-cli"},
	"hax":              {"hax-cli"},
	"reasonix":         {"reasonix-cli"},
	"open-interpreter": {"open-interpreter-cli"},
	"grok":             {"grok-cli"},
}

var canonical33Harnesses = []struct {
	ID    string
	Addon string
}{
	{"pi-cli", "pi"},
	{"copilot-cli", "copilot-cli"},
	{"opencode-cli", "opencode"},
	{"codex-cli", "codex-cli"},
	{"claude-cli", "claude-code"},
	{"muse-cli", "muse-code"},
	{"codewhale-cli", "codewhale"},
	{"mini-swe-agent-cli", "mini-swe-agent"},
	{"jcode-cli", "jcode"},
	{"maki-cli", "maki"},
	{"prime-agent-cli", "prime-agent"},
	{"freebuff-cli", "freebuff"},
	{"crush-cli", "crush"},
	{"droid", "droid"},
	{"hax-cli", "hax"},
	{"reasonix-cli", "reasonix"},
	{"open-interpreter-cli", "open-interpreter"},
	{"grok-cli", "grok"},
	{"codex-gui", "codex-gui"},
	{"claude-gui", "claude-gui"},
	{"openwebui-gui", "openwebui-gui"},
	{"deepseek-harness-gui", "deepseek-harness-gui"},
	{"mimocode-gui", "mimocode-gui"},
	{"antigravity-gui", "antigravity-gui"},
	{"juggler-gui", "juggler-gui"},
	{"openchamber-gui", "openchamber-gui"},
	{"paseo-gui", "paseo-gui"},
	{"paradev-gui", "paradev-gui"},
	{"omnigent-gui", "omnigent-gui"},
	{"opencode-gui", "opencode-gui"},
	{"t3code-gui", "t3code-gui"},
	{"conductor-gui", "conductor-gui"},
	{"cursor-glass-gui", "cursor-glass-gui"},
}

func scanHarnessAddons(addonsDir string) []harnessReport {
	entries, err := os.ReadDir(addonsDir)
	if err != nil {
		return []harnessReport{}
	}
	reports := []harnessReport{}
	for _, e := range entries {
		if !e.IsDir() || e.Name() == "shared" {
			continue
		}
		dir := filepath.Join(addonsDir, e.Name())
		has := func(patterns ...string) bool {
			for _, pat := range patterns {
				matches, _ := filepath.Glob(filepath.Join(dir, pat))
				if len(matches) > 0 {
					return true
				}
			}
			return false
		}
		r := harnessReport{
			Name:       e.Name(),
			Aliases:    harnessAddonAliases[e.Name()],
			Install:    has("install.mjs", "install.js", "install.py", "install.ps1"),
			Battery:    has("bin/test-*-ext.mjs", "bin/test-*.mjs"),
			MetaDoc:    has("meta-model.*"),
			McpConfig:  has("mcp.json", "mcp_config.json", "mcp.*.json", "mcp.*.jsonc", "mcp.*.snippet", "mcp.*.toml", "plugin/hypernexus/.mcp.json", "plugin/hypernexus/mcp.json"),
			Swarm:      has("swarm-prompt-block.md", "swarm.mjs", "skills/hn-swarm/SKILL.md", "agent/swarm-leader.md"),
			Connection: has("connection.json"),
		}
		if r.Install && r.MetaDoc {
			r.Status = "ok"
		} else {
			r.Status = "partial"
		}
		reports = append(reports, r)
	}
	sort.Slice(reports, func(i, j int) bool { return reports[i].Name < reports[j].Name })
	return reports
}

func (s *Server) buildHarnessDoctorPayload() map[string]any {
	reports := scanHarnessAddons(filepath.Join(s.cfg.WorkspaceRoot, "addons"))
	ok, partial := 0, 0
	byName := make(map[string]harnessReport, len(reports))
	for _, rep := range reports {
		byName[rep.Name] = rep
		if rep.Status == "ok" {
			ok++
		} else {
			partial++
		}
	}
	matrixEntries := make([]map[string]any, 0, len(canonical33Harnesses))
	matrixOK := 0
	for _, item := range canonical33Harnesses {
		rep, found := byName[item.Addon]
		st := "missing"
		if found {
			st = rep.Status
		}
		if st == "ok" {
			matrixOK++
		}
		matrixEntries = append(matrixEntries, map[string]any{
			"harness":   item.ID,
			"addon":     item.Addon,
			"status":    st,
			"install":   rep.Install,
			"battery":   rep.Battery,
			"metaDoc":   rep.MetaDoc,
			"mcpConfig": rep.McpConfig,
			"swarm":     rep.Swarm,
		})
	}
	counts := map[string]any{"total": len(reports), "ok": ok, "partial": partial}
	return map[string]any{
		"success": true,
		"data": map[string]any{
			"harnesses": reports,
			"counts":    counts,
			"summary":   counts,
			"matrix33": map[string]any{
				"total":   len(canonical33Harnesses),
				"ok":      matrixOK,
				"models":  []string{"meta/muse-wonder-1.0-contributor", "meta/muse-spark-1.3-contributor"},
				"entries": matrixEntries,
			},
			"note": strings.TrimSpace("layout scan only; run addons/<h>/bin/test-*-ext.mjs for battery verdicts"),
		},
	}
}

func (s *Server) handleHarnessDoctor(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	if r.URL.Query().Get("fresh") == "1" || s.cacheService == nil {
		payload := s.buildHarnessDoctorPayload()
		if s.cacheService != nil {
			s.cacheService.SetTTL("harness:doctor", payload, 10000)
		}
		writeJSON(w, http.StatusOK, payload)
		return
	}
	val, err := cache.Cached(s.cacheService, "harness:doctor", func() (interface{}, error) {
		return s.buildHarnessDoctorPayload(), nil
	}, 10000)
	if err != nil {
		writeJSON(w, http.StatusOK, s.buildHarnessDoctorPayload())
		return
	}
	writeJSON(w, http.StatusOK, val)
}
