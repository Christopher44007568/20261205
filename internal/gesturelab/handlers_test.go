package gesturelab

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type apiEnvelope struct {
	OK      bool               `json:"ok"`
	Error   string             `json:"error"`
	Plan    []PlanStep         `json:"plan"`
	Regions []RegionDescriptor `json:"regions"`
	Packet  map[string]any     `json:"packet"`
	Proxy   ProxyMeta          `json:"proxy"`
}

func startAPITestServer(t *testing.T) *httptest.Server {
	t.Helper()
	upstream, err := NewUpstream()
	if err != nil {
		t.Fatalf("启动本机上游失败: %v", err)
	}
	t.Cleanup(func() { _ = upstream.Close() })

	proxy := NewRetryProxy(upstream.BaseURL())
	proxy.BackoffBase = time.Millisecond
	server := NewServer(proxy)
	ts := httptest.NewServer(server.Routes())
	t.Cleanup(ts.Close)
	return ts
}

func getJSON(t *testing.T, url string) (int, apiEnvelope) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET %s 失败: %v", url, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var env apiEnvelope
	_ = json.Unmarshal(raw, &env)
	return resp.StatusCode, env
}

func TestHealthAndPlanContract(t *testing.T) {
	ts := startAPITestServer(t)

	status, env := getJSON(t, ts.URL+"/api/health")
	if status != http.StatusOK || !env.OK {
		t.Fatalf("health 异常 status=%d env=%+v", status, env)
	}

	status, env = getJSON(t, ts.URL+"/api/coordinator/plan")
	if status != http.StatusOK || len(env.Plan) != 5 {
		t.Fatalf("plan 应含 5 步，status=%d len=%d", status, len(env.Plan))
	}
	ids := map[string]bool{}
	for _, step := range env.Plan {
		ids[step.ID] = true
		if step.Title == "" || step.Detail == "" {
			t.Fatalf("步骤 %s 缺少标题/说明", step.ID)
		}
	}
	for _, want := range []string{"capture-begin", "threshold", "direction", "capture-claim", "cleanup"} {
		if !ids[want] {
			t.Fatalf("计划缺少步骤 %s", want)
		}
	}
}

func TestRegionsMatchDomTree(t *testing.T) {
	ts := startAPITestServer(t)
	status, env := getJSON(t, ts.URL+"/api/regions")
	if status != http.StatusOK {
		t.Fatalf("regions status=%d", status)
	}
	if len(env.Regions) != 9 {
		t.Fatalf("期望 9 个区域（标签条+纵滚+拖拽列表+6 轮播），实际 %d", len(env.Regions))
	}
	byID := map[string]RegionDescriptor{}
	for _, region := range env.Regions {
		byID[region.ID] = region
	}
	for _, want := range []string{"tab-strip", "vertical-scroller", "drag-list", "h-carousel-1", "h-carousel-6"} {
		if _, ok := byID[want]; !ok {
			t.Fatalf("缺少区域 %s", want)
		}
	}
	if byID["vertical-scroller"].Axis != "y" || !contains(byID["vertical-scroller"].Supports, "panY") {
		t.Fatalf("纵向滚动区能力声明错误: %+v", byID["vertical-scroller"])
	}
	if byID["h-carousel-1"].Axis != "x" || !contains(byID["h-carousel-1"].Supports, "panX") {
		t.Fatalf("轮播区域能力声明错误: %+v", byID["h-carousel-1"])
	}
}

func TestCoordinateProxyRetriesFlakyUpstream(t *testing.T) {
	ts := startAPITestServer(t)
	url := ts.URL + "/api/proxy/coordinate?step=direction&token=e2e-token&flaky=2&delayMs=0"
	status, env := getJSON(t, url)
	if status != http.StatusOK {
		t.Fatalf("flaky=2 重试后应成功，status=%d error=%s meta=%+v", status, env.Error, env.Proxy)
	}
	if env.Proxy.Attempts != 3 || env.Proxy.Retried != 2 {
		t.Fatalf("期望 3 尝试 2 重试，实际 %+v", env.Proxy)
	}
	if env.Packet["verdict"] != "axis-and-hierarchy-negotiated" {
		t.Fatalf("回执 verdict 不符: %v", env.Packet["verdict"])
	}
}

func TestCoordinateProxyForceFailReturns502(t *testing.T) {
	ts := startAPITestServer(t)
	url := ts.URL + "/api/proxy/coordinate?step=direction&token=fail-token&forceFail=1"
	status, env := getJSON(t, url)
	if status != http.StatusBadGateway {
		t.Fatalf("永久失败应返回 502，实际 %d", status)
	}
	if env.OK || env.Error != "proxy_retries_exhausted" {
		t.Fatalf("错误信封不符: %+v", env)
	}
	if env.Proxy.Attempts != 3 {
		t.Fatalf("应重试 3 次，实际 %d", env.Proxy.Attempts)
	}
}

func TestCoordinateProxyRejectsMissingStep(t *testing.T) {
	ts := startAPITestServer(t)
	status, _ := getJSON(t, ts.URL+"/api/proxy/coordinate?token=x")
	if status != http.StatusBadRequest {
		t.Fatalf("缺少 step 应 400，实际 %d", status)
	}
}

func TestLatePacketProxy(t *testing.T) {
	ts := startAPITestServer(t)
	status, env := getJSON(t, ts.URL+"/api/proxy/packet?label=late-probe&delayMs=0")
	if status != http.StatusOK || env.Packet["label"] != "late-probe" {
		t.Fatalf("迟到回包代理异常 status=%d env=%+v", status, env)
	}
}

func contains(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}
