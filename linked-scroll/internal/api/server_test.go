package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"linkedscroll/internal/service"
)

func newTestServer(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	manager := service.NewManager()
	handler := NewServer(manager, "")
	return handler, httptest.NewServer(handler.Handler())
}

func postJSON(t *testing.T, url string, body interface{}) map[string]interface{} {
	t.Helper()
	payload, _ := json.Marshal(body)
	resp, err := http.Post(url, "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode >= 300 {
		t.Fatalf("request failed: %d %v", resp.StatusCode, out)
	}
	return out
}

func putJSON(t *testing.T, url string, body interface{}) map[string]interface{} {
	t.Helper()
	payload, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPut, url, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode >= 300 {
		t.Fatalf("request failed: %d %v", resp.StatusCode, out)
	}
	return out
}

func TestFullAPIFlow(t *testing.T) {
	_, server := newTestServer(t)
	defer server.Close()

	created := postJSON(t, server.URL+"/api/sessions", map[string]string{
		"id": "web-1", "leftDocId": "alpha", "rightDocId": "beta",
	})
	if created["requestId"] == "" || created["ok"] != true {
		t.Fatalf("bad create response: %v", created)
	}

	switched := putJSON(t, server.URL+"/api/sessions/web-1/strategy",
		map[string]string{"strategy": "offset"})
	data := switched["data"].(map[string]interface{})
	if data["paused"] != false {
		t.Fatalf("unexpected session data: %v", data)
	}

	paused := putJSON(t, server.URL+"/api/sessions/web-1/pause", map[string]bool{"paused": true})
	pausedData := paused["data"].(map[string]interface{})
	if pausedData["paused"] != true {
		t.Fatalf("pause did not stick: %v", pausedData)
	}

	mapped := postJSON(t, server.URL+"/api/sessions/web-1/map-offset",
		map[string]interface{}{"side": "left", "offset": 120})
	mappedData := mapped["data"].(map[string]interface{})
	if mappedData["skipped"] == nil {
		t.Fatalf("paused map-offset must report a skip: %v", mappedData)
	}

	resp, err := http.Get(server.URL + "/api/sessions/web-1/traces")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var traceResp map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&traceResp); err != nil {
		t.Fatal(err)
	}
	traces := traceResp["data"].([]interface{})
	if len(traces) < 4 {
		t.Fatalf("expected audit entries, got %d", len(traces))
	}
}

func TestSessionsIsolatedOverHTTP(t *testing.T) {
	_, server := newTestServer(t)
	defer server.Close()

	first := postJSON(t, server.URL+"/api/sessions", map[string]string{
		"id": "iso-a", "leftDocId": "alpha", "rightDocId": "beta",
	})
	second := postJSON(t, server.URL+"/api/sessions", map[string]string{
		"id": "iso-b", "leftDocId": "gamma", "rightDocId": "delta",
	})

	firstData := first["data"].(map[string]interface{})
	secondData := second["data"].(map[string]interface{})
	if firstData["leftDocId"] == secondData["leftDocId"] {
		t.Fatal("sessions appear to share document selection")
	}

	putJSON(t, server.URL+"/api/sessions/iso-a/pause", map[string]bool{"paused": true})
	resp, err := http.Get(server.URL + "/api/sessions/iso-b")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var view map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&view); err != nil {
		t.Fatal(err)
	}
	if view["data"].(map[string]interface{})["paused"] != false {
		t.Fatal("pause leaked across sessions")
	}
}

func TestSearchLifecycleOverHTTP(t *testing.T) {
	_, server := newTestServer(t)
	defer server.Close()

	postJSON(t, server.URL+"/api/sessions", map[string]string{
		"id": "search-1", "leftDocId": "alpha", "rightDocId": "beta",
	})
	started := postJSON(t, server.URL+"/api/sessions/search-1/search",
		map[string]interface{}{"requestId": "http-r1", "side": "left", "query": "同步", "delayMs": 40})
	startData := started["data"].(map[string]interface{})
	if startData["async"] != true {
		t.Fatalf("search should be async: %v", startData)
	}

	resp, err := http.Get(server.URL + "/api/sessions/search-1/search?requestId=http-r1")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var outcome map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&outcome); err != nil {
		t.Fatal(err)
	}
	data := outcome["data"].(map[string]interface{})
	if data["status"] != "delivered" {
		t.Fatalf("expected delivered search, got %v", data)
	}
}
