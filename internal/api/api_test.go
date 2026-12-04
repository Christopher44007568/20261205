package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"icuwb/internal/store"
)

func newServer(t *testing.T) http.Handler {
	t.Helper()
	doc, params := store.Seed()
	h := &Handler{Store: store.New(doc), Params: params}
	mux := http.NewServeMux()
	h.Routes(mux)
	return mux
}

func TestGetVersionedDocument(t *testing.T) {
	srv := newServer(t)
	req := httptest.NewRequest(http.MethodGet, "/api/messages?version=1", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	var body documentResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Document.Version != 1 || len(body.Document.Messages) == 0 {
		t.Fatalf("unexpected body: %#v", body.Document)
	}
}

func TestCommitConflictAndPreview(t *testing.T) {
	srv := newServer(t)
	commit := func(base int, key, text string) int {
		payload, _ := json.Marshal(commitRequest{
			BaseVersion: base,
			Messages:    []store.Message{{Key: key, Messages: map[string]string{"en": text}}},
		})
		req := httptest.NewRequest(http.MethodPost, "/api/messages", bytes.NewReader(payload))
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec.Code
	}
	if code := commit(1, "greeting", "Hey {name}"); code != http.StatusOK {
		t.Fatalf("first commit status %d", code)
	}
	if code := commit(1, "greeting", "Stale {name}"); code != http.StatusConflict {
		t.Fatalf("stale commit should conflict, got %d", code)
	}

	payload, _ := json.Marshal(previewRequest{
		Locale: "en",
		Source: "{count, plural, one {# item} other {# items}}",
		Params: map[string]any{"count": 2},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/preview", bytes.NewReader(payload))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte("2 items")) {
		t.Fatalf("preview failed: %d %s", rec.Code, rec.Body.String())
	}
}

func TestValidateSeparatesKinds(t *testing.T) {
	srv := newServer(t)
	payload, _ := json.Marshal(validateRequest{
		Locale: "en",
		Source: "{count, plural, other {# items}}",
		Params: []string{"count", "unused"},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/validate", bytes.NewReader(payload))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	body := rec.Body.String()
	for _, want := range []string{"missing_plural_branch", "extra_variable"} {
		if !bytes.Contains([]byte(body), []byte(want)) {
			t.Fatalf("expected %s in %s", want, body)
		}
	}
}
