package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"fontfallback/internal/manifest"
	"fontfallback/internal/store"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	bundle, err := manifest.Load("../../data")
	if err != nil {
		t.Fatalf("load bundle: %v", err)
	}
	runStore, err := store.New(t.TempDir(), "var/font-fallback-runs")
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	server := NewServer(bundle, runStore, nil)
	return httptest.NewServer(server.Routes())
}

func decodeEnvelope(t *testing.T, resp *http.Response) Envelope {
	t.Helper()
	defer resp.Body.Close()
	var envelope Envelope
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	return envelope
}

func TestHealthAndVersionHeaders(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/v1/health")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health status=%d", resp.StatusCode)
	}
	if got := resp.Header.Get("X-API-Version"); got != "v1" {
		t.Fatalf("X-API-Version=%q want v1", got)
	}
	if got := resp.Header.Get("X-Response-Version"); got != "font-fallback-response/1" {
		t.Fatalf("X-Response-Version=%q", got)
	}
	envelope := decodeEnvelope(t, resp)
	if !envelope.Ok || envelope.Service != "font-fallback-data" {
		t.Fatalf("unexpected health envelope: %+v", envelope)
	}
}

func TestAnalyzePersistsBeforeResponseAndRunReadBack(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()

	body := `{
      "requestVersion":"font-fallback-request/1",
      "clientRequestId":"api-target-test",
      "languageIds":["en"],
      "assignments":{"en":"dejavu-mono"},
      "options":{"fontSizePx":18,"containerWidthPx":520,"lineHeight":1.5}
    }`
	resp, err := http.Post(ts.URL+"/api/v1/fallback/analyze", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	envelope := decodeEnvelope(t, resp)
	if resp.StatusCode != http.StatusOK || !envelope.Ok {
		t.Fatalf("analyze status=%d envelope=%+v", resp.StatusCode, envelope)
	}
	if envelope.RunID == "" || envelope.Persistence == nil || !envelope.Persistence.Persisted || !envelope.Persistence.ReadBack {
		t.Fatalf("missing persistence gate: run=%q proof=%+v", envelope.RunID, envelope.Persistence)
	}
	if got := resp.Header.Get("X-Persistence"); got != "persisted-readback" {
		t.Fatalf("X-Persistence=%q", got)
	}

	runResp, err := http.Get(ts.URL + "/api/v1/runs/" + envelope.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if runResp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(runResp.Body)
		runResp.Body.Close()
		t.Fatalf("run read status=%d body=%s", runResp.StatusCode, bodyBytes)
	}
	var record map[string]any
	if err := json.NewDecoder(runResp.Body).Decode(&record); err != nil {
		runResp.Body.Close()
		t.Fatal(err)
	}
	runResp.Body.Close()
	proof, _ := record["proof"].(map[string]any)
	if record["runId"] != envelope.RunID || proof["persisted"] != true || proof["readBack"] != true {
		t.Fatalf("persisted record mismatch: %+v", record)
	}
}

func TestAnalyzeVersionAndScopeValidation(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/api/v1/fallback/analyze", "application/json",
		strings.NewReader(`{"requestVersion":"font-fallback-request/99","languageIds":["en"]}`))
	if err != nil {
		t.Fatal(err)
	}
	envelope := decodeEnvelope(t, resp)
	if resp.StatusCode != http.StatusBadRequest || envelope.Error == nil || envelope.Error.Code != "unsupported_request_version" {
		t.Fatalf("expected version rejection, status=%d envelope=%+v", resp.StatusCode, envelope)
	}

	resp, err = http.Post(ts.URL+"/api/v1/fallback/analyze", "application/json",
		strings.NewReader(`{"languageIds":["missing-language"]}`))
	if err != nil {
		t.Fatal(err)
	}
	envelope = decodeEnvelope(t, resp)
	if resp.StatusCode != http.StatusBadRequest || envelope.Error == nil || envelope.Error.Code != "unknown_scope" {
		t.Fatalf("expected scope rejection, status=%d envelope=%+v", resp.StatusCode, envelope)
	}

	resp, err = http.Get(ts.URL + "/api/v1/runs/does-not-exist")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("missing run status=%d want 404", resp.StatusCode)
	}
	resp.Body.Close()
}

func TestFontFileRouteServesLocalFontAndPreservesMissingFixture(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/v1/fonts/dejavu-sans/file")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("font status=%d", resp.StatusCode)
	}
	if !strings.Contains(resp.Header.Get("Content-Type"), "font/ttf") {
		t.Fatalf("content type=%q", resp.Header.Get("Content-Type"))
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()

	resp, err = http.Get(ts.URL + "/api/v1/fonts/missing-demo/file")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("broken fixture font status=%d want 404", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), "缺失示例字体") {
		t.Fatalf("error should preserve original font name: %s", body)
	}
}
