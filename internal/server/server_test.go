package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"locale-match-explainer/internal/search"
)

func requestJSON(t *testing.T, handler http.Handler, method, path string, body interface{}) *httptest.ResponseRecorder {
	t.Helper()
	var payload []byte
	var err error
	if body != nil {
		payload, err = json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
	}
	request := httptest.NewRequest(method, path, bytes.NewReader(payload))
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func decodeEnvelope(t *testing.T, recorder *httptest.ResponseRecorder) Envelope {
	t.Helper()
	var envelope Envelope
	if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode envelope: %v\n%s", err, recorder.Body.String())
	}
	return envelope
}

func decodeData(t *testing.T, envelope Envelope, target interface{}) {
	t.Helper()
	raw, err := json.Marshal(envelope.Data)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, target); err != nil {
		t.Fatalf("decode data: %v\n%s", err, raw)
	}
}

func searchBodyFor(query, locale string, filters search.Filters) map[string]interface{} {
	return map[string]interface{}{
		"query":  query,
		"locale": locale,
		"filters": map[string]bool{
			"accent": filters.Accent, "case": filters.Case,
			"wordOrder": filters.WordOrder, "prefix": filters.Prefix, "alias": filters.Alias,
		},
	}
}

func TestSearchAPIExplainsAndRecomputes(t *testing.T) {
	srv := New("")
	fullRecorder := requestJSON(t, srv, http.MethodPost, "/api/search",
		searchBodyFor("CAFE", "fr-FR", search.AllFilters(true)))
	if fullRecorder.Code != http.StatusOK {
		t.Fatalf("search status=%d body=%s", fullRecorder.Code, fullRecorder.Body.String())
	}
	var full search.SearchResponse
	decodeData(t, decodeEnvelope(t, fullRecorder), &full)
	if full.Total == 0 {
		t.Fatal("expected hits")
	}
	if full.FactorImpact["accent"].With <= full.FactorImpact["accent"].Without {
		t.Fatalf("accent impact missing: %#v", full.FactorImpact["accent"])
	}
	if len(full.Priority) != 5 || full.Priority[0].Key != search.FactorAccent {
		t.Fatalf("priority contract changed: %#v", full.Priority)
	}

	noAlias := search.AllFilters(true).With(search.FactorAlias, false)
	aliasRecorder := requestJSON(t, srv, http.MethodPost, "/api/search",
		searchBodyFor("NYC", "en-US", noAlias))
	var aliasResult search.SearchResponse
	decodeData(t, decodeEnvelope(t, aliasRecorder), &aliasResult)
	if aliasResult.Total != 0 {
		t.Fatalf("alias toggle should recompute results: %#v", aliasResult.Results)
	}
}

func TestSearchIsStableAcrossRepeatedRequests(t *testing.T) {
	srv := New("")
	body := searchBodyFor("a", "en-US", search.AllFilters(true))
	first := requestJSON(t, srv, http.MethodPost, "/api/search", body)
	second := requestJSON(t, srv, http.MethodPost, "/api/search", body)
	var firstData, secondData search.SearchResponse
	decodeData(t, decodeEnvelope(t, first), &firstData)
	decodeData(t, decodeEnvelope(t, second), &secondData)
	if !reflect.DeepEqual(firstData.Results, secondData.Results) {
		t.Fatal("refresh must preserve search results and ordering")
	}
	for _, result := range firstData.Results {
		if result.StableKey != result.ID {
			t.Fatalf("stable key changed: %#v", result)
		}
	}
}

func TestFilterTogglesDoNotMutateRecords(t *testing.T) {
	srv := New("")
	before := requestJSON(t, srv, http.MethodGet, "/api/records?locale=fr-FR", nil)
	_ = requestJSON(t, srv, http.MethodPost, "/api/search",
		searchBodyFor("Cafe", "fr-FR", search.AllFilters(true).With(search.FactorAccent, false)))
	after := requestJSON(t, srv, http.MethodGet, "/api/records?locale=fr-FR", nil)
	if before.Body.String() != after.Body.String() {
		t.Fatal("filter toggles must not modify original records")
	}
}

func TestRetryableStubFailureKeepsContract(t *testing.T) {
	srv := New("")
	payload := searchBodyFor("Cafe", "fr-FR", search.AllFilters(true))
	payload["simulateError"] = true
	recorder := requestJSON(t, srv, http.MethodPost, "/api/search", payload)
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", recorder.Code)
	}
	envelope := decodeEnvelope(t, recorder)
	if envelope.OK || envelope.Error == nil || !envelope.Error.Retryable {
		t.Fatalf("failure contract missing: %#v", envelope)
	}
	if envelope.Error.Candidate == nil || !envelope.Error.Candidate.RetryLocally {
		t.Fatalf("error candidate missing: %#v", envelope.Error)
	}
	delete(payload, "simulateError")
	retry := requestJSON(t, srv, http.MethodPost, "/api/search", payload)
	if retry.Code != http.StatusOK {
		t.Fatalf("local retry failed: %d %s", retry.Code, retry.Body.String())
	}
}

func TestBackgroundMergeKeepsStableIdentity(t *testing.T) {
	srv := New("")
	recorder := requestJSON(t, srv, http.MethodPost, "/api/merge", map[string]string{
		"recordId": "cafe-mont-royal", "locale": "fr-FR", "kind": "object",
	})
	if recorder.Code != http.StatusOK {
		t.Fatalf("merge failed: %d %s", recorder.Code, recorder.Body.String())
	}
	var data map[string]interface{}
	decodeData(t, decodeEnvelope(t, recorder), &data)
	if data["stableId"] != "cafe-mont-royal" {
		t.Fatalf("stable identity changed: %#v", data)
	}
	if data["kind"] != "object" {
		t.Fatalf("merge kind mismatch: %#v", data)
	}

	condition := requestJSON(t, srv, http.MethodPost, "/api/merge", map[string]string{
		"recordId": "cafe-mont-royal", "locale": "fr-FR", "kind": "condition",
	})
	if condition.Code != http.StatusOK {
		t.Fatalf("condition merge failed: %d", condition.Code)
	}
	var conditionData map[string]interface{}
	decodeData(t, decodeEnvelope(t, condition), &conditionData)
	if len(conditionData["changedFields"].([]interface{})) != 0 {
		t.Fatalf("condition merge must not mutate object content: %#v", conditionData)
	}
}

func TestAPIValidation(t *testing.T) {
	srv := New("")
	badFilter := searchBodyFor("Cafe", "fr-FR", search.AllFilters(true))
	badFilter["filters"] = map[string]bool{"mystery": true}
	recorder := requestJSON(t, srv, http.MethodPost, "/api/search", badFilter)
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown filter accepted: %d", recorder.Code)
	}
	long := requestJSON(t, srv, http.MethodPost, "/api/search",
		searchBodyFor(strings.Repeat("a", 81), "fr-FR", search.AllFilters(true)))
	if long.Code != http.StatusUnprocessableEntity {
		t.Fatalf("long query accepted: %d", long.Code)
	}
}
