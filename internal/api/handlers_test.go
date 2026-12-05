package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"language-negotiation-sim/internal/gitinfo"
	"language-negotiation-sim/internal/negotiate"
)

func testServer(t *testing.T) *Server {
	t.Helper()
	gitSvc, err := gitinfo.New()
	if err != nil {
		t.Fatalf("gitinfo.New: %v", err)
	}
	srv := NewServer(negotiate.NewEngine(), gitSvc)
	srv.WebDir = filepath.Join("..", "..", "web")
	return srv
}

func doJSON(t *testing.T, handler http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func decodeEnvelope(t *testing.T, rec *httptest.ResponseRecorder) Envelope {
	t.Helper()
	var env Envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode envelope: %v body=%s", err, rec.Body.String())
	}
	return env
}

const regionRequest = `{
  "preferencesText": "zh-Hant-TW;q=0.9, fr-CA;q=0.8, en;q=0.7",
  "available": ["zh-Hant","zh","fr","en"]
}`

func TestHealthAndCatalog(t *testing.T) {
	srv := testServer(t)
	rec := doJSON(t, srv.Handler(), http.MethodGet, "/api/health", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("health status %d", rec.Code)
	}
	env := decodeEnvelope(t, rec)
	if !env.OK {
		t.Fatal("health envelope not ok")
	}
	rec = doJSON(t, srv.Handler(), http.MethodGet, "/api/catalog", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("catalog status %d", rec.Code)
	}
	env = decodeEnvelope(t, rec)
	cat, ok := env.Data.(map[string]any)
	if !ok || cat["presets"] == nil || cat["catalogOrder"] == nil {
		t.Fatalf("catalog data wrong: %+v", env.Data)
	}
}

func TestNegotiateVersionedProfiles(t *testing.T) {
	srv := testServer(t)
	for _, tc := range []struct {
		version string
		want    string
	}{
		{"v1", "zh"},
		{"v2-region", "zh-Hant"},
		{"v2-normalize", "zh"},
		{"v2", "zh-Hant"},
		{"", "zh-Hant"}, // API default is the combined current profile
	} {
		body := map[string]any{}
		_ = json.Unmarshal([]byte(regionRequest), &body)
		if tc.version != "" {
			body["version"] = tc.version
		}
		rec := doJSON(t, srv.Handler(), http.MethodPost, "/api/negotiate", body)
		if rec.Code != http.StatusOK {
			t.Fatalf("version %s status %d body=%s", tc.version, rec.Code, rec.Body.String())
		}
		env := decodeEnvelope(t, rec)
		res, ok := env.Data.(map[string]any)
		if !ok {
			t.Fatalf("version %s data not result: %T", tc.version, env.Data)
		}
		if res["selected"] != tc.want {
			t.Fatalf("version %s selected=%v want %s", tc.version, res["selected"], tc.want)
		}
		if res["version"] == "" {
			t.Fatalf("result must carry version tag: %+v", res)
		}
	}
}

func TestUnknownVersionRejected(t *testing.T) {
	srv := testServer(t)
	body := map[string]any{"preferencesText": "en", "available": []string{"en"}, "version": "v9"}
	rec := doJSON(t, srv.Handler(), http.MethodPost, "/api/negotiate", body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", rec.Code)
	}
	env := decodeEnvelope(t, rec)
	if env.Error == nil || env.Error.Code != "UNKNOWN_VERSION" {
		t.Fatalf("want UNKNOWN_VERSION error, got %+v", env.Error)
	}
}

