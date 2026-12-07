package main

// Tests for resolveWorkspaceRoot — the crash-log placement resolver hardened
// 2026-12-06 after the watchdog's missing -WorkingDirectory made the kernel
// register crash fatals in C:\WINDOWS\system32\. The contract under test:
// env override wins; marker walks find the workspace from either CWD or the
// executable's directory; and when nothing matches, we return "" so the
// caller degrades LOUDLY instead of writing to an arbitrary directory.

import (
	"os"
	"path/filepath"
	"testing"
)

// makeWorkspace creates a dir containing the given marker file/dir name.
func makeWorkspace(t *testing.T, marker string) string {
	t.Helper()
	dir := t.TempDir()
	if marker == ".hypernexus" {
		if err := os.Mkdir(filepath.Join(dir, marker), 0o755); err != nil {
			t.Fatal(err)
		}
	} else {
		if err := os.WriteFile(filepath.Join(dir, marker), []byte("1.0.101\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// testClimb keeps the marker walks INSIDE the test's temp trees. Production
// climbs 8 (bin/ or a deep subdir up to the repo root); tests must not reach
// the real user home, which on this machine contains its own .hypernexus
// marker and would otherwise be (correctly!) discovered from any temp dir.
const testClimb = 3

func TestResolveWorkspaceRootEnvWins(t *testing.T) {
	envRoot := t.TempDir()
	cwd := makeWorkspace(t, "VERSION") // a valid marker — must still lose to env
	got := resolveWorkspaceRoot(envRoot, cwd, "", testClimb)
	if got != envRoot {
		t.Fatalf("env override ignored: got %q want %q", got, envRoot)
	}
}

func TestResolveWorkspaceRootCwdMarkers(t *testing.T) {
	root := makeWorkspace(t, ".hypernexus")
	sub := filepath.Join(root, "bin", "deep") // nested: walk must climb out
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := resolveWorkspaceRoot("", sub, "", testClimb); got != root {
		t.Fatalf("cwd walk: got %q want %q", got, root)
	}

	root2 := makeWorkspace(t, "VERSION")
	if got := resolveWorkspaceRoot("", root2, "", testClimb); got != root2 {
		t.Fatalf("VERSION marker: got %q want %q", got, root2)
	}
}

func TestResolveWorkspaceRootExeDirFallback(t *testing.T) {
	// CWD is an unmarked temp dir (the system32 shape); the workspace is
	// discoverable from the executable's directory instead. This is the exact
	// scenario the 2026-12-06 fix exists for.
	root := makeWorkspace(t, "VERSION")
	exeDir := filepath.Join(root, "bin")
	if err := os.MkdirAll(exeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	unmarked := t.TempDir()
	got := resolveWorkspaceRoot("", unmarked, exeDir, testClimb)
	if got != root {
		t.Fatalf("exe-dir walk: got %q want %q", got, root)
	}
}

func TestResolveWorkspaceRootNoWorkspaceReturnsEmpty(t *testing.T) {
	// Both starts unmarked: the resolver must return "" so the caller can
	// refuse to write (loud degradation), not fall back to an arbitrary dir.
	a := t.TempDir()
	b := t.TempDir()
	if got := resolveWorkspaceRoot("", a, b, testClimb); got != "" {
		t.Fatalf("expected empty for unmarked dirs, got %q", got)
	}
	if got := resolveWorkspaceRoot("", "", "", testClimb); got != "" {
		t.Fatalf("expected empty for empty inputs, got %q", got)
	}
}
