package httpserver_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"formerr/internal/formerr"
	"formerr/internal/httpserver"
)

func newTestServer(t *testing.T) (*httpserver.Server, *httptest.Server) {
	t.Helper()
	server := httpserver.NewDemoServer()
	testServer := httptest.NewServer(server.Handler())
	t.Cleanup(testServer.Close)
	return server, testServer
}

func getBody(t *testing.T, url string) (int, string) {
	t.Helper()
	response, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, string(body)
}

func TestHealthz(t *testing.T) {
	_, testServer := newTestServer(t)
	status, body := getBody(t, testServer.URL+"/healthz")
	if status != http.StatusOK || !strings.Contains(body, `"status": "ok"`) {
		t.Fatalf("healthz status=%d body=%s", status, body)
	}
}

// TestHTTP_LanguageSwitchKeepsFocusAndData drives the real HTTP page for the
// three languages and checks the same anchors/focus plus echoed form data.
func TestHTTP_LanguageSwitchKeepsFocusAndData(t *testing.T) {
	_, testServer := newTestServer(t)
	wantMessage := map[string]string{
		"zh-CN": "有效",
		"en-US": "valid email",
		"ja-JP": "メール",
	}
	for locale, fragment := range wantMessage {
		status, page := getBody(t, testServer.URL+"/?lang="+locale)
		if status != http.StatusOK {
			t.Fatalf("%s status=%d", locale, status)
		}
		for _, anchor := range []string{
			`<html lang="` + locale + `">`,
			`data-field="email"`,
			`id="field-email"`,
			`autofocus data-autofocus="true"`,
			`value="not-an-email"`,
			fragment,
		} {
			if !strings.Contains(page, anchor) {
				t.Errorf("%s page missing %q", locale, anchor)
			}
		}
	}

	for _, locale := range []string{"zh-CN", "en-US", "ja-JP"} {
		status, body := getBody(t, testServer.URL+"/api/presentation?lang="+locale)
		if status != http.StatusOK {
			t.Fatalf("api %s status=%d", locale, status)
		}
		var presentation formerr.Presentation
		if err := json.Unmarshal([]byte(body), &presentation); err != nil {
			t.Fatal(err)
		}
		if presentation.Focus == nil || presentation.Focus.Field != "email" || presentation.Focus.Selector != "#field-email" {
			t.Errorf("%s focus = %+v", locale, presentation.Focus)
		}
	}
}

// TestHTTP_DeleteSourceIncremental calls the delete endpoint and verifies the
// response delta reflects only the affected source removal through the API.
func TestHTTP_DeleteSourceIncremental(t *testing.T) {
	server, testServer := newTestServer(t)

	request, err := http.NewRequest(http.MethodDelete, testServer.URL+"/api/sources/src-validation", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("delete status=%d body=%s", response.StatusCode, body)
	}
	var delta formerr.Delta
	if err := json.Unmarshal(body, &delta); err != nil {
		t.Fatal(err)
	}
	if delta.Action != "delete_source" || delta.SourceID != "src-validation" {
		t.Errorf("delta meta = %s/%s", delta.Action, delta.SourceID)
	}
	if !containsField(delta.AffectedFields, "email") || !containsField(delta.AffectedFields, "name") {
		t.Errorf("affected fields = %v, want email+name", delta.AffectedFields)
	}
	order := delta.Presentation.Order
	if len(order) != 2 || order[0] != "age" || order[1] != "phone" {
		t.Errorf("order after delete = %v, want [age phone]", order)
	}
	if delta.Presentation.Focus == nil || delta.Presentation.Focus.Field != "phone" {
		t.Errorf("focus after delete = %+v, want phone (unknown-code severity error)", delta.Presentation.Focus)
	}
	if server.Incremental().RegionCallCount(formerr.FieldRegion("age")) < 1 {
		t.Error("age region should have been computed during sync/delete")
	}

	// The presentation API now observes the post-delete state.
	status, later := getBody(t, testServer.URL+"/api/presentation")
	if status != http.StatusOK {
		t.Fatalf("presentation after delete status=%d", status)
	}
	var presentation formerr.Presentation
	if err := json.Unmarshal([]byte(later), &presentation); err != nil {
		t.Fatal(err)
	}
	if presentation.FieldViewByKey("email") != nil || presentation.FieldViewByKey("name") != nil {
		t.Error("deleted source fields must not appear in later presentation")
	}
	if presentation.FieldViewByKey("phone") == nil || presentation.Diagnostics[0].Code != "unknown.code.phone_format" {
		t.Errorf("phone unknown diagnostic should remain: %+v", presentation.Diagnostics)
	}
}

func containsField(fields []formerr.FieldKey, want formerr.FieldKey) bool {
	for _, field := range fields {
		if field == want {
			return true
		}
	}
	return false
}
