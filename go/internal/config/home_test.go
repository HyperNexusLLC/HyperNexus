package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestIsSystemDir(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows-specific")
	}
	sysRoot := filepath.Clean(os.Getenv("SystemRoot"))
	if sysRoot == "" {
		t.Skip("no SystemRoot")
	}
	cases := []struct {
		dir  string
		want bool
	}{
		{filepath.Join(sysRoot, "System32"), true},
		{filepath.Join(sysRoot, "System32", "config", "systemprofile"), true},
		{filepath.Join(sysRoot, "SysWOW64"), true},
		{sysRoot, true},
		{filepath.Join("C:", "Users", "jakeg"), false},
		{t.TempDir(), false},
	}
	for _, c := range cases {
		if got := isSystemDir(c.dir); got != c.want {
			t.Errorf("isSystemDir(%q) = %v, want %v", c.dir, got, c.want)
		}
	}
}

func TestUserHomeDirSkipsSystemProfile(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows-specific")
	}
	sysRoot := os.Getenv("SystemRoot")
	if sysRoot == "" {
		t.Skip("no SystemRoot")
	}
	// Simulate a service account whose USERPROFILE/LOCALAPPDATA resolve inside
	// the Windows directory; userHomeDir must fall back to a writable path.
	t.Setenv("USERPROFILE", filepath.Join(sysRoot, "System32"))
	t.Setenv("HOMEDRIVE", "")
	t.Setenv("HOMEPATH", "")
	t.Setenv("LOCALAPPDATA", filepath.Join(sysRoot, "System32", "config"))
	t.Setenv("APPDATA", t.TempDir())

	home, err := userHomeDir()
	if err != nil {
		t.Fatalf("userHomeDir: %v", err)
	}
	if isSystemDir(home) {
		t.Fatalf("userHomeDir returned a system directory %q", home)
	}
}
