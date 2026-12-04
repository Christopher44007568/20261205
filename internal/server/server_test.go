package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func newTestServer(t *testing.T) (*httptest.Server, *SessionStore) {
	t.Helper()
	store := NewSessionStore()
	return httptest.NewServer(New(store).Handler()), store
}

func postJSON(t *testing.T, url string, body any) (int, map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	resp, err := http.Post(url, "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	defer resp.Body.Close()
	out := map[string]any{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func createFixtureSession(t *testing.T, base, fixtureID string) (string, int64) {
	t.Helper()
	status, body := postJSON(t, base+"/api/sessions", map[string]string{"fixtureId": fixtureID})
	if status != http.StatusCreated {
		t.Fatalf("创建会话失败: %d %v", status, body)
	}
	session := body["session"].(map[string]any)
	return session["id"].(string), int64(session["revision"].(float64))
}

func TestFixtureListAndCreateSession(t *testing.T) {
	server, _ := newTestServer(t)
	defer server.Close()

	resp, err := http.Get(server.URL + "/api/fixtures")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body struct {
		Fixtures []Fixture `json:"fixtures"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if len(body.Fixtures) < 7 {
		t.Fatalf("备选数据数量不足: %d", len(body.Fixtures))
	}

	id, revision := createFixtureSession(t, server.URL, "mixed-errors")
	if id == "" || revision != 2 {
		t.Fatalf("会话初始状态异常: id=%s revision=%d", id, revision)
	}
}

func TestCheckFlowAndFixUpdatesCount(t *testing.T) {
	server, _ := newTestServer(t)
	defer server.Close()
	id, revision := createFixtureSession(t, server.URL, "mixed-errors")

	// 初始报告应同时包含变量缺失与标签嵌套问题。
	_, body := postJSON(t, server.URL+"/api/sessions/"+id+"/check", map[string]any{
		"source":       "<b>Hello ${user}, your order <i>${orderId}</i> is confirmed</b> for ${count} items.",
		"translation":  "<b>欢迎 ${user}，您的订单 <i>${orderId}</b></i> 已确认。",
		"baseRevision": revision,
	})
	report := body["report"].(map[string]any)
	total := int(report["total"].(float64))
	if total == 0 {
		t.Fatal("初始检查应发现问题")
	}
	counts := report["counts"].(map[string]any)
	if counts["variable"] == nil || counts["tag"] == nil {
		t.Fatalf("变量与标签问题应分别定位: %v", counts)
	}

	// 修复标签层级，剩余问题数量应同步下降。
	newRevision := int64(body["session"].(map[string]any)["revision"].(float64))
	_, body2 := postJSON(t, server.URL+"/api/sessions/"+id+"/check", map[string]any{
		"source":       "<b>Hello ${user}, your order <i>${orderId}</i> is confirmed</b> for ${count} items.",
		"translation":  "<b>欢迎 ${user}，您的订单 <i>${orderId}</i> 已确认</b>。",
		"baseRevision": newRevision,
	})
	report2 := body2["report"].(map[string]any)
	if int(report2["total"].(float64)) >= total {
		t.Fatalf("修复标签后剩余问题应减少: %d -> %v", total, report2["total"])
	}
	if counts2 := report2["counts"].(map[string]any); counts2["tag"] != nil {
		t.Fatalf("标签问题修复后不应残留标签错误: %v", counts2)
	}
}

func TestSwitchVersionRemapsPlaceholders(t *testing.T) {
	server, _ := newTestServer(t)
	defer server.Close()
	id, _ := createFixtureSession(t, server.URL, "punctuation")

	status, body := postJSON(t, server.URL+"/api/sessions/"+id+"/version", map[string]string{"version": "v2"})
	if status != http.StatusOK {
		t.Fatalf("切换版本失败: %v", body)
	}
	session := body["session"].(map[string]any)
	if session["version"] != "v2" {
		t.Fatal("版本字段未更新")
	}
	report := body["report"].(map[string]any)
	sourceTokens := report["sourceTokens"].([]any)
	firstToken := sourceTokens[0].(map[string]any)
	if firstToken["id"] != "p1" {
		t.Fatalf("切换版本后占位符应重新映射，首个标点 ID 应为 p1，实际 %v", firstToken["id"])
	}
}

func TestEndedSessionRejectsWrites(t *testing.T) {
	server, _ := newTestServer(t)
	defer server.Close()
	id, revision := createFixtureSession(t, server.URL, "legal-reorder")

	status, _ := postJSON(t, server.URL+"/api/sessions/"+id+"/end", map[string]any{})
	if status != http.StatusOK {
		t.Fatal("结束会话失败")
	}

	// 结束后的检查请求不能重新写入状态。
	status, body := postJSON(t, server.URL+"/api/sessions/"+id+"/check", map[string]any{
		"source": "x", "translation": "y", "baseRevision": revision,
	})
	if status != http.StatusConflict || body["code"] != "session_ended" {
		t.Fatalf("已结束会话应返回 409 session_ended，实际 %d %v", status, body)
	}

	// 版本切换同样被拒绝。
	status, _ = postJSON(t, server.URL+"/api/sessions/"+id+"/version", map[string]string{"version": "v2"})
	if status != http.StatusConflict {
		t.Fatalf("已结束会话拒绝版本切换，实际 %d", status)
	}

	// 导出是只读操作，结束后仍然可用。
	resp, err := http.Get(server.URL + "/api/sessions/" + id + "/export")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("结束后导出应仍可用，实际 %d", resp.StatusCode)
	}
}

func TestStaleRevisionRejected(t *testing.T) {
	server, _ := newTestServer(t)
	defer server.Close()
	id, revision := createFixtureSession(t, server.URL, "duplicate-vars")

	// 先产生一次新修改。
	_, body := postJSON(t, server.URL+"/api/sessions/"+id+"/check", map[string]any{
		"source": "${name} arrived", "translation": "${name} 到达", "baseRevision": revision,
	})
	latest := int64(body["session"].(map[string]any)["revision"].(float64))

	// 旧版本号的请求必须被拒绝，不能覆盖新状态。
	status, errBody := postJSON(t, server.URL+"/api/sessions/"+id+"/check", map[string]any{
		"source": "stale", "translation": "stale", "baseRevision": revision,
	})
	if status != http.StatusConflict || errBody["code"] != "stale_revision" {
		t.Fatalf("过期请求应返回 409 stale_revision，实际 %d %v", status, errBody)
	}

	resp, err := http.Get(server.URL + "/api/sessions/" + id)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var current map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&current)
	if int64(current["session"].(map[string]any)["revision"].(float64)) != latest {
		t.Fatal("过期请求不得改变会话版本号")
	}
}

func TestConcurrentChecksOnlyLatestWins(t *testing.T) {
	server, _ := newTestServer(t)
	defer server.Close()
	id, revision := createFixtureSession(t, server.URL, "legal-reorder")

	var wg sync.WaitGroup
	statuses := make([]int, 5)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			status, _ := postJSON(t, server.URL+"/api/sessions/"+id+"/check", map[string]any{
				"source":       "${guest} arrived",
				"translation":  "${guest} 到达",
				"baseRevision": revision,
			})
			statuses[index] = status
		}(i)
	}
	wg.Wait()

	accepted, rejected := 0, 0
	for _, status := range statuses {
		if status == http.StatusOK {
			accepted++
		}
		if status == http.StatusConflict {
			rejected++
		}
	}
	if accepted != 1 || rejected != 4 {
		t.Fatalf("并发修改只应 1 个成功 4 个拒绝，实际成功 %d 拒绝 %d", accepted, rejected)
	}
}

func TestExportNeverFillsMissingVariables(t *testing.T) {
	server, _ := newTestServer(t)
	defer server.Close()
	id, revision := createFixtureSession(t, server.URL, "mixed-errors")

	resp, err := http.Get(server.URL + "/api/sessions/" + id + "/export")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	buffer := make([]byte, 4096)
	n, _ := resp.Body.Read(buffer)
	exported := string(buffer[:n])

	if strings.Contains(exported, "${count}") {
		t.Fatal("导出译文不得自动补齐缺失变量")
	}
	if !strings.Contains(exported, "${user}") {
		t.Fatal("导出应保留译者实际输入")
	}

	// 确认该会话确实存在变量缺失，形成对照。
	_, body := postJSON(t, server.URL+"/api/sessions/"+id+"/check", map[string]any{
		"source":       "<b>Hello ${user}, order <i>${orderId}</i> ok</b> for ${count} items.",
		"translation":  exported,
		"baseRevision": revision,
	})
	report := body["report"].(map[string]any)
	if report["total"].(float64) == 0 {
		t.Fatal("对照检查应仍报告缺失问题")
	}
}

func TestSimulatedFailures(t *testing.T) {
	server, _ := newTestServer(t)
	defer server.Close()

	id, _ := createFixtureSession(t, server.URL, "server-error")
	status, body := postJSON(t, server.URL+"/api/sessions/"+id+"/check", map[string]any{
		"source": "x", "translation": "y",
	})
	if status != http.StatusInternalServerError || body["code"] != "simulated_error" {
		t.Fatalf("500 异常流程模拟失败: %d %v", status, body)
	}

	emptyID, _ := createFixtureSession(t, server.URL, "empty-payload")
	resp, err := http.Post(server.URL+"/api/sessions/"+emptyID+"/check", "application/json", strings.NewReader(`{"source":"","translation":""}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	buffer := make([]byte, 64)
	n, _ := resp.Body.Read(buffer)
	if n != 0 {
		t.Fatalf("空响应模拟失败，实际读到 %d 字节", n)
	}
}

func TestSimulatedTimeoutRespectsCancellation(t *testing.T) {
	server, _ := newTestServer(t)
	defer server.Close()
	id, _ := createFixtureSession(t, server.URL, "server-timeout")

	client := &http.Client{Timeout: 300 * time.Millisecond}
	raw, _ := json.Marshal(map[string]string{"source": "s", "translation": "t"})
	start := time.Now()
	_, err := client.Post(server.URL+"/api/sessions/"+id+"/check", "application/json", bytes.NewReader(raw))
	if err == nil {
		t.Fatal("超时场景应触发客户端超时错误")
	}
	if time.Since(start) > time.Second {
		t.Fatal("客户端取消应快速返回，不应等满服务端延迟")
	}
}

func TestEndedSessionConcurrentWritesAllRejected(t *testing.T) {
	server, _ := newTestServer(t)
	defer server.Close()
	id, revision := createFixtureSession(t, server.URL, "legal-reorder")

	if status, _ := postJSON(t, server.URL+"/api/sessions/"+id+"/end", map[string]any{}); status != http.StatusOK {
		t.Fatalf("结束会话失败: %d", status)
	}

	var wg sync.WaitGroup
	statuses := make([]int, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			status, _ := postJSON(t, server.URL+"/api/sessions/"+id+"/check", map[string]any{
				"source": "a", "translation": "b", "baseRevision": revision,
			})
			statuses[index] = status
		}(i)
	}
	wg.Wait()

	for _, status := range statuses {
		if status != http.StatusConflict {
			t.Fatalf("结束后的并发写必须全部 409，实际出现 %d", status)
		}
	}

	resp, err := http.Get(server.URL + "/api/sessions/" + id)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&body)
	session := body["session"].(map[string]any)
	if session["ended"] != true {
		t.Fatal("会话结束标记被改写")
	}
	if session["source"] == "a" || session["translation"] == "b" {
		t.Fatal("结束后的写入污染了会话状态")
	}
}

func TestEndedSessionOnErrorFixtureStillRejected(t *testing.T) {
	server, _ := newTestServer(t)
	defer server.Close()
	id, _ := createFixtureSession(t, server.URL, "server-error")

	if status, _ := postJSON(t, server.URL+"/api/sessions/"+id+"/end", map[string]any{}); status != http.StatusOK {
		t.Fatal("结束会话失败")
	}
	status, body := postJSON(t, server.URL+"/api/sessions/"+id+"/check", map[string]any{
		"source": "x", "translation": "y",
	})
	if status != http.StatusConflict || body["code"] != "session_ended" {
		t.Fatalf("异常流程数据上，结束态应优先返回 409，实际 %d %v", status, body)
	}
}
