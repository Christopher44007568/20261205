package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"i18nconv/internal/convert"
)

const poContent = "msgid \"hello\"\nmsgstr \"你好\"\n"

func newTestServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	dir := t.TempDir()
	srv := New(convert.NewManager(nil), filepath.Join(dir, "exports"))
	return httptest.NewServer(srv.Handler()), dir
}

func post(t *testing.T, url string, body any) (int, map[string]any) {
	t.Helper()
	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(url, "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, out
}

func convertBody(key string, delay int) map[string]any {
	return map[string]any{
		"source_format": "po", "target_format": "json",
		"source_name": "app.po", "content": poContent,
		"idempotency_key": key, "delay_ms": delay,
	}
}

func TestConvertExportFlow(t *testing.T) {
	ts, dir := newTestServer(t)
	defer ts.Close()

	status, res := post(t, ts.URL+"/api/convert", convertBody("req-1", 0))
	if status != 200 {
		t.Fatalf("convert: status %d body %v", status, res)
	}
	jobID := res["job"].(map[string]any)["id"].(string)
	if res["replayed"].(bool) {
		t.Fatal("first call must not be a replay")
	}

	// A delayed retry with the same idempotency key returns the same job.
	status, res2 := post(t, ts.URL+"/api/convert", convertBody("req-1", 10))
	if status != 200 || !res2["replayed"].(bool) || res2["job"].(map[string]any)["id"] != jobID {
		t.Fatalf("idempotent retry failed: status %d body %v", status, res2)
	}

	// Confirm exports the file.
	status, res3 := post(t, ts.URL+"/api/export", map[string]any{
		"job_id": jobID, "confirm": true, "content": poContent,
	})
	if status != 200 || res3["status"] != "exported" {
		t.Fatalf("export: status %d body %v", status, res3)
	}
	data, err := os.ReadFile(filepath.Join(dir, "exports", "app.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "你好") {
		t.Fatalf("unexpected export content: %s", data)
	}

	// Re-planning to the same output path conflicts: existing files are
	// never overwritten.
	_, res4 := post(t, ts.URL+"/api/convert", convertBody("", 0))
	job2 := res4["job"].(map[string]any)["id"].(string)
	status, res5 := post(t, ts.URL+"/api/export", map[string]any{"job_id": job2, "confirm": true})
	if status != http.StatusConflict {
		t.Fatalf("expected 409 for existing output, got %d body %v", status, res5)
	}
}

func TestCancelWritesNothing(t *testing.T) {
	ts, dir := newTestServer(t)
	defer ts.Close()

	body := convertBody("", 0)
	body["target_format"] = "csv"
	_, res := post(t, ts.URL+"/api/convert", body)
	jobID := res["job"].(map[string]any)["id"].(string)
	status, _ := post(t, ts.URL+"/api/export", map[string]any{"job_id": jobID, "confirm": false})
	if status != 200 {
		t.Fatalf("cancel: status %d", status)
	}
	if _, err := os.Stat(filepath.Join(dir, "exports", "app.csv")); !os.IsNotExist(err) {
		t.Fatal("cancelled job must not produce output")
	}
}

func TestMatrixAndRoundtripEndpoints(t *testing.T) {
	ts, _ := newTestServer(t)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/matrix")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var matrix convert.Matrix
	if err := json.NewDecoder(resp.Body).Decode(&matrix); err != nil {
		t.Fatal(err)
	}
	if len(matrix.Formats) != 3 || len(matrix.Support["po"]) != 6 {
		t.Fatalf("unexpected matrix: %+v", matrix)
	}

	status, res := post(t, ts.URL+"/api/roundtrip", map[string]any{
		"source_format": "po", "target_format": "json",
		"content": "# note\nmsgid \"a\"\nmsgstr \"甲\"\n",
	})
	if status != 200 {
		t.Fatalf("roundtrip: status %d body %v", status, res)
	}
	if !res["expressible_ok"].(bool) {
		t.Fatalf("expressible fields must survive: %v", res)
	}
	loss := res["loss"].(map[string]any)
	if len(loss["items"].([]any)) == 0 {
		t.Fatal("translator comment loss must be reported for json target")
	}
}
