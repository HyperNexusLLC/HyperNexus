package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBuildBranding(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	t.Setenv("HN_EDITION", "")

	cfg := loadBrandingConfig()
	want := HyperNexusBranding()
	if buildEdition == EditionTormentNexus {
		want = tormentNexusBranding()
	}
	if *cfg != *want {
		t.Fatalf("brand = %+v, want %+v", cfg, want)
	}
}

func TestNexusNamesPreserveLegacySettingsAndState(t *testing.T) {
	t.Setenv("NEXUS_EXAMPLE", "")
	t.Setenv("TORMENT"+"NEXUS_EXAMPLE", "old")
	if got := NexusEnv("EXAMPLE"); got != "old" {
		t.Fatalf("legacy setting = %q", got)
	}
	t.Setenv("NEXUS_EXAMPLE", "new")
	if got := NexusEnv("EXAMPLE"); got != "new" {
		t.Fatalf("neutral setting = %q", got)
	}

	root := t.TempDir()
	preferred := filepath.Join(root, NexusStateDirectory)
	legacy := filepath.Join(root, LegacyNexusStateDirectory)
	if got := NexusStateDir(root); got != preferred {
		t.Fatalf("fresh state directory = %q", got)
	}
	if err := os.Mkdir(legacy, 0755); err != nil {
		t.Fatal(err)
	}
	if got := NexusStateDir(root); got != legacy {
		t.Fatalf("existing state directory = %q", got)
	}
	if err := os.Mkdir(preferred, 0755); err != nil {
		t.Fatal(err)
	}
	if got := NexusStateDir(root); got != preferred {
		t.Fatalf("preferred state directory = %q", got)
	}
}
