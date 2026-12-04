package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"l10ncheck/internal/locale"
)

func newTestServer(t *testing.T) (http.Handler, *AuditLog, *DraftStore) {
	t.Helper()
	h, audit, drafts := New(Config{AuditCap: 32})
	return h, audit, drafts
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any) (int, map[string]any) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("response not JSON: %v body=%s", err, rec.Body.String())
		}
	}
	return rec.Code, out
}

func TestCompareEndpointIsolatesBrokenPackage(t *testing.T) {
	h, _, _ := newTestServer(t)
	req := locale.CompareRequest{
		BaseName: "en",
		Base: locale.PackageInput{
			Name: "en.json", Content: `{"a": "Hello {name}", "b": "World"}`,
		},
		Packages: []locale.PackageInput{
			{Name: "broken.json", Content: `{oops`},
			{Name: "ok.json", Language: "en", Content: `{"a": "Hola {name}"}`},
		},
	}
	status, out := doJSON(t, h, http.MethodPost, "/api/validate", req)
	if status != http.StatusOK {
		t.Fatalf("want 200 with structured report, got %d", status)
	}
	pkgs := out["packages"].([]any)
	if len(pkgs) != 2 {
		t.Fatalf("want 2 package reports, got %d", len(pkgs))
	}
	first := pkgs[0].(map[string]any)
	if first["parseError"] == nil {
		t.Fatal("broken package must report parseError, not be silently dropped")
	}
	second := pkgs[1].(map[string]any)
	if second["parseError"] != nil {
		t.Fatal("valid package must still be parsed and compared")
	}
	summary := out["summary"].(map[string]any)
	if summary["parseFailed"].(float64) != 1 {
		t.Fatalf("want parseFailed=1, got %v", summary["parseFailed"])
	}
}

func TestCompareEndpointRejectsInvalidRequestWithExplicitError(t *testing.T) {
	h, _, _ := newTestServer(t)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/validate", strings.NewReader("{not json"))
	h.ServeHTTP(rec, req)
	if rec.Code == http.StatusOK {
		t.Fatal("malformed request must not return success")
	}
	var errBody ErrorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil {
		t.Fatalf("error body not JSON: %v", err)
	}
	if errBody.OK || errBody.Code == "" {
		t.Fatalf("failure must be explicit, got %+v", errBody)
	}
}

func TestRecheckEndpointOnlyRecomputesOnePackage(t *testing.T) {
	h, _, _ := newTestServer(t)
	body := RecheckRequest{
		BaseName: "en",
		Base:     locale.PackageInput{Name: "en.json", Content: `{"a": "Hi {name}"}`},
		Package:  locale.PackageInput{Name: "fr.json", Language: "fr", Content: `{broken`},
	}
	status, out := doJSON(t, h, http.MethodPost, "/api/recheck", body)
	if status != http.StatusOK || out["parseError"] == nil {
		t.Fatalf("broken package recheck must surface parseError, status=%d", status)
	}

	body.Package.Content = `{"a": "Salut {name}"}`
	status, out = doJSON(t, h, http.MethodPost, "/api/recheck", body)
	if status != http.StatusOK {
		t.Fatalf("fixed recheck status = %d", status)
	}
	if out["parseError"] != nil {
		t.Fatal("fixed package must parse cleanly")
	}
	summary := out["summary"].(map[string]any)
	if summary["hasAnyIssue"].(bool) {
		t.Fatalf("identical translation must be clean, got %v", summary)
	}
}

func TestAuditAndDraftAreStrictlySeparated(t *testing.T) {
	h, audit, drafts := newTestServer(t)

	// 校验请求被审计记录，但不得创建或修改任何草稿。
	req := locale.CompareRequest{
		BaseName: "en",
		Base:     locale.PackageInput{Name: "en.json", Content: `{"a": "x"}`},
		Packages: []locale.PackageInput{{Name: "zh.json", Content: `{"a": "y"}`}},
	}
	doJSON(t, h, http.MethodPost, "/api/validate", req)
	if _, err := drafts.Get(); err != ErrDraftNotFound {
		t.Fatalf("validate must not touch drafts, got err=%v", err)
	}
	if len(audit.Entries()) != 1 {
		t.Fatalf("validate request must be audited, entries=%d", len(audit.Entries()))
	}

	// 显式保存草稿后，审计记录数量不应变化（草稿存储不写审计）。
	draftBody := DraftData{BaseName: "en", Base: `{"a":"x"}`}
	status, _ := doJSON(t, h, http.MethodPut, "/api/drafts", draftBody)
	if status != http.StatusOK {
		t.Fatalf("draft save status = %d", status)
	}
	if len(audit.Entries()) != 2 {
		t.Fatalf("draft save is also an HTTP request and should be audited once, entries=%d",
			len(audit.Entries()))
	}
	saved, err := drafts.Get()
	if err != nil || saved.Data.Base != `{"a":"x"}` {
		t.Fatalf("draft not persisted: %+v err=%v", saved, err)
	}

	// 再次校验：草稿内容必须保持不变。
	doJSON(t, h, http.MethodPost, "/api/validate", req)
	saved, _ = drafts.Get()
	if saved.Data.Base != `{"a":"x"}` {
		t.Fatal("validate must never overwrite an existing draft")
	}
}
