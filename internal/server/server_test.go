package server_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"lang-preference-inheritor/internal/inherit"
	"lang-preference-inheritor/internal/server"
)

type testEnv struct {
	t      *testing.T
	server *httptest.Server
	client *http.Client
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	_, thisFile, _, _ := runtime.Caller(0)
	repoRoot := filepath.Join(filepath.Dir(thisFile), "..", "..")
	dataDir := t.TempDir()
	// Ship the local multilingual bundles into the temp data dir; the four
	// source/account/legacy fixtures are seeded by the store from the same
	// deterministic baseline.
	if err := copyDir(filepath.Join(repoRoot, "data", "i18n"), filepath.Join(dataDir, "i18n")); err != nil {
		t.Fatalf("copy i18n: %v", err)
	}
	store, err := inherit.NewStore(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	srv := server.NewFromStore("127.0.0.1:0", store, nil)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return &testEnv{t: t, server: ts, client: ts.Client()}
}

func copyDir(src, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(src, e.Name()))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dst, e.Name()), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func (e *testEnv) do(method, path string, body any) (int, map[string]any) {
	e.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			e.t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, e.server.URL+path, reader)
	if err != nil {
		e.t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := e.client.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var envelope map[string]any
	_ = json.Unmarshal(raw, &envelope)
	return resp.StatusCode, envelope
}

