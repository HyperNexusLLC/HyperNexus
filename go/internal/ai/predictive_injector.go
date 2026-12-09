package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type PredictiveLLMMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type PredictiveLLMRequest struct {
	Model       string                 `json:"model"`
	Messages    []PredictiveLLMMessage `json:"messages"`
	MaxTokens   int                    `json:"max_tokens"`
	Temperature float32                `json:"temperature"`
}

type PredictiveLLMResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

var (
	predictClientOnce           sync.Once
	predictHTTPClient           *http.Client
	predictUnreachableUntil     sync.Map // map[string]int64 (unix nano)
	defaultPredictVerified      sync.Map // map[string]bool (verified live by background TCP probe)
	defaultPredictLastProbeNano atomic.Int64
	defaultPredictProbing       atomic.Bool
)

const predictCooldownDuration = 60 * time.Second

var defaultPredictEndpoints = []string{
	"http://127.0.0.1:4000/v1/chat/completions",
	"http://127.0.0.1:1234/v1/chat/completions",
}

func getPredictHTTPClient() *http.Client {
	predictClientOnce.Do(func() {
		dialer := &net.Dialer{
			Timeout:   150 * time.Millisecond,
			KeepAlive: 30 * time.Second,
		}
		predictHTTPClient = &http.Client{
			Timeout: 400 * time.Millisecond,
			Transport: &http.Transport{
				DialContext:         dialer.DialContext,
				MaxIdleConns:        8,
				MaxIdleConnsPerHost: 4,
				IdleConnTimeout:     30 * time.Second,
			},
		}
	})
	return predictHTTPClient
}

func isPredictURLInCooldown(url string) bool {
	v, ok := predictUnreachableUntil.Load(url)
	if !ok {
		return false
	}
	untilNano, ok := v.(int64)
	if !ok {
		return false
	}
	if time.Now().UnixNano() < untilNano {
		return true
	}
	predictUnreachableUntil.Delete(url)
	return false
}

func markPredictURLCooldown(url string) {
	predictUnreachableUntil.Store(url, time.Now().Add(predictCooldownDuration).UnixNano())
}

