package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"flowdesigner/web"
)

func newTestServer() *httptest.Server {
	return httptest.NewServer(New(web.Assets, Options{MaxDelay: 2 * time.Second}))
}

func getJSON(t *testing.T, url string) map[string]any {
	t.Helper()
	response, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: status %d", url, response.StatusCode)
	}
	var body map[string]any
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode %s: %v", url, err)
	}
	return body
}

func TestSkeletonContractIsFixed(t *testing.T) {
	server := newTestServer()
	defer server.Close()

	first := getJSON(t, server.URL+"/api/flow-skeleton")
	second := getJSON(t, server.URL+"/api/flow-skeleton?direction=rtl")

	expected := []string{
		"canvas", "direction", "edges", "menus", "nodes", "panels",
		"requestId", "responseTimeMs", "schemaVersion", "serverTime",
		"skeleton", "statuses",
	}
	for _, field := range expected {
		if _, ok := first[field]; !ok {
			t.Errorf("response missing fixed field %q", field)
		}
		if _, ok := second[field]; !ok {
			t.Errorf("alternate response missing fixed field %q", field)
		}
	}
	if len(first) != len(expected) {
		t.Errorf("unexpected response fields: got %d, want %d", len(first), len(expected))
	}
	if first["schemaVersion"] != "flow-skeleton.v1" {
		t.Errorf("schemaVersion = %v", first["schemaVersion"])
	}
	if len(first["nodes"].([]any)) != 5 || len(first["edges"].([]any)) != 5 {
		t.Errorf("unexpected node/edge counts: %d/%d", len(first["nodes"].([]any)), len(first["edges"].([]any)))
	}
	if second["direction"] != "rtl" {
		t.Errorf("direction override = %v, want rtl", second["direction"])
	}
	nodesBefore, _ := json.Marshal(first["nodes"])
	nodesAfter, _ := json.Marshal(second["nodes"])
	if string(nodesBefore) != string(nodesAfter) {
		t.Error("node logical coordinates changed with display direction")
	}
}

func TestResponseTimeIsPreserved(t *testing.T) {
	server := newTestServer()
	defer server.Close()

	started := time.Now()
	response, err := http.Get(server.URL + "/api/flow-skeleton?delayMs=80")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	wallElapsed := time.Since(started)
	if wallElapsed < 60*time.Millisecond {
		t.Fatalf("mock delay was not preserved: wall elapsed %v", wallElapsed)
	}

	var envelope SkeletonEnvelope
	if err := json.NewDecoder(response.Body).Decode(&envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.ResponseTimeMs < 75 {
		t.Fatalf("responseTimeMs = %v, want >= 75", envelope.ResponseTimeMs)
	}
	headerValue := response.Header.Get("X-Response-Time-Ms")
	headerNumber, err := strconv.ParseFloat(headerValue, 64)
	if err != nil {
		t.Fatalf("X-Response-Time-Ms = %q: %v", headerValue, err)
	}
	if headerNumber == 0 || headerNumber != envelope.ResponseTimeMs {
		t.Errorf("header time %v != body time %v", headerNumber, envelope.ResponseTimeMs)
	}
	if !strings.Contains(response.Header.Get("Server-Timing"), "mock;dur=") {
		t.Errorf("missing Server-Timing duration: %q", response.Header.Get("Server-Timing"))
	}
}

func TestRouteAliasesAndHealth(t *testing.T) {
	server := newTestServer()
	defer server.Close()

	for _, path := range []string{"/api/flow", "/api/diagram", "/api/skeleton", "/api/bootstrap", "/api/designer/skeleton"} {
		body := getJSON(t, server.URL+path)
		if len(body["nodes"].([]any)) != 5 {
			t.Errorf("%s returned unexpected skeleton", path)
		}
	}
	health := getJSON(t, server.URL+"/api/health")
	if health["ok"] != true {
		t.Errorf("health response = %v", health)
	}
}

func TestStaticAppAndLTRIslands(t *testing.T) {
	server := newTestServer()
	defer server.Close()

	response, err := http.Get(server.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	htmlBytes, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	html := string(htmlBytes)
	for _, want := range []string{`dir="ltr"`, `class="status-token" dir="ltr"`, `/js/app.js`, "流程设计器外壳"} {
		if !strings.Contains(html, want) {
			t.Errorf("index.html missing %q", want)
		}
	}
}

func TestUnsupportedMethodIsRejected(t *testing.T) {
	server := newTestServer()
	defer server.Close()

	request, err := http.NewRequest(http.MethodPost, server.URL+"/api/flow-skeleton", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("POST status = %d, want %d", response.StatusCode, http.StatusMethodNotAllowed)
	}
}
