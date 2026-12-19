package lockfile

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// closedPort returns a TCP port on 127.0.0.1 that is guaranteed closed at the
// moment it is returned (it was just listened on and released).
func closedPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if err := ln.Close(); err != nil {
		t.Fatalf("close listener: %v", err)
	}
	return port
}

func testRecord(pid, port int) Record {
	return Record{
		Host:      "127.0.0.1",
		Port:      port,
		PID:       pid,
		Version:   "test",
		StartedAt: time.Now().UTC().Format(time.RFC3339),
	}
}

func TestAcquireFirstWinsSecondFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	port := closedPort(t)

	first, err := Acquire(path, testRecord(os.Getpid(), port))
	if err != nil {
		t.Fatalf("first Acquire: %v", err)
	}
	defer first.Release()

	// The holder record names the current (live) test process, so a second
	// Acquire must be refused with ErrAlreadyRunning even though the port
	// is closed — PID aliveness is enough.
	second, err := Acquire(path, testRecord(os.Getpid()+100000, port))
	if err == nil {
		second.Release()
		t.Fatal("second Acquire succeeded, want ErrAlreadyRunning")
	}
	if !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("second Acquire error = %v, want ErrAlreadyRunning", err)
	}
	var are *AlreadyRunningError
	if !errors.As(err, &are) {
		t.Fatalf("second Acquire error type = %T, want *AlreadyRunningError", err)
	}
	if are.Holder.PID != os.Getpid() {
		t.Fatalf("holder PID = %d, want current test process %d", are.Holder.PID, os.Getpid())
	}
}

func TestAcquireStaleReclaim(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	port := closedPort(t)

	// A lock left behind by a crashed serve: dead PID, closed port.
	if err := Write(path, testRecord(999999, port)); err != nil {
		t.Fatalf("Write stale lock: %v", err)
	}

	h, err := Acquire(path, testRecord(os.Getpid(), port))
	if err != nil {
		t.Fatalf("Acquire over stale lock: %v", err)
	}
	defer h.Release()

	rec, err := Read(path)
	if err != nil {
		t.Fatalf("Read reclaimed lock: %v", err)
	}
	if rec.PID != os.Getpid() {
		t.Fatalf("reclaimed lock PID = %d, want %d", rec.PID, os.Getpid())
	}
}

func TestAcquireRaceExactlyOneWinner(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	port := closedPort(t)

	const racers = 8
	start := make(chan struct{})
	results := make(chan error, racers)
	handles := make(chan *Handle, racers)
	var wg sync.WaitGroup
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			h, err := Acquire(path, testRecord(os.Getpid(), port))
			if err == nil {
				handles <- h
			}
			results <- err
		}(i)
	}
	close(start)
	wg.Wait()
	close(results)
	close(handles)

	successes := 0
	for err := range results {
		if err == nil {
			successes++
		} else if !errors.Is(err, ErrAlreadyRunning) {
			t.Errorf("racer error = %v, want nil or ErrAlreadyRunning", err)
		}
	}
	if successes != 1 {
		t.Fatalf("successes = %d, want exactly 1", successes)
	}
	for h := range handles {
		h.Release()
	}
}

func TestReleaseRemovesAndReacquire(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	port := closedPort(t)

	h, err := Acquire(path, testRecord(os.Getpid(), port))
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("lock file missing after Acquire: %v", err)
	}

	h.Release()
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("lock file still present after Release (stat err = %v)", err)
	}

	// Release is idempotent.
	h.Release()

	h2, err := Acquire(path, testRecord(os.Getpid(), port))
	if err != nil {
		t.Fatalf("Acquire after Release: %v", err)
	}
	h2.Release()
}

func TestHolderAlive(t *testing.T) {
	port := closedPort(t)

	if !HolderAlive(testRecord(os.Getpid(), port)) {
		t.Error("HolderAlive(current PID, closed port) = false, want true")
	}
	if HolderAlive(testRecord(999999, port)) {
		t.Error("HolderAlive(dead PID, closed port) = true, want false")
	}
	if HolderAlive(Record{}) {
		t.Error("HolderAlive(empty record) = true, want false")
	}

	// A live listener makes the holder alive by dial even with a dead PID.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	livePort := ln.Addr().(*net.TCPAddr).Port
	if !HolderAlive(testRecord(999999, livePort)) {
		t.Error("HolderAlive(dead PID, live port) = false, want true (dial)")
	}
}
