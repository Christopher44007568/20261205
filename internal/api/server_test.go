package api_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"pseudoloc/internal/api"
	"pseudoloc/internal/store"
)

type testServer struct {
	base string
	h    *api.Handler
}

func newTestServer(t *testing.T) *testServer {
	t.Helper()
	h := &api.Handler{Store: store.New(store.SeedCatalog())}
	mux := http.NewServeMux()
	h.Routes(mux)
	assetsDir := filepath.Join("..", "..", "cmd", "server", "assets")
	mux.Handle("GET /", http.FileServer(http.Dir(assetsDir)))
	ts := httptest.NewServer(h.VersionMiddleware(mux))
	t.Cleanup(ts.Close)
	return &testServer{base: ts.URL, h: h}
}

func (ts *testServer) do(t *testing.T, method, path string, body any) (int, map[string]any, http.Header) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, ts.base+path, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var env map[string]any
	_ = json.Unmarshal(raw, &env)
	return resp.StatusCode, env, resp.Header
}

func TestVersionEnvelopeAndHeaders(t *testing.T) {
	ts := newTestServer(t)
	status, env, headers := ts.do(t, "GET", "/api/version", nil)
	if status != 200 {
		t.Fatalf("status = %d", status)
	}
	if env["ok"] != true {
		t.Fatalf("envelope not ok: %v", env)
	}
	if env["service"] != api.ServiceName || env["version"] != api.ServerVersion || env["apiVersion"] != api.APIVersion {
		t.Fatalf("version markers wrong: %v", env)
	}
	data := env["data"].(map[string]any)
	if data["serverVersion"] != api.ServerVersion {
		t.Fatalf("data.serverVersion = %v", data["serverVersion"])
	}
	if headers.Get("X-PseudoLoc-Version") != api.ServerVersion {
		t.Fatalf("missing version header: %v", headers)
	}
	if headers.Get("X-PseudoLoc-Data-Version") != "0" {
		t.Fatalf("initial data version header = %q", headers.Get("X-PseudoLoc-Data-Version"))
	}

	status, health, _ := ts.do(t, "GET", "/api/health", nil)
	if status != 200 || health["ok"] != true {
		t.Fatalf("health failed: %d %v", status, health)
	}
}

func TestCatalogSeed(t *testing.T) {
	ts := newTestServer(t)
	status, env, _ := ts.do(t, "GET", "/api/catalog", nil)
	if status != 200 {
		t.Fatalf("status = %d", status)
	}
	data := env["data"].(map[string]any)
	entries := data["entries"].([]any)
	if len(entries) != 34 {
		t.Fatalf("seed entries = %d, want 34", len(entries))
	}
	hasProtected := false
	for _, e := range entries {
		src := e.(map[string]any)["source"].(string)
		if strings.Contains(src, "{") || strings.Contains(src, "Ctrl+") || strings.Contains(src, "http") {
			hasProtected = true
		}
	}
	if !hasProtected {
		t.Fatal("catalog seed contains no protected samples")
	}
}

func TestPreviewEndpointMatchesEngine(t *testing.T) {
	ts := newTestServer(t)
	body := map[string]any{
		"ratio": 2,
		"items": []map[string]any{
			{"id": "save", "source": "保存（Ctrl+S）"},
			{"id": "var", "source": "欢迎 {userName}"},
		},
	}
	status, env, _ := ts.do(t, "POST", "/api/pseudo/preview", body)
	if status != 200 {
		t.Fatalf("status = %d env=%v", status, env)
	}
	data := env["data"].(map[string]any)
	results := data["results"].([]any)
	if len(results) != 2 {
		t.Fatalf("results = %d", len(results))
	}
	first := results[0].(map[string]any)
	if first["text"] != "保起存为（长Ctrl+S）么" {
		t.Fatalf("server preview text mismatch: %q", first["text"])
	}
	if first["engineVersion"] != "pseudo-engine-go/1.0.0" {
		t.Fatalf("engine version = %v", first["engineVersion"])
	}
	if env["engineVersion"] != "pseudo-engine-go/1.0.0" {
		t.Fatalf("envelope engine version missing: %v", env["engineVersion"])
	}
	second := results[1].(map[string]any)
	text := second["text"].(string)
	if !strings.Contains(text, "{userName}") {
		t.Fatalf("variable lost in server preview: %q", text)
	}

	// Single-string shortcut form.
	status, env2, _ := ts.do(t, "POST", "/api/pseudo/preview", map[string]any{
		"source": "新建文档", "ratio": 1.5,
	})
	if status != 200 {
		t.Fatalf("single preview status = %d", status)
	}
	single := env2["data"].(map[string]any)["results"].([]any)[0].(map[string]any)
	if single["text"] != "新公建他文档" {
		t.Fatalf("single preview mismatch: %q", single["text"])
	}
}

