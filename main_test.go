package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func do(t *testing.T, h http.HandlerFunc, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	var r *http.Request
	if body != "" {
		r = httptest.NewRequest(method, target, strings.NewReader(body))
	} else {
		r = httptest.NewRequest(method, target, nil)
	}
	w := httptest.NewRecorder()
	h(w, r)
	return w
}

func sampleOf(t *testing.T, s *Server, filter string) sampleResponse {
	t.Helper()
	w := do(t, s.handleSample, http.MethodGet, "/api/coordinator/sample?filter="+filter, "")
	if w.Code != http.StatusOK {
		t.Fatalf("sample status = %d", w.Code)
	}
	var resp sampleResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestConfirmThenFilterKeepsDoneOnlyForConfirmed(t *testing.T) {
	s := newServer()
	w := do(t, s.handleConfirm, http.MethodPost, "/api/coordinator/confirm", `{"id":"item-2"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("confirm status = %d", w.Code)
	}
	resp := sampleOf(t, s, "even")
	if len(resp.Items) != 2 {
		t.Fatalf("even filter items = %d, want 2", len(resp.Items))
	}
	for _, it := range resp.Items {
		want := "pending"
		if it.ID == "item-2" {
			want = "done"
		}
		if it.Status != want {
			t.Errorf("%s status = %q, want %q", it.ID, it.Status, want)
		}
	}
}

func TestBumpResetsRoundAndKeepsDrafts(t *testing.T) {
	s := newServer()
	do(t, s.handleConfirm, http.MethodPost, "/api/coordinator/confirm", `{"id":"item-1"}`)
	w := do(t, s.handleBump, http.MethodPost, "/api/coordinator/bump", "")
	if w.Code != http.StatusOK {
		t.Fatalf("bump status = %d", w.Code)
	}
	resp := sampleOf(t, s, "all")
	if resp.Version != 1 {
		t.Fatalf("version = %d, want 1", resp.Version)
	}
	for _, it := range resp.Items {
		if it.Status != "pending" {
			t.Errorf("after bump %s status = %q, want pending", it.ID, it.Status)
		}
	}
	w = do(t, s.handleDrafts, http.MethodGet, "/api/drafts", "")
	var drafts struct {
		Drafts []string `json:"drafts"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &drafts); err != nil {
		t.Fatal(err)
	}
	if len(drafts.Drafts) != 3 {
		t.Fatalf("drafts = %v, want 3 entries unchanged", drafts.Drafts)
	}
}
