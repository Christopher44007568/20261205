package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"focuseditor/internal/policy"
)

func newTestServer(t *testing.T) (*Server, *policy.Store) {
	t.Helper()
	store, err := policy.NewStore(filepath.Join(t.TempDir(), "policy.json"), policy.DefaultThemes())
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	srv := New(store, http.NotFoundHandler())
	return srv, store
}

func TestHealthResponseShapeAndOrder(t *testing.T) {
	srv, _ := newTestServer(t)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	want := `{"status":"ok","code":200,"message":"focus-visibility editor is running"}` + "\n"
	if body != want {
		t.Fatalf("unstable/incorrect body:\n%s", body)
	}
}

func TestGetPolicyHasStableTopLevelOrder(t *testing.T) {
	srv, _ := newTestServer(t)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/policy", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	keys := []string{`"status"`, `"code"`, `"message"`, `"policy"`, `"version"`, `"name"`, `"default"`, `"keyboard"`, `"mouse"`, `"touch"`, `"highContrast"`, `"previewOnly"`, `"updatedAt"`}
	last := -1
	for _, k := range keys {
		idx := strings.Index(body, k)
		if idx < 0 {
			t.Fatalf("missing key %s in %s", k, body)
		}
		if idx <= last {
			t.Fatalf("key %s out of stable order", k)
		}
		last = idx
	}
}

func TestImportFailureKeepsOldStrategyOverHTTP(t *testing.T) {
	srv, store := newTestServer(t)
	before := store.Active()

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/policy/import", bytes.NewBufferString("{broken")))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", rec.Code)
	}
	var resp response
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Status != "error" || resp.Policy == nil {
		t.Fatalf("response must carry explicit error status and retained policy: %+v", resp)
	}
	if store.Active() != before {
		t.Fatal("active policy changed despite failed import")
	}
	if !strings.Contains(resp.Message, "retained") {
		t.Fatalf("message should state retention: %q", resp.Message)
	}
}

func TestPutValidationFailureIsExplicit(t *testing.T) {
	srv, store := newTestServer(t)
	bad := store.Active()
	bad.Touch.Offset = 999
	raw, _ := json.Marshal(bad)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/policy", bytes.NewReader(raw)))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", rec.Code)
	}
	var resp response
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Issues) == 0 || resp.Issues[0].Path != "touch.offset" {
		t.Fatalf("expected touch.offset issue, got %+v", resp.Issues)
	}
}

func TestThemesAreReturned(t *testing.T) {
	srv, _ := newTestServer(t)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/themes", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"production":true`) {
		t.Fatalf("themes missing: %s", rec.Body.String())
	}
}
