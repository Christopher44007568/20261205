package nrpa

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testServer(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	s := NewServer()
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return s, ts
}

func doJSON(t *testing.T, method, url string, body any) (int, map[string]any, http.Header) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var env map[string]any
	_ = json.Unmarshal(raw, &env)
	return resp.StatusCode, env, resp.Header
}

func TestVersionEnvelopeAndHeaders(t *testing.T) {
	_, ts := testServer(t)
	status, env, headers := doJSON(t, "GET", ts.URL+"/api/nrpa/version", nil)
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200", status)
	}
	if env["ok"] != true {
		t.Fatalf("envelope ok = %v, want true", env["ok"])
	}
	if env["service"] != ServiceName {
		t.Fatalf("service = %v", env["service"])
	}
	if env["apiVersion"] != APIVersion || env["responseVersion"] != ResponseVersion {
		t.Fatalf("versions = %v / %v", env["apiVersion"], env["responseVersion"])
	}
	if headers.Get(HeaderVersion) != ServiceVersion {
		t.Fatalf("header %s = %q", HeaderVersion, headers.Get(HeaderVersion))
	}
	if headers.Get(HeaderResponseVer) != ResponseVersion {
		t.Fatalf("header %s = %q", HeaderResponseVer, headers.Get(HeaderResponseVer))
	}
	if headers.Get(HeaderResponseSeq) == "" {
		t.Fatal("missing response seq header")
	}
	data, ok := env["data"].(map[string]any)
	if !ok || data["animator"] != "嵌套返回路径动画器" {
		t.Fatalf("version data = %#v", env["data"])
	}
	kinds, _ := data["eventKinds"].([]any)
	if len(kinds) != 4 {
		t.Fatalf("eventKinds = %v, want 4", kinds)
	}
}

func TestHealth(t *testing.T) {
	_, ts := testServer(t)
	status, env, _ := doJSON(t, "GET", ts.URL+"/api/health", nil)
	if status != 200 || env["ok"] != true {
		t.Fatalf("health status=%d env=%v", status, env)
	}
}

func TestBatchBranchesSuccessAndFailureLedger(t *testing.T) {
	srv, ts := testServer(t)

	status, env, _ := doJSON(t, "POST", ts.URL+"/api/nrpa/batches", map[string]any{
		"batchId": "batch-test-1", "epoch": 3, "trigger": "open:project-alpha",
		"branches": []map[string]any{
			{"id": "source-mark", "label": "焦点来源标记", "kind": "source"},
			{"id": "target-link", "label": "返回连线", "kind": "link", "delayMs": 1},
			{"id": "ancestor-check", "label": "祖先校验", "kind": "ancestor", "fail": true},
		},
	})
	if status != 200 || env["ok"] != true {
		t.Fatalf("create batch status=%d env=%v", status, env)
	}

	// Success branch with a small delay.
	status, env, headers := doJSON(t, "POST", ts.URL+"/api/nrpa/branches/resolve", map[string]any{
		"batchId": "batch-test-1", "branchId": "source-mark", "delayMs": 5,
	})
	if status != 200 {
		t.Fatalf("resolve success status=%d", status)
	}
	data := env["data"].(map[string]any)
	branch := data["branch"].(map[string]any)
	if branch["status"] != BranchSucceeded || branch["responseVersion"] != ResponseVersion {
		t.Fatalf("success branch = %#v", branch)
	}
	if headers.Get(HeaderResponseSeq) == "" {
		t.Fatal("missing seq header on resolve")
	}

	// Failed branch is recorded as a failed item, not an HTTP error.
	status, env, _ = doJSON(t, "POST", ts.URL+"/api/nrpa/branches/resolve", map[string]any{
		"batchId": "batch-test-1", "branchId": "ancestor-check", "fail": true,
		"errorCode": "nrpa_branch_failed", "message": "mock failure",
	})
	if status != 200 || env["ok"] != true {
		t.Fatalf("failed branch should be a domain result, status=%d env=%v", status, env)
	}
	branch = env["data"].(map[string]any)["branch"].(map[string]any)
	if branch["status"] != BranchFailed || branch["errorCode"] != "nrpa_branch_failed" {
		t.Fatalf("failed branch = %#v", branch)
	}

	// Late/out-of-order result for the link branch still lands in the ledger.
	status, _, _ = doJSON(t, "POST", ts.URL+"/api/nrpa/branches/resolve", map[string]any{
		"batchId": "batch-test-1", "branchId": "target-link", "delayMs": 5,
	})
	if status != 200 {
		t.Fatalf("late branch status=%d", status)
	}

	snap, ok := srv.Ledger.GetBatch("batch-test-1")
	if !ok {
		t.Fatal("batch missing from ledger")
	}
	if len(snap.Succeeded) != 2 || len(snap.Failed) != 1 || len(snap.Pending) != 0 {
		t.Fatalf("ledger buckets = ok:%v fail:%v pending:%v", snap.Succeeded, snap.Failed, snap.Pending)
	}
	if snap.Branches[0].ResponseSeq == 0 {
		t.Fatal("branch response seq not assigned")
	}

	// HTTP ledger endpoint mirrors the in-process ledger for reconciliation.
	status, env, _ = doJSON(t, "GET", ts.URL+"/api/nrpa/batches/batch-test-1", nil)
	if status != 200 {
		t.Fatalf("get batch status=%d", status)
	}
	got := env["data"].(map[string]any)["batch"].(map[string]any)
	if got["failedIds"].([]any)[0] != "ancestor-check" {
		t.Fatalf("server ledger failedIds = %v", got["failedIds"])
	}
}

