package service

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newTestServer() (*Server, *httptest.Server) {
	store := NewStore(DefaultScenarios())
	server := NewServer(store)
	server.now = func() time.Time { return time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC) }
	return server, httptest.NewServer(server.Handler())
}

func postJSON(t *testing.T, url string, body any) (int, map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	resp, err := http.Post(url, "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var decoded map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&decoded)
	return resp.StatusCode, decoded
}

func getJSON(t *testing.T, url string) (int, map[string]any) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var decoded map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&decoded)
	return resp.StatusCode, decoded
}

func TestHTTPPreviewAndDownloadFlow(t *testing.T) {
	_, httpServer := newTestServer()
	defer httpServer.Close()

	status, body := postJSON(t, httpServer.URL+"/api/filenames/preview", map[string]any{
		"scenarioId": "repeated-downloads",
		"documentId": "doc-rep-1",
		"platform":   "portable",
	})
	if status != http.StatusOK {
		t.Fatalf("preview status = %d body %v", status, body)
	}
	planned, ok := body["plannedFileName"].(string)
	if !ok || !strings.HasSuffix(planned, ".pdf") || !strings.Contains(planned, "20261205") {
		t.Fatalf("bad planned name: %v", body)
	}

	status, body = postJSON(t, httpServer.URL+"/api/downloads", map[string]any{
		"scenarioId": "repeated-downloads",
		"documentId": "doc-rep-1",
		"platform":   "portable",
	})
	if status != http.StatusCreated {
		t.Fatalf("download status = %d body %v", status, body)
	}

	// Second download same day must carry the stable _02 sequence.
	_, body = postJSON(t, httpServer.URL+"/api/filenames/preview", map[string]any{
		"scenarioId": "repeated-downloads", "documentId": "doc-rep-1",
	})
	secondName := body["plannedFileName"].(string)
	if !strings.HasSuffix(strings.TrimSuffix(secondName, ".pdf"), "_02") {
		t.Fatalf("second preview missing _02: %s", secondName)
	}
}

func TestHTTPConflictReturnsCandidates(t *testing.T) {
	_, httpServer := newTestServer()
	defer httpServer.Close()

	payload := map[string]any{
		"scenarioId": "repeated-downloads", "documentId": "doc-rep-2",
		"platform": "windows", "date": "20261205",
	}
	if status, body := postJSON(t, httpServer.URL+"/api/downloads", payload); status != http.StatusCreated {
		t.Fatalf("first download failed: %d %v", status, body)
	}

	// Replaying the exact stored file name must be rejected as a conflict
	// rather than silently overwriting the first record.
	_, records := getJSON(t, httpServer.URL+"/api/records?scenarioId=repeated-downloads")
	recordList := records["records"].([]any)
	storedName := recordList[0].(map[string]any)["fileName"].(string)
	payload["fileName"] = storedName

	status, body := postJSON(t, httpServer.URL+"/api/downloads", payload)
	if status != http.StatusConflict {
		t.Fatalf("expected 409, got %d %v", status, body)
	}
	conflict := body["conflict"].(map[string]any)
	candidates := conflict["candidates"].([]any)
	if len(candidates) == 0 {
		t.Fatal("conflict response offered no candidates")
	}
	for _, candidate := range candidates {
		if candidate == storedName {
			t.Fatal("candidate duplicates the conflicting name")
		}
	}

	// Picking a candidate succeeds.
	payload["fileName"] = candidates[0].(string)
	if status, body = postJSON(t, httpServer.URL+"/api/downloads", payload); status != http.StatusCreated {
		t.Fatalf("candidate download failed: %d %v", status, body)
	}
}

func TestHTTPSyncStatsExcludesDrafts(t *testing.T) {
	_, httpServer := newTestServer()
	defer httpServer.Close()
	status, body := getJSON(t, httpServer.URL+"/api/sync-stats?scenarioId=draft-sync-review")
	if status != http.StatusOK {
		t.Fatalf("stats status = %d", status)
	}
	stats := body["stats"].(map[string]any)
	if stats["pendingDraft"].(float64) != 1 {
		t.Fatalf("pendingDraft = %v", stats)
	}
	if stats["draftsIncludedInSynced"].(float64) != 0 {
		t.Fatal("draft leaked into synced count")
	}
	if stats["synced"].(float64) != 1 {
		t.Fatalf("synced = %v", stats)
	}
}

func TestHTTPScenarioSwitchAndFilters(t *testing.T) {
	_, httpServer := newTestServer()
	defer httpServer.Close()

	if status, body := postJSON(t, httpServer.URL+"/api/scenarios/active",
		map[string]string{"scenarioId": "illegal-chars"}); status != http.StatusOK || body["active"] != "illegal-chars" {
		t.Fatalf("scenario switch failed: %d %v", status, body)
	}

	status, body := getJSON(t, httpServer.URL+"/api/documents?status=pending_draft")
	if status != http.StatusOK {
		t.Fatalf("documents status = %d", status)
	}
	docs := body["documents"].([]any)
	if len(docs) != 1 {
		t.Fatalf("draft filter returned %d docs", len(docs))
	}
	// Unfiltered view still has every document.
	_, body = getJSON(t, httpServer.URL+"/api/documents")
	if len(body["documents"].([]any)) != 3 {
		t.Fatal("filter changed underlying data")
	}
}

func TestHTTPRejectsUnplannedName(t *testing.T) {
	_, httpServer := newTestServer()
	defer httpServer.Close()
	status, body := postJSON(t, httpServer.URL+"/api/downloads", map[string]any{
		"scenarioId": "repeated-downloads", "documentId": "doc-rep-1",
		"fileName": "../../etc/passwd",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d %v", status, body)
	}
}
