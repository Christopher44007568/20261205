package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"pluralboundary/internal/plural"
)

func newTestHandler(t *testing.T) (*Handlers, *plural.Language) {
	t.Helper()
	langs := plural.BuiltinLanguages()
	registry := map[string]*plural.Language{}
	for _, lang := range langs {
		registry[lang.Tag] = lang
	}
	store := NewStore(langs)
	return &Handlers{Store: store, Languages: registry}, registry["ja"]
}

func TestEmptySample(t *testing.T) {
	h, _ := newTestHandler(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/empty?language=xx", nil)
	rec := httptest.NewRecorder()
	h.Routes().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var vm VersionedMatrix
	if err := json.Unmarshal(rec.Body.Bytes(), &vm); err != nil {
		t.Fatal(err)
	}
	if vm.SchemaVersion != APIVersion || vm.Version != 0 || len(vm.Matrix.Rows) != 0 {
		t.Fatalf("bad empty sample: %+v", vm)
	}
}

func TestVersionsAreDistinguished(t *testing.T) {
	h, ja := newTestHandler(t)
	first, _ := h.Store.Latest("ja")
	second := h.Store.Refresh(ja)
	if first.Version == second.Version {
		t.Fatal("refresh must produce a new version")
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/matrix/ja?version=1", nil)
	rec := httptest.NewRecorder()
	h.Routes().ServeHTTP(rec, req)
	var vm VersionedMatrix
	if err := json.Unmarshal(rec.Body.Bytes(), &vm); err != nil {
		t.Fatal(err)
	}
	if vm.Version != 1 {
		t.Fatalf("got version %d want 1", vm.Version)
	}
}

func TestResolveIsIdempotent(t *testing.T) {
	h, _ := newTestHandler(t)
	do := func() (int, map[string]any) {
		body := bytes.NewBufferString(`{"diagnosticId":"missing:ja:one","idempotencyKey":"k-1"}`)
		req := httptest.NewRequest(http.MethodPost,
			"/api/v1/diagnostics/ja/resolve", body)
		rec := httptest.NewRecorder()
		h.Routes().ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	status1, out1 := do()
	status2, out2 := do()
	if status1 != http.StatusCreated || out1["applied"] != true {
		t.Fatalf("first resolve: %d %v", status1, out1)
	}
	if status2 != http.StatusOK || out2["duplicate"] != true {
		t.Fatalf("retry must be duplicate no-op: %d %v", status2, out2)
	}
}

func TestRefreshPreservesResolutions(t *testing.T) {
	h, ja := newTestHandler(t)
	h.Store.Resolve("ja", "missing:ja:one", "k-9")
	vm := h.Store.Refresh(ja)
	if vm.Resolutions["missing:ja:one"] != "k-9" {
		t.Fatalf("resolution lost across refresh: %v", vm.Resolutions)
	}
}

func TestDiagnosticQueuesStaySeparate(t *testing.T) {
	h, _ := newTestHandler(t)
	vm, ok := h.Store.Latest("ja")
	if !ok {
		t.Fatal("ja missing")
	}
	missing := vm.Matrix.DiagnosticsByType(plural.DiagMissingCategory)
	dups := vm.Matrix.DiagnosticsByType(plural.DiagDuplicateRule)
	if len(missing) == 0 || len(dups) != 0 {
		t.Fatalf("queues merged: missing=%d duplicate=%d", len(missing), len(dups))
	}
}
