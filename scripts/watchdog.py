"""
TormentNexus Watchdog
=====================
Ensures all workers are always running. If any process dies, restarts it.
Checks every 60 seconds. Runs in the background.

Monitored workers:
  - swarm_v7.py (5 workers, freellm-only code generation)
  - bobbybookmarks_sync.py (hourly bookmark sync)
  - trends_analyzer.py (6-hour trend analysis)
"""

import subprocess
import sys
import time
import signal
import os
import json
from datetime import datetime
from pathlib import Path

WORKSPACE = Path(__file__).resolve().parent
LOG_PATH = WORKSPACE / "data" / "watchdog.log"
CHECK_INTERVAL = 60  # seconds between health checks

WORKERS = {
    "swarm": {
        "script": "swarm_v7.py",
        "args": ["--forever"],
        "log": "data/swarm_watchdog.log",
        "type": "python",
        "critical": True,
        "pid_file": "data/swarm.pid",
    },
    # Core TormentNexus services (checked by port)
    "freellm_proxy": {
        "binary": "freellm.exe",
        "port": 4000,
        "type": "port",
        "critical": True,
        "cmd": ["../freellm/freellm.exe"],
        "log": "data/freellm_proxy_watchdog.log",
    },
    "go_sidecar": {
        "binary": "tormentnexus.exe",
        "port": 7778,
        "type": "port",
        "critical": True,
        "cmd": ["cmd.exe", "/c", "start.bat"],
        "log": "data/go_sidecar_watchdog.log",
    },


    "dashboard": {
        "binary": "node.exe",
        "port": 7779,
        "type": "port",
        "critical": True,
        "cmd": ["cmd.exe", "/c", "start.bat"],
        "log": "data/dashboard_watchdog.log",
    },
    "lm_studio": {
        "binary": "lm-studio.exe",
        "port": 1234,
        "type": "port",
        "critical": False,
    },
    "go_sidecar_old": {
        "binary": "tormentnexus.exe",
        "port": 8080,
        "type": "port",
        "critical": False,
    },
}


# Alert thresholds
MAX_RESTARTS_PER_HOUR = 5
restart_counts: Dict[str, list] = {name: [] for name in SERVICES}
FAILS_BEFORE_RESTART = 3  # consecutive unhealthy checks before the (destructive) restart
fail_streaks: Dict[str, int] = {name: 0 for name in SERVICES}

# Local override: the SERVICES table above is the Hetzner/production shape
# (systemd units, /var/log paths). Dev boxes and other hosts can replace it
# wholesale with scripts/watchdog.local.json (same schema as SERVICES).
_local_cfg = Path(__file__).resolve().parent / "watchdog.local.json"
if _local_cfg.exists():
    try:
        SERVICES = json.loads(_local_cfg.read_text(encoding="utf-8"))
        restart_counts.update({name: [] for name in SERVICES})
    except Exception as _e:
        print(f"watchdog.local.json ignored: {_e}")


class WatchdogLogger:
    """Thread-safe logger with rotation."""

    def __init__(self, log_path: Path):
        self.log_path = log_path
        self.log_path.parent.mkdir(parents=True, exist_ok=True)
        self._rotate_if_needed()

    def _rotate_if_needed(self):
        """Rotate log if larger than 10MB."""
        if self.log_path.exists() and self.log_path.stat().st_size > 10 * 1024 * 1024:
            rotated = self.log_path.with_suffix(
                f".{datetime.now().strftime('%Y%m%d_%H%M%S')}.log"
            )
            self.log_path.rename(rotated)
            # Clean old logs (keep last 5)
            logs = sorted(self.log_path.parent.glob("watchdog.*.log"))
            for old_log in logs[:-5]:
                old_log.unlink()

    def log(self, level: str, msg: str):
        ts = datetime.now().strftime("%Y-%m-%d %H:%M:%S")
        line = f"[{ts}][{level}] {msg}"
        try:
            with open(self.log_path, "a", encoding="utf-8") as f:
                f.write(line + "\n")
        except Exception:
            print(line, file=sys.stderr)

    def info(self, msg: str):
        self.log("INFO", msg)

    def warn(self, msg: str):
        self.log("WARN", msg)

    def error(self, msg: str):
        self.log("ERROR", msg)


