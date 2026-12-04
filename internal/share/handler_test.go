package share

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func newTestServer() (*Store, http.Handler) {
	s := NewStore()
	return s, NewHandler(s, NewConstructor(s))
}

func postJSON(t *testing.T, h http.Handler, path string, body any) (int, map[string]any) {
	t.Helper()
	return doJSON(t, h, http.MethodPost, path, body)
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any) (int, map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestHTTPCreateIdempotent(t *testing.T) {
	_, h := newTestServer()
	body := map[string]any{
		"cardId": "c1", "title": "标题", "summary": "摘要",
		"link": "https://x", "idempotencyKey": "idem-7",
	}
	code1, out1 := postJSON(t, h, "/api/share-tasks", body)
	code2, out2 := postJSON(t, h, "/api/share-tasks", body)
	if code1 != http.StatusCreated || code2 != http.StatusOK {
		t.Fatalf("状态码异常: %d %d", code1, code2)
	}
	id1 := out1["task"].(map[string]any)["id"]
	id2 := out2["task"].(map[string]any)["id"]
	if id1 != id2 || out2["reused"] != true {
		t.Fatal("重复请求必须复用同一任务")
	}
}

func TestHTTPConflictOnStaleVersion(t *testing.T) {
	s, h := newTestServer()
	task, _, _ := s.CreateTask(sampleReq("k"))

	code, _ := doJSON(t, h, http.MethodPatch, "/api/share-tasks/"+task.ID, map[string]any{
		"title": "先到的改动", "version": task.Version,
	})
	if code != http.StatusOK {
		t.Fatalf("首次更新应成功，得到 %d", code)
	}

	code, out := doJSON(t, h, http.MethodPatch, "/api/share-tasks/"+task.ID, map[string]any{
		"title": "后到的改动", "version": task.Version,
	})
	if code != http.StatusConflict {
		t.Fatalf("并发旧版本应返回 409，得到 %d", code)
	}
	if out["code"] != "version_conflict" {
		t.Fatalf("应返回明确错误码，得到 %v", out["code"])
	}
}

func TestHTTPHistoryReadOnly(t *testing.T) {
	s, h := newTestServer()
	task, _, _ := s.CreateTask(sampleReq("k"))

	req := httptest.NewRequest(http.MethodDelete, "/api/share-tasks/"+task.ID+"/history", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("历史仅作查看，删除应被拒绝，得到 %d", rec.Code)
	}
}
