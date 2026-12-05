package orientation_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"orientation-demo/internal/orientation"
	"orientation-demo/web"
)

type testServer struct {
	*httptest.Server
	controller *orientation.Controller
}

func newTestServer(t *testing.T) *testServer {
	t.Helper()
	controller, err := orientation.NewController("")
	if err != nil {
		t.Fatalf("NewController: %v", err)
	}
	t.Cleanup(func() { _ = controller.Close() })
	server := orientation.NewServer(controller, web.Assets)
	ts := httptest.NewServer(orientation.LoggingMiddleware(server.Handler()))
	t.Cleanup(ts.Close)
	return &testServer{Server: ts, controller: controller}
}

func (ts *testServer) request(t *testing.T, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, ts.URL+path, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request %s %s: %v", method, path, err)
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(response.Body)
	var data map[string]any
	_ = json.Unmarshal(raw, &data)
	return response.StatusCode, data
}

func (ts *testServer) rawGet(t *testing.T, path string) (int, string) {
	t.Helper()
	response, err := http.Get(ts.URL + path)
	if err != nil {
		t.Fatalf("get %s: %v", path, err)
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(raw)
}

func TestHTTPSHealthAndEmbeddedDemoPage(t *testing.T) {
	ts := newTestServer(t)
	status, health := ts.request(t, http.MethodGet, "/api/health", nil)
	if status != http.StatusOK {
		t.Fatalf("health status = %d", status)
	}
	if health["name"] != "屏幕方向响应控制器" || health["service"] != "screen-orientation-response-controller" {
		t.Fatalf("unexpected health payload: %+v", health)
	}

	status, html := ts.rawGet(t, "/")
	if status != http.StatusOK {
		t.Fatalf("index status = %d", status)
	}
	for _, marker := range []string{"屏幕方向适配器", "control-panel", "demo-canvas", "description-panel", "orientation-core.js", "app.js"} {
		if !strings.Contains(html, marker) {
			t.Errorf("index.html missing marker %q", marker)
		}
	}

	for _, asset := range []string{"/orientation-core.js", "/app.js", "/styles.css"} {
		status, content := ts.rawGet(t, asset)
		if status != http.StatusOK {
			t.Errorf("%s status = %d", asset, status)
		}
		if asset == "/orientation-core.js" && !strings.Contains(content, "classifyObservation") {
			t.Error("orientation-core.js content not served")
		}
	}

	status, samplesPayload := ts.request(t, http.MethodGet, "/api/orientation/samples", nil)
	if status != http.StatusOK || int(samplesPayload["count"].(float64)) != 8 {
		t.Fatalf("samples payload wrong: status=%d payload=%+v", status, samplesPayload)
	}
}

func TestHTTPEvaluateErrorRemoveReconstruct(t *testing.T) {
	ts := newTestServer(t)

	status, payload := ts.request(t, http.MethodPost, "/api/orientation/evaluate", map[string]any{
		"recordId": "rec-http-r8",
		"observation": map[string]any{
			"sampleId":     "sample-removal-probe",
			"apiSupported": true,
			"locked":       false,
			"orientation":  map[string]any{"type": "portrait-primary", "angle": 0},
			"viewport":     map[string]any{"width": 0, "height": 844},
		},
	})
	if status != http.StatusBadRequest {
		t.Fatalf("invalid evaluate status = %d, want 400", status)
	}
	errorBody, _ := payload["error"].(map[string]any)
	if errorBody["code"] != "INVALID_VIEWPORT" || !strings.Contains(errorBody["location"].(string), "classify.go") {
		t.Fatalf("error payload missing location: %+v", errorBody)
	}

	status, removed := ts.request(t, http.MethodDelete, "/api/orientation/samples/sample-removal-probe", nil)
	if status != http.StatusOK || removed["removed"] != true {
		t.Fatalf("remove sample failed: status=%d payload=%+v", status, removed)
	}
	status, _ = ts.request(t, http.MethodGet, "/api/orientation/samples/sample-removal-probe", nil)
	if status != http.StatusNotFound {
		t.Fatalf("removed sample GET status = %d, want 404", status)
	}

	status, recon := ts.request(t, http.MethodGet, "/api/orientation/logs/reconstruct?recordId=rec-http-r8", nil)
	if status != http.StatusOK {
		t.Fatalf("reconstruct status = %d", status)
	}
	if recon["found"] != true {
		t.Fatalf("reconstruction not found: %+v", recon)
	}
	inputVersion, _ := recon["inputVersion"].(string)
	if !strings.HasPrefix(inputVersion, "sha256:") || len(inputVersion) != 71 {
		t.Errorf("restored inputVersion invalid: %q", inputVersion)
	}
	errorLocation, _ := recon["errorLocation"].(string)
	if !strings.Contains(errorLocation, "classify.go") {
		t.Errorf("restored errorLocation invalid: %q", errorLocation)
	}
	if recon["sourceExists"] != false {
		t.Error("sourceExists must be false after removal")
	}
}

func TestHTTPBatchConfirmArchiveImmutability(t *testing.T) {
	ts := newTestServer(t)
	batchBody := map[string]any{
		"batchId": "http-batch-1",
		"records": []map[string]any{
			{"recordId": "rec-a", "observation": map[string]any{
				"apiSupported": true, "orientation": map[string]any{"type": "portrait-primary", "angle": 0},
				"viewport": map[string]any{"width": 390, "height": 844}}},
			{"recordId": "rec-b", "observation": map[string]any{
				"apiSupported": false, "sizeChanged": true,
				"viewport": map[string]any{"width": 844, "height": 390}}},
		},
	}
	status, batch := ts.request(t, http.MethodPost, "/api/orientation/batch", batchBody)
	if status != http.StatusOK {
		t.Fatalf("batch status = %d payload=%+v", status, batch)
	}
	results, _ := batch["results"].([]any)
	if len(results) != 2 {
		t.Fatalf("batch results len = %d", len(results))
	}

	status, confirm := ts.request(t, http.MethodPost, "/api/orientation/decisions/rec-a/confirm", map[string]any{"note": "ok"})
	if status != http.StatusOK || confirm["confirmed"] != true {
		t.Fatalf("confirm failed: status=%d payload=%+v", status, confirm)
	}
	decision, _ := confirm["decision"].(map[string]any)
	frozenVersion := decision["inputVersion"]

	// Second batch changes rec-a; it must be blocked and never overturn the
	// confirmed decision; rec-b's old result must be archived.
	batchBody2 := map[string]any{
		"batchId": "http-batch-2",
		"records": []map[string]any{
			{"recordId": "rec-a", "observation": map[string]any{
				"apiSupported": false, "sizeChanged": true,
				"viewport": map[string]any{"width": 844, "height": 390}}},
			{"recordId": "rec-b", "observation": map[string]any{
				"apiSupported": true, "orientation": map[string]any{"type": "portrait-primary", "angle": 0},
				"viewport": map[string]any{"width": 390, "height": 844}}},
		},
	}
	status, batch2 := ts.request(t, http.MethodPost, "/api/orientation/batch", batchBody2)
	if status != http.StatusOK {
		t.Fatalf("batch2 status = %d", status)
	}
	results2, _ := batch2["results"].([]any)
	var recA map[string]any
	for _, item := range results2 {
		entry := item.(map[string]any)
		if entry["recordId"] == "rec-a" {
			recA = entry
		}
	}
	if recA["blocked"] != true {
		t.Fatalf("rec-a should be blocked: %+v", recA)
	}
	blockedDecision, _ := recA["confirmedDecision"].(map[string]any)
	if blockedDecision["inputVersion"] != frozenVersion {
		t.Fatal("HTTP later batch overturned confirmed input version")
	}
	archived, _ := batch2["archived"].([]any)
	if len(archived) != 1 {
		t.Fatalf("expected one archive entry, got %d", len(archived))
	}

	status, archivePayload := ts.request(t, http.MethodGet, "/api/orientation/archive", nil)
	if status != http.StatusOK || int(archivePayload["count"].(float64)) != 1 {
		t.Fatalf("archive list wrong: status=%d payload=%+v", status, archivePayload)
	}
	status, decisionsPayload := ts.request(t, http.MethodGet, "/api/orientation/decisions", nil)
	if status != http.StatusOK || int(decisionsPayload["count"].(float64)) != 1 {
		t.Fatalf("decisions list wrong: %+v", decisionsPayload)
	}

	// Reset restores the controlled seed for repeatable verification.
	status, reset := ts.request(t, http.MethodPost, "/api/orientation/reset", nil)
	if status != http.StatusOK || int(reset["samples"].(float64)) != 8 {
		t.Fatalf("reset wrong: status=%d payload=%+v", status, reset)
	}
}

func TestHTTPSBadJSONAndMissingRecordID(t *testing.T) {
	ts := newTestServer(t)
	response, err := http.Post(ts.URL+"/api/orientation/evaluate", "application/json", strings.NewReader("{not-json"))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad json status = %d", response.StatusCode)
	}

	status, payload := ts.request(t, http.MethodGet, "/api/orientation/logs/reconstruct", nil)
	if status != http.StatusBadRequest {
		t.Fatalf("reconstruct without recordId status = %d, payload=%+v", status, payload)
	}
}
