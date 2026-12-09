package controlplane

// Contract pins for the canonical memory identity. The .memdb idempotence
// guarantee and the portability re-key (spec §4 rule 1) both rest on this
// function being STABLE across releases — an algorithm change would silently
// fork every existing content-addressed row on the next write.

import (
	"strings"
	"testing"
)

func TestDeriveMemID_StableContentAddressed(t *testing.T) {
	a := DeriveMemID("same fact")
	b := DeriveMemID("same fact")
	if a != b {
		t.Fatalf("same content derived differently: %q vs %q", a, b)
	}
	if !strings.HasPrefix(a, "mem-") {
		t.Fatalf("mem- prefix is load-bearing (extract_relations): got %q", a)
	}
	if DeriveMemID("different fact") == a {
		t.Fatalf("distinct content collided: %q", a)
	}
	if DeriveMemID("") == "" {
		t.Fatalf("empty content must still derive an id")
	}
}
