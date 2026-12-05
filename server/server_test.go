package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"readingreturn/rrm"
)

func newTestServer(t *testing.T) (*httptest.Server, *rrm.Manager) {
	t.Helper()
	clock := func() time.Time {
		return time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	}
	mgr, err := rrm.NewManager(rrm.NewMemoryStore(), clock)
	if err != nil {
		t.Fatalf("manager: %v", err)
	}
	srv := httptest.NewServer(New(mgr).Handler())
	t.Cleanup(srv.Close)
	return srv, mgr
}

func doJSON(t *testing.T, method, url string, body any) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode: %v", err)
		}
	}
	req, err := http.NewRequest(method, url, &buf)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return resp.StatusCode, out
}

func TestHTTPEndToEnd(t *testing.T) {
	srv, _ := newTestServer(t)
	base := srv.URL

	if status, body := doJSON(t, http.MethodPut, base+"/books/book-1",
		map[string]string{"title": "HTTP 样例书"}); status != http.StatusOK {
		t.Fatalf("upsert book status=%d body=%v", status, body)
	}

	chapter := map[string]any{
		"title": "第一章", "order": 1, "version": 1,
		"blocks": []map[string]any{
			{"id": "h1", "heading": true, "text": "第一章"},
			{"id": "p1", "text": "脚注所在段落 [1]。"},
			{"id": "p2", "text": "包含术语锚点的段落。"},
		},
	}
	if status, body := doJSON(t, http.MethodPut, base+"/books/book-1/chapters/ch1", chapter); status != http.StatusCreated {
		t.Fatalf("put chapter status=%d body=%v", status, body)
	}

	// 三类返回点。
	status, body := doJSON(t, http.MethodPost, base+"/books/book-1/points", map[string]any{
		"source": "footnote", "ref": "fn-1", "chapterId": "ch1",
		"anchor": map[string]any{"kind": "paragraph", "blockId": "p1", "scrollFraction": 0.2},
	})
	if status != http.StatusCreated {
		t.Fatalf("create footnote status=%d body=%v", status, body)
	}
	footnoteID := body["id"].(string)

	status, body = doJSON(t, http.MethodPost, base+"/books/book-1/points", map[string]any{
		"source": "term", "ref": "术语", "chapterId": "ch1",
		"anchor": map[string]any{
			"kind": "selection", "blockId": "p2", "quote": "术语",
			"startRune": 2, "endRune": 4, "scrollFraction": 0.4,
		},
	})
	if status != http.StatusCreated {
		t.Fatalf("create term status=%d body=%v", status, body)
	}
	termID := body["id"].(string)

	// 章节内容变化：p2 删除，术语文字移动到 p3。
	updated := map[string]any{
		"title": "第一章", "order": 1, "version": 2,
		"blocks": []map[string]any{
			{"id": "h1", "heading": true, "text": "第一章"},
			{"id": "p1", "text": "脚注所在段落 [1]。"},
			{"id": "p3", "text": "新段落，术语文字还在这里。"},
		},
	}
	status, body = doJSON(t, http.MethodPut, base+"/books/book-1/chapters/ch1", updated)
	if status != http.StatusOK {
		t.Fatalf("update chapter status=%d body=%v", status, body)
	}
	remapped := body["remapped"].([]any)
	if len(remapped) != 2 {
		t.Fatalf("remapped count = %d, want 2", len(remapped))
	}

	status, pointBody := doJSON(t, http.MethodGet, base+"/points/"+termID, nil)
	if status != http.StatusOK {
		t.Fatalf("get term point: %d", status)
	}
	current := pointBody["current"].(map[string]any)
	anchor := current["anchor"].(map[string]any)
	if anchor["blockId"] != "p3" || pointBody["status"] != "remapped" {
		t.Fatalf("term not remapped to p3: %v", pointBody)
	}

	// 恢复提示 -> 可见 -> 放弃术语点。
	status, bundle := doJSON(t, http.MethodPost, base+"/books/book-1/restore/bundle", nil)
	if status != http.StatusOK {
		t.Fatalf("bundle: %d %v", status, bundle)
	}
	snapID := bundle["id"].(string)
	if status, _ = doJSON(t, http.MethodPost, base+"/restore/"+snapID+"/visible", nil); status != http.StatusOK {
		t.Fatalf("visible: %d", status)
	}
	if status, _ = doJSON(t, http.MethodPost,
		base+"/restore/"+snapID+"/items/"+termID+"/dismiss", nil); status != http.StatusOK {
		t.Fatalf("dismiss item: %d", status)
	}
	if status, _ = doJSON(t, http.MethodPost, base+"/restore/"+snapID+"/close", nil); status != http.StatusOK {
		t.Fatalf("close: %d", status)
	}

	// 刷新：新 bundle 不再包含被放弃的术语点。
	status, refreshed := doJSON(t, http.MethodPost, base+"/books/book-1/restore/bundle", nil)
	if status != http.StatusOK {
		t.Fatalf("refresh bundle: %d", status)
	}
	for _, raw := range refreshed["items"].([]any) {
		item := raw.(map[string]any)
		if point, ok := item["point"].(map[string]any); ok && point["id"] == termID {
			t.Fatal("dismissed term point reappeared after refresh")
		}
	}

	// 健康检查与状态导出。
	if status, _ = doJSON(t, http.MethodGet, base+"/health", nil); status != http.StatusOK {
		t.Fatalf("health: %d", status)
	}
	if status, state := doJSON(t, http.MethodGet, base+"/state", nil); status != http.StatusOK {
		t.Fatalf("state: %d", status)
	} else if _, ok := state["points"]; !ok {
		t.Fatal("state export missing points")
	}
	_ = footnoteID
}
