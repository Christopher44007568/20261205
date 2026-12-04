package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func newTestServer(t *testing.T, delay time.Duration) *Server {
	t.Helper()
	s, err := New(t.TempDir()+"/store.json", delay)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return s
}

func do(t *testing.T, s *Server, req *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, req)
	return rr
}

func TestDelayPreservesIdentity(t *testing.T) {
	s := newTestServer(t, 150*time.Millisecond)
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	req.Header.Set(HeaderRequestID, "req-123")
	req.Header.Set(HeaderOwnerID, "owner-a")
	req.Header.Set(HeaderExecutionID, "exec-9")

	start := time.Now()
	rr := do(t, s, req)
	elapsed := time.Since(start)

	if elapsed < 150*time.Millisecond {
		t.Fatalf("expected delay >=150ms, got %s", elapsed)
	}
	if got := rr.Header().Get(HeaderRequestID); got != "req-123" {
		t.Fatalf("request id lost after delay: %q", got)
	}
	if got := rr.Header().Get(HeaderOwnerID); got != "owner-a" {
		t.Fatalf("owner id lost after delay: %q", got)
	}
	if got := rr.Header().Get(HeaderExecutionID); got != "exec-9" {
		t.Fatalf("execution id lost after delay: %q", got)
	}
	var body struct {
		Identity Identity `json:"identity"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Identity.RequestID != "req-123" || body.Identity.OwnerID != "owner-a" {
		t.Fatalf("identity not echoed in body: %+v", body.Identity)
	}
}

func TestDelayOverrideViaHeader(t *testing.T) {
	s := newTestServer(t, 0)
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	req.Header.Set(HeaderTestDelay, "120")
	start := time.Now()
	do(t, s, req)
	if elapsed := time.Since(start); elapsed < 120*time.Millisecond {
		t.Fatalf("header delay not applied: %s", elapsed)
	}
}

func TestServerGeneratesRequestID(t *testing.T) {
	s := newTestServer(t, 0)
	rr := do(t, s, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if rr.Header().Get(HeaderRequestID) == "" {
		t.Fatal("expected server-issued request id")
	}
}