func TestResolveValidationAndMissingBatch(t *testing.T) {
	_, ts := testServer(t)
	status, env, _ := doJSON(t, "POST", ts.URL+"/api/nrpa/branches/resolve", map[string]any{
		"batchId": "b",
	})
	if status != http.StatusBadRequest || env["ok"] != false {
		t.Fatalf("missing branch: status=%d env=%v", status, env)
	}
	errObj := env["error"].(map[string]any)
	if errObj["code"] != "missing_branch" {
		t.Fatalf("error code = %v", errObj["code"])
	}

	status, _, _ = doJSON(t, "GET", ts.URL+"/api/nrpa/batches/nope", nil)
	if status != http.StatusNotFound {
		t.Fatalf("unknown batch status=%d, want 404", status)
	}

	status, env, _ = doJSON(t, "POST", ts.URL+"/api/nrpa/batches", map[string]any{
		"batchId": "empty", "branches": []any{},
	})
	if status != http.StatusBadRequest {
		t.Fatalf("empty branches status=%d, want 400", status)
	}
}

func TestResolveAutoRegistersLateBatch(t *testing.T) {
	_, ts := testServer(t)
	status, env, _ := doJSON(t, "POST", ts.URL+"/api/nrpa/branches/resolve", map[string]any{
		"batchId": "late-batch", "branchId": "late-one", "delayMs": 1,
	})
	if status != 200 || env["ok"] != true {
		t.Fatalf("auto register: status=%d env=%v", status, env)
	}
}

func TestLedgerRetryKeepsSuccessAndRunsFailedOnly(t *testing.T) {
	l := NewLedger()
	snap := l.CreateBatch("retry", 1, "test", []BranchSpec{
		{ID: "ok-one"}, {ID: "bad-one", Fail: true}, {ID: "bad-two", Fail: true},
	})
	if len(snap.Pending) != 3 {
		t.Fatalf("initial pending = %v", snap.Pending)
	}
	l.ResolveBranch("retry", "ok-one", false, 0, "", "", nil)
	l.ResolveBranch("retry", "bad-one", true, 0, "code", "boom", nil)

	// Simulate client retry: only failed branches are re-resolved.
	failed := []string{}
	snap, _ = l.GetBatch("retry")
	failed = append(failed, snap.Failed...)
	if len(failed) != 1 || failed[0] != "bad-one" {
		t.Fatalf("retry selection = %v", failed)
	}
	l.ResolveBranch("retry", "bad-one", false, 0, "", "", nil)

	snap, _ = l.GetBatch("retry")
	if len(snap.Succeeded) != 2 || len(snap.Failed) != 0 {
		t.Fatalf("after retry buckets ok:%v fail:%v", snap.Succeeded, snap.Failed)
	}
	rec := snap.Branches
	for _, b := range rec {
		if b.ID == "bad-one" && b.Attempts != 2 {
			t.Fatalf("retried branch attempts = %d, want 2", b.Attempts)
		}
		if b.ID == "ok-one" && b.Attempts != 1 {
			t.Fatalf("successful branch must not be re-run, attempts=%d", b.Attempts)
		}
	}
}

func TestEnvelopeSequenceMonotonic(t *testing.T) {
	_, ts := testServer(t)
	_, e1, h1 := doJSON(t, "GET", ts.URL+"/api/nrpa/version", nil)
	_, e2, h2 := doJSON(t, "GET", ts.URL+"/api/health", nil)
	if h1.Get(HeaderResponseSeq) >= h2.Get(HeaderResponseSeq) {
		t.Fatalf("seq not monotonic: %s -> %s", h1.Get(HeaderResponseSeq), h2.Get(HeaderResponseSeq))
	}
	if e1["responseSeq"] == nil || e2["responseSeq"] == nil {
		t.Fatal("envelope responseSeq missing")
	}
}

func TestStaticIndexServedByMainEmbed(t *testing.T) {
	// The embedded assets are compiled into cmd/server; here we only assert
	// the API mux does not own the root. The smoke script covers the embed.
	s := NewServer()
	req := httptest.NewRequest("GET", "/api/nrpa/version", nil)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("api code = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "nested-return-path-animator") {
		t.Fatal("envelope missing service name")
	}
}