func probePredictEndpoint(ep string) bool {
	hostPort := strings.TrimPrefix(strings.TrimPrefix(ep, "http://"), "https://")
	if idx := strings.IndexByte(hostPort, '/'); idx >= 0 {
		hostPort = hostPort[:idx]
	}
	conn, err := net.DialTimeout("tcp", hostPort, 80*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func refreshDefaultPredictEndpoints() {
	defaultPredictLastProbeNano.Store(time.Now().UnixNano())
	for _, ep := range defaultPredictEndpoints {
		if probePredictEndpoint(ep) {
			defaultPredictVerified.Store(ep, true)
			predictUnreachableUntil.Delete(ep)
		} else {
			defaultPredictVerified.Store(ep, false)
			markPredictURLCooldown(ep)
		}
	}
}

func maybeRefreshDefaultPredictEndpointsAsync() {
	lastNano := defaultPredictLastProbeNano.Load()
	if lastNano > 0 && time.Since(time.Unix(0, lastNano)) < predictCooldownDuration {
		return
	}
	if !defaultPredictProbing.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer defaultPredictProbing.Store(false)
		refreshDefaultPredictEndpoints()
	}()
}

// WarmPredictEndpoints probes configured local predictor ports on kernel startup
// so request #1 never pays cold dial latency when optional sidecars (:4000/:1234) are offline.
func WarmPredictEndpoints() {
	if custom := strings.TrimSpace(os.Getenv("HYPERNEXUS_PREDICT_LLM_URL")); custom != "" {
		if !isPredictURLInCooldown(custom) && !probePredictEndpoint(custom) {
			markPredictURLCooldown(custom)
		}
		return
	}
	refreshDefaultPredictEndpoints()
}

// PredictTools selects the best tools for the current query/goal context.
// Explicit HYPERNEXUS_PREDICT_LLM_URL endpoints use a 150ms dial timeout + 60s
// circuit-breaker; unconfigured default sidecar ports (:4000/:1234) are verified
// strictly in the background so offline ports never stall foreground requests
// even after cooldown expiry, falling back immediately (<0.2ms) to deterministic
// lexical + intent ranking.
func PredictTools(ctx context.Context, query string, availableTools []string) ([]string, error) {
	if len(availableTools) == 0 {
		return []string{}, nil
	}
	trimmedQuery := strings.TrimSpace(query)
	if trimmedQuery == "" {
		return []string{}, nil
	}

	promptTools := availableTools
	if len(promptTools) > 50 {
		promptTools = promptTools[:50]
	}

	endpoints := make([]string, 0, 2)
	if custom := strings.TrimSpace(os.Getenv("HYPERNEXUS_PREDICT_LLM_URL")); custom != "" {
		endpoints = append(endpoints, custom)
	} else {
		maybeRefreshDefaultPredictEndpointsAsync()
		for _, ep := range defaultPredictEndpoints {
			if v, ok := defaultPredictVerified.Load(ep); ok {
				if live, _ := v.(bool); live && !isPredictURLInCooldown(ep) {
					endpoints = append(endpoints, ep)
				}
			}
		}
	}

	hasCandidateEndpoint := false
	for _, ep := range endpoints {
		if !isPredictURLInCooldown(ep) {
			hasCandidateEndpoint = true
			break
		}
	}

	if hasCandidateEndpoint {
		prompt := fmt.Sprintf(`You are an expert developer assistant orchestrator.
Given the developer's objective/query and the list of available tools, predict and select the top 3-5 tools that are most relevant to solve the objective.

Objective/Query: %s
Available Tools: %s

Respond ONLY with a JSON array of strings containing the selected tool names, e.g. ["read_file", "grep_search"]. Do not include any markdown format blocks or extra text.`, trimmedQuery, strings.Join(promptTools, ", "))

		reqPayload := PredictiveLLMRequest{
			Model: "free-llm",
			Messages: []PredictiveLLMMessage{
				{Role: "user", Content: prompt},
			},
			MaxTokens:   150,
			Temperature: 0.1,
		}

		if jsonData, err := json.Marshal(reqPayload); err == nil {
			client := getPredictHTTPClient()
			for _, ep := range endpoints {
				if isPredictURLInCooldown(ep) {
					continue
				}
				req, reqErr := http.NewRequestWithContext(ctx, http.MethodPost, ep, bytes.NewReader(jsonData))
				if reqErr != nil {
					continue
				}
				req.Header.Set("Content-Type", "application/json")
				resp, doErr := client.Do(req)
				if doErr != nil {
					if ctx.Err() == nil {
						markPredictURLCooldown(ep)
					}
					continue
				}
				var response PredictiveLLMResponse
				decodeErr := json.NewDecoder(resp.Body).Decode(&response)
				_ = resp.Body.Close()
				if resp.StatusCode != http.StatusOK || decodeErr != nil || len(response.Choices) == 0 {
					if resp.StatusCode >= 400 {
						markPredictURLCooldown(ep)
					}
					continue
				}
				rawContent := strings.TrimSpace(response.Choices[0].Message.Content)
				rawContent = strings.TrimPrefix(rawContent, "```json")
				rawContent = strings.TrimPrefix(rawContent, "```")
				rawContent = strings.TrimSuffix(rawContent, "```")
				rawContent = strings.TrimSpace(rawContent)

				var predictedTools []string
				if json.Unmarshal([]byte(rawContent), &predictedTools) == nil && len(predictedTools) > 0 {
					return predictedTools, nil
				}
			}
		}
	}

	return LexicalPredictTools(trimmedQuery, availableTools, 5), nil
}

type intentCluster struct {
	keywords []string
	tools    []string
}

var defaultIntentClusters = []intentCluster{
	{
		keywords: []string{"memory", "recall", "remember", "fact", "facts", "scratchpad", "handoff", "history", "prior", "fts", "vault", "compact", "compaction", "maintenance", "dedup"},
		tools:    []string{"search_memory", "memory_fts_search", "add_memory", "memory_scratchpad_get", "memory_scratchpad_set", "memory_maintenance", "memory_stats"},
	},
	{
		keywords: []string{"code", "symbol", "symbols", "reference", "references", "definition", "definitions", "ast", "repograph", "repomap", "search", "grep", "find"},
		tools:    []string{"repograph_search", "repograph_find_references", "repograph_definitions", "tool_context", "repomap", "codebase_search", "grep"},
	},
	{
		keywords: []string{"edit", "patch", "fix", "replace", "write", "refactor", "file", "read"},
		tools:    []string{"apply_search_replace", "read_file", "edit", "write_file", "read", "write"},
	},
	{
		keywords: []string{"session", "sessions", "context", "bootstrap", "goal", "objective", "swarm", "bus", "fleet", "worker", "coordinator", "harness", "doctor", "imported", "resume", "transcript", "transcripts"},
		tools:    []string{"session_context", "imported_sessions", "session_bus", "harness_doctor"},
	},
	{
		keywords: []string{"status", "health", "latency", "observability", "metrics", "billing", "quota", "mcp", "server", "servers", "tool", "tools"},
		tools:    []string{"observability_summary", "system_status", "billing_status", "mcp_list_tools", "mcp_call_tool", "mcp_status", "tool_context"},
	},
}

// LexicalPredictTools deterministically ranks availableTools against query tokens and intent clusters in <0.2ms.
func LexicalPredictTools(query string, availableTools []string, maxResults int) []string {
	if len(availableTools) == 0 || maxResults <= 0 {
		return []string{}
	}
	lowerQ := strings.ToLower(strings.TrimSpace(query))
	if lowerQ == "" {
		return []string{}
	}

	rawTokens := strings.FieldsFunc(lowerQ, func(r rune) bool {
		return !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9')
	})
	tokens := make([]string, 0, len(rawTokens))
	tokenSet := make(map[string]struct{}, len(rawTokens))
	for _, tok := range rawTokens {
		if len(tok) < 3 {
			continue
		}
		if _, dup := tokenSet[tok]; !dup {
			tokenSet[tok] = struct{}{}
			tokens = append(tokens, tok)
		}
	}

	intentBoost := make(map[string]int, 16)
	for _, cluster := range defaultIntentClusters {
		matchedCluster := false
		for _, kw := range cluster.keywords {
			if _, ok := tokenSet[kw]; ok {
				matchedCluster = true
				break
			}
		}
		if matchedCluster {
			for rank, toolName := range cluster.tools {
				boost := 12 - rank
				if boost < 4 {
					boost = 4
				}
				intentBoost[toolName] += boost
			}
		}
	}

	type scored struct {
		name  string
		score int
		idx   int
	}
	candidates := make([]scored, 0, len(availableTools))
	seen := make(map[string]struct{}, len(availableTools))
	for idx, rawTool := range availableTools {
		toolName := strings.TrimSpace(rawTool)
		if toolName == "" {
			continue
		}
		if _, dup := seen[toolName]; dup {
			continue
		}
		seen[toolName] = struct{}{}

		lowerTool := strings.ToLower(toolName)
		baseTool := lowerTool
		if pos := strings.LastIndex(lowerTool, "__"); pos >= 0 {
			baseTool = lowerTool[pos+2:]
		}

		score := intentBoost[lowerTool] + intentBoost[baseTool]
		toolParts := strings.FieldsFunc(baseTool, func(r rune) bool { return r == '_' || r == '-' })
		for _, tok := range tokens {
			if baseTool == tok || lowerTool == tok {
				score += 25
				continue
			}
			matchedPart := false
			for _, part := range toolParts {
				if part == tok {
					score += 14
					matchedPart = true
					break
				}
				if len(tok) >= 4 && (strings.HasPrefix(part, tok) || strings.HasPrefix(tok, part)) && len(part) >= 4 {
					score += 8
					matchedPart = true
					break
				}
			}
			if !matchedPart && len(tok) >= 4 && strings.Contains(lowerTool, tok) {
				score += 5
			}
		}

		if score > 0 {
			candidates = append(candidates, scored{name: toolName, score: score, idx: idx})
		}
	}

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].score != candidates[j].score {
			return candidates[i].score > candidates[j].score
		}
		return candidates[i].idx < candidates[j].idx
	})

	if len(candidates) > maxResults {
		candidates = candidates[:maxResults]
	}
	out := make([]string, len(candidates))
	for i, c := range candidates {
		out[i] = c.name
	}
	return out
}
