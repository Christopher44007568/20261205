package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"legacy-locale-migration/internal/migration"
)

func testServer(t *testing.T) *Server {
	t.Helper()
	return New("127.0.0.1:0", fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte("<!doctype html><title>test</title>")},
	})
}

func doJSON(t *testing.T, handler http.Handler, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	var payload map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&payload); err != nil {
		t.Fatalf("%s %s decode: %v", method, path, err)
	}
	return rec.Code, payload
}

func httpOverrides() []map[string]string {
	return []map[string]string{
		{"kind": "locale", "id": "loc-sr-cs", "new": "sr-Latn-RS"},
		{"kind": "region", "id": "reg-su", "new": "RU"},
		{"kind": "region", "id": "reg-yu", "new": "RS"},
		{"kind": "resource", "id": "res-sr-cs", "new": "bundle_sr-Latn-RS.po"},
		{"kind": "resource", "id": "res-legacy-xx", "new": "messages_und.properties"},
		{"kind": "preference", "id": "pref-report-region", "new": "RU"},
	}
}

func TestMigrationAPIFlow(t *testing.T) {
	srv := testServer(t)

	code, body := doJSON(t, srv.Handler(), "GET", "/api/v1/migration/state", nil)
	if code != http.StatusOK {
		t.Fatalf("state: %d %v", code, body)
	}
	data := body["data"].(map[string]any)
	if data["phase"] != "legacy" || data["revision"].(float64) != 0 {
		t.Fatalf("initial state = %v", data)
	}

	executeReq := map[string]any{
		"run_id": "first", "base_revision": 0, "attempt": 1,
		"inject_failure": true, "overrides": httpOverrides(),
	}
	code, body = doJSON(t, srv.Handler(), "POST", "/api/v1/migration/execute", executeReq)
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("partial failure should be 422: %d %v", code, body)
	}
	errObj := body["error"].(map[string]any)
	if errObj["code"] != "partial_failure" || errObj["retryable"] != true {
		t.Fatalf("partial failure error = %v", errObj)
	}
	if body["data"].(map[string]any)["committed"] != false {
		t.Fatalf("partial failure must not commit: %v", body["data"])
	}

	_, stateBody := doJSON(t, srv.Handler(), "GET", "/api/v1/migration/state", nil)
	stateData := stateBody["data"].(map[string]any)
	if stateData["phase"] != "legacy" || stateData["revision"].(float64) != 0 {
		t.Fatalf("state after rollback = %v", stateData)
	}

	executeReq["run_id"] = "retry"
	executeReq["attempt"] = 2
	code, body = doJSON(t, srv.Handler(), "POST", "/api/v1/migration/execute", executeReq)
	if code != http.StatusOK {
		t.Fatalf("retry execute: %d %v", code, body)
	}
	result := body["data"].(map[string]any)
	if result["committed"] != true || result["revision"].(float64) != 1 {
		t.Fatalf("retry result = %v", result)
	}

	code, body = doJSON(t, srv.Handler(), "POST", "/api/v1/migration/confirm",
		map[string]any{"run_id": "retry", "revision": 1})
	if code != http.StatusOK {
		t.Fatalf("confirm: %d %v", code, body)
	}
	confirmation := body["data"].(map[string]any)["confirmation"].(map[string]any)
	if confirmation["confirmed"] != true || confirmation["confirmed_run_id"] != "retry" {
		t.Fatalf("confirmation = %v", confirmation)
	}

	code, body = doJSON(t, srv.Handler(), "POST", "/api/v1/migration/confirm",
		map[string]any{"run_id": "late", "revision": 1})
	if code != http.StatusConflict || body["error"].(map[string]any)["code"] != "confirmation_locked" {
		t.Fatalf("late confirm should be locked: %d %v", code, body)
	}

	code, body = doJSON(t, srv.Handler(), "GET", "/api/v1/legacy/entry?entry=language-settings", nil)
	if code != http.StatusOK {
		t.Fatalf("legacy read: %d %v", code, body)
	}
	legacy := body["data"].(map[string]any)
	if legacy["blocked"] != true {
		t.Fatalf("legacy entry should be blocked: %v", legacy)
	}
	if _, hasOld := legacy["old_locale"]; hasOld {
		t.Fatalf("blocked legacy entry leaked old locale: %v", legacy)
	}

	code, body = doJSON(t, srv.Handler(), "POST", "/api/v1/legacy/entry",
		map[string]any{"entry": "language-settings"})
	if code != http.StatusConflict || body["error"].(map[string]any)["code"] != "migration_required" {
		t.Fatalf("legacy write should be blocked: %d %v", code, body)
	}
}

func TestSampleAPIRetryIsDeterministic(t *testing.T) {
	srv := testServer(t)
	code, body := doJSON(t, srv.Handler(), "GET", "/api/v1/migration/sample?attempt=1", nil)
	if code != http.StatusOK {
		t.Fatalf("sample: %d %v", code, body)
	}
	sample := body["data"].(map[string]any)
	signature := sample["signature"]
	if signature == "" || sample["deterministic"] != true {
		t.Fatalf("sample values = %v", sample)
	}

	code, body = doJSON(t, srv.Handler(), "POST", "/api/v1/migration/sample/retry",
		map[string]any{"attempt": 1, "scenario": "fault-once", "previous_signature": signature})
	if code != http.StatusOK {
		t.Fatalf("sample retry: %d %v", code, body)
	}
	data := body["data"].(map[string]any)
	if data["matches_previous"] != true {
		t.Fatalf("sample retry signature mismatch: %v", data)
	}
}

func TestExecuteAfterMigrationIsRejected(t *testing.T) {
	srv := testServer(t)
	_, _ = srv.engine.Execute(migration.ExecuteRequest{
		RunID: "run-a", BaseRevision: 0, Attempt: 1,
		Overrides: []migration.Override{
			{Kind: migration.KindLocale, ID: "loc-sr-cs", New: "sr-Latn-RS"},
			{Kind: migration.KindRegion, ID: "reg-su", New: "RU"},
			{Kind: migration.KindRegion, ID: "reg-yu", New: "RS"},
			{Kind: migration.KindResource, ID: "res-sr-cs", New: "bundle_sr-Latn-RS.po"},
			{Kind: migration.KindResource, ID: "res-legacy-xx", New: "messages_und.properties"},
			{Kind: migration.KindPreference, ID: "pref-report-region", New: "RU"},
		},
	})
	code, body := doJSON(t, srv.Handler(), "POST", "/api/v1/migration/execute",
		map[string]any{"run_id": "late", "base_revision": 1, "attempt": 1})
	if code != http.StatusConflict || body["error"].(map[string]any)["code"] != "already_migrated" {
		t.Fatalf("post-migration execute must fail: %d %v", code, body)
	}
}
