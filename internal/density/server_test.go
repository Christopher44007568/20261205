package density

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func newTestServer(t *testing.T) (*Server, http.Handler) {
	t.Helper()
	r := newTestRegulator(t)
	s := NewServer(r)
	return s, s.Handler()
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		buf.Write(raw)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var decoded map[string]any
	if rec.Body.Len() > 0 {
		_ = json.Unmarshal(rec.Body.Bytes(), &decoded)
	}
	return rec.Code, decoded
}

func TestHTTPStateContract(t *testing.T) {
	_, h := newTestServer(t)
	code, d := doJSON(t, h, http.MethodGet, "/api/density/state", nil)
	if code != http.StatusOK {
		t.Fatalf("status %d", code)
	}
	if d["ok"] != true || d["app"] != "density-console" {
		t.Fatalf("missing conventional envelope: %+v", d)
	}
	if d["active"] != "standard" || d["revision"].(float64) != 0 {
		t.Fatalf("state fields wrong: active=%v revision=%v", d["active"], d["revision"])
	}
	presets, ok := d["presets"].(map[string]any)
	if !ok || len(presets) != 3 {
		t.Fatalf("presets catalog missing: %+v", d["presets"])
	}
	std := presets["standard"].(map[string]any)
	tokens := std["tokens"].(map[string]any)
	if tokens["rowHeight"].(float64) != 48 || tokens["hitTarget"].(float64) != 44 {
		t.Fatalf("standard tokens wrong: %+v", tokens)
	}
	deps := d["dependencies"].(map[string]any)
	if deps["preset-catalog"] != true || deps["custom-store"] != true {
		t.Fatalf("default deps wrong: %+v", deps)
	}
}

