package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/pprof"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"time"

	"gitlab.com/HyperNexusLLC/HyperNexus/foundation/adapters"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/buildinfo"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/config"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/controlplane"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/httpapi"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/license"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/lockfile"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/protocol"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/sessionimport"
	"path/filepath"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

// installCrashCapture redirects the runtime's crash output (unrecoverable
// fatals like "concurrent map iteration and map write", unrecovered panics,
// out-of-memory) to <workspace>/.hypernexus/kernel-crash.log. Without this the
// fatal text is lost to whichever parent spawned us, and every crash is
// undiagnosable. The path is ABSOLUTE: crash attribution must not scatter with
// whatever cwd a watchdog or sibling agent happened to use (it once landed in
// bin/ and looked like a missing crash log).
// resolveWorkspaceRoot locates the workspace root for crash-log placement.
// Order: explicit env override, marker walk up from CWD, marker walk up from
// the EXECUTABLE's directory. It deliberately does NOT fall back to "whatever
// CWD happens to be": the 2026-12-06 watchdog bug left the kernel's CWD at
// C:\WINDOWS\system32 and the old fallback cheerfully created .hypernexus\ in
// system32 and registered crash fatals there. Returns "" when no workspace is
// found — callers must degrade LOUDLY rather than write to an arbitrary dir.
func resolveWorkspaceRoot(envRoot, cwd, exeDir string, maxClimb int) string {
	if root := strings.TrimSpace(envRoot); root != "" {
		return root
	}
	for _, start := range []string{cwd, exeDir} {
		if root := walkForWorkspaceMarkers(start, maxClimb); root != "" {
			return root
		}
	}
	return ""
}