func decodeData[T any](t *testing.T, envelope map[string]any) T {
	t.Helper()
	raw, err := json.Marshal(envelope["data"])
	if err != nil {
		t.Fatal(err)
	}
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestHTTPSampleEndpointScenarioSwitching(t *testing.T) {
	env := newTestEnv(t)

	status, env_ := env.do(http.MethodGet, "/api/health", nil)
	if status != 200 {
		t.Fatalf("health status %d", status)
	}
	health := decodeData[map[string]any](t, env_)
	if health["contract"] != "user-language-preference-inheritance" {
		t.Fatalf("bad health contract: %v", health["contract"])
	}

	status, catalogEnv := env.do(http.MethodGet, "/api/v1/inherit/sample", nil)
	if status != 200 {
		t.Fatalf("catalog status %d", status)
	}
	catalog := decodeData[inherit.SampleContract](t, catalogEnv)
	if len(catalog.Scenarios) != 6 || catalog.Contract != inherit.ContractName {
		t.Fatalf("bad catalog: %+v", catalog)
	}

	status, reportEnv := env.do(http.MethodGet, "/api/v1/inherit/sample?scenario=variant-conflict", nil)
	if status != 200 {
		t.Fatalf("sample status %d envelope=%v", status, reportEnv["error"])
	}
	report := decodeData[inherit.Report](t, reportEnv)
	if len(report.Conflicts) != 2 || report.Conflicts[0].Kind != inherit.IssueVariant {
		t.Fatalf("expected two variant conflicts, got %+v", report.Conflicts)
	}
	if report.ContractFields["contract"] == "" {
		t.Fatal("contract field docs missing")
	}

	status, badEnv := env.do(http.MethodGet, "/api/v1/inherit/sample?scenario=bogus", nil)
	if status != 400 {
		t.Fatalf("expected 400, got %d", status)
	}
	errPayload, _ := badEnv["error"].(map[string]any)
	if errPayload["code"] != "unknown_scenario" {
		t.Fatalf("bad error: %v", badEnv["error"])
	}

	status, bundleEnv := env.do(http.MethodGet, "/api/v1/i18n/bundle?lang=zh-CN", nil)
	if status != 200 {
		t.Fatalf("bundle status %d", status)
	}
	bundle := decodeData[map[string]any](t, bundleEnv)
	strings_, _ := bundle["strings"].(map[string]any)
	if strings_["app.title"] == "" {
		t.Fatal("zh-CN bundle missing app.title")
	}
}

func TestHTTPWritebackRetryBindingFlow(t *testing.T) {
	env := newTestEnv(t)

	if status, e := env.do(http.MethodPost, "/api/v1/inherit/reset", map[string]any{}); status != 200 {
		t.Fatalf("reset %d %v", status, e["error"])
	}
	status, runEnv := env.do(http.MethodPost, "/api/v1/inherit/run", map[string]any{})
	if status != 200 {
		t.Fatalf("run %d %v", status, runEnv["error"])
	}
	run := decodeData[inherit.Report](t, runEnv)
	task1 := run.Task
	if task1 == nil || task1.Version != 1 {
		t.Fatalf("bad run task: %+v", task1)
	}

	for _, res := range []map[string]string{
		{"item_key": "cf-locale-zh", "value": "zh-TW", "source": "anonymous_session"},
		{"item_key": "cf-fallback-en", "value": "en-GB", "source": "anonymous_session"},
	} {
		status, resEnv := env.do(http.MethodPost, "/api/v1/inherit/resolve", res)
		if status != 200 {
			t.Fatalf("resolve %s -> %d %v", res["item_key"], status, resEnv["error"])
		}
	}

	status, wbEnv := env.do(http.MethodPost, "/api/v1/preferences/writeback", map[string]any{"task_id": task1.ID})
	if status != 200 {
		t.Fatalf("writeback %d %v", status, wbEnv["error"])
	}
	wb := decodeData[inherit.WritebackResult](t, wbEnv)
	if wb.Writeback.ToVersion != 2 || wb.Preference.Language != "zh-TW" {
		t.Fatalf("bad writeback result: %+v", wb.Writeback)
	}

	status, staleEnv := env.do(http.MethodPost, "/api/v1/preferences/writeback", map[string]any{"task_id": task1.ID})
	if status != 409 {
		t.Fatalf("expected stale 409, got %d", status)
	}
	staleErr, _ := staleEnv["error"].(map[string]any)
	if staleErr["code"] != "stale_task_binding" {
		t.Fatalf("expected stale_task_binding, got %v", staleErr)
	}

	status, retryEnv := env.do(http.MethodPost, "/api/v1/inherit/retry", map[string]any{"task_id": task1.ID})
	if status != 200 {
		t.Fatalf("retry %d %v", status, retryEnv["error"])
	}
	retry := decodeData[inherit.Report](t, retryEnv)
	if retry.Task == nil || retry.Task.ID == task1.ID || retry.Task.Version != 2 {
		t.Fatalf("retry must return new v2 task: %+v", retry.Task)
	}
	if retry.RetryBinding == nil || !retry.RetryBinding.Rebound || retry.RetryBinding.PreviousTaskID != task1.ID {
		t.Fatalf("bad retry binding: %+v", retry.RetryBinding)
	}
}

func TestHTTPMigrationPartialThenRetry(t *testing.T) {
	env := newTestEnv(t)
	_, _ = env.do(http.MethodPost, "/api/v1/inherit/reset", map[string]any{})

	status, partialEnv := env.do(http.MethodPost, "/api/v1/migration/run",
		map[string]any{"inject_failures": []string{"leg-mix-2", "leg-mix-4"}})
	if status != 422 {
		t.Fatalf("expected 422, got %d", status)
	}
	partialErr, _ := partialEnv["error"].(map[string]any)
	if partialErr["code"] != "partial_failure" {
		t.Fatalf("expected partial_failure, got %v", partialErr)
	}
	partial := decodeData[inherit.Report](t, partialEnv)
	if partial.Migration == nil || partial.Migration.Committed || partial.Migration.FailedCount != 2 {
		t.Fatalf("bad partial report: %+v", partial.Migration)
	}
	failedTask := partial.Migration.TaskID

	status, retryEnv := env.do(http.MethodPost, "/api/v1/migration/retry", map[string]any{"task_id": failedTask})
	if status != 200 {
		t.Fatalf("migration retry %d %v", status, retryEnv["error"])
	}
	retry := decodeData[inherit.Report](t, retryEnv)
	if retry.Migration == nil || !retry.Migration.Committed {
		t.Fatalf("retry should commit: %+v", retry.Migration)
	}
	if len(retry.History) != 1 || len(retry.History[0].Archived) != 5 {
		t.Fatalf("history archive wrong: %+v", retry.History)
	}
	if retry.LegacyGuard == nil || retry.LegacyGuard.Status != "archived_to_history" {
		t.Fatalf("guard wrong: %+v", retry.LegacyGuard)
	}
}