logger = WatchdogLogger(LOG_PATH)


def check_port(port: int) -> bool:
    """Check if a port is listening (cross-platform)."""
    try:
        result = subprocess.run(
            ["ss", "-tlnp"],
            capture_output=True,
            text=True,
            timeout=5,
        )
        return f":{port} " in result.stdout
    except Exception:
        pass
    # Windows: ss does not exist. Use netstat (always present).
    try:
        result = subprocess.run(
            ["netstat", "-ano", "-p", "TCP"],
            capture_output=True,
            text=True,
            timeout=10,
        )
        for line in result.stdout.splitlines():
            if f":{port} " in line and "LISTENING" in line:
                return True
    except Exception:
        pass
    return False


def check_systemd_unit(unit: str) -> bool:
    """Check if a systemd unit is active."""
    try:
        result = subprocess.run(
            ["systemctl", "is-active", unit],
            capture_output=True,
            text=True,
            timeout=5,
        )
        return result.stdout.strip() == "active"
    except Exception:
        return False


def check_health_url(url: str) -> bool:
    """Check if a health endpoint responds."""
    try:
        result = subprocess.run(
            ["curl", "-s", "-o", "/dev/null", "-w", "%{http_code}", url],
            capture_output=True,
            text=True,
            timeout=10,
        )
        code = result.stdout.strip()
        return code in ("200", "301", "302", "307")
    except Exception:
        return False


def get_service_status(name: str, config: Dict[str, Any]) -> Dict[str, Any]:
    """Get detailed status of a service."""
    status = {
        "name": name,
        "healthy": False,
        "port_open": False,
        "systemd_active": False,
        "health_ok": False,
        "pid": None,
    }

    # Check port
    if "port" in config:
        status["port_open"] = check_port(config["port"])

    # Check systemd
    if config.get("type") == "systemd" and "unit" in config:
        status["systemd_active"] = check_systemd_unit(config["unit"])
        # Get PID
        try:
            result = subprocess.run(
                ["netstat", "-ano"],
                capture_output=True,
                text=True,
                timeout=10,
                creationflags=subprocess.CREATE_NO_WINDOW,
            )
            for line in result.stdout.split("\n"):
                if f":{config['port']} " in line and "LISTENING" in line:
                    pid = line.strip().split()[-1]
                    if pid.isdigit():
                        return [int(pid)]
            return []
        except Exception:
            return []
    else:
        # FIRST: Check PID file — it's the authoritative source
        pid_file = config.get("pid_file")
        if pid_file:
            pid_path = WORKSPACE / pid_file
            if pid_path.exists():
                try:
                    stored_pid = int(pid_path.read_text().strip())
                    # Verify the process is actually running and matches our script
                    check = subprocess.run(
                        ["tasklist", "/FI", f"PID eq {stored_pid}", "/FO", "CSV", "/NH"],
                        capture_output=True, text=True, timeout=5,
                        creationflags=subprocess.CREATE_NO_WINDOW,
                    )
                    if str(stored_pid) in check.stdout:
                        return [stored_pid]
                except (ValueError, OSError):
                    pass
                # Stale PID file — remove it
                pid_path.unlink(missing_ok=True)

        # SECOND: Scan running processes, kill ALL duplicates, return the first
        script_name = config["script"]
        try:
            result = subprocess.run(
                [
                    "wmic",
                    "process",
                    "where",
                    'name="pythonw.exe" or name="python.exe"',
                    "get",
                    "ProcessId,CommandLine",
                    "/format:csv",
                ],
                capture_output=True,
                text=True,
                timeout=10,
                creationflags=subprocess.CREATE_NO_WINDOW,
            )
            pids = []
            for line in result.stdout.split("\n"):
                if script_name in line and "python" in line.lower():
                    parts = line.strip().split(",")
                    for part in parts:
                        if part.strip().isdigit():
                            pids.append(int(part.strip()))
                            break
            # Kill all but the first PID to prevent duplicates
            if len(pids) > 1:
                for extra in pids[1:]:
                    try:
                        subprocess.run(["taskkill", "/F", "/PID", str(extra)], capture_output=True, timeout=5, creationflags=subprocess.CREATE_NO_WINDOW)
                        log(f"{name}: killed zombie PID {extra}")
                    except Exception:
                        pass
                return [pids[0]]
            return pids
        except Exception:
            return []


