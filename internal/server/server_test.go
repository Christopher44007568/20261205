package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func postBatch(t *testing.T, h http.Handler, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/batch", bytes.NewBufferString(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestBatchContradictionRejectedAndNotMerged(t *testing.T) {
	h := New().Handler()
	body := `{"records":[
		{"id":"r1","action":"acquire","duration":600},
		{"id":"r1","action":"release"}
	]}`
	rec := postBatch(t, h, body)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp["error"] != "contradictory_batch" {
		t.Fatalf("unexpected error code: %v", resp["error"])
	}

	// Nothing must have been written.
	listReq := httptest.NewRequest(http.MethodGet, "/api/records", nil)
	listRec := httptest.NewRecorder()
	h.ServeHTTP(listRec, listReq)
	if !bytes.Contains(listRec.Body.Bytes(), []byte(`[]`)) {
		t.Fatalf("expected empty records after rejection, got %s", listRec.Body.String())
	}
}

func TestBatchIdenticalDuplicatesAccepted(t *testing.T) {
	h := New().Handler()
	body := `{"records":[
		{"id":"r1","action":"acquire","duration":600},
		{"id":"r1","action":"acquire","duration":600}
	]}`
	rec := postBatch(t, h, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var result BatchResult
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Duplicates != 1 || len(result.Processed) != 2 {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestBatchMalformedItem(t *testing.T) {
	h := New().Handler()
	body := `{"records":[{"id":"r1","action":"explode"}]}`
	rec := postBatch(t, h, body)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d", rec.Code)
	}
}

func TestPanelFailureResponse(t *testing.T) {
	h := New().Handler()
	req := httptest.NewRequest(http.MethodGet, "/api/panel?fail=1", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", rec.Code)
	}
	var resp map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp["error"] != "panel_unavailable" || resp["reason"] == "" {
		t.Fatalf("missing explanatory failure: %+v", resp)
	}
}

func TestPanelRequestCanceledIndependently(t *testing.T) {
	h := New().Handler()
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, "/api/panel?fail=1&delay=5s", nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		h.ServeHTTP(rec, req)
		close(done)
	}()
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("handler did not return after context cancellation")
	}
	// A canceled request must not be rendered as a failure response.
	if rec.Code != http.StatusOK || rec.Body.Len() != 0 {
		t.Fatalf("expected empty canceled response, got status=%d body=%q", rec.Code, rec.Body.String())
	}
}

func TestPanelSuccess(t *testing.T) {
	h := New().Handler()
	req := httptest.NewRequest(http.MethodGet, "/api/panel", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}
