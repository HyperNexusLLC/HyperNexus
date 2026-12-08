package httpapi

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// e2e audit 2026-12-08 F2: empty `facts/add` and malformed `observations/record`
// payloads answered 503 ("missing memory content" / "missing observation
// content"). 503 = service unavailable; a CLIENT validation error must be 400.
// These pin the status class at the handler boundary (validation runs before
// any upstream bridge call, so bad input also costs zero round-trips).

func TestFactsAdd_EmptyContentIs400Not503(t *testing.T) {
	s := &Server{}
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/memory/facts/add", strings.NewReader(`{"title":"no content"}`))
	s.handleMemoryAddFact(w, r)
	if w.Code != 400 {
		t.Fatalf("empty facts/add content: status = %d (%s), want 400", w.Code, w.Body.String())
	}
}

func TestRecordObservation_EmptyContentIs400Not503(t *testing.T) {
	s := &Server{}
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/memory/observations/record", strings.NewReader(`{"type":"discovery"}`))
	s.handleMemoryRecordObservation(w, r)
	if w.Code != 400 {
		t.Fatalf("empty observation content+narrative: status = %d (%s), want 400", w.Code, w.Body.String())
	}
}
