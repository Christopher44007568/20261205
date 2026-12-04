package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"linguasort/internal/search"
)

func TestSearchEndpointOK(t *testing.T) {
	srv := httptest.NewServer(NewMux())
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/directory/search?locale=tr&q=")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var body search.Response
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.ResolvedLocale != "tr" || body.MatchedEntries != body.TotalEntries {
		t.Fatalf("unexpected body: %+v", body)
	}
}

func TestFallbackThroughAPI(t *testing.T) {
	srv := httptest.NewServer(NewMux())
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/directory/search?locale=ja&q=")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body search.Response
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.ResolvedLocale != "en" || body.RequestedLocale != "ja" {
		t.Fatalf("fallback not applied: %+v", body)
	}
}

func TestSimulatedFailuresAreLocal(t *testing.T) {
	srv := httptest.NewServer(NewMux())
	defer srv.Close()

	for _, tc := range []struct {
		sim    string
		status int
		code   string
	}{
		{"failure", http.StatusServiceUnavailable, "SIMULATED_UNAVAILABLE"},
		{"bad-locale", http.StatusBadRequest, "SIMULATED_BAD_LOCALE"},
	} {
		resp, err := http.Get(srv.URL + "/api/directory/search?locale=en&simulate=" + tc.sim)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != tc.status {
			t.Fatalf("%s: status = %d, want %d", tc.sim, resp.StatusCode, tc.status)
		}
		var errBody ErrorBody
		if err := json.NewDecoder(resp.Body).Decode(&errBody); err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if errBody.Code != tc.code || !errBody.Local {
			t.Fatalf("%s: unexpected error body %+v", tc.sim, errBody)
		}
	}
}

func TestMissingLocaleRejected(t *testing.T) {
	srv := httptest.NewServer(NewMux())
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/directory/search?q=x")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}
}

func TestStaticIndexServed(t *testing.T) {
	srv := httptest.NewServer(NewMux())
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("index status = %d", resp.StatusCode)
	}
}
