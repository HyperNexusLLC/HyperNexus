package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindWorkspaceRootFromNestedBinDir(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "VERSION"), []byte("1.0.84\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := findWorkspaceRootFrom(bin); got != root {
		t.Fatalf("findWorkspaceRootFrom(bin) = %q, want %q", got, root)
	}
	if got := findWorkspaceRootFrom(root); got != root {
		t.Fatalf("findWorkspaceRootFrom(root) = %q, want %q", got, root)
	}
}

func TestFindWorkspaceRootFromRejectsNonWorkspace(t *testing.T) {
	dir := t.TempDir()
	// VERSION without .git is not a workspace (e.g. an installed binary dir).
	if err := os.WriteFile(filepath.Join(dir, "VERSION"), []byte("1.0.84\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := findWorkspaceRootFrom(dir); got != "" {
		t.Fatalf("findWorkspaceRootFrom(non-workspace) = %q, want empty", got)
	}
	if isWorkspaceRoot(dir) {
		t.Fatal("isWorkspaceRoot(non-workspace) = true, want false")
	}
}
