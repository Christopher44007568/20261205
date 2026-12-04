package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"localnumber/internal/number"
)

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	mux := http.NewServeMux()
	NewService().Routes(mux)
	return mux
}

func postJSON(t *testing.T, handler http.Handler, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestV1ParseEnvelope(t *testing.T) {
	handler := newTestServer(t)
	rec := postJSON(t, handler, "/api/v1/parse", map[string]string{
		"input":  "1,234,567.89",
		"locale": "en-US",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var resp parseV1Response
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.APIVersion != "v1" || !resp.OK {
		t.Fatalf("unexpected envelope: %+v", resp)
	}
	if resp.Internal.String() != "1234567.89" || resp.Formatted != "1,234,567.89" {
		t.Fatalf("parse values wrong: %+v", resp)
	}
	if resp.ElapsedMS < 0 {
		t.Fatal("response time missing")
	}
}

func TestV2ParseIncludesEvidenceAndCandidates(t *testing.T) {
	handler := newTestServer(t)
	rec := postJSON(t, handler, "/api/v2/parse", map[string]string{
		"input":  "12.5%",
		"locale": "en-US",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var resp parseV2Response
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.APIVersion != "v2" || !resp.IsPercent {
		t.Fatalf("v2 envelope wrong: %+v", resp)
	}
	if resp.Internal.String() != "0.125" {
		t.Fatalf("percent internal value = %s", resp.Internal.String())
	}
	if len(resp.Tokens) == 0 {
		t.Fatal("evidence tokens missing in v2")
	}
	if len(resp.Steps) == 0 {
		t.Fatal("explanation steps missing in v2")
	}
	if len(resp.Candidates) != len(number.LocaleIDs()) {
		t.Fatalf("candidate count = %d, want %d", len(resp.Candidates), len(number.LocaleIDs()))
	}
}

func TestParseErrorStatusCodeAndCode(t *testing.T) {
	handler := newTestServer(t)
	rec := postJSON(t, handler, "/api/v2/parse", map[string]string{
		"input":  "1.2.3",
		"locale": "en-US",
	})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", rec.Code)
	}
	var envelope apiError
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Code != string(number.ErrMultipleDecimal) {
		t.Fatalf("code = %s, want %s", envelope.Code, number.ErrMultipleDecimal)
	}
}

func TestEmptyIsReportedNotZero(t *testing.T) {
	handler := newTestServer(t)
	rec := postJSON(t, handler, "/api/v1/parse", map[string]string{
		"input":  "",
		"locale": "en-US",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("empty should still return 200 envelope, got %d", rec.Code)
	}
	var resp parseV1Response
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.OK || !resp.Empty {
		t.Fatalf("empty input must be flagged distinctly: %+v", resp)
	}
	if resp.Error == nil || resp.Error.Code != number.ErrEmpty {
		t.Fatalf("expected structured ErrEmpty, got %+v", resp.Error)
	}
}
