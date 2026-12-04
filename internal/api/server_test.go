package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"mqbuilder/internal/store"
)

func newTestServer() *Server {
	return New(store.New())
}

func do(t *testing.T, h http.Handler, method, target string, body any) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, target, &buf)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestSampleStates(t *testing.T) {
	srv := newTestServer()

	// 1. 正常取样例
	code, body := do(t, srv.Mux, "GET", "/api/samples?bizId=BIZ-1001", nil)
	if code != http.StatusOK || body["status"] != "ok" {
		t.Fatalf("expected ok sample, got %d %v", code, body)
	}

	// 2. 无记录：404 + not_found，区别于接口失败
	code, body = do(t, srv.Mux, "GET", "/api/samples?bizId=BIZ-9001", nil)
	if code != http.StatusNotFound || body["error"] != "not_found" {
		t.Fatalf("expected not_found 404, got %d %v", code, body)
	}

	// 3. 接口失败：502 + upstream_failure
	code, body = do(t, srv.Mux, "GET", "/api/samples?bizId=BIZ-ERR-1", nil)
	if code != http.StatusBadGateway || body["error"] != "upstream_failure" {
		t.Fatalf("expected upstream_failure 502, got %d %v", code, body)
	}

	// 动态开关的失败模拟
	srv.Store.SetFail("BIZ-1001", true)
	code, body = do(t, srv.Mux, "GET", "/api/samples?bizId=BIZ-1001", nil)
	if code != http.StatusBadGateway {
		t.Fatalf("expected toggled failure, got %d %v", code, body)
	}
}

func TestValidateBeforeSave(t *testing.T) {
	srv := newTestServer()

	code, body := do(t, srv.Mux, "POST", "/api/queries/validate", map[string]string{
		"query": "(min-width: 600px) and (pointer: fine)",
	})
	if code != http.StatusOK || body["valid"] != true {
		t.Fatalf("valid query rejected: %d %v", code, body)
	}

	code, body = do(t, srv.Mux, "POST", "/api/queries/validate", map[string]string{
		"query": "(min-width: wide)",
	})
	if code != http.StatusBadRequest || body["error"] != "invalid_syntax" {
		t.Fatalf("invalid query should fail syntax check, got %d %v", code, body)
	}
}

func TestConfirmLocksSelection(t *testing.T) {
	srv := newTestServer()
	payload := map[string]string{
		"bizId": "BIZ-1001", "componentId": "hero-banner",
		"query": "(pointer: coarse)", "label": "触控大按钮版",
	}
	code, _ := do(t, srv.Mux, "POST", "/api/selections", payload)
	if code != http.StatusCreated {
		t.Fatalf("first confirm should succeed, got %d", code)
	}

	// 已确认的选择不能被反向改写
	payload["query"] = "(pointer: fine)"
	code, body := do(t, srv.Mux, "POST", "/api/selections", payload)
	if code != http.StatusConflict || body["error"] != "selection_locked" {
		t.Fatalf("expected selection_locked 409, got %d %v", code, body)
	}

	// 无效语法不允许保存
	bad := map[string]string{
		"bizId": "BIZ-1001", "componentId": "nav-bar",
		"query": "(orientation: sideways)",
	}
	code, body = do(t, srv.Mux, "POST", "/api/selections", bad)
	if code != http.StatusBadRequest || body["error"] != "invalid_syntax" {
		t.Fatalf("expected invalid_syntax 400, got %d %v", code, body)
	}

	// 显式解锁后可重新确认
	req := httptest.NewRequest(http.MethodDelete, "/api/selections/BIZ-1001/hero-banner", nil)
	rec := httptest.NewRecorder()
	srv.Mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("release failed: %d", rec.Code)
	}
	code, _ = do(t, srv.Mux, "POST", "/api/selections", map[string]string{
		"bizId": "BIZ-1001", "componentId": "hero-banner",
		"query": "(pointer: fine)", "label": "精细指针版",
	})
	if code != http.StatusCreated {
		t.Fatalf("re-confirm after release should succeed, got %d", code)
	}
}

func TestPublishRevisionAndHistory(t *testing.T) {
	srv := newTestServer()
	code, body := do(t, srv.Mux, "POST", "/api/samples/revision", map[string]any{
		"bizId":      "BIZ-9001",
		"components": []store.Component{},
	})
	if code != http.StatusCreated {
		t.Fatalf("publish failed: %d %v", code, body)
	}
	code, body = do(t, srv.Mux, "GET", "/api/samples?bizId=BIZ-9001", nil)
	if code != http.StatusOK {
		t.Fatalf("new revision should now resolve, got %d %v", code, body)
	}
	code, body = do(t, srv.Mux, "GET", "/api/samples/history?bizId=BIZ-1001", nil)
	if code != http.StatusOK || len(body["history"].([]any)) != 2 {
		t.Fatalf("history should contain 2 revisions, got %d %v", code, body)
	}
}
