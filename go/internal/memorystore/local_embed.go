package memorystore

import (
	"context"
	"fmt"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/config"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/knights-analytics/hugot"
	"github.com/knights-analytics/hugot/pipelines"
)

// localEmbedDim is the output dimension of the bundled all-MiniLM-L6-v2 model.
// It intentionally matches fallbackDim so semantic and hash embeddings share
// the same vector space.
const localEmbedDim = 384

var (
	localEmbedMu      sync.Mutex // serializes pipeline inference (hugot pipelines are not concurrency-safe)
	localEmbedPipe    *pipelines.FeatureExtractionPipeline
	localEmbedSession *hugot.Session
	localEmbedErr     error
	localEmbedTried   bool
)

// Query/content embedding cache: repeated searches for the same text (and
// duplicate memory writes) otherwise pay a full ONNX inference under the
// store mutex on every call. Small LRU + TTL keeps hot embeddings in memory.
const (
	embedCacheMaxEntries = 256
	embedCacheTTL        = 10 * time.Minute
)

type embedCacheEntry struct {
	vec []float32
	at  time.Time
}

var (
	embedCacheMu     sync.Mutex
	embedCache       = map[string]embedCacheEntry{}
	embedCacheOrder  []string // LRU order, most-recently-used last
	embedCacheHits   atomic.Uint64
	embedCacheMisses atomic.Uint64
)

// EmbedCacheStats reports the current LRU size, capacity, and cumulative hit/miss counters.
func EmbedCacheStats() (entries int, maxEntries int, hits uint64, misses uint64) {
	embedCacheMu.Lock()
	entries = len(embedCache)
	embedCacheMu.Unlock()
	return entries, embedCacheMaxEntries, embedCacheHits.Load(), embedCacheMisses.Load()
}

func embedCacheKey(text string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(text))), " ")
}

func embedCacheGet(key string) []float32 {
	embedCacheMu.Lock()
	defer embedCacheMu.Unlock()
	e, ok := embedCache[key]
	if !ok {
		embedCacheMisses.Add(1)
		return nil
	}
	if time.Since(e.at) > embedCacheTTL {
		delete(embedCache, key)
		embedCacheMisses.Add(1)
		return nil
	}
	embedCacheHits.Add(1)
	// Refresh LRU position.
	for i, k := range embedCacheOrder {
		if k == key {
			embedCacheOrder = append(embedCacheOrder[:i], embedCacheOrder[i+1:]...)
			break
		}
	}
	embedCacheOrder = append(embedCacheOrder, key)
	out := make([]float32, len(e.vec))
	copy(out, e.vec)
	return out
}

func embedCachePut(key string, vec []float32) {
	embedCacheMu.Lock()
	defer embedCacheMu.Unlock()
	cp := make([]float32, len(vec))
	copy(cp, vec)
	if _, exists := embedCache[key]; !exists {
		embedCacheOrder = append(embedCacheOrder, key)
	}
	embedCache[key] = embedCacheEntry{vec: cp, at: time.Now()}
	for len(embedCacheOrder) > embedCacheMaxEntries {
		delete(embedCache, embedCacheOrder[0])
		embedCacheOrder = embedCacheOrder[1:]
	}
}

func embedCacheClear() {
	embedCacheMu.Lock()
	defer embedCacheMu.Unlock()
	embedCache = map[string]embedCacheEntry{}
	embedCacheOrder = nil
}

// localEmbedModelPath returns the directory holding model.onnx + tokenizer.json.
// Override with HYPERNEXUS_EMBED_MODEL_PATH for custom deployments.
func localEmbedModelPath() string {
	if p := os.Getenv("HYPERNEXUS_EMBED_MODEL_PATH"); p != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	candidates := []string{
		filepath.Join(home, ".hypernexus", "models", "all-MiniLM-L6-v2"),
		filepath.Join(config.NexusStateDir(home), "models", "all-MiniLM-L6-v2"),
	}
	if localApp := os.Getenv("LOCALAPPDATA"); localApp != "" {
		candidates = append(candidates, filepath.Join(localApp, "HyperNexus", "models", "all-MiniLM-L6-v2"))
	}
	for _, c := range candidates {
		if _, statErr := os.Stat(filepath.Join(c, "model.onnx")); statErr == nil {
			return c
		}
	}
	return candidates[0]
}

// EmbedderAvailable reports whether the bundled ONNX sentence-transformer model is loaded and active.
func EmbedderAvailable() bool {
	return ensureLocalEmbedder() == nil && localEmbedPipe != nil
}

// EmbedderError returns the loader's cached failure VERBATIM ("" when the
// embedder loaded fine). 2026-12-07: the embedder died silently for days
// behind a boolean flag — error states must be exposable, not just booleans.
func EmbedderError() string {
	_ = ensureLocalEmbedder()
	localEmbedMu.Lock()
	defer localEmbedMu.Unlock()
	if localEmbedErr != nil {
		return localEmbedErr.Error()
	}
	return ""
}

