package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"localdaterange/internal/daterange"
	"localdaterange/internal/store"
)

func newTestServer() http.Handler {
	return (&Handler{Store: store.New()}).Routes()
}

func do(t *testing.T, h http.Handler, method, path, owner string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if owner != "" {
		req.Header.Set("X-User-Id", owner)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestQuerySuccessAndFailureEnvelope(t *testing.T) {
	h := newTestServer()

	ok := do(t, h, "POST", "/api/daterange/query", "u1", daterange.Request{
		StartDate: "2026-03-10", EndDate: "2026-03-12",
		Timezone: "Asia/Shanghai", Locale: "zh-CN",
	})
	if ok.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", ok.Code, ok.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(ok.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	boundary := resp["boundary"].(map[string]any)
	if boundary["startUtc"] != "2026-03-09T16:00:00Z" {
		t.Fatalf("unexpected boundary: %v", boundary)
	}

	bad := do(t, h, "POST", "/api/daterange/query", "u1", daterange.Request{
		StartDate: "2026-03-12", EndDate: "2026-03-10",
		Timezone: "Asia/Shanghai",
	})
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", bad.Code)
	}
	var verr daterange.ValidationError
	if err := json.Unmarshal(bad.Body.Bytes(), &verr); err != nil {
		t.Fatal(err)
	}
	if verr.Code != "VALIDATION_FAILED" || len(verr.Fields) == 0 {
		t.Fatalf("unexpected failure body: %s", bad.Body.String())
	}
}

func TestHistoryIsScopedByOwner(t *testing.T) {
	h := newTestServer()
	do(t, h, "POST", "/api/daterange/query", "u1", daterange.Request{
		StartDate: "2026-03-10", EndDate: "2026-03-10", Timezone: "UTC",
	})
	do(t, h, "POST", "/api/daterange/query", "u2", daterange.Request{
		StartDate: "2026-04-01", EndDate: "2026-04-02", Timezone: "UTC",
	})

	rec := do(t, h, "GET", "/api/daterange/history", "u1", nil)
	var page struct {
		Records []store.Record `json:"records"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Records) != 1 || page.Records[0].OwnerID != "u1" {
		t.Fatalf("history leaked across owners: %+v", page.Records)
	}
}

func TestLegacyImportChecksOwnership(t *testing.T) {
	h := newTestServer()
	op := store.LegacyOperation{
		SchemaVersion: 1, OwnerID: "u1",
		StartDate: "2026-03-10", EndDate: "2026-03-12",
		Timezone: "Asia/Shanghai", Locale: "zh-CN",
	}

	denied := do(t, h, "POST", "/api/daterange/import", "u2", op)
	if denied.Code != http.StatusForbidden {
		t.Fatalf("cross-owner import status = %d, want 403", denied.Code)
	}

	allowed := do(t, h, "POST", "/api/daterange/import", "u1", op)
	if allowed.Code != http.StatusOK {
		t.Fatalf("owner import status = %d, body = %s", allowed.Code, allowed.Body.String())
	}
	var resp struct {
		Restored bool        `json:"restored"`
		Draft    store.Draft `json:"draft"`
	}
	if err := json.Unmarshal(allowed.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.Restored || resp.Draft.StartDate != "2026-03-10" {
		t.Fatalf("import did not restore draft: %+v", resp)
	}

	// The restored draft must be readable by its owner only.
	got := do(t, h, "GET", "/api/daterange/drafts/"+resp.Draft.ID, "u1", nil)
	if got.Code != http.StatusOK {
		t.Fatalf("owner draft read = %d", got.Code)
	}
	stolen := do(t, h, "GET", "/api/daterange/drafts/"+resp.Draft.ID, "u2", nil)
	if stolen.Code != http.StatusForbidden {
		t.Fatalf("cross-owner draft read = %d, want 403", stolen.Code)
	}
}

func TestMissingOwnerRejected(t *testing.T) {
	h := newTestServer()
	rec := do(t, h, "GET", "/api/daterange/history", "", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}
