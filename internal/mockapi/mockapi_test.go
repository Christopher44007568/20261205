package mockapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func postRoleCheck(t *testing.T, srv *Server, req CheckRequest) CheckResponse {
	t.Helper()
	body, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	r := httptest.NewRequest(http.MethodPost, "/api/aria/role-check", bytes.NewReader(body))
	w := httptest.NewRecorder()
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	var resp CheckResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return resp
}

func TestEmptySampleShape(t *testing.T) {
	srv := NewServer()
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)
	r := httptest.NewRequest(http.MethodGet, "/api/aria/empty-sample", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	var sample EmptySample
	if err := json.Unmarshal(w.Body.Bytes(), &sample); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if sample.Version != 1 || sample.Diagnostics == nil || len(sample.Diagnostics) != 0 {
		t.Fatalf("unexpected sample: %+v", sample)
	}
}

func TestSameOperationAppliesOnlyOnce(t *testing.T) {
	srv := NewServer()
	req := CheckRequest{
		OperationID: "op-1",
		Attempt:     1,
		Items:       []CheckItem{{ID: "n1", Role: "button"}},
	}
	first := postRoleCheck(t, srv, req)
	if first.Duplicate {
		t.Fatal("first call must not be marked duplicate")
	}
	// Re-send the identical operation: must be served from cache.
	second := postRoleCheck(t, srv, req)
	if !second.Duplicate {
		t.Fatal("second call with same operationId must be marked duplicate")
	}
	if second.CheckedAt != first.CheckedAt {
		t.Fatal("duplicate call must return the cached result, not reprocess")
	}
	// A mutated payload under the same operationId is still ignored.
	mutated := req
	mutated.Items = []CheckItem{{ID: "n1", Role: "not-a-role"}}
	third := postRoleCheck(t, srv, mutated)
	if !third.Duplicate || third.Results[0].Role != "button" {
		t.Fatalf("operation must take effect only once, got %+v", third)
	}
}

func TestRetryOnlyFailedItemsKeepsSuccesses(t *testing.T) {
	srv := NewServer()
	items := []CheckItem{
		{ID: "keep-ok", Role: "button"},
		{ID: "flaky-a", Role: "checkbox"},
		{ID: "flaky-b", Role: "link"},
	}
	first := postRoleCheck(t, srv, CheckRequest{OperationID: "op-2", Attempt: 1, Items: items})

	failed := map[string]bool{}
	succeeded := map[string]bool{}
	for _, res := range first.Results {
		if res.Status == "failed" {
			failed[res.ID] = true
		} else {
			succeeded[res.ID] = true
		}
	}
	if len(failed) == 0 {
		t.Skip("mock produced no transient failures for these IDs")
	}

	// Client retries with only the failed items under a new operationId.
	retryItems := []CheckItem{}
	for _, it := range items {
		if failed[it.ID] {
			retryItems = append(retryItems, it)
		}
	}
	second := postRoleCheck(t, srv, CheckRequest{OperationID: "op-3", Attempt: 2, Items: retryItems})
	if len(second.Results) != len(retryItems) {
		t.Fatalf("retry must only process failed items, got %+v", second.Results)
	}
	for _, res := range second.Results {
		if succeeded[res.ID] {
			t.Fatalf("previously successful item %s was reprocessed", res.ID)
		}
		if res.Status != "ok" {
			t.Fatalf("retried item %s should now succeed: %s", res.ID, res.Reason)
		}
	}
}

func TestUnknownRoleAlwaysFails(t *testing.T) {
	srv := NewServer()
	req := CheckRequest{
		OperationID: "op-4",
		Attempt:     1,
		Items:       []CheckItem{{ID: "x", Role: "definitely-not-a-role"}},
	}
	resp := postRoleCheck(t, srv, req)
	if resp.Results[0].Status != "failed" {
		t.Fatalf("unknown role must fail, got %+v", resp.Results[0])
	}
}

func TestRoleCheckRejectsBadInput(t *testing.T) {
	srv := NewServer()
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	r := httptest.NewRequest(http.MethodGet, "/api/aria/role-check", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET must be rejected, got %d", w.Code)
	}

	r = httptest.NewRequest(http.MethodPost, "/api/aria/role-check",
		bytes.NewReader([]byte(`{"items":[]}`)))
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("missing operationId must be rejected, got %d", w.Code)
	}
}
