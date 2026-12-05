package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"uid5-0030/internal/model"
)

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	return NewServer(EmbeddedWeb()).Routes()
}

func TestRegionsEndpoint(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/api/regions", nil)
	recorder := httptest.NewRecorder()
	newTestServer(t).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	var payload struct {
		Regions []model.RegionFormat `json:"regions"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Regions) < 8 {
		t.Fatalf("expected >=8 regions, got %d", len(payload.Regions))
	}
}

func TestSampleEndpointReproducible(t *testing.T) {
	handler := newTestServer(t)
	call := func() model.SampleResult {
		request := httptest.NewRequest(http.MethodGet, "/api/sample?region=JP&seed=abc", nil)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d body=%s", recorder.Code, recorder.Body.String())
		}
		var result model.SampleResult
		if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	if call().Checksum != call().Checksum {
		t.Fatal("simulator endpoint must be reproducible")
	}
}

func TestSampleEndpointCanceled(t *testing.T) {
	handler := newTestServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	request := httptest.NewRequest(http.MethodGet, "/api/sample?region=DE", nil).WithContext(ctx)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != 499 {
		t.Fatalf("canceled request should return 499, got %d", recorder.Code)
	}
	var result model.SampleResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if !result.Cancelled {
		t.Fatal("canceled payload must set cancelled=true")
	}
}

func TestValidateEndpoint(t *testing.T) {
	body, _ := json.Marshal(model.ValidateRequest{Region: "US", Values: map[string]string{}})
	request := httptest.NewRequest(http.MethodPost, "/api/validate", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	newTestServer(t).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	var result model.ValidateResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Valid {
		t.Fatal("empty US draft should fail validation")
	}
}

func TestStaticIndexServed(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	recorder := httptest.NewRecorder()
	newTestServer(t).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("index status = %d", recorder.Code)
	}
	if !bytes.Contains(recorder.Body.Bytes(), []byte("Multilingual Address Format Editor")) {
		t.Fatal("embedded index.html not served")
	}
}
