package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func newTestServer() *Server {
	return NewServer(nil)
}

func TestVersionEndpoint(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/version", nil)
	rec := httptest.NewRecorder()
	newTestServer().Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["schemaVersion"] != "1.0.0" {
		t.Fatalf("unexpected schema version %v", body["schemaVersion"])
	}
	if body["servedAt"] == "" {
		t.Fatal("servedAt metadata is required")
	}
}

func TestSamplesEndpointKeepsMetadata(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/samples?seed=11&count=6", nil)
	rec := httptest.NewRecorder()
	newTestServer().Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Metadata map[string]any   `json:"metadata"`
		Records  []map[string]any `json:"records"`
		ServedAt string           `json:"servedAt"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Records) != 6 {
		t.Fatalf("expected 6 records, got %d", len(body.Records))
	}
	if body.Metadata["checksum"] == "" || body.Metadata["seed"] != float64(11) {
		t.Fatalf("metadata not preserved: %#v", body.Metadata)
	}
	if body.ServedAt == "" {
		t.Fatal("transport metadata servedAt missing")
	}
}

func TestSamplesRejectsBadCountGracefully(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/samples?count=nope", nil)
	rec := httptest.NewRecorder()
	newTestServer().Routes().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("default fallback expected, status = %d", rec.Code)
	}
}

func TestProxyRequiresURL(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/proxy", nil)
	rec := httptest.NewRecorder()
	newTestServer().Routes().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestProxyForwardsWithMetadataHeaders(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()

	req := httptest.NewRequest(http.MethodGet, "/api/proxy?url="+upstream.URL, nil)
	rec := httptest.NewRecorder()
	newTestServer().Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if rec.Header().Get("X-Upstream-Status") != "200" {
		t.Fatalf("upstream status metadata missing: %#v", rec.Header())
	}
	if rec.Header().Get("X-Proxied-Url") != upstream.URL {
		t.Fatal("proxied url metadata missing")
	}
	if rec.Body.String() != `{"ok":true}` {
		t.Fatalf("body not forwarded: %s", rec.Body.String())
	}
}
