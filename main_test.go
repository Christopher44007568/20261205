package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func testServer(t *testing.T) (*appServer, *httptest.Server) {
	t.Helper()
	app, err := newAppServer()
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(app.handler())
	t.Cleanup(server.Close)
	return app, server
}

func postJSON(t *testing.T, url string, payload any) *http.Response {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	return response
}

func decodeResult(t *testing.T, response *http.Response) resolveResult {
	t.Helper()
	defer response.Body.Close()
	var result resolveResult
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestCatalogIsLocalAndServed(t *testing.T) {
	_, server := testServer(t)
	response, err := http.Get(server.URL + "/api/catalog")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("catalog status = %d", response.StatusCode)
	}
	var catalog struct {
		Sections []struct {
			ID string `json:"id"`
		} `json:"sections"`
	}
	if err := json.NewDecoder(response.Body).Decode(&catalog); err != nil {
		t.Fatal(err)
	}
	if len(catalog.Sections) != 5 {
		t.Fatalf("catalog sections = %d, want 5", len(catalog.Sections))
	}
}

func TestRepeatedSourceReturnsOneCachedResult(t *testing.T) {
	_, server := testServer(t)
	payload := map[string]any{
		"source":         "main-scroll",
		"idempotencyKey": "main-scroll:rev-7",
		"revision":       7,
		"viewport":       map[string]int{"width": 1200, "height": 800},
		"decision":       "fitted",
	}
	first := decodeResult(t, postJSON(t, server.URL+"/api/coordinator/resolve", payload))
	second := decodeResult(t, postJSON(t, server.URL+"/api/coordinator/resolve", payload))
	if first.Cached {
		t.Fatal("first result must not be marked cached")
	}
	if !second.Cached {
		t.Fatal("second result must reuse the cached result")
	}
	if first.CompletedAt != second.CompletedAt || first.Fingerprint != second.Fingerprint {
		t.Fatal("same source must map to exactly one result")
	}
}

func TestConcurrentSourceIsSingleFlight(t *testing.T) {
	_, server := testServer(t)
	payload := map[string]any{
		"source":         "nested-archive",
		"idempotencyKey": "nested-archive:rev-2",
		"revision":       2,
	}
	const requests = 8
	results := make(chan resolveResult, requests)
	var group sync.WaitGroup
	for range requests {
		group.Add(1)
		go func() {
			defer group.Done()
			results <- decodeResult(t, postJSON(t, server.URL+"/api/coordinator/resolve", payload))
		}()
	}
	group.Wait()
	close(results)

	var completed time.Time
	uncached := 0
	for result := range results {
		if !result.OK {
			t.Fatal("concurrent request failed")
		}
		if !result.Cached {
			uncached++
		}
		if completed.IsZero() {
			completed = result.CompletedAt
		} else if completed != result.CompletedAt {
			t.Fatal("concurrent requests produced more than one result")
		}
	}
	if uncached != 1 {
		t.Fatalf("uncached results = %d, want exactly 1", uncached)
	}
}

func TestFaultSceneReturnsExplicitFailure(t *testing.T) {
	_, server := testServer(t)
	response := postJSON(t, server.URL+"/api/simulator/scene", map[string]any{
		"mode":      "fault",
		"delayMs":   0,
		"faultCode": "UPSTREAM_UNAVAILABLE",
	})
	if response.StatusCode != http.StatusOK {
		t.Fatalf("scene switch status = %d", response.StatusCode)
	}
	response.Body.Close()

	request := map[string]any{"source": "main-scroll", "idempotencyKey": "fault-check", "revision": 3}
	failed := postJSON(t, server.URL+"/api/coordinator/resolve", request)
	if failed.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("fault status = %d, want 503", failed.StatusCode)
	}
	result := decodeResult(t, failed)
	if result.OK || result.Error == nil || result.Error.Code != "UPSTREAM_UNAVAILABLE" {
		t.Fatalf("unexpected fault response: %+v", result)
	}
	if result.Mode != modeFault {
		t.Fatalf("result mode = %q, want fault", result.Mode)
	}
}

func TestDelayedSceneWaitsAndRejectsInvalidConfig(t *testing.T) {
	_, server := testServer(t)
	response := postJSON(t, server.URL+"/api/simulator/scene", map[string]any{
		"mode":    "delayed",
		"delayMs": 45,
	})
	if response.StatusCode != http.StatusOK {
		t.Fatalf("scene switch status = %d", response.StatusCode)
	}
	response.Body.Close()

	started := time.Now()
	result := decodeResult(t, postJSON(t, server.URL+"/api/coordinator/resolve", map[string]any{
		"source": "delayed-source", "revision": 1,
	}))
	if elapsed := time.Since(started); elapsed < 35*time.Millisecond {
		t.Fatalf("delayed response took %v, want at least 35ms", elapsed)
	}
	if !result.OK || result.Mode != modeDelayed {
		t.Fatalf("unexpected delayed response: %+v", result)
	}

	invalid := postJSON(t, server.URL+"/api/simulator/scene", map[string]any{
		"mode": "unknown", "delayMs": 0,
	})
	defer invalid.Body.Close()
	if invalid.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid scene status = %d, want 400", invalid.StatusCode)
	}
}
