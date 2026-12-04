package httpapi

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/config"
)

// Error-contract pins from the 2026-11-16 exhaustive probe: malformed tool
// calls and missing supervisor sessions are client errors (400/404), not
// 500/503, so monitors do not read them as service outages.
func TestAgentToolAndSupervisorErrorContracts(t *testing.T) {
	cfg := config.Default()
	cfg.MainConfigDir = t.TempDir()
	server := New(cfg, stubDetector{})
	defer server.Close()

	cases := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
		contains   string
	}{
		{"agent tool missing name", http.MethodPost, "/api/agent/tool", `{"tool":"search_memory","arguments":{}}`, http.StatusBadRequest, "missing tool name"},
		{"agent tool missing required arg", http.MethodPost, "/api/agent/tool", `{"toolName":"memory_scratchpad_get","arguments":{}}`, http.StatusBadRequest, "missing required argument"},
		{"supervisor health missing session", http.MethodGet, "/api/sessions/supervisor/health?id=nope", "", http.StatusNotFound, "not found"},
		{"supervisor start missing session", http.MethodPost, "/api/sessions/supervisor/start", `{"id":"nope"}`, http.StatusNotFound, "not found"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			request.Header.Set("content-type", "application/json")
			recorder := httptest.NewRecorder()
			server.Handler().ServeHTTP(recorder, request)
			if recorder.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body: %s)", recorder.Code, tc.wantStatus, recorder.Body.String())
			}
			if !strings.Contains(recorder.Body.String(), tc.contains) {
				t.Fatalf("body %q does not contain %q", recorder.Body.String(), tc.contains)
			}
		})
	}
}

func TestDefaultLocalSessionCommand(t *testing.T) {
	tests := []struct {
		name     string
		cliType  string
		args     []string
		wantCmd  string
		wantArgs []string
	}{
		{
			name:     "claude-code maps to installed claude executable",
			cliType:  "claude-code",
			wantCmd:  "claude",
			wantArgs: nil,
		},
		{
			name:     "claude-code preserves provided args",
			cliType:  "claude-code",
			args:     []string{"--resume"},
			wantCmd:  "claude",
			wantArgs: []string{"--resume"},
		},
		{
			name:     "factory-droid maps to droid",
			cliType:  "factory-droid",
			wantCmd:  "droid",
			wantArgs: nil,
		},
		{
			name:     "unknown cli type passes through",
			cliType:  "codex",
			wantCmd:  "codex",
			wantArgs: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotCmd, gotArgs := defaultLocalSessionCommand(tt.cliType, tt.args)
			if gotCmd != tt.wantCmd {
				t.Errorf("command = %q, want %q", gotCmd, tt.wantCmd)
			}
			if tt.wantArgs == nil {
				if len(gotArgs) != 0 {
					t.Errorf("args = %v, want none", gotArgs)
				}
			} else if !reflect.DeepEqual(gotArgs, tt.wantArgs) {
				t.Errorf("args = %v, want %v", gotArgs, tt.wantArgs)
			}
		})
	}
}