// ensureLocalEmbedder loads the bundled ONNX sentence-transformer once. The
// first caller pays the model-load cost (and runs a warmup embed); later calls
// are cheap. On any failure it records the error and callers fall back to
// simpleEmbed.
func ensureLocalEmbedder() error {
	if localEmbedTried {
		return localEmbedErr
	}
	localEmbedMu.Lock()
	defer localEmbedMu.Unlock()
	if localEmbedTried {
		return localEmbedErr
	}
	localEmbedTried = true

	modelPath := localEmbedModelPath()
	if modelPath == "" {
		localEmbedErr = fmt.Errorf("could not resolve embedding model path")
		return localEmbedErr
	}
	if _, err := os.Stat(filepath.Join(modelPath, "model.onnx")); err != nil {
		localEmbedErr = fmt.Errorf("embedding model not found at %s (run the model downloader): %w", modelPath, err)
		return localEmbedErr
	}

	// hugot.NewGoSession is the pure-Go backend and rejects EVERY hugot option
	// (WithIntraOpNumThreads & friends are ORT-backend-only). Passing the thread
	// cap here made NewGoSession fail on every call — silently, behind a cached
	// error — and killed the embed pipeline entirely (2026-12-07 root cause).
	// The CPU-saturation cap the option was meant to provide is enforced by the
	// bounded embed queue below instead.
	session, err := hugot.NewGoSession()
	if err != nil {
		localEmbedErr = fmt.Errorf("hugot session: %w", err)
		return localEmbedErr
	}

	config := hugot.FeatureExtractionConfig{
		ModelPath:    modelPath,
		Name:         "tn-embedder",
		OnnxFilename: "model.onnx",
		Options:      []hugot.FeatureExtractionOption{pipelines.WithNormalization()},
	}
	pipe, err := hugot.NewPipeline(session, config)
	if err != nil {
		_ = session.Destroy()
		localEmbedErr = fmt.Errorf("hugot pipeline: %w", err)
		return localEmbedErr
	}

	// Warm up so the first real query does not pay JIT/first-run latency.
	_, _ = pipe.RunPipeline([]string{"warmup"})

	localEmbedPipe = pipe
	localEmbedSession = session
	return nil
}

// ── Bounded embed queue ──────────────────────────────────────────────────────
// ONNX inference is serialized on localEmbedMu (hugot pipelines are not
// concurrency-safe) and each RunPipeline is CPU-heavy. The previous design
// spawned one goroutine per embed request and let them pile up behind the
// mutex: during bursts (every harvested turn writes a memory) back-to-back
// inferences starved the whole kernel and even trivial HTTP routes measured
// hundreds of ms. This queue bounds the backlog: synchronous callers
// (search queries) run on a priority lane so they never wait behind a pile
// of write-path embeds, and saturated background writes fall back to the
// cheap hash embedding instead of queueing without limit.

const (
	embedPrioQueueSize = 64
	embedBgQueueSize   = 256
	// embedMaxBatch caps how many texts share one hugot/GoMLX forward pass.
	// Batching is the key CPU fix: transformer inference amortizes its fixed cost
	// across N texts, so the old 1-text-per-call loop was the kernel's ~1.3-core
	// runaway. 32 balances throughput against first-job latency (a lone job still
	// ships immediately as a batch of 1).
	embedMaxBatch = 32
)

type embedJob struct {
	text   string
	result chan []float32  // optional: synchronous caller waits here
	onDone func([]float32) // optional: async completion hook
}

var (
	embedPrioQ      = make(chan embedJob, embedPrioQueueSize)
	embedBgQ        = make(chan embedJob, embedBgQueueSize)
	embedWorkerOnce sync.Once
)

func startEmbedWorker() {
	embedWorkerOnce.Do(func() {
		go func() {
			for {
				// Block for the first job, PRIORITY lane first so synchronous callers
				// are never starved behind a backlog of background writes.
				var batch []embedJob
				select {
				case j := <-embedPrioQ:
					batch = append(batch, j)
				case j := <-embedBgQ:
					batch = append(batch, j)
				}
				// Then drain whatever else is ALREADY queued (non-blocking, priority
				// first) up to the batch cap. A lone job becomes a batch of 1 (no added
				// latency); a deep queue is amortized into ONE model call. This is what
				// turns the per-text CPU runaway into a bounded, efficient workload.
				for len(batch) < embedMaxBatch {
					select {
					case j := <-embedPrioQ:
						batch = append(batch, j)
						continue
					default:
					}
					select {
					case j := <-embedBgQ:
						batch = append(batch, j)
						continue
					default:
					}
					break
				}
				runEmbedBatch(batch)
			}
		}()
	})
}

