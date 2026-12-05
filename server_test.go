package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func testServer(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(NewApp().Handler())
	t.Cleanup(server.Close)
	return server
}

func requestJSON(t *testing.T, client *http.Client, method, url string, body any, status int, target any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(data)
	}
	request, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != status {
		payload, _ := io.ReadAll(response.Body)
		t.Fatalf("status = %d, want %d, body = %s", response.StatusCode, status, payload)
	}
	if target != nil {
		if err := json.NewDecoder(response.Body).Decode(target); err != nil {
			t.Fatal(err)
		}
	}
}

func TestProxyDeliversRenderableMockPayload(t *testing.T) {
	server := testServer(t)
	var response ProxyResponse
	requestJSON(t, server.Client(), http.MethodGet, server.URL+"/api/proxy/documents?lang=en", nil, http.StatusOK, &response)
	if response.Status != "ok" || !response.Renderable || response.StatusCode != http.StatusOK {
		t.Fatalf("unexpected proxy status: %#v", response)
	}
	if response.Payload == nil {
		t.Fatal("expected a renderable payload")
	}
	if got := len(response.Payload.Documents["en"].Sections); got != len(sectionSeeds) {
		t.Fatalf("english sections = %d, want %d", got, len(sectionSeeds))
	}
	if !response.Payload.Render.TitleIndependent {
		t.Fatal("payload must declare title-independent rendering")
	}
}

func TestProxyErrorHasExplicitStatus(t *testing.T) {
	server := testServer(t)
	var response ProxyResponse
	requestJSON(t, server.Client(), http.MethodGet, server.URL+"/api/proxy/documents?simulate=error", nil, http.StatusBadGateway, &response)
	if response.Status != "degraded" || response.Renderable || response.Payload != nil {
		t.Fatalf("unexpected degraded response: %#v", response)
	}
}

func TestPublishIsBlockedUntilConceptIDsAreFixed(t *testing.T) {
	server := testServer(t)
	var blocked PublishResult
	requestJSON(t, server.Client(), http.MethodPost, server.URL+"/api/publish", nil, http.StatusConflict, &blocked)
	if blocked.Status != "blocked" {
		t.Fatalf("publish status = %q", blocked.Status)
	}
	var duplicate, missing bool
	for _, issue := range blocked.Issues {
		duplicate = duplicate || issue.Code == "duplicate-concept-id"
		missing = missing || issue.Code == "missing-concept-id"
	}
	if !duplicate || !missing {
		t.Fatalf("expected duplicate and missing issues, got %#v", blocked.Issues)
	}

	var changed MutationResponse
	requestJSON(t, server.Client(), http.MethodPatch, server.URL+"/api/sections/sec-zh-backup",
		map[string]string{"conceptId": "backup-restore"}, http.StatusOK, &changed)
	requestJSON(t, server.Client(), http.MethodPatch, server.URL+"/api/sections/sec-zh-release",
		map[string]string{"conceptId": "release-notes"}, http.StatusOK, &changed)
	if changed.Snapshot.Validation.Valid != true {
		t.Fatalf("validation should be clean after fixes: %#v", changed.Snapshot.Validation)
	}

	var published PublishResult
	requestJSON(t, server.Client(), http.MethodPost, server.URL+"/api/publish", nil, http.StatusOK, &published)
	if published.Status != "published" || len(published.Manifest) != 8 || published.PublishedAt == "" {
		t.Fatalf("unexpected publish result: %#v", published)
	}
}

func TestSameConceptSharesAnchorAcrossLanguages(t *testing.T) {
	server := testServer(t)
	var state StateSnapshot
	requestJSON(t, server.Client(), http.MethodGet, server.URL+"/api/state?lang=zh", nil, http.StatusOK, &state)

	var titles []string
	anchors := map[string]bool{}
	for _, language := range []string{"zh", "en", "ja"} {
		for _, section := range state.Documents[language].Sections {
			if section.ConceptID != "quickstart" {
				continue
			}
			titles = append(titles, section.Title)
			anchors[section.Anchor] = true
		}
	}
	if len(anchors) != 1 {
		t.Fatalf("quickstart anchors are not stable: %#v", anchors)
	}
	if len(titles) != 3 || titles[0] == titles[1] || titles[1] == titles[2] {
		t.Fatalf("expected three different localized titles, got %#v", titles)
	}
}

func TestRepairPreservesLegacyLinkSource(t *testing.T) {
	server := testServer(t)
	var before StateSnapshot
	requestJSON(t, server.Client(), http.MethodGet, server.URL+"/api/state?lang=zh", nil, http.StatusOK, &before)
	original := findLink(t, before.Links, "lnk-104")
	if original.Status != "dangling" {
		t.Fatalf("seed link status = %q, want dangling", original.Status)
	}

	var repaired MutationResponse
	requestJSON(t, server.Client(), http.MethodPost, server.URL+"/api/links/lnk-104/repair",
		map[string]string{"conceptId": "deployment"}, http.StatusOK, &repaired)
	link := findLink(t, repaired.Snapshot.Links, "lnk-104")
	if link.Status != "resolved" || link.TargetConcept != "deployment" || link.RepairedAt == "" {
		t.Fatalf("link was not repaired: %#v", link)
	}
	if link.OldAnchor != original.OldAnchor || link.FullPath != original.FullPath || link.Source != original.Source {
		t.Fatalf("legacy source changed during repair: before=%#v after=%#v", original, link)
	}
}

func TestDeleteMakesAffectedLinksPendingWithoutTitleFallback(t *testing.T) {
	server := testServer(t)
	var deleted MutationResponse
	requestJSON(t, server.Client(), http.MethodDelete, server.URL+"/api/sections/sec-zh-quickstart", nil, http.StatusOK, &deleted)
	if len(deleted.AffectedLinks) != 1 || deleted.AffectedLinks[0] != "lnk-101" {
		t.Fatalf("affected links = %#v", deleted.AffectedLinks)
	}
	link := findLink(t, deleted.Snapshot.Links, "lnk-101")
	if link.Status != "pending" || link.TargetConcept != "quickstart" || link.DetachedFrom == "" {
		t.Fatalf("affected link should remain concept-bound and pending: %#v", link)
	}
	if link.OldAnchor != "getting-started" || link.FullPath != "/docs/zh/getting-started" {
		t.Fatalf("pending link lost its original source: %#v", link)
	}
	for _, section := range deleted.Snapshot.Documents["zh"].Sections {
		if section.Title == "快速开始" {
			t.Fatal("deleted section should not remain available for title fallback")
		}
	}
}

func findLink(t *testing.T, links []Link, id string) Link {
	t.Helper()
	for _, link := range links {
		if link.ID == id {
			return link
		}
	}
	t.Fatalf("link %s not found", id)
	return Link{}
}
