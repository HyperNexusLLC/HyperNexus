package supervisor

import (
	"context"
	"runtime"
	"testing"
	"time"
)

// Health semantics: only a failed process is "crashed"; a session that has
// not started is "idle" and one that exited cleanly (or was stopped on
// purpose) is "stopped". Reporting "degraded" for those normal states made
// external monitors flag a healthy supervisor as degraded.
func TestSessionHealthLifecycleSemantics(t *testing.T) {
	m := NewManager()
	cwd := t.TempDir()

	command, args := "cmd.exe", []string{"/c", "echo", "ok"}
	if runtime.GOOS != "windows" {
		command, args = "sh", []string{"-c", "echo ok"}
	}
	session, err := m.CreateSession("health-probe", command, args, nil, cwd, 0)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	_ = session

	health, err := m.GetSessionHealth("health-probe")
	if err != nil {
		t.Fatalf("health after create: %v", err)
	}
	if health.Status != "idle" {
		t.Fatalf("created session health = %q, want idle", health.Status)
	}

	if err := m.StartSession(context.Background(), "health-probe"); err != nil {
		t.Fatalf("start: %v", err)
	}

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		health, err = m.GetSessionHealth("health-probe")
		if err != nil {
			t.Fatalf("health after start: %v", err)
		}
		if health.Status == "stopped" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if health.Status != "stopped" {
		t.Fatalf("cleanly exited session health = %q, want stopped", health.Status)
	}
	if health.LastExitCode == nil || *health.LastExitCode != 0 {
		t.Fatalf("clean exit code = %v, want 0", health.LastExitCode)
	}
}

func TestDefaultRestoredHealthStatus(t *testing.T) {
	cases := map[SessionState]string{
		StateFailed:  "crashed",
		StateRunning: "healthy",
		StateCreated: "idle",
		StateStopped: "stopped",
	}
	for state, want := range cases {
		if got := defaultRestoredHealthStatus(state); got != want {
			t.Errorf("defaultRestoredHealthStatus(%q) = %q, want %q", state, got, want)
		}
	}
}
