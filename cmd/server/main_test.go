package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersionEndpoint(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/__layerdebug/version", nil)
	rec := httptest.NewRecorder()
	versionHandler(rec, req)

	if got := rec.Header().Get("X-LayerDebug-Server-Version"); got != ServerVersion {
		t.Fatalf("version header = %q, want %q", got, ServerVersion)
	}
	body := rec.Body.String()
	if !strings.Contains(body, ServerVersion) {
		t.Fatalf("body %q missing version %q", body, ServerVersion)
	}
}

func TestVersionHeaderOnStaticFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html></html>"), 0o600); err != nil {
		t.Fatal(err)
	}
	handler := versionHeader(http.FileServer(http.Dir(dir)))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("X-LayerDebug-Server-Version"); got != ServerVersion {
		t.Fatalf("static version header = %q, want %q", got, ServerVersion)
	}
}

func TestHealthEndpoint(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/__layerdebug/health", nil)
	rec := httptest.NewRecorder()
	healthHandler(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "ok") {
		t.Fatalf("unexpected health response: code=%d body=%s", rec.Code, rec.Body.String())
	}
}