func TestHTTPSubmitApplyAndQueueRetryContract(t *testing.T) {
	s, h := newTestServer(t)

	code, d := doJSON(t, h, http.MethodPost, "/api/density/changes",
		map[string]any{"kind": "preset", "preset": "compact"})
	if code != http.StatusOK {
		t.Fatalf("apply status %d body %v", code, d)
	}
	if d["status"] != "applied" || d["queued"] != false {
		t.Fatalf("apply response wrong: %+v", d)
	}
	changeID, _ := d["changeId"].(string)
	if changeID == "" || d["revision"].(float64) != 1 {
		t.Fatalf("changeId/revision missing: %+v", d)
	}

	// Missing dependency -> 202 + pending queue contract.
	if code, _ := doJSON(t, h, http.MethodPost, "/api/density/dependencies",
		map[string]any{"name": "custom-store", "ready": false}); code != http.StatusOK {
		t.Fatalf("dep set status %d", code)
	}
	code, d = doJSON(t, h, http.MethodPost, "/api/density/changes", map[string]any{
		"kind":   "custom",
		"tokens": map[string]any{"rowHeight": 42, "spacing": 10, "iconSize": 17, "fontSize": 13.5},
	})
	if code != http.StatusAccepted {
		t.Fatalf("queued submit expected 202, got %d body %v", code, d)
	}
	if d["status"] != "pending" || d["queued"] != true || d["retryable"] != true {
		t.Fatalf("pending contract wrong: %+v", d)
	}
	queueID, _ := d["queueId"].(string)
	if queueID == "" || queueID != d["changeId"] {
		t.Fatalf("queueId should alias changeId: %+v", d)
	}
	ch := d["change"].(map[string]any)
	if qs, _ := ch["queueState"].(string); qs != "queued" {
		t.Fatalf("queueState alias missing: %+v", ch)
	}
	missing := ch["missingDeps"].([]any)
	if len(missing) != 1 || missing[0] != "custom-store" {
		t.Fatalf("missingDeps wrong: %+v", missing)
	}

	// Recover old revision while the newer entry is pending -> 409 block.
	code, rd := doJSON(t, h, http.MethodPost, "/api/density/recover",
		map[string]any{"restoreRevision": 1})
	if code != http.StatusConflict {
		t.Fatalf("blocked recover expected 409, got %d", code)
	}
	if rd["code"] != "newer_changes_unprocessed" || rd["blocked"] != true {
		t.Fatalf("recover block contract wrong: %+v", rd)
	}
	blockedBy := rd["blockedBy"].([]any)
	if len(blockedBy) != 1 || blockedBy[0] != queueID {
		t.Fatalf("blockedBy should name queue entry: %+v", blockedBy)
	}

	// Dependency recovers; local retry endpoint applies the queued change.
	if code, _ := doJSON(t, h, http.MethodPost, "/api/density/dependencies",
		map[string]any{"name": "custom-store", "ready": true}); code != http.StatusOK {
		t.Fatalf("dep restore status %d", code)
	}
	code, d = doJSON(t, h, http.MethodPost, "/api/density/queue/"+queueID+"/retry", nil)
	if code != http.StatusOK || d["status"] != "applied" {
		t.Fatalf("retry expected applied 200, got %d %+v", code, d)
	}

	// Reset custom source over HTTP clears only custom.
	code, d = doJSON(t, h, http.MethodPost, "/api/density/reset", map[string]any{"source": "custom"})
	if code != http.StatusOK || d["status"] != "applied" {
		t.Fatalf("reset custom failed: %d %+v", code, d)
	}
	state := d["state"].(map[string]any)
	if _, exists := state["custom"]; exists {
		t.Fatalf("custom should be omitted after reset: %+v", state)
	}

	// Invalid size -> 400 conventional error.
	code, ed := doJSON(t, h, http.MethodPost, "/api/density/changes", map[string]any{
		"kind":   "custom",
		"tokens": map[string]any{"rowHeight": 1, "spacing": 10, "iconSize": 17, "fontSize": 13.5},
	})
	if code != http.StatusBadRequest || ed["code"] != "invalid_custom_size" || ed["ok"] != false {
		t.Fatalf("invalid size contract wrong: %d %+v", code, ed)
	}

	// Stale base revision -> 409 conflict with current revision.
	code, cd := doJSON(t, h, http.MethodPost, "/api/density/changes", map[string]any{
		"kind": "preset", "preset": "relaxed", "baseRevision": 999,
	})
	if code != http.StatusConflict || cd["code"] != "revision_conflict" || cd["currentRevision"].(float64) != 3 {
		t.Fatalf("conflict contract wrong: %d %+v", code, cd)
	}

	// Queue endpoint reflects empty queue.
	code, qd := doJSON(t, h, http.MethodGet, "/api/density/queue", nil)
	if code != http.StatusOK || qd["count"].(float64) != 0 {
		t.Fatalf("queue should be empty: %d %+v", code, qd)
	}
	_ = s
}

func TestHTTPDrainEndpoint(t *testing.T) {
	_, h := newTestServer(t)
	if _, d := doJSON(t, h, http.MethodPost, "/api/density/dependencies",
		map[string]any{"dependencies": map[string]bool{"custom-store": false}}); d["ok"] != true {
		t.Fatalf("bulk dep set failed: %+v", d)
	}
	code, _ := doJSON(t, h, http.MethodPost, "/api/density/changes", map[string]any{
		"kind":   "custom",
		"tokens": map[string]any{"rowHeight": 40, "spacing": 8, "iconSize": 16, "fontSize": 13},
	})
	if code != http.StatusAccepted {
		t.Fatalf("expected queued: %d", code)
	}
	if _, d := doJSON(t, h, http.MethodPost, "/api/density/dependencies",
		map[string]any{"dependencies": map[string]bool{"custom-store": true}}); d["ok"] != true {
		t.Fatalf("dep restore failed")
	}
	code, rd := doJSON(t, h, http.MethodPost, "/api/density/queue/drain", nil)
	if code != http.StatusOK || rd["appliedCount"].(float64) != 1 || rd["pendingCount"].(float64) != 0 {
		t.Fatalf("drain contract wrong: %d %+v", code, rd)
	}
}

func TestHTTPUnknownRouteAndMethod(t *testing.T) {
	_, h := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/api/density/nope", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown route status = %d", rec.Code)
	}
}
