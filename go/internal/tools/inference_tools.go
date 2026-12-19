package tools

// Inference gateway tools (follow-on 10, stage D — kernel half).
//
// Four MCP tools expose the Bifrost inference gateway (loopback
// 127.0.0.1:4100 on the box) and the per-tenant inference config store:
//
//   - inference_list_routes      — routes configured in Bifrost
//   - inference_tenant_usage     — per-tenant usage aggregated from Bifrost logs
//   - inference_set_tenant_route — set default/allowed routes for a tenant
//   - inference_set_tenant_limits — set budget/rpm/tpm limits for a tenant
//
// Per-tenant config lives at tenants/<tenantId>/inference.json under the
// tenants root (see inferenceTenantsRoot). The store is fail-closed:
// no config -> platform default config; malformed config -> platform
// default config plus a surfaced alert. Never open, never an error on
// the read path.
//
// Tenant pin: when HYPERNEXUS_TENANT_ID is set (non-empty), tenant-scoped
// tools only serve that tenant; any other tenantId is a tool error.
// When unset (platform caller), all tenants are allowed.
//
// The Bifrost setup token is read from BIFROST_SETUP_TOKEN at call time
// and is only ever sent as the X-Bifrost-Setup-Token header to the
// gateway itself. It is never logged or returned.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// Per-tenant config store
// ---------------------------------------------------------------------------

// InferenceLimits holds the per-tenant inference limits.
type InferenceLimits struct {
	MonthlyBudgetUsd float64 `json:"monthlyBudgetUsd,omitempty"`
	RPM              int     `json:"rpm,omitempty"`
	TPM              int     `json:"tpm,omitempty"`
}

// InferenceModels holds the per-tenant model preferences.
type InferenceModels struct {
	Default string `json:"default,omitempty"`
	Cheap   string `json:"cheap,omitempty"`
}

// InferenceConfig is the tenants/<id>/inference.json shape.
type InferenceConfig struct {
	DefaultRoute  string            `json:"defaultRoute"`
	AllowedRoutes []string          `json:"allowedRoutes"`
	Byok          map[string]string `json:"byok,omitempty"`
	Limits        InferenceLimits   `json:"limits"`
	Models        InferenceModels   `json:"models"`
}

// defaultInferenceConfig is the fail-closed platform default applied when
// a tenant has no (readable) inference.json.
func defaultInferenceConfig() InferenceConfig {
	return InferenceConfig{
		DefaultRoute:  "meta-api",
		AllowedRoutes: []string{"meta-api", "mimo"},
		Limits:        InferenceLimits{},
		Models:        InferenceModels{},
	}
}

var inferenceTenantIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-_]*$`)

// validateInferenceTenantID normalizes (lowercases) and validates a
// tenantId. A valid tenantId can never escape the tenants root: no path
// separators, no "..", must match [a-z0-9][a-z0-9-_]* after lowering.
func validateInferenceTenantID(raw string) (string, error) {
	id := strings.ToLower(strings.TrimSpace(raw))
	if id == "" {
		return "", fmt.Errorf("tenantId is required")
	}
	if strings.Contains(id, "..") || strings.ContainsAny(id, `/\`) {
		return "", fmt.Errorf("invalid tenantId %q", raw)
	}
	if !inferenceTenantIDPattern.MatchString(id) {
		return "", fmt.Errorf("invalid tenantId %q", raw)
	}
	return id, nil
}

// checkInferenceTenantPin enforces the HYPERNEXUS_TENANT_ID pin.
func checkInferenceTenantPin(tenantID string) error {
	pin := strings.ToLower(strings.TrimSpace(os.Getenv("HYPERNEXUS_TENANT_ID")))
	if pin == "" {
		return nil
	}
	if pin != tenantID {
		return fmt.Errorf("tenant pin mismatch")
	}
	return nil
}

// inferenceTenantsRoot resolves the tenants root directory:
// HYPERNEXUS_TENANTS_ROOT wins; otherwise
// $HYPERNEXUS_WORKSPACE_ROOT/.hypernexus/tenants; otherwise
// <cwd>/.hypernexus/tenants.
func inferenceTenantsRoot() string {
	if v := strings.TrimSpace(os.Getenv("HYPERNEXUS_TENANTS_ROOT")); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv("HYPERNEXUS_WORKSPACE_ROOT")); v != "" {
		return filepath.Join(v, ".hypernexus", "tenants")
	}
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}
	return filepath.Join(cwd, ".hypernexus", "tenants")
}

// inferenceConfigPath returns the inference.json path for a validated
// tenantId, verified to stay inside the tenants root.
func inferenceConfigPath(tenantID string) (string, error) {
	root := inferenceTenantsRoot()
	dir := filepath.Join(root, tenantID)
	cleanRoot := filepath.Clean(root)
	cleanDir := filepath.Clean(dir)
	if cleanDir != cleanRoot && !strings.HasPrefix(cleanDir, cleanRoot+string(os.PathSeparator)) {
		return "", fmt.Errorf("invalid tenantId %q", tenantID)
	}
	return filepath.Join(dir, "inference.json"), nil
}

// readInferenceConfig loads a tenant's inference.json fail-closed:
// missing file -> default config, no alert; malformed file -> default
// config plus a non-empty alert string. It never errors on bad content.
func readInferenceConfig(tenantID string) (InferenceConfig, string) {
	path, err := inferenceConfigPath(tenantID)
	if err != nil {
		return defaultInferenceConfig(), fmt.Sprintf("stored config could not be located (%v); platform defaults applied", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		// Missing (or unreadable) config is the normal no-config case:
		// platform default route under platform limits.
		return defaultInferenceConfig(), ""
	}
	var cfg InferenceConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return defaultInferenceConfig(), fmt.Sprintf("stored inference.json for tenant %s was malformed (%v); platform defaults applied", tenantID, err)
	}
	if cfg.DefaultRoute == "" && len(cfg.AllowedRoutes) == 0 {
		cfg = defaultInferenceConfig()
	}
	return cfg, ""
}

// writeInferenceConfig writes inference.json atomically (temp + rename)
// inside the tenant directory, creating directories as needed.
func writeInferenceConfig(tenantID string, cfg InferenceConfig) error {
	path, err := inferenceConfigPath(tenantID)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create tenant dir: %w", err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal inference config: %w", err)
	}
	tmp, err := os.CreateTemp(dir, "inference.json.tmp-*")
	if err != nil {
		return fmt.Errorf("create temp config: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write temp config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp config: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("rename config into place: %w", err)
	}
	return nil
}

// resolveInferenceTenant validates the tenantId argument and the tenant
// pin for a tenant-scoped tool call.
func resolveInferenceTenant(args map[string]interface{}) (string, error) {
	raw, _ := getString(args, "tenantId")
	id, err := validateInferenceTenantID(raw)
	if err != nil {
		return "", err
	}
	if err := checkInferenceTenantPin(id); err != nil {
		return "", err
	}
	return id, nil
}

// ---------------------------------------------------------------------------
// Bifrost client
// ---------------------------------------------------------------------------

type bifrostClient struct {
	baseURL string
	token   string
	http    *http.Client
}

func newBifrostClient() *bifrostClient {
	base := strings.TrimSpace(os.Getenv("BIFROST_BASE_URL"))
	if base == "" {
		base = "http://127.0.0.1:4100"
	}
	return &bifrostClient{
		baseURL: strings.TrimRight(base, "/"),
		token:   os.Getenv("BIFROST_SETUP_TOKEN"),
		http:    &http.Client{Timeout: 20 * time.Second},
	}
}

// do performs one Bifrost /api call. The setup token goes only in the
// X-Bifrost-Setup-Token header; it is never logged or returned.
func (c *bifrostClient) do(ctx context.Context, method, path string, body any) ([]byte, error) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("marshal bifrost request: %w", err)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return nil, fmt.Errorf("build bifrost request: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("X-Bifrost-Setup-Token", c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("bifrost unreachable at %s: %w", c.baseURL, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("read bifrost response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("bifrost %s %s returned HTTP %d", method, path, resp.StatusCode)
	}
	return data, nil
}

// bifrostProvider mirrors one entry of GET /api/providers.
type bifrostProvider struct {
	Name           string `json:"name"`
	ProviderStatus string `json:"provider_status"`
	Status         string `json:"status"`
	NetworkConfig  struct {
		BaseURL string `json:"base_url"`
	} `json:"network_config"`
}

func (c *bifrostClient) listProviders(ctx context.Context) ([]bifrostProvider, error) {
	data, err := c.do(ctx, http.MethodGet, "/api/providers", nil)
	if err != nil {
		return nil, err
	}
	var out struct {
		Providers []bifrostProvider `json:"providers"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("parse bifrost providers: %w", err)
	}
	return out.Providers, nil
}

