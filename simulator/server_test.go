package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func newTestServer(t *testing.T) (*Server, *http.ServeMux) {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "ledger.jsonl"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	srv := NewServer(store)
	mux := http.NewServeMux()
	srv.Routes(mux)
	return srv, mux
}

func do(t *testing.T, mux *http.ServeMux, target string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response %q: %v", rec.Body.String(), err)
	}
	return rec.Code, body
}

func TestSimulateFailsThenRetrySucceeds(t *testing.T) {
	_, mux := newTestServer(t)

	status, body := do(t, mux, "/api/simulate?origin=tab-a&tabId=t1&attempt=1&failUntil=3")
	if status != http.StatusServiceUnavailable {
		t.Fatalf("attempt 1 status = %d, want 503", status)
	}
	if body["retryable"] != true {
		t.Fatalf("attempt 1 should be retryable, got %v", body)
	}

	status, body = do(t, mux, "/api/simulate?origin=tab-a&tabId=t1&attempt=2&failUntil=3")
	if status != http.StatusServiceUnavailable {
		t.Fatalf("attempt 2 status = %d, want 503", status)
	}

	status, body = do(t, mux, "/api/simulate?origin=tab-a&tabId=t1&attempt=3&failUntil=3")
	if status != http.StatusOK {
		t.Fatalf("attempt 3 status = %d, want 200", status)
	}
	if body["retryable"] != false {
		t.Fatalf("attempt 3 should not be retryable, got %v", body)
	}
	if body["failCount"] != float64(2) {
		t.Fatalf("failCount = %v, want 2", body["failCount"])
	}
}

func TestRequestLedgerRecordsOriginAndFilters(t *testing.T) {
	_, mux := newTestServer(t)

	do(t, mux, "/api/simulate?origin=tab-a&tabId=t1&attempt=1&failUntil=1")
	do(t, mux, "/api/simulate?origin=tab-b&tabId=t2&attempt=1&failUntil=1")

	status, body := do(t, mux, "/api/requests")
	if status != http.StatusOK || body["count"] != float64(2) {
		t.Fatalf("full ledger = %v (status %d)", body, status)
	}

	status, body = do(t, mux, "/api/requests?origin=tab-b")
	if status != http.StatusOK || body["count"] != float64(1) {
		t.Fatalf("filtered ledger = %v (status %d)", body, status)
	}
	records := body["records"].([]any)
	record := records[0].(map[string]any)
	if record["origin"] != "tab-b" || record["tabId"] != "t2" {
		t.Fatalf("origin labels missing: %v", record)
	}
	if record["result"] != "succeeded" {
		t.Fatalf("result = %v, want succeeded", record["result"])
	}
}

func TestLedgerPersistsAcrossReopen(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ledger.jsonl")

	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	if err := store.Append(SourceRecord{ID: "x1", Origin: "tab-a", Result: "failed"}); err != nil {
		t.Fatalf("append: %v", err)
	}

	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	if got := reopened.FailCount("tab-a"); got != 1 {
		t.Fatalf("reopened fail count = %d, want 1", got)
	}
	if len(reopened.All()) != 1 {
		t.Fatalf("reopened records = %d, want 1", len(reopened.All()))
	}
}

func TestResetClearsLedger(t *testing.T) {
	srv, mux := newTestServer(t)
	do(t, mux, "/api/simulate?origin=tab-a&attempt=1&failUntil=2")

	req := httptest.NewRequest(http.MethodPost, "/api/requests/reset", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("reset status = %d", rec.Code)
	}
	if len(srv.store.All()) != 0 || srv.store.FailCount("tab-a") != 0 {
		t.Fatalf("store not cleared: %+v", srv.store.All())
	}
}
