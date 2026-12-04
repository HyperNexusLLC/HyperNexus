package cache

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestCachedSingleflightsConcurrentMisses pins the stampede fix: at a TTL
// expiry, concurrent Cached() misses must run the builder exactly once and
// every caller must observe the built value.
func TestCachedSingleflightsConcurrentMisses(t *testing.T) {
	c := New(CacheOptions{})
	var builds atomic.Int32
	builder := func() (interface{}, error) {
		builds.Add(1)
		time.Sleep(50 * time.Millisecond)
		return "built", nil
	}

	const callers = 24
	var wg sync.WaitGroup
	errs := make(chan error, callers)
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			val, err := Cached(c, "hot-key", builder, 60000)
			if err != nil {
				errs <- err
				return
			}
			if val != "built" {
				errs <- errors.New("unexpected cached value")
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent Cached caller failed: %v", err)
	}
	if got := builds.Load(); got != 1 {
		t.Fatalf("builder ran %d times for concurrent misses, want exactly 1", got)
	}

	// A subsequent call is a plain cache hit: no further builds.
	if _, err := Cached(c, "hot-key", builder, 60000); err != nil {
		t.Fatalf("cache hit failed: %v", err)
	}
	if got := builds.Load(); got != 1 {
		t.Fatalf("builder ran %d times after cache hit, want 1", got)
	}
}

// TestCachedSharesBuilderErrorAndRetries verifies a failed build is not
// cached and the next caller retries the builder.
func TestCachedSharesBuilderErrorAndRetries(t *testing.T) {
	c := New(CacheOptions{})
	var builds atomic.Int32
	builder := func() (interface{}, error) {
		if builds.Add(1) == 1 {
			return nil, errors.New("boom")
		}
		return "recovered", nil
	}
	if _, err := Cached(c, "flaky", builder, 60000); err == nil {
		t.Fatal("first build must surface its error")
	}
	val, err := Cached(c, "flaky", builder, 60000)
	if err != nil || val != "recovered" {
		t.Fatalf("retry after error = %v, %v; want recovered, nil", val, err)
	}
}