def free_port(port: int) -> None:
    """Kill whatever LISTENS on the port. A wedged instance that accepts
    connections but never answers HTTP keeps the port bound; restarting
    without freeing it produces EADDRINUSE forever and the service stays
    half-dead (verified 2026-12-03: dashboard wedged, restarts failed with
    EADDRINUSE, watchdog kept seeing the port open)."""
    try:
        if os.name == "nt":
            subprocess.run(
                [
                    "powershell",
                    "-NoProfile",
                    "-Command",
                    f"Get-NetTCPConnection -LocalPort {port} -State Listen -ErrorAction SilentlyContinue | ForEach-Object {{ Stop-Process -Id /c/Users/hyper/workspace/HyperNexus.OwningProcess -Force -ErrorAction SilentlyContinue }}",
                ],
                capture_output=True,
                timeout=20,
            )
        else:
            subprocess.run(["fuser", "-k", f"{port}/tcp"], capture_output=True, timeout=10)
        time.sleep(1)
    except Exception as e:
        logger.warn(f"free_port({port}): {e}")


def restart_service(name: str, config: Dict[str, Any]) -> bool:
    """Restart a service. Returns True if restart was attempted."""
    now = time.time()

    # Check restart rate limiting
    restart_counts[name] = [t for t in restart_counts[name] if now - t < 3600]
    if len(restart_counts[name]) >= MAX_RESTARTS_PER_HOUR:
        logger.error(
            f"{name}: Too many restarts ({len(restart_counts[name])}/hour). Skipping."
        )
        return False

    logger.warn(f"{name}: Restarting...")

    # Free the port first: wedged holders cause EADDRINUSE on the new instance.
    if "port" in config:
        free_port(config["port"])
    restart_counts[name].append(now)

    try:
        cmd = [sys.executable, "-u", str(script_path)] + config["args"]
        logfile = open(log_path, "a", buffering=1)

        proc = subprocess.Popen(
            cmd,
            stdout=logfile,
            stderr=subprocess.STDOUT,
            cwd=str(WORKSPACE),
            creationflags=subprocess.CREATE_NO_WINDOW
            | subprocess.CREATE_NEW_PROCESS_GROUP
            | subprocess.DETACHED_PROCESS,
        )

        log(f"Started {name} (PID {proc.pid})")

        # Write PID file if configured
        pid_file = config.get("pid_file")
        if pid_file:
            pid_path = WORKSPACE / pid_file
            with open(pid_path, "w") as f:
                f.write(str(proc.pid))

        return proc.pid
    except Exception as e:
        log(f"Failed to start {name}: {e}")
        return None


def check_and_repair():
    """Check all workers and restart any that died."""
    all_ok = True

    for name, config in WORKERS.items():
        pids = find_process(name, config)


