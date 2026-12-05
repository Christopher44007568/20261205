package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTestMux() *http.ServeMux {
	// Recreate the same routing table via a small helper to keep main lean.
	mux := http.NewServeMux()
	registerRoutes(mux)
	return mux
}

func TestSamplesEndpoint(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/samples", nil)
	rec := httptest.NewRecorder()
	newTestMux().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if _, ok := payload["messages"]; !ok {
		t.Fatal("samples payload missing messages")
	}
}

func TestMessagesEndpointRejectsUnknownLocale(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/messages?locale=de&messageId=save.succeeded", nil)
	rec := httptest.NewRecorder()
	newTestMux().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestSimulateBatchEndpoint(t *testing.T) {
	body := `{"batchId":"B-X","recordIds":["r-1","r-2","r-3"],"attempt":1,"locale":"zh"}`
	req := httptest.NewRequest(http.MethodPost, "/api/simulate/batch", strings.NewReader(body))
	rec := httptest.NewRecorder()
	newTestMux().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Result struct {
			Failed int `json:"failed"`
		} `json:"result"`
		Announcements map[string]string `json:"announcements"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if payload.Result.Failed != 1 {
		t.Fatalf("failed = %d, want 1", payload.Result.Failed)
	}
	if !strings.Contains(payload.Announcements["batch.summary"], "批次 B-X") {
		t.Fatalf("missing localized summary: %v", payload.Announcements)
	}
	if !strings.Contains(payload.Announcements["batch.failed"], "失败") {
		t.Fatalf("missing localized failure message: %v", payload.Announcements)
	}
}

func TestSimulateBatchValidatesInput(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/simulate/batch", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()
	newTestMux().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}
