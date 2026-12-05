package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEmbeddedFrontendServedAtRoot(t *testing.T) {
	handler := frontendHandler("")

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d", rec.Code)
	}
	if body := rec.Body.String(); !strings.Contains(body, "多层容器卡片编排器") || !strings.Contains(body, `data-card-grid="primary"`) {
		t.Fatalf("index.html missing orchestrator markup")
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("index content-type = %q", ct)
	}

	for _, asset := range []string{"/app.js", "/card-orchestrator.js", "/layout-core.js", "/record-store.js", "/styles.css", "/favicon.svg"} {
		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodGet, asset, nil)
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d", asset, rec.Code)
		}
		if rec.Body.Len() < 100 {
			t.Fatalf("GET %s body too small: %d bytes", asset, rec.Body.Len())
		}
	}
}

func TestNoGlobalMediaBreakpointsInStylesheet(t *testing.T) {
	handler := frontendHandler("")
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/styles.css", nil)
	handler.ServeHTTP(rec, req)
	if strings.Contains(rec.Body.String(), "@media") {
		t.Fatalf("styles.css must not contain global @media breakpoints")
	}
	if !strings.Contains(rec.Body.String(), "@container") {
		t.Fatalf("styles.css should use @container queries")
	}
}