def check_all_services():
    """Check all services and restart if needed."""
    results = {}
    issues = []

    for name, config in SERVICES.items():
        status = get_service_status(name, config)
        results[name] = status

        if status["healthy"]:
            fail_streaks[name] = 0
        if not status["healthy"]:
            issues.append(name)
            logger.warn(
                f"{name}: UNHEALTHY - port={status['port_open']}, systemd={status['systemd_active']}, health={status['health_ok']}"
            )

            if config.get("critical", False):
                fail_streaks[name] = fail_streaks.get(name, 0) + 1
                if fail_streaks[name] < FAILS_BEFORE_RESTART:
                    logger.warn(f"{name}: unhealthy ({fail_streaks[name]}/{FAILS_BEFORE_RESTART} before restart)")
                    continue
                success = restart_service(name, config)
                if not success:
                    send_alert(
                        f"Critical service {name} is down and restart failed!",
                        critical=True,
        if pids:
            # If more than one, kill duplicates — keep the first one
            if len(pids) > 1:
                for extra in pids[1:]:
                    try:
                        subprocess.run(["taskkill", "/F", "/PID", str(extra)], capture_output=True, timeout=5, creationflags=subprocess.CREATE_NO_WINDOW)
                        log(f"{name}: killed duplicate PID {extra}", "WARN")
                    except Exception:
                        pass
            log(f"{name}: OK (PID {pids[0]})")
        else:
            log(f"{name}: DOWN — restarting...")
            all_ok = False
            if config.get("type") == "port":
                if "cmd" in config:
                    try:
                        cmd = config["cmd"]
                        log_path = str(WORKSPACE / config.get("log", "data/port_service.log"))
                        logfile = open(log_path, "a", buffering=1)
                        proc = subprocess.Popen(
                            cmd,
                            stdout=logfile,
                            stderr=subprocess.STDOUT,
                            cwd=str(WORKSPACE),
                            creationflags=subprocess.CREATE_NO_WINDOW
                            | subprocess.CREATE_NEW_PROCESS_GROUP
                            | subprocess.DETACHED_PROCESS,
                        )
                        log(f"{name}: started successfully via watchdog (PID {proc.pid})")
                    except Exception as e:
                        log(f"{name}: FAILED to start port-based service: {e}")
                else:
                    log(
                        f"{name} is a port-based service — cannot auto-restart. Check manually."
                    )
            else:
                pid = start_worker(name, config)
                if pid:
                    log(f"{name}: restarted successfully (PID {pid})")
                else:
                    log(f"{name}: FAILED to restart")

    return all_ok


def acquire_single_instance_lock() -> None:
    """Two watchdogs double-start services (EADDRINUSE races) and fight over
    kill decisions. One instance only."""
    lock = Path(__file__).resolve().parent / ".watchdog.pid"
    if lock.exists():
        try:
            old = int(lock.read_text().strip())
            # If the pid is alive AND is a watchdog, exit. Cross-platform probe.
            if os.name == "nt":
                r = subprocess.run(["tasklist", "/FI", f"PID eq {old}"], capture_output=True, text=True, timeout=10)
                alive = str(old) in r.stdout
            else:
                alive = os.path.exists(f"/proc/{old}")
            if alive:
                print(f"watchdog already running (pid {old}); exiting")
                raise SystemExit(0)
        except SystemExit:
            raise
        except Exception:
            pass
    lock.write_text(str(os.getpid()))

def main() -> None:
    acquire_single_instance_lock()
    """Main watchdog loop."""
    signal.signal(signal.SIGTERM, cleanup)
    signal.signal(signal.SIGINT, cleanup)
def main():
    log("=" * 60)
    log("TORMENTNEXUS WATCHDOG STARTED")
    log(f"Monitoring {len(WORKERS)} workers")
    log(f"Check interval: {CHECK_INTERVAL}s")
    log("=" * 60)

    # Initial startup: start all workers
    for name, config in WORKERS.items():
        pids = find_process(name, config)
        if not pids:
            if config.get("type") == "port" and "cmd" in config:
                log(f"Starting port service {name} for first time...")
                try:
                    cmd = config["cmd"]
                    log_path = str(WORKSPACE / config.get("log", "data/port_service.log"))
                    logfile = open(log_path, "a", buffering=1)
                    proc = subprocess.Popen(
                        cmd,
                        stdout=logfile,
                        stderr=subprocess.STDOUT,
                        cwd=str(WORKSPACE),
                        creationflags=subprocess.CREATE_NO_WINDOW
                        | subprocess.CREATE_NEW_PROCESS_GROUP
                        | subprocess.DETACHED_PROCESS,
                    )
                    log(f"{name}: started successfully via startup (PID {proc.pid})")
                except Exception as e:
                    log(f"{name}: FAILED to start port-based service on startup: {e}")
            elif config.get("type") == "port":
                log(f"{name}: port {config['port']} not listening — check manually")
            else:
                log(f"Starting script {name} for first time...")
                start_worker(name, config)
        else:
            log(f"{name} already running (PID {'/'.join(str(p) for p in pids)})")

    cycles = 0
    while True:
        cycles += 1

        log(f"--- Health check #{cycles} ---")
        all_ok = check_and_repair()

        if all_ok:
            log("All workers healthy")
        else:
            log("Some workers were repaired")

        # Rotate log every 1000 checks (~16.6 hours)
        if cycles % 1000 == 0:
            log(f"Watchdog running for {cycles * CHECK_INTERVAL / 3600:.1f} hours")
            log(f"Last check: {datetime.now().isoformat()}")

        time.sleep(CHECK_INTERVAL)


if __name__ == "__main__":
    main()
