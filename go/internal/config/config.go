package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type Config struct {
	Host          string
	Port          int
	ConfigDir     string
	MainConfigDir string
	WorkspaceRoot string
}

func Default() Config {
	return Config{
		Host:          "127.0.0.1",
		Port:          7778,
		ConfigDir:     DefaultConfigDir(),
		MainConfigDir: DefaultMainConfigDir(),
		WorkspaceRoot: DefaultWorkspaceRoot(),
	}
}

// userHomeDir resolves the user's home directory, guarding against a known
// Windows failure mode: when the kernel is launched under a service/agent
// account whose USERPROFILE points at C:\Windows\System32, os.UserHomeDir
// silently returns that path and every subsequent mkdir fails with
// "Access is denied". We detect system directories and fall back to a
// writable location instead.
func userHomeDir() (string, error) {
	home, err := os.UserHomeDir()
	if err == nil && home != "" && !isSystemDir(home) {
		return home, nil
	}

	// Windows fallbacks, most-authoritative first.
	if runtime.GOOS == "windows" {
		if v := os.Getenv("USERPROFILE"); v != "" && !isSystemDir(v) {
			return v, nil
		}
		if drive := os.Getenv("HOMEDRIVE"); drive != "" {
			if p := os.Getenv("HOMEPATH"); p != "" {
				joined := filepath.Join(drive, p)
				if !isSystemDir(joined) {
					return joined, nil
				}
			}
		}
		if v := os.Getenv("LOCALAPPDATA"); v != "" && !isSystemDir(v) {
			return v, nil
		}
		if v := os.Getenv("APPDATA"); v != "" && !isSystemDir(v) {
			return v, nil
		}
	}

	if home != "" {
		return home, nil
	}
	return "", err
}

// isSystemDir reports whether dir is (or lives inside) a Windows system
// directory where HyperNexus must never persist state.
func isSystemDir(dir string) bool {
	cleaned := strings.ToLower(filepath.Clean(dir))
	if cleaned == "" {
		return false
	}
	base := strings.ToLower(filepath.Base(dir))
	if base == "system32" || base == "syswow64" || base == "windows" {
		return true
	}
	if root := strings.ToLower(os.Getenv("SystemRoot")); root != "" {
		root = filepath.Clean(root)
		if cleaned == root || strings.HasPrefix(cleaned, root+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func DefaultConfigDir() string {
	// Check new env var first, then old one for backward compat
	if configured := os.Getenv("HYPERNEXUS_CONFIG_DIR"); configured != "" {
		return configured
	}
	if configured := os.Getenv("HYPERNEXUS_GO_CONFIG_DIR"); configured != "" {
		return configured
	}

	homeDir, err := userHomeDir()
	if err != nil {
		return ".hypernexus"
	}

	// Migrate from old .hypernexus-go if it exists
	oldDir := filepath.Join(homeDir, ".hypernexus-go")
	newDir := filepath.Join(homeDir, ".hypernexus")
	if oldInfo, oldErr := os.Stat(oldDir); oldErr == nil && oldInfo.IsDir() {
		if newInfo, newErr := os.Stat(newDir); newErr != nil || !newInfo.IsDir() {
			// Old dir exists, new doesn't — migrate
			if err := os.Rename(oldDir, newDir); err == nil {
				fmt.Printf("[Config] Migrated %s → %s\n", oldDir, newDir)
				return newDir
			}
			// Rename failed, try copying
			fmt.Printf("[Config] Migration rename failed: %v, using old dir\n", err)
			return oldDir
		}
	}

	return newDir
}

func DefaultMainConfigDir() string {
	if configured := os.Getenv("HYPERNEXUS_MAIN_CONFIG_DIR"); configured != "" {
		return configured
	}

	// Fallback to legacy env var for backward compatibility
	if legacy := os.Getenv("HYPERNEXUS_CONFIG_DIR"); legacy != "" {
		return legacy
	}

	homeDir, err := userHomeDir()
	if err != nil {
		return ".hypernexus"
	}

	return filepath.Join(homeDir, ".hypernexus")
}

func DefaultWorkspaceRoot() string {
	configured := os.Getenv("HYPERNEXUS_WORKSPACE_ROOT")
	if configured == "" {
		// Backward-compat: some installs (older MiMoCode configs) set the legacy name.
		configured = os.Getenv("TORMENTNEXUS_WORKSPACE_ROOT")
	}
	if configured != "" {
		return configured
	}

	workingDir, err := os.Getwd()
	if err != nil {
		return "."
	}

	return workingDir
}

func (c Config) BaseURL() string {
	return fmt.Sprintf("http://%s:%d", browserHost(c.Host), c.Port)
}

func (c Config) LockPath() string {
	return filepath.Join(c.ConfigDir, "lock")
}

func (c Config) MainLockPath() string {
	return filepath.Join(c.MainConfigDir, "lock")
}

func (c Config) ImportedInstructionsPath() string {
	return filepath.Join(c.WorkspaceRoot, ".hypernexus", "imported_sessions", "docs", "auto-imported-agent-instructions.md")
}

// AccountDBPath returns the path to the accounts SQLite database.
func (c Config) AccountDBPath() string {
	return filepath.Join(c.ConfigDir, "accounts.db")
}

func browserHost(host string) string {
	switch host {
	case "", "0.0.0.0", "::", "[::]":
		return "127.0.0.1"
	default:
		return host
	}
}
