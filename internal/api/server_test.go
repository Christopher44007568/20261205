package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"overflowlab/internal/lab"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	handler := New(lab.NewCatalog(), nil)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server
}

func TestHealthAndInstanceEnvelope(t *testing.T) {
	server := newTestServer(t)
	response, err := http.Get(server.URL + "/api/health")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d", response.StatusCode)
	}

	response, err = http.Get(server.URL + "/api/instances?sample_id=scroll-policy")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if got := response.Header.Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	var envelope InstanceEnvelope
	if err := json.NewDecoder(response.Body).Decode(&envelope); err != nil {
		t.Fatal(err)
	}
	if !envelope.OK {
		t.Fatal("instance envelope is not ok")
	}
	if envelope.Instance.Sample.ID != "scroll-policy" {
		t.Fatalf("sample id = %q", envelope.Instance.Sample.ID)
	}
	if len(envelope.Instance.Samples) != 5 || len(envelope.Instance.Locales) != 5 {
		t.Fatalf("catalog summary = %d samples, %d locales", len(envelope.Instance.Samples), len(envelope.Instance.Locales))
	}
}

func TestConcurrentHTTPRequestsReturnDifferentInstances(t *testing.T) {
	server := newTestServer(t)
	const count = 32
	var wg sync.WaitGroup
	ids := make(chan string, count)
	errs := make(chan error, count)
	for range count {
		wg.Add(1)
		go func() {
			defer wg.Done()
			response, err := http.Get(server.URL + "/api/instances?sample_id=account-card")
			if err != nil {
				errs <- err
				return
			}
			defer response.Body.Close()
			var envelope InstanceEnvelope
			if err := json.NewDecoder(response.Body).Decode(&envelope); err != nil {
				errs <- err
				return
			}
			ids <- envelope.Instance.InstanceID
		}()
	}
	wg.Wait()
	close(ids)
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	unique := make(map[string]bool, count)
	for id := range ids {
		unique[id] = true
	}
	if len(unique) != count {
		t.Fatalf("unique HTTP instance IDs = %d, want %d", len(unique), count)
	}
}

func TestSampleUpdateChangesRevisionAndHash(t *testing.T) {
	server := newTestServer(t)
	before := fetchInstance(t, server.URL, "healthy-badge")
	body := fmt.Sprintf(
		`{"html":%q,"expected_revision":%d}`,
		before.Sample.HTML+"\n<!-- edited by API test -->",
		before.Sample.Revision,
	)
	request, err := http.NewRequest(http.MethodPut, server.URL+"/api/samples/healthy-badge", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("update status = %d", response.StatusCode)
	}
	var envelope SampleEnvelope
	if err := json.NewDecoder(response.Body).Decode(&envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Sample.Revision != before.Sample.Revision+1 {
		t.Fatalf("revision = %d", envelope.Sample.Revision)
	}
	if envelope.Sample.ContentHash == before.Sample.ContentHash {
		t.Fatal("content hash did not change")
	}
	if envelope.CatalogRevision != before.CatalogRevision+1 {
		t.Fatalf("catalog revision = %d", envelope.CatalogRevision)
	}

	after := fetchInstance(t, server.URL, "healthy-badge")
	if after.Sample.Revision != envelope.Sample.Revision {
		t.Fatalf("subsequent instance revision = %d", after.Sample.Revision)
	}
}

func TestStaleEditAndMissingSampleUseExplicitErrors(t *testing.T) {
	server := newTestServer(t)
	before := fetchInstance(t, server.URL, "account-card")
	body := fmt.Sprintf(
		`{"html":"<p>stale</p>","expected_revision":%d}`,
		before.Sample.Revision+4,
	)
	request, _ := http.NewRequest(http.MethodPut, server.URL+"/api/samples/account-card", strings.NewReader(body))
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusConflict {
		t.Fatalf("stale status = %d, want 409", response.StatusCode)
	}
	var errorEnvelope ErrorEnvelope
	if err := json.NewDecoder(response.Body).Decode(&errorEnvelope); err != nil {
		t.Fatal(err)
	}
	if errorEnvelope.OK || errorEnvelope.Error == nil || errorEnvelope.Error.Code != "revision_stale" {
		t.Fatalf("error envelope = %+v", errorEnvelope)
	}

	response, err = http.Get(server.URL + "/api/instances?sample_id=missing")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("missing sample status = %d", response.StatusCode)
	}
}

func TestStaticPageAndModuleAssetsAreEmbedded(t *testing.T) {
	server := newTestServer(t)
	for _, path := range []string{"/", "/styles.css", "/js/app.js", "/js/measure.js"} {
		response, err := http.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		content, readErr := io.ReadAll(response.Body)
		response.Body.Close()
		if readErr != nil {
			t.Fatal(readErr)
		}
		if response.StatusCode != http.StatusOK || len(content) == 0 {
			t.Fatalf("%s status=%d bytes=%d", path, response.StatusCode, len(content))
		}
	}
	response, err := http.Get(server.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var buffer bytes.Buffer
	_, _ = io.Copy(&buffer, response.Body)
	if !bytes.Contains(buffer.Bytes(), []byte("界面文案溢出压力测试台")) {
		t.Fatal("index does not contain the workbench title")
	}
}

func fetchInstance(t *testing.T, baseURL, sampleID string) lab.Instance {
	t.Helper()
	response, err := http.Get(baseURL + "/api/instances?sample_id=" + sampleID)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var envelope InstanceEnvelope
	if err := json.NewDecoder(response.Body).Decode(&envelope); err != nil {
		t.Fatal(err)
	}
	if !envelope.OK {
		t.Fatal("instance response is not ok")
	}
	return envelope.Instance
}
