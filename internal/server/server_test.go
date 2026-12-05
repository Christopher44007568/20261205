package server

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"zomaudit/internal/store"
)

func newTestServer(t *testing.T) (*Server, string, *store.Store) {
	t.Helper()
	dir := t.TempDir()
	pageHTML := "<html><head><title>卡片页</title></head><body>cards</body></html>"
	if err := os.WriteFile(filepath.Join(dir, "cards.html"), []byte(pageHTML), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	webFS := fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte("<html></html>")},
	}
	srv, err := New(st, dir, webFS)
	if err != nil {
		t.Fatal(err)
	}
	return srv, dir, st
}

func do(t *testing.T, h http.Handler, method, target string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, target, reader)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return out
}

func TestScanPagesAndVersionedConfig(t *testing.T) {
	srv, _, _ := newTestServer(t)
	rec := do(t, srv.Handler(), http.MethodGet, "/api/v1/pages", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("pages status=%d body=%s", rec.Code, rec.Body.String())
	}
	pages := decode[[]*store.PageRecord](t, rec)
	if len(pages) != 1 || pages[0].ID != "cards" || pages[0].Title != "卡片页" {
		t.Fatalf("unexpected pages: %+v", pages)
	}

	cfgRec := do(t, srv.Handler(), http.MethodGet, "/api/v1/config", nil)
	cfg := decode[map[string]any](t, cfgRec)
	if cfg["engineVersion"] != EngineVersion {
		t.Fatalf("engine version mismatch: %v", cfg["engineVersion"])
	}
	zooms := cfg["zooms"].([]any)
	if len(zooms) != 3 {
		t.Fatalf("expected 3 zoom levels, got %v", zooms)
	}
}

func TestAuditGetReturnsConflictWhenStale(t *testing.T) {
	srv, _, st := newTestServer(t)
	page := st.ListPages()[0]

	miss := do(t, srv.Handler(), http.MethodGet,
		"/api/v1/audits?pageId=cards&pageVersion="+page.Version+
			"&viewportId=narrow&zoom=1.5&engineVersion="+EngineVersion, nil)
	if miss.Code != http.StatusConflict {
		t.Fatalf("expected 409 for missing combo, got %d", miss.Code)
	}

	combo := &store.ComboResult{
		PageID: "cards", ViewportID: "narrow", Zoom: 1.5,
		Viewport: store.ViewportSpec{ID: "narrow", Width: 375, Height: 800},
	}
	saved := do(t, srv.Handler(), http.MethodPost, "/api/v1/audits",
		map[string]any{"combo": combo, "findings": []any{}})
	if saved.Code != http.StatusOK {
		t.Fatalf("post audit: %d %s", saved.Code, saved.Body.String())
	}

	hit := do(t, srv.Handler(), http.MethodGet,
		"/api/v1/audits?pageId=cards&pageVersion="+page.Version+
			"&viewportId=narrow&zoom=1.5&engineVersion="+EngineVersion, nil)
	if hit.Code != http.StatusOK {
		t.Fatalf("expected cache hit, got %d %s", hit.Code, hit.Body.String())
	}

	stale := do(t, srv.Handler(), http.MethodGet,
		"/api/v1/audits?pageId=cards&pageVersion=deadbeefdead&viewportId=narrow&zoom=1.5&engineVersion="+EngineVersion, nil)
	if stale.Code != http.StatusConflict {
		t.Fatalf("stale page version must return 409, got %d", stale.Code)
	}

	oldEngine := do(t, srv.Handler(), http.MethodGet,
		"/api/v1/audits?pageId=cards&pageVersion="+page.Version+
			"&viewportId=narrow&zoom=1.5&engineVersion=old-engine", nil)
	if oldEngine.Code != http.StatusConflict {
		t.Fatalf("old engine version must return 409, got %d", oldEngine.Code)
	}
}