// bifrostProviderConfig mirrors one provider_configs entry of a VK.
type bifrostProviderConfig struct {
	Provider string  `json:"provider"`
	Weight   float64 `json:"weight"`
}

// bifrostVirtualKey mirrors one entry of GET /api/governance/virtual-keys.
// NOTE (verified live, Dec 18, 2026): VK entries in this Bifrost build
// carry NO budget or rate-limit fields in the GET shape, so tenant limits
// are recorded in inference.json only (see HandleInferenceSetTenantLimits).
type bifrostVirtualKey struct {
	ID              string                  `json:"id"`
	Name            string                  `json:"name"`
	IsActive        bool                    `json:"is_active"`
	ProviderConfigs []bifrostProviderConfig `json:"provider_configs"`
}

func (c *bifrostClient) listVirtualKeys(ctx context.Context) ([]bifrostVirtualKey, error) {
	data, err := c.do(ctx, http.MethodGet, "/api/governance/virtual-keys", nil)
	if err != nil {
		return nil, err
	}
	var out struct {
		VirtualKeys []bifrostVirtualKey `json:"virtual_keys"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("parse bifrost virtual keys: %w", err)
	}
	return out.VirtualKeys, nil
}

func (c *bifrostClient) findVirtualKey(ctx context.Context, name string) (*bifrostVirtualKey, error) {
	vks, err := c.listVirtualKeys(ctx)
	if err != nil {
		return nil, err
	}
	for i := range vks {
		if vks[i].Name == name {
			return &vks[i], nil
		}
	}
	return nil, nil
}

// bifrostVKRender is the create/update body for a virtual key, mirroring
// the provider_configs structure of the GET shape.
type bifrostVKRender struct {
	Name            string                  `json:"name"`
	IsActive        bool                    `json:"is_active"`
	ProviderConfigs []bifrostProviderConfig `json:"provider_configs"`
}

// renderTenantVirtualKey creates or updates the tenant VK so its
// provider_configs match cfg.AllowedRoutes (weight 1 each). GET-first:
// an existing VK (found by name) is updated via PUT, otherwise POST.
func (c *bifrostClient) renderTenantVirtualKey(ctx context.Context, tenantID string, cfg InferenceConfig) (string, error) {
	name := "tenant-" + tenantID
	routes := cfg.AllowedRoutes
	if len(routes) == 0 && cfg.DefaultRoute != "" {
		routes = []string{cfg.DefaultRoute}
	}
	payload := bifrostVKRender{
		Name:            name,
		IsActive:        true,
		ProviderConfigs: make([]bifrostProviderConfig, 0, len(routes)),
	}
	for _, r := range routes {
		payload.ProviderConfigs = append(payload.ProviderConfigs, bifrostProviderConfig{Provider: r, Weight: 1})
	}
	existing, err := c.findVirtualKey(ctx, name)
	if err != nil {
		return "", err
	}
	if existing == nil {
		if _, err := c.do(ctx, http.MethodPost, "/api/governance/virtual-keys", payload); err != nil {
			return "", fmt.Errorf("create virtual key %s: %w", name, err)
		}
		return "created", nil
	}
	if _, err := c.do(ctx, http.MethodPut, "/api/governance/virtual-keys/"+existing.ID, payload); err != nil {
		return "", fmt.Errorf("update virtual key %s: %w", name, err)
	}
	return "updated", nil
}

// bifrostTokenUsage mirrors the token_usage object on a log entry.
// Verified live (Dec 18, 2026): entries carry prompt_tokens,
// completion_tokens, total_tokens (plus *_details sub-objects). Error
// entries may have no token_usage at all. There is NO per-request cost
// field on log entries in this build (cost appears only as an aggregate
// stats.total_cost), so per-tenant cost is reported as unavailable.
type bifrostTokenUsage struct {
	PromptTokens     int64 `json:"prompt_tokens"`
	CompletionTokens int64 `json:"completion_tokens"`
	TotalTokens      int64 `json:"total_tokens"`
}

// bifrostLogEntry mirrors one entry of GET /api/logs (fields verified
// live, Dec 18, 2026).
type bifrostLogEntry struct {
	Timestamp       string             `json:"timestamp"`
	Provider        string             `json:"provider"`
	Model           string             `json:"model"`
	Status          string             `json:"status"`
	VirtualKeyID    string             `json:"virtual_key_id"`
	VirtualKeyName  string             `json:"virtual_key_name"`
	NumberOfRetries int                `json:"number_of_retries"`
	TokenUsage      *bifrostTokenUsage `json:"token_usage"`
	// Cost is populated only if a future Bifrost build adds a
	// per-request cost field to log entries.
	Cost *float64 `json:"cost"`
}

func (c *bifrostClient) listLogsPage(ctx context.Context, limit, offset int) ([]bifrostLogEntry, error) {
	path := fmt.Sprintf("/api/logs?limit=%d&offset=%d", limit, offset)
	data, err := c.do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	var out struct {
		Logs []bifrostLogEntry `json:"logs"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("parse bifrost logs: %w", err)
	}
	return out.Logs, nil
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// inferenceFail is err() under a name that local error variables cannot
// shadow (handlers hold their own err values).
func inferenceFail(msg string) (ToolResponse, error) {
	return err(msg)
}

func inferenceJSONResult(payload map[string]any) (ToolResponse, error) {
	data, mErr := json.MarshalIndent(payload, "", "  ")
	if mErr != nil {
		return inferenceFail(fmt.Sprintf("marshal result: %v", mErr))
	}
	return ok(string(data))
}

func getStringArray(args map[string]interface{}, key string) ([]string, bool) {
	v, present := args[key]
	if !present {
		return nil, false
	}
	switch arr := v.(type) {
	case []interface{}:
		out := make([]string, 0, len(arr))
		for _, item := range arr {
			s, ok := item.(string)
			if !ok {
				return nil, false
			}
			out = append(out, s)
		}
		return out, true
	case []string:
		return append([]string(nil), arr...), true
	}
	return nil, false
}

// ---------------------------------------------------------------------------
// Tool handlers
// ---------------------------------------------------------------------------

// HandleInferenceListRoutes — inference_list_routes: routes configured in
// Bifrost, with base_url and a health note. Bifrost unreachable is an
// honest tool error, not an empty list.
func HandleInferenceListRoutes(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	client := newBifrostClient()
	providers, err := client.listProviders(ctx)
	if err != nil {
		return inferenceFail(fmt.Sprintf("inference_list_routes: %v", err))
	}
	routes := make([]map[string]any, 0, len(providers))
	for _, p := range providers {
		health := "configured in Bifrost"
		if p.ProviderStatus != "" {
			health = fmt.Sprintf("configured in Bifrost (provider_status: %s)", p.ProviderStatus)
		}
		if p.Status != "" {
			health += fmt.Sprintf("; status: %s", p.Status)
		}
		routes = append(routes, map[string]any{
			"name":     p.Name,
			"base_url": p.NetworkConfig.BaseURL,
			"health":   health,
		})
	}
	return inferenceJSONResult(map[string]any{
		"routes": routes,
		"count":  len(routes),
	})
}

// HandleInferenceTenantUsage — inference_tenant_usage: aggregate Bifrost
// logs for the tenant's virtual key and include the tenant's current
// inference config (or the fail-closed default).
func HandleInferenceTenantUsage(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	tenantID, terr := resolveInferenceTenant(args)
	if terr != nil {
		return inferenceFail(fmt.Sprintf("inference_tenant_usage: %v", terr))
	}
	cfg, alert := readInferenceConfig(tenantID)

	client := newBifrostClient()
	vkName := "tenant-" + tenantID
	vk, err := client.findVirtualKey(ctx, vkName)
	if err != nil {
		return inferenceFail(fmt.Sprintf("inference_tenant_usage: %v", err))
	}

	result := map[string]any{
		"tenantId": tenantID,
		"config":   cfg,
	}
	if alert != "" {
		result["alert"] = alert
	}
	if vk == nil {
		result["virtualKey"] = nil
		result["note"] = "no virtual key rendered yet for this tenant; usage is zero"
		result["usage"] = map[string]any{
			"totalRequests":    0,
			"byProvider":       map[string]int{},
			"byModel":          map[string]int{},
			"promptTokens":     int64(0),
			"completionTokens": int64(0),
			"totalTokens":      int64(0),
			"cost":             "unavailable — no virtual key rendered yet",
		}
		return inferenceJSONResult(result)
	}

	const pageSize = 100
	const maxPages = 20
	byProvider := map[string]int{}
	byModel := map[string]int{}
	var totalRequests int
	var promptTokens, completionTokens, totalTokens int64
	var costTotal float64
	costSeen := false
	for page := 0; page < maxPages; page++ {
		entries, err := client.listLogsPage(ctx, pageSize, page*pageSize)
		if err != nil {
			return inferenceFail(fmt.Sprintf("inference_tenant_usage: %v", err))
		}
		for _, e := range entries {
			if e.VirtualKeyID != vk.ID {
				continue
			}
			totalRequests++
			byProvider[e.Provider]++
			byModel[e.Provider+"/"+e.Model]++
			if e.TokenUsage != nil {
				promptTokens += e.TokenUsage.PromptTokens
				completionTokens += e.TokenUsage.CompletionTokens
				totalTokens += e.TokenUsage.TotalTokens
			}
			if e.Cost != nil {
				costSeen = true
				costTotal += *e.Cost
			}
		}
		if len(entries) < pageSize {
			break
		}
	}

	usage := map[string]any{
		"totalRequests":    totalRequests,
		"byProvider":       byProvider,
		"byModel":          byModel,
		"promptTokens":     promptTokens,
		"completionTokens": completionTokens,
		"totalTokens":      totalTokens,
	}
	if costSeen {
		usage["totalCostUsd"] = costTotal
	} else {
		usage["cost"] = "unavailable — Bifrost log entries in this build carry no per-request cost field; token totals are reported instead"
	}
	result["virtualKey"] = map[string]any{"id": vk.ID, "name": vk.Name, "is_active": vk.IsActive}
	result["usage"] = usage
	return inferenceJSONResult(result)
}

// HandleInferenceSetTenantRoute — inference_set_tenant_route: validate
// routes against the live Bifrost provider list, persist inference.json,
// then re-render the tenant virtual key.
func HandleInferenceSetTenantRoute(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	tenantID, terr := resolveInferenceTenant(args)
	if terr != nil {
		return inferenceFail(fmt.Sprintf("inference_set_tenant_route: %v", terr))
	}
	defaultRoute, hasDefault := getString(args, "defaultRoute")
	allowedRoutes, hasAllowed := getStringArray(args, "allowedRoutes")
	if _, present := args["allowedRoutes"]; present && !hasAllowed {
		return inferenceFail("inference_set_tenant_route: allowedRoutes must be an array of strings")
	}
	if !hasDefault && !hasAllowed {
		return inferenceFail("inference_set_tenant_route: provide defaultRoute and/or allowedRoutes")
	}

	client := newBifrostClient()
	providers, err := client.listProviders(ctx)
	if err != nil {
		return inferenceFail(fmt.Sprintf("inference_set_tenant_route: %v", err))
	}
	known := map[string]bool{}
	for _, p := range providers {
		known[p.Name] = true
	}
	if hasDefault && defaultRoute != "" && !known[defaultRoute] {
		return inferenceFail(fmt.Sprintf("inference_set_tenant_route: unknown route %q (not a Bifrost provider)", defaultRoute))
	}
	for _, r := range allowedRoutes {
		if !known[r] {
			return inferenceFail(fmt.Sprintf("inference_set_tenant_route: unknown route %q (not a Bifrost provider)", r))
		}
	}

	cfg, alert := readInferenceConfig(tenantID)
	if hasDefault && defaultRoute != "" {
		cfg.DefaultRoute = defaultRoute
	}
	if hasAllowed {
		cfg.AllowedRoutes = allowedRoutes
	}
	if err := writeInferenceConfig(tenantID, cfg); err != nil {
		return inferenceFail(fmt.Sprintf("inference_set_tenant_route: write config: %v", err))
	}
	action, err := client.renderTenantVirtualKey(ctx, tenantID, cfg)
	if err != nil {
		return inferenceFail(fmt.Sprintf("inference_set_tenant_route: config written but virtual key render failed: %v", err))
	}

	result := map[string]any{
		"tenantId":   tenantID,
		"config":     cfg,
		"virtualKey": "tenant-" + tenantID,
		"render":     action,
	}
	if alert != "" {
		result["alert"] = alert
	}
	return inferenceJSONResult(result)
}

// HandleInferenceSetTenantLimits — inference_set_tenant_limits: update
// inference.json limits (preserving everything else), then re-render the
// tenant virtual key. Verified live (Dec 18, 2026): virtual keys in this
// Bifrost build carry no budget/rate-limit fields in the GET shape, so
// limits are recorded in inference.json and the result states plainly
// that gateway-side enforcement is not available in this Bifrost build.
func HandleInferenceSetTenantLimits(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	tenantID, terr := resolveInferenceTenant(args)
	if terr != nil {
		return inferenceFail(fmt.Sprintf("inference_set_tenant_limits: %v", terr))
	}
	budget, hasBudget := getFloat(args, "monthlyBudgetUsd")
	rpm, hasRPM := getInt(args, "rpm")
	tpm, hasTPM := getInt(args, "tpm")
	if !hasBudget && !hasRPM && !hasTPM {
		return inferenceFail("inference_set_tenant_limits: provide at least one of monthlyBudgetUsd, rpm, tpm")
	}
	if hasBudget && budget < 0 {
		return inferenceFail("inference_set_tenant_limits: monthlyBudgetUsd must be >= 0")
	}
	if hasRPM && rpm < 0 {
		return inferenceFail("inference_set_tenant_limits: rpm must be >= 0")
	}
	if hasTPM && tpm < 0 {
		return inferenceFail("inference_set_tenant_limits: tpm must be >= 0")
	}

	cfg, alert := readInferenceConfig(tenantID)
	if hasBudget {
		cfg.Limits.MonthlyBudgetUsd = budget
	}
	if hasRPM {
		cfg.Limits.RPM = rpm
	}
	if hasTPM {
		cfg.Limits.TPM = tpm
	}
	if err := writeInferenceConfig(tenantID, cfg); err != nil {
		return inferenceFail(fmt.Sprintf("inference_set_tenant_limits: write config: %v", err))
	}

	client := newBifrostClient()
	action, err := client.renderTenantVirtualKey(ctx, tenantID, cfg)
	if err != nil {
		return inferenceFail(fmt.Sprintf("inference_set_tenant_limits: config written but virtual key render failed: %v", err))
	}

	result := map[string]any{
		"tenantId":   tenantID,
		"config":     cfg,
		"virtualKey": "tenant-" + tenantID,
		"render":     action,
		"note":       "limits recorded in inference.json; gateway-side enforcement is not available in this Bifrost build (virtual keys expose no budget/rate-limit fields in the live GET shape)",
	}
	if alert != "" {
		result["alert"] = alert
	}
	return inferenceJSONResult(result)
}
