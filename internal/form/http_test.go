package form

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func newTestApp(t *testing.T, policy StaleCallbackPolicy) (*App, http.Handler) {
	t.Helper()
	store, err := NewStore(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range DemoForms() {
		if err := store.SaveForm(d); err != nil {
			t.Fatal(err)
		}
	}
	app := NewApp(store, policy)
	handler, err := app.Handler(NewOrderedRunner(app))
	if err != nil {
		t.Fatal(err)
	}
	return app, handler
}

func do(t *testing.T, h http.Handler, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	if rec.Body.Len() > 0 {
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
	}
	return rec.Code, out
}

func TestOrderedTestRunPreservesOrderAndTiming(t *testing.T) {
	_, h := newTestApp(t, PolicyAudit)
	reqs := []TestRequest{
		{Seq: 1, Action: "open", FormID: "demo-healthy"},
		{Seq: 2, Action: "edit", FormID: "demo-healthy", FieldID: "attend", Value: true, DelayMS: 5},
		{Seq: 3, Action: "view", FormID: "demo-healthy"},
		{Seq: 4, Action: "close", FormID: "demo-healthy"},
	}
	status, out := do(t, h, "POST", "/api/test-runs", reqs)
	if status != 200 {
		t.Fatalf("status=%d body=%v", status, out)
	}
	run := decodeRun(t, out)
	if len(run.Responses) != 4 {
		t.Fatalf("expected 4 responses, got %d", len(run.Responses))
	}
	for i, resp := range run.Responses {
		if resp.Seq != i+1 {
			t.Fatalf("response order broken at %d: seq=%d", i, resp.Seq)
		}
		if resp.ReceivedAt == "" || resp.StartedAt == "" {
			t.Fatal("timestamps must be preserved")
		}
		if resp.Status != 200 {
			t.Fatalf("seq %d failed: %+v", resp.Seq, resp)
		}
	}
	slow := run.Responses[1]
	if slow.ElapsedMS < 4 {
		t.Fatalf("delay not reflected in elapsedMs: %d", slow.ElapsedMS)
	}
}

func TestStaleCallbackAfterReentry(t *testing.T) {
	app, h := newTestApp(t, PolicyAudit)
	openResp, _ := do(t, h, "POST", "/api/sessions/demo-healthy/open", nil)
	if openResp != 200 {
		t.Fatal("open failed")
	}
	sess, err := app.Sessions.Get("demo-healthy")
	if err != nil {
		t.Fatal(err)
	}
	epoch := sess.Epoch()

	// Close and re-enter: persisted state reloads under a new epoch.
	if code, _ := do(t, h, "POST", "/api/sessions/demo-healthy/close", nil); code != 200 {
		t.Fatal("close failed")
	}
	if code, _ := do(t, h, "POST", "/api/sessions/demo-healthy/open", nil); code != 200 {
		t.Fatal("reopen failed")
	}
	sess2, _ := app.Sessions.Get("demo-healthy")
	if sess2.Epoch() != epoch+1 {
		t.Fatalf("expected epoch %d, got %d", epoch+1, sess2.Epoch())
	}

	code, out := do(t, h, "POST", "/api/sessions/demo-healthy/callbacks", map[string]any{
		"callbackId": "cb-1", "epoch": epoch, "payload": "late",
	})
	if code != 200 {
		t.Fatalf("callback status %d", code)
	}
	if out["stale"] != true || out["applied"] != false {
		t.Fatalf("expired callback must be dropped, got %v", out)
	}
	code, auditOut := do(t, h, "GET", "/api/sessions/demo-healthy/audits", nil)
	if code != 200 {
		t.Fatal("audits failed")
	}
	audits, _ := auditOut["audits"].([]any)
	if len(audits) != 1 {
		t.Fatalf("expected one audit trail entry, got %v", auditOut)
	}

	// A current-epoch callback is applied.
	code, out = do(t, h, "POST", "/api/sessions/demo-healthy/callbacks", map[string]any{
		"callbackId": "cb-2", "epoch": sess2.Epoch(),
	})
	if out["stale"] != false {
		t.Fatalf("live callback must apply: %v", out)
	}
}

func TestDiscardPolicyLeavesNoTrail(t *testing.T) {
	app, h := newTestApp(t, PolicyDiscard)
	_, _ = do(t, h, "POST", "/api/sessions/demo-healthy/open", nil)
	sess, _ := app.Sessions.Get("demo-healthy")
	epoch := sess.Epoch()
	_, _ = do(t, h, "POST", "/api/sessions/demo-healthy/close", nil)
	_, _ = do(t, h, "POST", "/api/sessions/demo-healthy/open", nil)
	_, out := do(t, h, "POST", "/api/sessions/demo-healthy/callbacks", map[string]any{
		"callbackId": "cb-x", "epoch": epoch,
	})
	if out["stale"] != true {
		t.Fatal("expected stale callback")
	}
	audits := app.Sessions.Audits("demo-healthy")
	if len(audits) != 0 {
		t.Fatalf("discard policy must leave no trail, got %v", audits)
	}
}

func TestDeletedSourceObjectStaysDeleted(t *testing.T) {
	app, h := newTestApp(t, PolicyAudit)
	code, out := do(t, h, "DELETE", "/api/forms/demo-cycle", map[string]any{"reason": "obsolete"})
	if code != 200 || out["deleted"] != true {
		t.Fatalf("delete failed: %d %v", code, out)
	}
	// The user-visible read must reflect the saved deletion result.
	if code, _ := do(t, h, "GET", "/api/forms/demo-cycle", nil); code != 404 {
		t.Fatalf("deleted form must read as 404, got %d", code)
	}
	code, out = do(t, h, "GET", "/api/tombstones", nil)
	stones, _ := out["tombstones"].([]any)
	if code != 200 || len(stones) != 1 {
		t.Fatalf("tombstone missing: %v", out)
	}
	// Re-saving the same id is refused, including on a fresh store handle.
	if err := app.Store.SaveForm(demoCycle()); err == nil {
		t.Fatal("deleted source object must not be resurrected")
	}
}

func TestReopenShowsPersistedValuesAndHistory(t *testing.T) {
	_, h := newTestApp(t, PolicyAudit)
	_, _ = do(t, h, "POST", "/api/sessions/demo-healthy/open", nil)
	_, _ = do(t, h, "POST", "/api/sessions/demo-healthy/fields/name/value", map[string]any{"value": "Dana"})
	_, _ = do(t, h, "POST", "/api/sessions/demo-healthy/fields/name/restore", nil)
	_, _ = do(t, h, "POST", "/api/sessions/demo-healthy/close", nil)
	_, out := do(t, h, "POST", "/api/sessions/demo-healthy/open", nil)
	view, _ := out["view"].(map[string]any)
	history, _ := view["history"].([]any)
	if len(history) != 2 {
		t.Fatalf("change path must survive close/reopen, got %v", history)
	}
	if view["focusFieldId"] != "name" {
		t.Fatalf("focus position must survive, got %v", view["focusFieldId"])
	}
}

func decodeRun(t *testing.T, out map[string]any) *TestRun {
	t.Helper()
	data, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	var run TestRun
	if err := json.Unmarshal(data, &run); err != nil {
		t.Fatal(err)
	}
	return &run
}