func TestPostAuditOverridesClientVersions(t *testing.T) {
	srv, _, st := newTestServer(t)
	page := st.ListPages()[0]
	combo := &store.ComboResult{
		PageID: "cards", PageVersion: "forged", ViewportID: "narrow", Zoom: 2,
		EngineVersion: "forged-engine",
	}
	rec := do(t, srv.Handler(), http.MethodPost, "/api/v1/audits",
		map[string]any{"combo": combo, "findings": []any{
			map[string]any{
				"kind":     "tiny-target",
				"element":  map[string]any{"selector": "button", "tagName": "button"},
				"evidence": map[string]any{"metric": "m", "threshold": "t", "values": map[string]any{}},
				"message":  "x",
				"severity": "medium",
			},
		}})
	if rec.Code != http.StatusOK {
		t.Fatalf("post: %d %s", rec.Code, rec.Body.String())
	}
	findings := st.ListFindings("")
	if len(findings) != 1 {
		t.Fatalf("findings=%d", len(findings))
	}
	if findings[0].PageVersion != page.Version {
		t.Fatalf("server must derive versions, got %+v", findings[0])
	}
}

func TestCleanupProtectsUnresolved(t *testing.T) {
	srv, _, _ := newTestServer(t)
	combo := &store.ComboResult{
		PageID: "cards", ViewportID: "narrow", Zoom: 1.25,
		Viewport: store.ViewportSpec{ID: "narrow"},
	}
	do(t, srv.Handler(), http.MethodPost, "/api/v1/audits",
		map[string]any{"combo": combo, "findings": []any{
			map[string]any{
				"kind": "text-clipped", "severity": "high", "message": "m",
				"element":  map[string]any{"selector": "h2", "tagName": "h2"},
				"evidence": map[string]any{"metric": "m", "threshold": "t", "values": map[string]any{}},
			},
		}})

	blocked := do(t, srv.Handler(), http.MethodPost, "/api/v1/cleanup", nil)
	if blocked.Code != http.StatusConflict {
		t.Fatalf("cleanup must be blocked, got %d", blocked.Code)
	}

	findings := decode[[]*store.Finding](t,
		do(t, srv.Handler(), http.MethodGet, "/api/v1/findings", nil))
	if len(findings) != 1 {
		t.Fatalf("unresolved finding must survive blocked cleanup, got %d", len(findings))
	}

	resolve := do(t, srv.Handler(), http.MethodPut,
		"/api/v1/findings/"+findings[0].ID, map[string]any{"status": "resolved"})
	if resolve.Code != http.StatusOK {
		t.Fatalf("resolve: %d", resolve.Code)
	}
	ok := do(t, srv.Handler(), http.MethodPost, "/api/v1/cleanup", nil)
	if ok.Code != http.StatusOK {
		t.Fatalf("cleanup after resolve: %d %s", ok.Code, ok.Body.String())
	}
}

func TestEditPageBumpsVersionAndServesContent(t *testing.T) {
	srv, dir, st := newTestServer(t)
	before := st.ListPages()[0].Version

	updated := do(t, srv.Handler(), http.MethodPut, "/api/v1/pages/cards",
		map[string]any{"html": "<html><head><title>新标题</title></head><body>v2</body></html>"})
	if updated.Code != http.StatusOK {
		t.Fatalf("edit: %d %s", updated.Code, updated.Body.String())
	}
	after := st.ListPages()[0]
	if after.Version == before {
		t.Fatal("editing content must produce a new version")
	}
	content, err := os.ReadFile(filepath.Join(dir, "cards.html"))
	if err != nil || !strings.Contains(string(content), "v2") {
		t.Fatalf("file not written: %v %s", err, content)
	}

	badID := do(t, srv.Handler(), http.MethodPut, "/api/v1/pages/evil%20name",
		map[string]any{"html": "x"})
	if badID.Code != http.StatusBadRequest {
		t.Fatalf("invalid page id must be rejected, got %d", badID.Code)
	}

	served := httptest.NewRequest(http.MethodGet, "/testpages/cards.html", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, served)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "v2") {
		t.Fatalf("static page serving failed: %d", rec.Code)
	}
}

func TestUnknownFieldsRejected(t *testing.T) {
	srv, _, _ := newTestServer(t)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/findings/f_x",
		strings.NewReader(`{"status":"open","bogus":1}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for unknown field, got %d", rec.Code)
	}
}

var _ fs.FS = fstest.MapFS{}
