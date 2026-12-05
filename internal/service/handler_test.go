package service

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"treetable/internal/treetbl"
)

func newTestServer() (*httptest.Server, *treetbl.Store) {
	store := treetbl.NewStore([]treetbl.Node{
		{ID: "r", Name: "root"},
		{ID: "a", ParentID: "r", Name: "alpha"},
		{ID: "a1", ParentID: "a", Name: "alpha-one"},
		{ID: "b", ParentID: "r", Name: "beta"},
	})
	mux := http.NewServeMux()
	New(store, mux)
	return httptest.NewServer(mux), store
}

func call(t *testing.T, srv *httptest.Server, method, path, body string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(method, srv.URL+path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Request-Id", "req-"+path)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		out = map[string]any{}
	}
	return resp.StatusCode, out
}

func TestAuditRecordsCallOrderIncludingFailures(t *testing.T) {
	srv, store := newTestServer()
	defer srv.Close()

	call(t, srv, "POST", "/api/toggle", `{"id":"a"}`)
	call(t, srv, "POST", "/api/filter", `{"filter":"alpha"}`)
	call(t, srv, "POST", "/api/toggle", `{"id":"missing"}`) // failure, still audited
	call(t, srv, "POST", "/api/navigate", `{"key":"ArrowDown"}`)

	entries := store.Audit()
	if len(entries) != 4 {
		t.Fatalf("audit entries = %d, want 4", len(entries))
	}
	wantActions := []string{"toggle", "filter", "toggle", "navigate"}
	wantOK := []bool{true, true, false, true}
	for i, entry := range entries {
		if entry.Seq != i+1 {
			t.Fatalf("entry %d seq = %d, want %d", i, entry.Seq, i+1)
		}
		if entry.Action != wantActions[i] || entry.OK != wantOK[i] {
			t.Fatalf("entry %d = %+v, want action %s ok %v", i, entry, wantActions[i], wantOK[i])
		}
	}

	// The HTTP view must return the same order for independent verification.
	status, out := call(t, srv, "GET", "/api/audit", "")
	if status != http.StatusOK {
		t.Fatalf("audit status = %d", status)
	}
	raw := out["entries"].([]any)
	if len(raw) != 4 {
		t.Fatalf("http audit count = %d, want 4", len(raw))
	}
}

func TestBatchAndUndoOverHTTP(t *testing.T) {
	srv, store := newTestServer()
	defer srv.Close()

	status, _ := call(t, srv, "POST", "/api/batch", `{"batchId":"b1","ids":["a","b"],"target":true}`)
	if status != http.StatusOK {
		t.Fatalf("batch status = %d", status)
	}
	if !store.Selection.IsChecked(store.Tree, "a1") {
		t.Fatal("batch selection should cascade")
	}
	status, _ = call(t, srv, "POST", "/api/batch/undo", `{"batchId":"b1"}`)
	if status != http.StatusOK {
		t.Fatalf("undo status = %d", status)
	}
	if store.Selection.IsChecked(store.Tree, "a1") {
		t.Fatal("undo should restore the original empty collection")
	}
}

func TestStageCommitConflictOverHTTP(t *testing.T) {
	srv, store := newTestServer()
	defer srv.Close()

	status, _ := call(t, srv, "POST", "/api/stage",
		`{"changes":[{"kind":"add","node":{"id":"new","parentId":"r","name":"New"}}]}`)
	if status != http.StatusOK {
		t.Fatalf("stage status = %d", status)
	}

	// Concurrent modification before commit.
	call(t, srv, "POST", "/api/nodes", `{"id":"other","parentId":"r","name":"Other"}`)
	status, out := call(t, srv, "POST", "/api/stage/commit", `{}`)
	if status != http.StatusConflict {
		t.Fatalf("commit status = %d, want 409", status)
	}
	if out["error"] != treetbl.ErrStaleVersion.Error() {
		t.Fatalf("error = %v, want stale version message", out["error"])
	}
	if store.Tree.Has("new") {
		t.Fatal("conflicted commit must not apply staged data")
	}

	status, _ = call(t, srv, "DELETE", "/api/stage", `{}`)
	if status != http.StatusOK || store.Stage != nil {
		t.Fatal("discard should clear the local stage")
	}
}

func TestFilterFocusOverHTTP(t *testing.T) {
	srv, _ := newTestServer()
	defer srv.Close()

	call(t, srv, "POST", "/api/expand", `{"id":"r"}`)
	call(t, srv, "POST", "/api/filter", `{"filter":"one"}`)
	status, out := call(t, srv, "GET", "/api/state", "")
	if status != http.StatusOK {
		t.Fatalf("state status = %d", status)
	}
	if out["focus"] != "r" {
		t.Fatalf("focus = %v, want first visible row r (old focus path stays visible)", out["focus"])
	}
}
