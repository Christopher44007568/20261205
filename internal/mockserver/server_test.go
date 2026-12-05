package mockserver

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestServer(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	packFS := os.DirFS(filepath.Join(root, "testdata", "packs"))
	fbFS := os.DirFS(filepath.Join(root, "testdata", "fallback"))
	srv := New(Config{PackFS: packFS, FallbackFS: fbFS})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return srv, ts
}

func getJSON(t *testing.T, url string) (int, http.Header, map[string]any) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var v map[string]any
	_ = json.Unmarshal(body, &v)
	return resp.StatusCode, resp.Header, v
}

func TestManifest_MarksResponseVersion(t *testing.T) {
	_, ts := newTestServer(t)

	status, h, m := getJSON(t, ts.URL+"/api/manifest")
	if status != 200 {
		t.Fatalf("default manifest status=%d", status)
	}
	if h.Get("X-LangPack-Version") != "2026.12.05-v2" {
		t.Fatalf("default version header=%q", h.Get("X-LangPack-Version"))
	}
	if m["version"] != "2026.12.05-v2" {
		t.Fatalf("body version=%v", m["version"])
	}
	if h.Get("X-Resource-Name") != "manifest.v2.json" {
		t.Fatalf("resource header=%q", h.Get("X-Resource-Name"))
	}

	for _, q := range []string{"v1", "2026.12.05-v1"} {
		status, h, m := getJSON(t, ts.URL+"/api/manifest?version="+q)
		if status != 200 {
			t.Fatalf("manifest q=%s status=%d", q, status)
		}
		if h.Get("X-LangPack-Version") != "2026.12.05-v1" || m["version"] != "2026.12.05-v1" {
			t.Fatalf("q=%s did not resolve v1: header=%q body=%v", q, h.Get("X-LangPack-Version"), m["version"])
		}
	}
}

func TestModule_ResponseCarriesPinnedVersionAndResource(t *testing.T) {
	_, ts := newTestServer(t)
	url := ts.URL + "/langpack/2026.12.05-v2/zh-CN/editor.json"
	status, h, p := getJSON(t, url)
	if status != 200 {
		t.Fatalf("module status=%d", status)
	}
	if h.Get("X-LangPack-Version") != "2026.12.05-v2" {
		t.Fatalf("version header=%q", h.Get("X-LangPack-Version"))
	}
	if h.Get("X-Resource-Name") != "langpack/2026.12.05-v2/zh-CN/editor.json" {
		t.Fatalf("resource header=%q", h.Get("X-Resource-Name"))
	}
	if p["manifestVersion"] != "2026.12.05-v2" || p["module"] != "editor" || p["lang"] != "zh-CN" {
		t.Fatalf("module body fields wrong: %v", p)
	}
	stringsMap, _ := p["strings"].(map[string]any)
	if stringsMap["editor.save"] != "保存文稿到云端" {
		t.Fatalf("v2 editor wording wrong: %v", stringsMap["editor.save"])
	}
}

func TestMissingModule_ErrorNamesConcreteResource(t *testing.T) {
	_, ts := newTestServer(t)
	url := ts.URL + "/langpack/2026.12.05-v2/zh-CN/nope.json"
	status, h, env := getJSON(t, url)
	if status != 404 {
		t.Fatalf("missing module status=%d want 404", status)
	}
	errPayload, _ := env["error"].(map[string]any)
	wantResource := "langpack/2026.12.05-v2/zh-CN/nope.json"
	if errPayload["code"] != "MODULE_NOT_FOUND" {
		t.Fatalf("error code=%v", errPayload["code"])
	}
	if errPayload["resource"] != wantResource {
		t.Fatalf("error resource=%v want %s", errPayload["resource"], wantResource)
	}
	if h.Get("X-Resource-Name") != wantResource {
		t.Fatalf("header resource=%q", h.Get("X-Resource-Name"))
	}
	if !strings.Contains(errPayload["message"].(string), wantResource) {
		t.Fatalf("message should name the resource: %v", errPayload["message"])
	}
}