func TestCommitVersionFlowAndConflict(t *testing.T) {
	ts := newTestServer(t)
	records := []store.Record{
		{ID: "stg_1", Source: "导入的旧字符串 {name}", Origin: "import", Stage: "staging", Committed: false, ClaimedVersion: 9},
	}
	// First commit based on data version 0.
	status, env, headers := ts.do(t, "POST", "/api/commits", map[string]any{
		"baseDataVersion": 0,
		"note":            "首次显式提交",
		"ratio":           2,
		"pseudoEnabled":   true,
		"records":         records,
	})
	if status != 201 {
		t.Fatalf("first commit status = %d env=%v", status, env)
	}
	commit := env["data"].(map[string]any)["commit"].(map[string]any)
	if commit["version"].(float64) != 1 {
		t.Fatalf("commit version = %v", commit["version"])
	}
	stored := commit["records"].([]any)[0].(map[string]any)
	if stored["committed"] != true || stored["stage"] != "committed" {
		t.Fatalf("server must normalize submitted records to committed: %v", stored)
	}
	if headers.Get("X-PseudoLoc-Data-Version") != "1" {
		t.Fatalf("data version header after commit = %q", headers.Get("X-PseudoLoc-Data-Version"))
	}
	if env["dataVersion"].(float64) != 1 {
		t.Fatalf("envelope dataVersion = %v", env["dataVersion"])
	}

	// Stale base version -> 409 with current version details.
	status, conflict, _ := ts.do(t, "POST", "/api/commits", map[string]any{
		"baseDataVersion": 0,
		"records":         records,
	})
	if status != 409 {
		t.Fatalf("stale commit status = %d, want 409", status)
	}
	if conflict["ok"] != false {
		t.Fatalf("conflict envelope should be ok=false: %v", conflict)
	}
	errBody := conflict["error"].(map[string]any)
	if errBody["code"] != "version_conflict" {
		t.Fatalf("error code = %v", errBody["code"])
	}
	details := errBody["details"].(map[string]any)
	if details["currentDataVersion"].(float64) != 1 {
		t.Fatalf("conflict details = %v", details)
	}

	// Correct base -> second revision.
	status, env2, _ := ts.do(t, "POST", "/api/commits", map[string]any{
		"baseDataVersion": 1,
		"records":         records,
	})
	if status != 201 || env2["dataVersion"].(float64) != 2 {
		t.Fatalf("second commit failed: %d %v", status, env2)
	}

	// History list newest-first.
	status, list, _ := ts.do(t, "GET", "/api/commits", nil)
	if status != 200 {
		t.Fatalf("list status = %d", status)
	}
	commits := list["data"].(map[string]any)["commits"].([]any)
	if len(commits) != 2 || commits[0].(map[string]any)["version"].(float64) != 2 {
		t.Fatalf("commit list wrong: %v", commits)
	}

	// Fetch a specific revision.
	status, got, _ := ts.do(t, "GET", "/api/commits/1", nil)
	if status != 200 {
		t.Fatalf("get commit status = %d", status)
	}
	if got["data"].(map[string]any)["commit"].(map[string]any)["note"] != "首次显式提交" {
		t.Fatalf("commit payload mismatch: %v", got["data"])
	}

	// Unknown revision -> 404 explicit error.
	status, missing, _ := ts.do(t, "GET", "/api/commits/99", nil)
	if status != 404 || missing["error"].(map[string]any)["code"] != "commit_not_found" {
		t.Fatalf("missing commit response wrong: %d %v", status, missing)
	}
}

func TestCommitValidation(t *testing.T) {
	ts := newTestServer(t)
	status, env, _ := ts.do(t, "POST", "/api/commits", map[string]any{"baseDataVersion": 0, "records": []any{}})
	if status != 400 || env["error"].(map[string]any)["code"] != "empty_commit" {
		t.Fatalf("empty commit should be 400 empty_commit: %d %v", status, env)
	}

	req, _ := http.NewRequest("POST", ts.base+"/api/commits", strings.NewReader("{not json"))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 400 {
		t.Fatalf("bad json status = %d", resp.StatusCode)
	}
}

func TestStaticAssetsServed(t *testing.T) {
	ts := newTestServer(t)
	resp, err := http.Get(ts.base + "/js/engine.js")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("engine.js status = %d", resp.StatusCode)
	}
	raw, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(raw), "pseudo-engine-js") {
		t.Fatal("engine.js content unexpected")
	}
}
