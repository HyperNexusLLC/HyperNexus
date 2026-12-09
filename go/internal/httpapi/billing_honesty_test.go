package httpapi

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestLocalBillingStatusHonestDefaults pins the 2026-12-07 honesty fix: the
// local billing preview must NEVER fabricate subscription state. Before the
// fix, absent config defaulted to "Commercial Cloud SaaS" / "ACTIVE (PAID)" /
// "$499.00 / month" / "Visa ending in 4242" / an invented customer ID — a fake
// paid subscription rendered on the dashboard, contradicting both the
// consensus honesty rule ("defaults are honest emptiness, never invented
// revenue state") and ground-truth pricing (docs/PRICING.md: $5/seat/mo).
//
// Contract pinned here:
//   - absent config => fields empty/"unknown", never a paid-plan string
//   - stripe.available == false (the preview cannot verify real Stripe state)
//   - stripe.source == "local-preview-unverified"
//   - stripe.status is an explicit non-empty unknown marker
func TestLocalBillingStatusHonestDefaults(t *testing.T) {
	s := newTestServerHelper(t)
	resp := s.buildLocalBillingStatusResponse()
	raw, _ := json.Marshal(resp)

	for _, banned := range []string{
		"ACTIVE (PAID)",
		"499.00",
		"Visa ending in 4242",
		"cus_R8vB42tX910a",
		"Commercial Cloud SaaS",
	} {
		if strings.Contains(string(raw), banned) {
			t.Fatalf("local billing preview fabricates %q in defaults: %s", banned, raw)
		}
	}

	stripe, _ := resp["stripe"].(map[string]any)
	if stripe == nil {
		t.Fatal("stripe block missing from local billing preview")
	}
	if stripe["available"] != false {
		t.Fatalf("stripe.available must be false for an unverified local preview, got %v", stripe["available"])
	}
	if stripe["source"] != "local-preview-unverified" {
		t.Fatalf("stripe.source must label the preview unverified, got %v", stripe["source"])
	}
	if status, _ := stripe["status"].(string); status == "" {
		t.Fatal("stripe.status must be an explicit unknown marker, never empty")
	}
	if plan, _ := stripe["plan"].(string); plan != "" {
		t.Fatalf("absent config must leave stripe.plan empty, got %q", plan)
	}
}