func TestFaultResponses(t *testing.T) {
	srv := testServer(t)
	for _, fault := range []string{"500", "503", "504"} {
		body := map[string]any{
			"preferencesText": "en", "available": []string{"en"},
			"version": "v2", "fault": fault,
		}
		rec := doJSON(t, srv.Handler(), http.MethodPost, "/api/negotiate", body)
		wantStatus := map[string]int{"500": 500, "503": 503, "504": 504}[fault]
		if rec.Code != wantStatus {
			t.Fatalf("fault %s status=%d want %d", fault, rec.Code, wantStatus)
		}
		env := decodeEnvelope(t, rec)
		if env.OK || env.Error == nil || !env.Error.Retryable || env.Error.Version != "v2" {
			t.Fatalf("fault %s envelope wrong: %+v", fault, env)
		}
	}
	// Query-param fault also works.
	req := httptest.NewRequest(http.MethodPost, "/api/negotiate?fault=503", bytes.NewBufferString(`{"preferencesText":"en","available":["en"]}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("query fault status=%d", rec.Code)
	}
	// Common aliases fail/failure are accepted too.
	req = httptest.NewRequest(http.MethodPost, "/api/negotiate?fail=500", bytes.NewBufferString(`{"preferencesText":"en","available":["en"]}`))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("query fail alias status=%d", rec.Code)
	}
	rec = doJSON(t, srv.Handler(), http.MethodPost, "/api/negotiate",
		map[string]any{"preferencesText": "en", "available": []string{"en"}, "fail": "504"})
	if rec.Code != http.StatusGatewayTimeout {
		t.Fatalf("body fail alias status=%d", rec.Code)
	}
}

func TestRefreshJobProducesConflictMatrix(t *testing.T) {
	srv := testServer(t)
	var reqBody map[string]any
	_ = json.Unmarshal([]byte(regionRequest), &reqBody)
	rec := doJSON(t, srv.Handler(), http.MethodPost, "/api/refresh", reqBody)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("refresh start status=%d body=%s", rec.Code, rec.Body.String())
	}
	env := decodeEnvelope(t, rec)
	data := env.Data.(map[string]any)
	jobID := data["jobId"].(string)

	var job map[string]any
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		rec = doJSON(t, srv.Handler(), http.MethodGet, "/api/refresh/jobs/"+jobID, nil)
		env = decodeEnvelope(t, rec)
		job = env.Data.(map[string]any)
		if job["status"] == "done" || job["status"] == "failed" {
			break
		}
		time.Sleep(40 * time.Millisecond)
	}
	if job["status"] != "done" {
		t.Fatalf("job did not finish: %+v", job["status"])
	}
	matrix := job["matrix"].(map[string]any)
	if matrix["conflict"] != true {
		t.Fatalf("expected conflict matrix: %+v", matrix)
	}
	outcomes := matrix["outcomes"].([]any)
	if len(outcomes) != 4 {
		t.Fatalf("want 4 outcomes, got %d", len(outcomes))
	}
	want := []string{"zh", "zh-Hant", "zh", "zh-Hant"}
	for i, wantSel := range want {
		got := outcomes[i].(map[string]any)["selected"]
		if got != wantSel {
			t.Fatalf("outcome %d selected=%v want %s", i, got, wantSel)
		}
	}
	if results, ok := job["results"].([]any); !ok || len(results) != 4 {
		t.Fatalf("job should carry 4 full results")
	}
}

func TestGitOverviewCompareAndRestoreGate(t *testing.T) {
	srv := testServer(t)
	rec := doJSON(t, srv.Handler(), http.MethodGet, "/api/git/overview", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("overview status=%d", rec.Code)
	}
	env := decodeEnvelope(t, rec)
	ov, ok := env.Data.(map[string]any)
	if !ok || ov["available"] != true {
		t.Skip("scenario git repo not available in this checkout")
	}
	changes := ov["changes"].([]any)
	if len(changes) != 2 {
		t.Fatalf("want 2 changes, got %d", len(changes))
	}
	tipA := changes[0].(map[string]any)["tip"].(map[string]any)["sha"].(string)

	rec = doJSON(t, srv.Handler(), http.MethodGet,
		"/api/git/compare?base=3d9d462&head=change/region-variant", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("compare status=%d body=%s", rec.Code, rec.Body.String())
	}
	env = decodeEnvelope(t, rec)
	cmp := env.Data.(map[string]any)
	if diff, _ := cmp["diff"].(string); !strings.Contains(diff, "ChainLeveled") {
		t.Fatal("compare diff missing ChainLeveled")
	}

	// Restore with only change A reviewed must be blocked server-side.
	rec = doJSON(t, srv.Handler(), http.MethodPost, "/api/git/restore",
		map[string]any{"target": "3d9d462", "compared": []string{tipA}})
	if rec.Code != http.StatusConflict {
		t.Fatalf("gate should return 409, got %d body=%s", rec.Code, rec.Body.String())
	}
	env = decodeEnvelope(t, rec)
	if env.Error == nil || env.Error.Code != "COMPARE_GATE_REQUIRED" {
		t.Fatalf("want COMPARE_GATE_REQUIRED, got %+v", env.Error)
	}
}

func TestStaticFrontendServed(t *testing.T) {
	srv := testServer(t)
	rec := doJSON(t, srv.Handler(), http.MethodGet, "/", nil)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte("浏览器语言协商模拟器")) {
		t.Fatalf("index not served: status=%d", rec.Code)
	}
	rec = doJSON(t, srv.Handler(), http.MethodGet, "/app.js", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("app.js status=%d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "javascript") {
		t.Fatalf("app.js content-type=%q", ct)
	}
	rec = doJSON(t, srv.Handler(), http.MethodGet, "/negotiate.js", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("negotiate.js status=%d", rec.Code)
	}
}