// walkForWorkspaceMarkers climbs up to 8 parents looking for workspace
// markers (.hypernexus dir, or a VERSION file — the two canonical roots of
// this repo). Returns "" when nothing matches.
func walkForWorkspaceMarkers(start string, maxClimb int) string {
	if start == "" {
		return ""
	}
	dir := start
	for i := 0; i < maxClimb; i++ {
		if _, err := os.Stat(filepath.Join(dir, ".hypernexus")); err == nil {
			return dir
		}
		if _, err := os.Stat(filepath.Join(dir, "VERSION")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
	return ""
}

func installCrashCapture() {
	exeDir := ""
	if exe, err := os.Executable(); err == nil {
		exeDir = filepath.Dir(exe)
	}
	cwd := ""
	if d, err := os.Getwd(); err == nil {
		cwd = d
	}
	root := resolveWorkspaceRoot(os.Getenv("HYPERNEXUS_WORKSPACE_ROOT"), cwd, exeDir, 8)
	if root == "" {
		// Loud degradation: silently skipping would leave crashes unrecorded
		// with no clue why; silently writing to CWD is how .hypernexus ended
		// up in system32. Neither is acceptable.
		fmt.Fprintln(os.Stderr, "[CrashCapture] DISABLED: no workspace root found from HYPERNEXUS_WORKSPACE_ROOT, cwd, or executable dir — crash fatals will NOT be recorded")
		return
	}
	dir := filepath.Join(root, ".hypernexus")
	_ = os.MkdirAll(dir, 0o755)
	path := filepath.Join(dir, "kernel-crash.log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	debug.SetCrashOutput(f, debug.CrashOptions{})
	// MCP stdio mode: stdout is JSON-RPC — never write the banner there.
	// The general run() path uses log (stderr), so this is also stderr.
	if len(os.Args) <= 1 || os.Args[1] != "mcp" {
		fmt.Fprintf(os.Stderr, "[CrashCapture] kernel fatals -> %s\n", path)
	}
}

func run(args []string) int {
	installCrashCapture()
	// Check if this is first run - auto-install if needed
	if isFirstRun() {
		log.Printf("First run detected - running installation...")
		cmdInstall(nil)
	}

	command := "serve"
	if len(args) > 0 {
		if strings.HasPrefix(args[0], "hypernexus://") {
			return runDeepLink(args[0])
		}
		switch args[0] {
		case "serve", "version", "start", "stop", "status", "mcp", "register-protocol", "install", "export", "import":
			command = args[0]
			args = args[1:]
		}
	}

	switch command {
	case "version":
		fmt.Println(buildinfo.Version)
		return 0
	case "serve":
		return runServe(args)
	case "start":
		return cmdStart(args)
	case "stop":
		return cmdStop(args)
	case "status":
		return cmdStatus(args)
	case "mcp":
		return cmdMCP(args)
	case "register-protocol":
		return cmdRegisterProtocol(args)
	case "install":
		return cmdInstall(args)
	case "export":
		return runExport(args)
	case "import":
		return runImport(args)
	default:
		log.Printf("unknown command %q", command)
		return 1
	}
}

func cmdRegisterProtocol(args []string) int {
	log.Printf("Registering hypernexus:// protocol handler...")
	if err := protocol.RegisterProtocol(); err != nil {
		log.Printf("[ERROR] failed to register protocol handler: %v", err)
		return 1
	}
	log.Printf("Successfully registered hypernexus:// protocol handler in Windows registry.")
	return 0
}

func cmdInstall(args []string) int {
	log.Printf("Installing HyperNexus...")

	// Get the path to the current executable
	exePath, err := os.Executable()
	if err != nil {
		log.Printf("[ERROR] failed to get executable path: %v", err)
		return 1
	}

	// Resolve any symlinks
	exePath, err = filepath.EvalSymlinks(exePath)
	if err != nil {
		log.Printf("[ERROR] failed to resolve symlinks: %v", err)
		return 1
	}

	// Inject MCP config into Claude Desktop
	log.Printf("Configuring Claude Desktop...")
	if err := adapters.InjectMCPIntoClaudeDesktop(exePath); err != nil {
		log.Printf("[WARN] Could not configure Claude Desktop: %v", err)
	} else {
		log.Printf("✓ Claude Desktop configured with HyperNexus MCP server")
	}

	// Install Claude Desktop extension
	log.Printf("Installing Claude Desktop extension...")
	if err := adapters.InstallClaudeDesktopExtension(); err != nil {
		log.Printf("[WARN] Could not install Claude Desktop extension: %v", err)
	} else {
		log.Printf("✓ Claude Desktop extension installed")
	}

	// Create config directory
	configDir := filepath.Join(os.Getenv("USERPROFILE"), ".hypernexus")
	if _, err := os.Stat(configDir); os.IsNotExist(err) {
		os.MkdirAll(configDir, 0755)
	}

	// Mark as installed
	markInstalled()

	log.Printf("\nInstallation complete!")
	log.Printf("Please restart Claude Desktop to load the HyperNexus MCP server.")
	return 0
}

// isFirstRun checks if this is the first time running HyperNexus
func isFirstRun() bool {
	// Check for .hypernexus directory
	configDir := filepath.Join(os.Getenv("USERPROFILE"), ".hypernexus")
	if _, err := os.Stat(configDir); os.IsNotExist(err) {
		return true
	}

	// Check for installed marker file
	markerFile := filepath.Join(configDir, ".installed")
	if _, err := os.Stat(markerFile); os.IsNotExist(err) {
		return true
	}

	return false
}

// markInstalled creates a marker file to indicate installation is complete
func markInstalled() {
	configDir := filepath.Join(os.Getenv("USERPROFILE"), ".hypernexus")
	os.MkdirAll(configDir, 0755)
	markerFile := filepath.Join(configDir, ".installed")
	os.WriteFile(markerFile, []byte(time.Now().Format(time.RFC3339)), 0644)
}

func runDeepLink(deepLink string) int {
	cfg := config.Default()
	record, err := lockfile.Read(cfg.LockPath())
	if err != nil {
		log.Printf("HyperNexus TN Kernel is not currently running. Please start it using 'hypernexus serve' first.")
		return 1
	}

	targetURL := fmt.Sprintf("http://%s:%d/api/native/protocol/hypernexus", record.Host, record.Port)

	payload, err := json.Marshal(map[string]string{"url": deepLink})
	if err != nil {
		log.Printf("Failed to marshal deep link payload: %v", err)
		return 1
	}

	resp, err := http.Post(targetURL, "application/json", bytes.NewBuffer(payload))
	if err != nil {
		log.Printf("Failed to dispatch deep link to running HyperNexus server: %v", err)
		return 1
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		log.Printf("Server returned error (%d): %s", resp.StatusCode, string(body))
		return 1
	}

	log.Printf("Deep link dispatched successfully: %s", string(body))
	return 0
}

// setConsoleTitle is platform-specific: the Windows implementation (kernel32 /
// user32 syscall) lives in main_windows.go; main_other.go provides a no-op for
// non-Windows so Linux/Darwin builds don't fail on undefined syscall.NewLazyDLL.
// This call site stays identical on every platform.

func runServe(args []string) int {
	cfg := config.Default()

	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.StringVar(&cfg.Host, "host", cfg.Host, "Host to bind the experimental Go cli-orchestrator port to.")
	fs.IntVar(&cfg.Port, "port", cfg.Port, "Port to bind the experimental Go cli-orchestrator port to.")
	fs.StringVar(&cfg.ConfigDir, "config-dir", cfg.ConfigDir, "Config directory for the experimental Go cli-orchestrator port.")
	if err := fs.Parse(args); err != nil {
		log.Printf("failed to parse flags: %v", err)
		return 2
	}

	// Verify offline license if present in workspace root
	licPath := filepath.Join(cfg.WorkspaceRoot, "hypernexus.lic")
	if _, err := os.Stat(licPath); err == nil {
		lic, err := license.VerifyLicense(cfg.WorkspaceRoot)
		if err != nil {
			log.Printf("License validation failed: %v", err)
			return 1
		}
		log.Printf("Licensed to: %s (Seats: %d, Expires: %s)", lic.Holder, lic.Seats, lic.ExpiresAt.Format(time.RFC822))
	} else {
		log.Printf("No hypernexus.lic license file found. Running under free limitations.")
	}

	// Single-instance guard: atomically acquire the config-dir-keyed serve
	// lock BEFORE opening the memory store (httpapi.New below). The old
	// read-check-write sequence was not atomic — two serves launched together
	// (the fleet's MCP tabs auto-spawning at once) both passed the check and
	// both opened the store, and only the port bind sorted them out.
	// lockfile.Acquire creates the lock with O_CREATE|O_EXCL, reclaims it
	// when the recorded holder is dead, and reports a live holder as
	// ErrAlreadyRunning, so exactly one serve ever proceeds past this point.
	record := lockfile.Record{
		Host:      cfg.Host,
		Port:      cfg.Port,
		PID:       os.Getpid(),
		Version:   buildinfo.Version,
		StartedAt: time.Now().UTC().Format(time.RFC3339),
	}
	lockHandle, err := lockfile.Acquire(cfg.LockPath(), record)
	if err != nil {
		if errors.Is(err, lockfile.ErrAlreadyRunning) {
			var holder lockfile.Record
			var are *lockfile.AlreadyRunningError
			if errors.As(err, &are) {
				holder = are.Holder
			}
			log.Printf("Another HyperNexus instance is already running on %s:%d (pid %d, started %s). Refusing to start a second instance. Use /api/shutdown to stop it first.", holder.Host, holder.Port, holder.PID, holder.StartedAt)
			return 0
		}
		log.Printf("failed to acquire lock file: %v", err)
		return 1
	}
	defer lockHandle.Release()

	// Belt-and-braces: we hold the lock, but the configured port may still be
	// bound by a NON-HyperNexus process (which would never write our lock).
	// Our own listener is not up yet, so a successful dial can only be a
	// foreign process — refuse, as before. Use a direct TCP dial (no proxy) —
	// Go's http.Client routes localhost through system proxies on Windows,
	// which would false-negative the probe.
	checkAlive := func(host string, port int) bool {
		addr := net.JoinHostPort(host, fmt.Sprint(port))
		conn, err := net.DialTimeout("tcp", addr, 1500*time.Millisecond)
		if err != nil {
			return false
		}
		_ = conn.Close()
		return true
	}
	if checkAlive(cfg.Host, cfg.Port) {
		log.Printf("Port %s:%d is already in use by a running process (lock was free). Refusing to start.", cfg.Host, cfg.Port)
		return 0
	}

	// Set console window title so it doesn't inherit a stale label
	// (e.g. "pi" from a prior Pi CLI session in the same terminal).
	setConsoleTitle("HyperNexus — " + buildinfo.Version)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	detector := controlplane.NewDetector(1500*time.Millisecond, 30*time.Minute)
	server := httpapi.New(cfg, detector)

	// Pre-warm caches in the background
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, _ = detector.DetectAll(ctx)
	}()
	go func() {
		// Pre-warm import scan cache
		homeDir, _ := os.UserHomeDir()
		if homeDir == "" {
			homeDir = cfg.MainConfigDir
		}
		scanner := sessionimport.NewScanner(cfg.WorkspaceRoot, homeDir, 50)
		results, _ := scanner.ScanValidated()
		server.PreWarmImportCache(results)
	}()

	log.Printf(
		"Experimental Go cli-orchestrator port listening on %s (index: %s/api/index, runtime: %s/api/runtime/status, cli: %s/api/cli/summary, import: %s/api/import/summary, providers: %s/api/providers/routing-summary)",
		cfg.BaseURL(),
		cfg.BaseURL(),
		cfg.BaseURL(),
		cfg.BaseURL(),
		cfg.BaseURL(),
		cfg.BaseURL(),
	)
	// pprof loopback debug listener (added 2026-12-09). WHY: the kernel has a
	// recurring silent CPU+memory runaway (spins ~1.35 cores + grows past 1GB then
	// eventually stalls). The spinning goroutine could not be identified - there was
	// no /debug/pprof endpoint, the CrashCapture log only traps fatals (not spins),
	// and no external dump tool (procdump/dlv) is installed. A dedicated, loopback-only
	// listener on :6060 serves net/http/pprof on its OWN mux (so it can never leak into
	// or disturb the main server's routes). When the kernel next runs hot,
	// GET http://127.0.0.1:6060/debug/pprof/goroutine?debug=2 (and /debug/pprof/profile
	// for a CPU sample) names the exact hot/leaked goroutine. Loopback-bound so profiles
	// are never exposed off-box.
	go func() {
		mux := http.NewServeMux()
		mux.HandleFunc("/debug/pprof/", pprof.Index)
		mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
		mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
		mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
		mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
		log.Printf("[pprof] loopback debug listener on http://127.0.0.1:6060/debug/pprof/")
		if err := http.ListenAndServe("127.0.0.1:6060", mux); err != nil {
			log.Printf("[pprof] debug listener stopped: %v", err)
		}
	}()
	server.PreWarmCaches()
	if err := server.ListenAndServe(ctx); err != nil {
		log.Printf("server failed: %v", err)
		return 1
	}

	return 0
}
