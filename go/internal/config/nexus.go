package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	NexusStateDirectory       = ".nexus"
	LegacyNexusStateDirectory = ".torment" + "nexus"
)

// NexusEnv reads the neutral setting, with a fallback for existing launchers.
func NexusEnv(key string) string {
	if value := os.Getenv("NEXUS_" + key); value != "" {
		return value
	}
	return os.Getenv("TORMENT" + "NEXUS_" + key)
}

// NexusStateDir selects the existing state directory or the neutral path for a new workspace.
func NexusStateDir(root string) string {
	preferred := filepath.Join(root, NexusStateDirectory)
	if _, err := os.Stat(preferred); !errors.Is(err, fs.ErrNotExist) {
		return preferred
	}
	legacy := filepath.Join(root, LegacyNexusStateDirectory)
	if info, err := os.Stat(legacy); err == nil && info.IsDir() {
		return legacy
	}
	return preferred
}
