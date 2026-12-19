package lockfile

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// ErrAlreadyRunning is returned (wrapped in *AlreadyRunningError) by Acquire
// when a live process already holds the lock.
var ErrAlreadyRunning = errors.New("lockfile: another instance is already running")

// AlreadyRunningError is the typed error Acquire returns when the lock is
// held by a live instance. Holder is the record read from the existing lock
// file, so callers can report who holds it. It matches ErrAlreadyRunning via
// errors.Is.
type AlreadyRunningError struct {
	Holder Record
}

func (e *AlreadyRunningError) Error() string {
	return fmt.Sprintf("%s (pid %d, %s:%d, started %s)", ErrAlreadyRunning, e.Holder.PID, e.Holder.Host, e.Holder.Port, e.Holder.StartedAt)
}

func (e *AlreadyRunningError) Is(target error) bool {
	return target == ErrAlreadyRunning
}

// Handle is a held lock returned by Acquire. The lock file stays open for the
// life of the Handle; Release closes it and removes the file.
type Handle struct {
	path string
	file *os.File

	mu       sync.Mutex
	released bool
}

// Release closes the lock file handle and removes the lock file. It is safe
// to call more than once; only the first call has an effect.
func (h *Handle) Release() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.released {
		return
	}
	h.released = true
	if h.file != nil {
		_ = h.file.Close()
	}
	_ = os.Remove(h.path)
}

// dialAlive reports whether host:port accepts a TCP connection within the
// given timeout. It uses a direct dial (no proxy) — Go's http.Client routes
// localhost through system proxies on Windows, which would false-negative
// the probe.
func dialAlive(host string, port int, timeout time.Duration) bool {
	if host == "" || port <= 0 {
		return false
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, fmt.Sprint(port)), timeout)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// HolderAlive reports whether the process described by rec is still serving:
// either its recorded host:port accepts a TCP connection (750ms timeout), or
// its recorded PID is a currently-running process. Read-only: it never takes,
// creates, or removes the lock, so MCP stdio sessions can use it freely.
func HolderAlive(rec Record) bool {
	if dialAlive(rec.Host, rec.Port, 750*time.Millisecond) {
		return true
	}
	if rec.PID > 0 && pidAlive(rec.PID) {
		return true
	}
	return false
}

// readHolder reads the holder record from an existing lock file. A racing
// Acquire creates the file (O_EXCL) a moment before it writes the record, so
// a read that fails or yields an empty record is retried briefly before the
// caller treats the file as anything other than mid-creation.
func readHolder(lockPath string) (Record, error) {
	var rec Record
	var err error
	for i := 0; i < 10; i++ {
		rec, err = Read(lockPath)
		if err == nil && (rec.PID > 0 || rec.Port > 0) {
			return rec, nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		return Record{}, err
	}
	return rec, nil
}

// Acquire atomically takes the single-instance lock at lockPath and records
// rec in it.
//
// The lock file is created with O_CREATE|O_EXCL, so exactly one of any number
// of racing callers wins creation. If the file already exists, the holder is
// checked for aliveness (see HolderAlive): a live holder yields
// *AlreadyRunningError (matching ErrAlreadyRunning) carrying the holder's
// record. A dead holder is stale — the file is removed and the atomic create
// retried exactly once; if that retry also collides, someone else won the
// race and ErrAlreadyRunning is returned.
//
// On success the returned Handle keeps the lock file open for the process
// lifetime; the caller must defer Handle.Release().
func Acquire(lockPath string, rec Record) (*Handle, error) {
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o755); err != nil {
		return nil, err
	}

	payload, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return nil, err
	}

	for attempt := 0; attempt < 2; attempt++ {
		f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			if _, werr := f.Write(payload); werr != nil {
				_ = f.Close()
				_ = os.Remove(lockPath)
				return nil, werr
			}
			return &Handle{path: lockPath, file: f}, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, err
		}

		// The file exists: find out who holds it.
		holder, rerr := readHolder(lockPath)
		if rerr != nil {
			// Unreadable even after retries: another acquirer created the
			// file but has not finished writing (or the file is corrupt).
			// Conservatively treat it as held — exactly one acquirer may
			// proceed, and it is not us.
			return nil, &AlreadyRunningError{Holder: holder}
		}
		if HolderAlive(holder) {
			return nil, &AlreadyRunningError{Holder: holder}
		}
		if attempt == 1 {
			// We already reclaimed one stale lock and collided again:
			// someone else won the race. That is the correct outcome.
			return nil, &AlreadyRunningError{Holder: holder}
		}
		// Stale lock (crashed/killed holder): remove it and retry the
		// atomic create once.
		if rerr := os.Remove(lockPath); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
			return nil, rerr
		}
	}

	// Unreachable in practice (the loop returns on every path), but the
	// compiler cannot prove it.
	return nil, &AlreadyRunningError{}
}