func TestFaultFailOnce_RepeatableRetrySequenceAndLog(t *testing.T) {
	srv, ts := newTestServer(t)
	control := func(body string) {
		t.Helper()
		resp, err := http.Post(ts.URL+"/mock/control", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	reset := func() {
		t.Helper()
		resp, err := http.Post(ts.URL+"/mock/reset", "application/json", nil)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}

	reset()
	control(`{"faults":[{"resource":"zh-CN/editor","failTimes":1}]}`)

	editorURL := ts.URL + "/langpack/2026.12.05-v2/zh-CN/editor.json"
	status1, _, env1 := getJSON(t, editorURL)
	if status1 != 500 {
		t.Fatalf("first request status=%d want 500", status1)
	}
	if e, _ := env1["error"].(map[string]any); e["code"] != "MODULE_FETCH_FAILED" {
		t.Fatalf("injected error code=%v", e["code"])
	}
	status2, _, p2 := getJSON(t, editorURL)
	if status2 != 200 || p2["module"] != "editor" {
		t.Fatalf("second request should succeed after fail-once, status=%d", status2)
	}

	_, _, state := getJSON(t, ts.URL+"/mock/state")
	reqs, _ := state["requests"].([]any)
	if len(reqs) != 2 {
		t.Fatalf("request log length=%d want 2", len(reqs))
	}
	outcomes := []string{}
	for _, r := range reqs {
		rec := r.(map[string]any)
		outcomes = append(outcomes, rec["outcome"].(string))
		if !strings.Contains(rec["resource"].(string), "/zh-CN/editor.json") {
			t.Fatalf("log must only contain editor requests, got %v", rec["resource"])
		}
	}
	if outcomes[0] != "fail" || outcomes[1] != "ok" {
		t.Fatalf("outcome sequence=%v want [fail ok]", outcomes)
	}
	views, _ := state["faults"].([]any)
	if len(views) != 1 {
		t.Fatalf("fault views=%d want 1", len(views))
	}
	fv := views[0].(map[string]any)
	if fv["remaining"].(float64) != 0 {
		t.Fatalf("fail-once token should be consumed, remaining=%v", fv["remaining"])
	}

	reset()
	_, _, state2 := getJSON(t, ts.URL+"/mock/state")
	if len(state2["requests"].([]any)) != 0 || len(state2["faults"].([]any)) != 0 {
		t.Fatal("reset must clear faults and request log")
	}
	_ = srv
}

func TestPersistentMissingFault_Stays404(t *testing.T) {
	_, ts := newTestServer(t)
	resp, err := http.Post(ts.URL+"/mock/control", "application/json",
		strings.NewReader(`{"faults":[{"resource":"zh-CN/panel","missing":true}]}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	url := ts.URL + "/langpack/2026.12.05-v2/zh-CN/panel.json"
	for i := 0; i < 2; i++ {
		status, _, env := getJSON(t, url)
		if status != 404 {
			t.Fatalf("missing fault request %d status=%d want 404", i+1, status)
		}
		if e, _ := env["error"].(map[string]any); e["code"] != "MODULE_NOT_FOUND" {
			t.Fatalf("missing code=%v", e["code"])
		}
	}
}

func TestFallbackEndpoint_ServesLocalPack(t *testing.T) {
	_, ts := newTestServer(t)
	status, h, fb := getJSON(t, ts.URL+"/local-fallback/zh-CN.json")
	if status != 200 {
		t.Fatalf("fallback status=%d", status)
	}
	if h.Get("X-LangPack-Version") != "local-fallback" {
		t.Fatalf("fallback version header=%q", h.Get("X-LangPack-Version"))
	}
	mods, _ := fb["modules"].(map[string]any)
	editor, _ := mods["editor"].(map[string]any)
	stringsMap, _ := editor["strings"].(map[string]any)
	if stringsMap["editor.save"] != "保存文稿" {
		t.Fatalf("fallback editor baseline wrong: %v", stringsMap["editor.save"])
	}
}

func TestNormalizeKey_AcceptsResourcePaths(t *testing.T) {
	cases := map[string]string{
		"zh-CN/editor": "zh-CN/editor",
		"langpack/2026.12.05-v2/zh-CN/panel.json": "zh-CN/panel",
		"2026.12.05-v1/en-US/reports.json":        "en-US/reports",
	}
	for in, want := range cases {
		if got := NormalizeKey(in); got != want {
			t.Errorf("NormalizeKey(%q)=%q want %q", in, got, want)
		}
	}
}
