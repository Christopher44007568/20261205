package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func newTestServer() *Server {
	store := NewStore()
	store.seed() // v1, v2
	return NewServer(store)
}

func do(t *testing.T, srv *Server, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec
}

func TestGetActionsByVersion(t *testing.T) {
	srv := newTestServer()

	rec := do(t, srv, "GET", "/api/orchestrator/actions?version=v1", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("v1 status = %d", rec.Code)
	}
	var v1 ActionSet
	_ = json.NewDecoder(rec.Body).Decode(&v1)
	if v1.Version != "v1" || len(v1.Steps) != 3 {
		t.Fatalf("v1 = %+v", v1)
	}
	if rec.Header().Get("X-Action-Version") != "v1" {
		t.Fatalf("missing version header")
	}

	rec = do(t, srv, "GET", "/api/orchestrator/actions", nil)
	var cur ActionSet
	_ = json.NewDecoder(rec.Body).Decode(&cur)
	if cur.Version != "v2" {
		t.Fatalf("current = %s", cur.Version)
	}

	rec = do(t, srv, "GET", "/api/orchestrator/actions?version=v99", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown version status = %d", rec.Code)
	}
}

func TestSyncConcurrentConflictNotSilentlyResolved(t *testing.T) {
	srv := newTestServer()
	base, _ := srv.store.Get("v2")

	// 另一个视图先把服务端推进到 v3。
	other := *base
	other.Steps = append(other.Steps, Step{ID: "x1", Type: StepFocus, Selector: "#other"})
	rec := do(t, srv, "POST", "/api/orchestrator/sync", SyncRequest{BaseVersion: "v2", View: other})
	if rec.Code != http.StatusOK {
		t.Fatalf("first sync status = %d", rec.Code)
	}

	// 本视图同样基于 v2 做了不同修改，必须冲突而不是悄悄选一个。
	mine := *base
	mine.Steps = append(mine.Steps, Step{ID: "y1", Type: StepInput, Selector: "#mine", Value: "v"})
	rec = do(t, srv, "POST", "/api/orchestrator/sync", SyncRequest{BaseVersion: "v2", View: mine})
	if rec.Code != http.StatusConflict {
		t.Fatalf("conflict status = %d", rec.Code)
	}
	var resp SyncResponse
	_ = json.NewDecoder(rec.Body).Decode(&resp)
	if resp.Status != "conflict" || resp.ServerVersion != "v3" || resp.ServerView == nil {
		t.Fatalf("conflict resp = %+v", resp)
	}
	if got := srv.store.Current(); got != "v3" {
		t.Fatalf("conflict must not advance version, got %s", got)
	}
}

func TestSyncNoopWhenUnchanged(t *testing.T) {
	srv := newTestServer()
	base, _ := srv.store.Get("v2")
	rec := do(t, srv, "POST", "/api/orchestrator/sync", SyncRequest{BaseVersion: "v2", View: *base})
	var resp SyncResponse
	_ = json.NewDecoder(rec.Body).Decode(&resp)
	if resp.Status != "noop" || srv.store.Current() != "v2" {
		t.Fatalf("resp = %+v current = %s", resp, srv.store.Current())
	}
}

func TestImportCheckpointConflictThenForce(t *testing.T) {
	srv := newTestServer()
	old, _ := srv.store.Get("v1") // 旧数据，检查点与当前 v2 不同

	rec := do(t, srv, "POST", "/api/orchestrator/import", old)
	if rec.Code != http.StatusConflict {
		t.Fatalf("stale import status = %d", rec.Code)
	}
	var resp ImportResponse
	_ = json.NewDecoder(rec.Body).Decode(&resp)
	if resp.Status != "checkpoint_conflict" || resp.CurrentVersion != "v2" {
		t.Fatalf("resp = %+v", resp)
	}
	if srv.store.Current() != "v2" {
		t.Fatalf("conflict import must not write")
	}

	rec = do(t, srv, "POST", "/api/orchestrator/import?force=true", old)
	if rec.Code != http.StatusOK {
		t.Fatalf("forced import status = %d", rec.Code)
	}
	_ = json.NewDecoder(rec.Body).Decode(&resp)
	if resp.Status != "imported" || resp.Version != "v3" {
		t.Fatalf("forced resp = %+v", resp)
	}
}
