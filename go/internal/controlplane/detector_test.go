package controlplane

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func writeFakeCLIBinary(t *testing.T, dir, baseName, markerFile, versionOut string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		binPath := filepath.Join(dir, baseName+".cmd")
		body := "@echo off\r\necho ran > \"" + markerFile + "\"\r\necho " + versionOut + "\r\n"
		if err := os.WriteFile(binPath, []byte(body), 0o755); err != nil {
			t.Fatalf("write fake cmd failed: %v", err)
		}
		return binPath
	}
	binPath := filepath.Join(dir, baseName)
	body := "#!/bin/sh\necho ran > \"" + markerFile + "\"\necho " + versionOut + "\n"
	if err := os.WriteFile(binPath, []byte(body), 0o755); err != nil {
		t.Fatalf("write fake sh failed: %v", err)
	}
	return binPath
}

func TestDetectorPersistsBinaryStatCacheAndInvalidatesOnChange(t *testing.T) {
	tmp := t.TempDir()
	cachePath := filepath.Join(tmp, ".hypernexus", "cli_detector_cache.json")
	marker := filepath.Join(tmp, "invoked.marker")
	t.Setenv("HYPERNEXUS_DETECTOR_CACHE_PATH", cachePath)

	binPath := writeFakeCLIBinary(t, tmp, "fake-cli", marker, "v1.2.3")

	d1 := &Detector{
		timeout: 15 * time.Second,
		ttl:     30 * time.Second,
		definitions: []definition{
			{Type: "fake", Name: "Fake CLI", Command: binPath, VersionArgs: []string{"--version"}, Capabilities: []string{"chat"}},
		},
	}

	tools1, err := d1.DetectAll(context.Background())
	if err != nil {
		t.Fatalf("DetectAll #1 failed: %v", err)
	}
	if len(tools1) != 1 || !tools1[0].Available || tools1[0].Version != "1.2.3" {
		t.Fatalf("unexpected tools1: %#v", tools1)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("expected subprocess to run on cold cache: %v", err)
	}
	if _, err := os.Stat(cachePath); err != nil {
		t.Fatalf("expected persisted cache file at %s: %v", cachePath, err)
	}

	// Remove marker and create a brand-new Detector (simulating kernel restart).
	_ = os.Remove(marker)
	d2 := &Detector{
		timeout: 15 * time.Second,
		ttl:     30 * time.Second,
		definitions: []definition{
			{Type: "fake", Name: "Fake CLI", Command: binPath, VersionArgs: []string{"--version"}, Capabilities: []string{"chat"}},
		},
	}
	tools2, err := d2.DetectAll(context.Background())
	if err != nil {
		t.Fatalf("DetectAll #2 failed: %v", err)
	}
	if len(tools2) != 1 || !tools2[0].Available || tools2[0].Version != "1.2.3" {
		t.Fatalf("expected cached version 1.2.3 on restart, got %#v", tools2)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("expected zero subprocess invocations on stat-cache hit, but marker exists")
	}

	// Mutate binary size + mtime -> stat fingerprint changes -> re-probes v2.4.0.
	time.Sleep(15 * time.Millisecond)
	_ = writeFakeCLIBinary(t, tmp, "fake-cli", marker, "v2.4.0-extra")
	future := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(binPath, future, future)

	d3 := &Detector{
		timeout: 15 * time.Second,
		ttl:     30 * time.Second,
		definitions: []definition{
			{Type: "fake", Name: "Fake CLI", Command: binPath, VersionArgs: []string{"--version"}, Capabilities: []string{"chat"}},
		},
	}
	tools3, err := d3.DetectAll(context.Background())
	if err != nil {
		t.Fatalf("DetectAll #3 failed: %v", err)
	}
	if len(tools3) != 1 || tools3[0].Version != "2.4.0" {
		t.Fatalf("expected invalidated binary to re-probe 2.4.0, got %#v", tools3)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("expected subprocess re-probe after binary mtime/size change: %v", err)
	}
}

func TestDetectorZeroTTLBypassesDiskCache(t *testing.T) {
	tmp := t.TempDir()
	cachePath := filepath.Join(tmp, ".hypernexus", "cli_detector_cache.json")
	marker := filepath.Join(tmp, "invoked.marker")
	t.Setenv("HYPERNEXUS_DETECTOR_CACHE_PATH", cachePath)

	binPath := writeFakeCLIBinary(t, tmp, "zero-ttl-cli", marker, "v9.8.7")
	d := &Detector{
		timeout: 15 * time.Second,
		ttl:     0,
		definitions: []definition{
			{Type: "zero", Name: "Zero TTL CLI", Command: binPath, VersionArgs: []string{"--version"}},
		},
	}
	tools, err := d.DetectAll(context.Background())
	if err != nil || len(tools) != 1 || tools[0].Version != "9.8.7" {
		t.Fatalf("unexpected DetectAll result: %#v, err=%v", tools, err)
	}
	if _, err := os.Stat(cachePath); !os.IsNotExist(err) {
		t.Fatalf("expected ttl=0 detector not to write disk cache, but found %s", cachePath)
	}
}