// runEmbedBatch resolves a group of embed jobs with ONE model forward pass and
// fans the results back to each job's result channel / completion hook. Ordering
// is preserved end-to-end: computeEmbedBatch returns embeddings positionally
// aligned to its input texts, which are aligned to the batch slice.
func runEmbedBatch(batch []embedJob) {
	texts := make([]string, len(batch))
	for i, j := range batch {
		texts[i] = j.text
	}
	vecs := computeEmbedBatch(texts)
	for i, j := range batch {
		if j.result != nil {
			j.result <- vecs[i]
		}
		if j.onDone != nil {
			j.onDone(vecs[i])
		}
	}
}

// run() is the single-job convenience path (kept so callers that hold one job
// reuse the exact same fan-out as the batched worker instead of a second copy).
func (j embedJob) run() {
	runEmbedBatch([]embedJob{j})
}

// computeEmbedBatch is the cache-aware embedding core for a group of texts. It
// runs ONE hugot/GoMLX forward pass over the cache-MISSES only (already-cached
// texts short-circuit), which is dramatically cheaper per text than one call each.
// Inference runs under localEmbedMu because hugot pipelines are not concurrency-safe.
// Returns embeddings positionally aligned with texts (nil where the model is
// unavailable or inference failed, matching computeEmbed's nil-on-failure).
func computeEmbedBatch(texts []string) [][]float32 {
	out := make([][]float32, len(texts))
	if err := ensureLocalEmbedder(); err != nil || localEmbedPipe == nil {
		return out
	}
	var missIdx []int
	var missTexts []string
	for i, t := range texts {
		if cached := embedCacheGet(embedCacheKey(t)); cached != nil {
			out[i] = cached
		} else {
			missIdx = append(missIdx, i)
			missTexts = append(missTexts, t)
		}
	}
	if len(missTexts) == 0 {
		return out
	}
	localEmbedMu.Lock()
	defer localEmbedMu.Unlock()
	res, err := localEmbedPipe.RunPipeline(missTexts) // one call for all misses
	if err != nil {
		return out
	}
	// Map each computed embedding back to its ORIGINAL text slot (missIdx[k]) and
	// warm the cache. Guard the slice bounds so a short model response degrades to
	// nil for that slot rather than panicking.
	for k, i := range missIdx {
		if k < len(res.Embeddings) && len(res.Embeddings[k]) > 0 {
			out[i] = res.Embeddings[k]
			embedCachePut(embedCacheKey(texts[i]), res.Embeddings[k])
		}
	}
	return out
}

// computeEmbed is the single-text convenience wrapper over computeEmbedBatch
// (kept for the sync path / warmup so there is exactly one embedding code path).
func computeEmbed(text string) []float32 {
	return computeEmbedBatch([]string{text})[0]
}

// tryQueueEmbed queues a fire-and-forget background embedding. onDone runs on
// the worker goroutine (or inline on a cache hit — it must be safe to call
// without holding the VectorStore's main mutex). Returns false when the model
// is unavailable or the backlog is full so the caller can degrade to its own
// cheap fallback immediately.
func tryQueueEmbed(text string, onDone func([]float32)) bool {
	if err := ensureLocalEmbedder(); err != nil || localEmbedPipe == nil {
		return false
	}
	if cached := embedCacheGet(embedCacheKey(text)); cached != nil {
		onDone(cached)
		return true
	}
	startEmbedWorker()
	select {
	case embedBgQ <- embedJob{text: text, onDone: onDone}:
		return true
	default:
		return false
	}
}

// localEmbed returns a localEmbedDim semantic embedding for text, or nil when
// the bundled model is unavailable — the caller then falls back to simpleEmbed.
// Synchronous callers run through the priority lane; ctx bounds the wait (a
// timed-out job still completes in the background and warms the cache).
func localEmbed(ctx context.Context, text string) []float32 {
	if err := ensureLocalEmbedder(); err != nil || localEmbedPipe == nil {
		return nil
	}
	if cached := embedCacheGet(embedCacheKey(text)); cached != nil {
		return cached
	}
	if ctx == nil {
		ctx = context.Background()
	}
	startEmbedWorker()
	job := embedJob{text: text, result: make(chan []float32, 1)}
	select {
	case embedPrioQ <- job:
	case <-ctx.Done():
		return nil
	}
	select {
	case vec := <-job.result:
		if len(vec) == 0 {
			return nil
		}
		return vec
	case <-ctx.Done():
		return nil
	}
}

// closeLocalEmbedder releases the ONNX session (used by tests and shutdown).
// PreloadEmbedder warms the bundled ONNX model in the background at startup so
// the first memory write/search doesn't pay the ~1s model-load + first-inference
// cost. Safe to call multiple times and from a goroutine.
func PreloadEmbedder() {
	_ = ensureLocalEmbedder()
}

func closeLocalEmbedder() {
	localEmbedMu.Lock()
	defer localEmbedMu.Unlock()
	if localEmbedSession != nil {
		_ = localEmbedSession.Destroy()
		localEmbedSession = nil
	}
	localEmbedPipe = nil
	embedCacheClear()
	localEmbedTried = false
	localEmbedErr = nil
}
