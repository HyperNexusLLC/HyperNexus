package httpapi

import (
	"bufio"
	"fmt"
	"math"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	latencyRingSize  = 128
	latencyMaxRoutes = 160
)

type routeLatencyRing struct {
	mu      sync.Mutex
	count   uint64
	errors  uint64
	totalNs uint64
	maxNs   uint64
	samples [latencyRingSize]uint64
	filled  int
	idx     int
}

func (r *routeLatencyRing) record(dur time.Duration, status int) {
	ns := uint64(dur.Nanoseconds())
	r.mu.Lock()
	r.count++
	if status >= 500 {
		r.errors++
	}
	r.totalNs += ns
	if ns > r.maxNs {
		r.maxNs = ns
	}
	r.samples[r.idx] = ns
	r.idx = (r.idx + 1) % latencyRingSize
	if r.filled < latencyRingSize {
		r.filled++
	}
	r.mu.Unlock()
}

type RouteLatencyStats struct {
	Route  string  `json:"route"`
	Count  uint64  `json:"count"`
	Errors uint64  `json:"errors"`
	AvgMs  float64 `json:"avgMs"`
	P50Ms  float64 `json:"p50Ms"`
	P95Ms  float64 `json:"p95Ms"`
	P99Ms  float64 `json:"p99Ms"`
	MaxMs  float64 `json:"maxMs"`
}

func roundMs(ns float64) float64 {
	return math.Round((ns/1e6)*100) / 100
}

func percentileNs(sorted []uint64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	pos := int(math.Ceil(p*float64(len(sorted)))) - 1
	if pos < 0 {
		pos = 0
	}
	if pos >= len(sorted) {
		pos = len(sorted) - 1
	}
	return float64(sorted[pos])
}

func (r *routeLatencyRing) snapshot(route string) RouteLatencyStats {
	r.mu.Lock()
	count := r.count
	errors := r.errors
	totalNs := r.totalNs
	maxNs := r.maxNs
	n := r.filled
	buf := make([]uint64, n)
	copy(buf, r.samples[:n])
	r.mu.Unlock()

	sort.Slice(buf, func(i, j int) bool { return buf[i] < buf[j] })
	avgNs := 0.0
	if count > 0 {
		avgNs = float64(totalNs) / float64(count)
	}
	return RouteLatencyStats{
		Route:  route,
		Count:  count,
		Errors: errors,
		AvgMs:  roundMs(avgNs),
		P50Ms:  roundMs(percentileNs(buf, 0.50)),
		P95Ms:  roundMs(percentileNs(buf, 0.95)),
		P99Ms:  roundMs(percentileNs(buf, 0.99)),
		MaxMs:  roundMs(float64(maxNs)),
	}
}

type latencyTracker struct {
	mu     sync.RWMutex
	routes map[string]*routeLatencyRing
}

func newLatencyTracker() *latencyTracker {
	return &latencyTracker{
		routes: make(map[string]*routeLatencyRing, 64),
	}
}

func normalizeLatencyRoute(method, rawPath string) string {
	p := strings.TrimSpace(rawPath)
	if p == "" {
		p = "/"
	}
	// Collapse dynamic tRPC subpaths (/trpc/<proc> stays readable up to 64 chars)
	if len(p) > 80 {
		p = p[:80]
	}
	return method + " " + p
}

func (t *latencyTracker) record(method, path string, dur time.Duration, status int) {
	key := normalizeLatencyRoute(method, path)
	t.mu.RLock()
	ring := t.routes[key]
	full := len(t.routes) >= latencyMaxRoutes
	t.mu.RUnlock()

	if ring == nil {
		if full {
			key = "OTHER *"
		}
		t.mu.Lock()
		ring = t.routes[key]
		if ring == nil {
			ring = &routeLatencyRing{}
			t.routes[key] = ring
		}
		t.mu.Unlock()
	}
	ring.record(dur, status)
}

func (t *latencyTracker) snapshot(limit int) []RouteLatencyStats {
	t.mu.RLock()
	out := make([]RouteLatencyStats, 0, len(t.routes))
	for route, ring := range t.routes {
		out = append(out, ring.snapshot(route))
	}
	t.mu.RUnlock()

	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Route < out[j].Route
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

type latencyStatusWriter struct {
	http.ResponseWriter
	status int
}

func (w *latencyStatusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *latencyStatusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *latencyStatusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if h, ok := w.ResponseWriter.(http.Hijacker); ok {
		return h.Hijack()
	}
	return nil, nil, fmt.Errorf("underlying ResponseWriter does not support http.Hijacker")
}

func (w *latencyStatusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (s *Server) ensureLatencyTracker() *latencyTracker {
	s.latencyOnce.Do(func() {
		if s.latency == nil {
			s.latency = newLatencyTracker()
		}
	})
	return s.latency
}

func (s *Server) wrapLatencyHandler(next http.Handler) http.Handler {
	tracker := s.ensureLatencyTracker()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &latencyStatusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		tracker.record(r.Method, r.URL.Path, time.Since(start), sw.status)
	})
}

func (s *Server) latencySummary(limit int) map[string]any {
	tracker := s.ensureLatencyTracker()
	routes := tracker.snapshot(0)
	var totalReqs, totalErrs uint64
	var maxP95 float64
	for _, rt := range routes {
		totalReqs += rt.Count
		totalErrs += rt.Errors
		if rt.P95Ms > maxP95 {
			maxP95 = rt.P95Ms
		}
	}
	top := routes
	if limit > 0 && len(top) > limit {
		top = top[:limit]
	}
	return map[string]any{
		"trackedRoutes": len(routes),
		"totalRequests": totalReqs,
		"totalErrors":   totalErrs,
		"peakP95Ms":     maxP95,
		"topRoutes":     top,
		"routes":        top,
	}
}

func (s *Server) handleObservabilityLatency(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	limit := 50
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}
	summary := s.latencySummary(limit)
	writeJSON(w, http.StatusOK, map[string]any{
		"success":       true,
		"data":          summary,
		"trackedRoutes": summary["trackedRoutes"],
		"totalRequests": summary["totalRequests"],
		"totalErrors":   summary["totalErrors"],
		"peakP95Ms":     summary["peakP95Ms"],
		"topRoutes":     summary["topRoutes"],
		"routes":        summary["routes"],
	})
}
