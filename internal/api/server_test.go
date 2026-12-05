package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"uid5-0055/internal/domain"
	"uid5-0055/internal/guide"
	"uid5-0055/internal/simulator"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	ids := []string{"projects", "docs", "tickets"}
	return New(simulator.New(ids), guide.NewStore(ids), NewDataStore(), nil)
}

func doJSON(t *testing.T, h http.Handler, method, path, body string) (int, map[string]any) {
	t.Helper()
	var reader *strings.Reader
	if body != "" {
		reader = strings.NewReader(body)
	} else {
		reader = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var decoded map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &decoded)
	return rec.Code, decoded
}

func setScenario(t *testing.T, srv *Server, ws, sc string) {
	t.Helper()
	code, body := doJSON(t, srv.Routes(), http.MethodPost, "/api/simulator/scenario",
		`{"workspace":"`+ws+`","scenario":"`+sc+`"}`)
	if code != http.StatusOK || body["ok"] != true {
		t.Fatalf("set scenario %s/%s failed: code=%d body=%v", ws, sc, code, body)
	}
}

func TestFourStatesHaveDistinctReasonsAndNextSteps(t *testing.T) {
	srv := newTestServer(t)
	cases := []struct {
		scenario   string
		wantStatus int
		wantBranch string
		wantCode   string
	}{
		{"empty", http.StatusOK, domain.BranchEmptyData, "WORKSPACE_EMPTY"},
		{"error", http.StatusInternalServerError, domain.BranchLoadError, "SIMULATED_LOAD_FAILURE"},
		{"no-results", http.StatusOK, domain.BranchNoResults, "SEARCH_NO_RESULTS"},
		{"forbidden", http.StatusForbidden, domain.BranchForbidden, "WORKSPACE_FORBIDDEN"},
	}
	reasons := map[string]string{}
	for _, tc := range cases {
		setScenario(t, srv, "projects", tc.scenario)
		code, body := doJSON(t, srv.Routes(), http.MethodGet,
			"/api/workspaces/projects/items?q=%E7%84%A6%E7%82%B9&status=all", "")
		if code != tc.wantStatus {
			t.Fatalf("scenario %s: status=%d want %d", tc.scenario, code, tc.wantStatus)
		}
		var reason string
		var actionCount int
		if errBody, ok := body["error"].(map[string]any); ok {
			if errBody["failureBranch"] != tc.wantBranch {
				t.Fatalf("scenario %s: branch=%v want %s", tc.scenario, errBody["failureBranch"], tc.wantBranch)
			}
			if errBody["code"] != tc.wantCode {
				t.Fatalf("scenario %s: code=%v want %s", tc.scenario, errBody["code"], tc.wantCode)
			}
			reason, _ = errBody["reason"].(string)
			if steps, ok := errBody["nextSteps"].([]any); ok {
				actionCount = len(steps)
			}
		} else if notice, ok := body["notice"].(map[string]any); ok {
			if notice["branch"] != tc.wantBranch {
				t.Fatalf("scenario %s: notice branch=%v want %s", tc.scenario, notice["branch"], tc.wantBranch)
			}
			if notice["code"] != tc.wantCode {
				t.Fatalf("scenario %s: code=%v want %s", tc.scenario, notice["code"], tc.wantCode)
			}
			reason, _ = notice["reason"].(string)
			if steps, ok := notice["nextSteps"].([]any); ok {
				actionCount = len(steps)
			}
		} else {
			t.Fatalf("scenario %s: expected error or notice, got %v", tc.scenario, body)
		}
		if reason == "" {
			t.Fatalf("scenario %s: empty reason", tc.scenario)
		}
		if actionCount < 2 {
			t.Fatalf("scenario %s: need at least 2 next steps, got %d", tc.scenario, actionCount)
		}
		reasons[tc.scenario] = reason
	}
	if reasons["empty"] == reasons["error"] || reasons["empty"] == reasons["no-results"] ||
		reasons["empty"] == reasons["forbidden"] || reasons["error"] == reasons["forbidden"] ||
		reasons["no-results"] == reasons["forbidden"] {
		t.Fatalf("state reasons must be distinct: %#v", reasons)
	}
}

func TestRetryQueryPreservesFiltersAndInput(t *testing.T) {
	srv := newTestServer(t)
	// Normal scenario: keyword + status filtering is real and echoed.
	code, body := doJSON(t, srv.Routes(), http.MethodGet,
		"/api/workspaces/projects/items?q=%E7%84%A6%E7%82%B9&status=active", "")
	if code != http.StatusOK || body["failureBranch"] != domain.BranchOK {
		t.Fatalf("filtered query failed: code=%d body=%v", code, body)
	}
	q, _ := body["query"].(map[string]any)
	if q["q"] != "焦点" || q["status"] != "active" {
		t.Fatalf("query not echoed/preserved: %v", q)
	}
	items, _ := body["items"].([]any)
	if len(items) == 0 {
		t.Fatal("expected matching items for 焦点+active")
	}
	for _, raw := range items {
		item := raw.(map[string]any)
		if item["status"] != "active" {
			t.Fatalf("status filter not applied: %v", item)
		}
	}
	// Repeating the same request (retry) yields the same result set.
	code2, body2 := doJSON(t, srv.Routes(), http.MethodGet,
		"/api/workspaces/projects/items?q=%E7%84%A6%E7%82%B9&status=active", "")
	if code2 != 200 || body2["total"] != body["total"] {
		t.Fatalf("retry changed result: %v vs %v", body2["total"], body["total"])
	}
}

func TestScenarioSwitchDoesNotOverwriteData(t *testing.T) {
	srv := newTestServer(t)
	before := srv.Data.All("projects")
	if len(before) < 5 {
		t.Fatalf("seed data missing: %d", len(before))
	}
	setScenario(t, srv, "projects", "empty")
	code, body := doJSON(t, srv.Routes(), http.MethodGet, "/api/workspaces/projects/items", "")
	if code != 200 || body["total"].(float64) != 0 {
		t.Fatalf("empty scenario should return zero items: %v", body)
	}
	// The stored last-good data must be untouched.
	if got := srv.Data.All("projects"); len(got) != len(before) {
		t.Fatalf("data store overwritten by scenario switch: %d vs %d", len(got), len(before))
	}
	setScenario(t, srv, "projects", "normal")
	code, body = doJSON(t, srv.Routes(), http.MethodGet, "/api/workspaces/projects/items", "")
	if code != 200 || int(body["total"].(float64)) != len(before) {
		t.Fatalf("normal recovery should restore all seed items: code=%d body=%v", code, body["total"])
	}
}

func TestGuideResultCarriesSourceVersionAndBranch(t *testing.T) {
	srv := newTestServer(t)
	code, body := doJSON(t, srv.Routes(), http.MethodGet, "/api/action-guide?workspace=docs", "")
	if code != 200 {
		t.Fatalf("guide normal code=%d body=%v", code, body)
	}
	if body["source"] != guide.SourceBuiltinSeed || body["version"].(float64) != 1 ||
		body["failureBranch"] != guide.BranchNone {
		t.Fatalf("unexpected guide metadata: %v", body)
	}
	if _, ok := body["emptySample"].(map[string]any); !ok {
		t.Fatal("guide result must embed the Go empty-result sample")
	}

	code, body = doJSON(t, srv.Routes(), http.MethodGet, "/api/action-guide?workspace=docs&mode=empty", "")
	if code != 200 || body["failureBranch"] != guide.BranchEmptyResult {
		t.Fatalf("empty branch wrong: code=%d body=%v", code, body)
	}
	if body["source"] != guide.SourceEmptySample {
		t.Fatalf("empty branch source should be %s, got %v", guide.SourceEmptySample, body["source"])
	}

	code, body = doJSON(t, srv.Routes(), http.MethodGet, "/api/action-guide?workspace=docs&mode=error", "")
	if code != http.StatusInternalServerError || body["failureBranch"] != guide.BranchServiceError {
		t.Fatalf("error branch wrong: code=%d body=%v", code, body)
	}
	if body["error"] == nil {
		t.Fatal("error branch must include error summary")
	}
}

func TestGuideConcurrentModificationConflicts(t *testing.T) {
	srv := newTestServer(t)
	const n = 8
	var wg sync.WaitGroup
	results := make([]map[string]any, n)
	codes := make([]int, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			payload := `{"workspaceId":"projects","expectedVersion":1,"actor":"racer-` +
				string(rune('a'+i)) + `","note":"race","steps":[{"id":"x","title":"t","action":"create-item"}]}`
			codes[i], results[i] = doJSON(t, srv.Routes(), http.MethodPost, "/api/action-guide/modify", payload)
		}(i)
	}
	wg.Wait()

	wins, conflicts := 0, 0
	for i, body := range results {
		if body["source"] == nil || body["version"] == nil || body["failureBranch"] == nil {
			t.Fatalf("race result %d missing source/version/failureBranch: %v", i, body)
		}
		switch body["failureBranch"] {
		case guide.BranchNone:
			wins++
			if codes[i] != 200 || body["version"].(float64) != 2 {
				t.Fatalf("winner %d unexpected: code=%d version=%v", i, codes[i], body["version"])
			}
		case guide.BranchVersionConflict:
			conflicts++
			if codes[i] != 409 {
				t.Fatalf("conflict %d should be 409, got %d", i, codes[i])
			}
			conflict, _ := body["conflict"].(map[string]any)
			if conflict["currentVersion"].(float64) != 2 {
				t.Fatalf("conflict must report current version 2: %v", conflict)
			}
		default:
			t.Fatalf("unexpected branch for racer %d: %v", i, body["failureBranch"])
		}
	}
	if wins != 1 || conflicts != n-1 {
		t.Fatalf("expected exactly 1 win and %d conflicts, got wins=%d conflicts=%d", n-1, wins, conflicts)
	}

	// A sequential update based on the new version succeeds and bumps again.
	code, body := doJSON(t, srv.Routes(), http.MethodPost, "/api/action-guide/modify",
		`{"workspaceId":"projects","expectedVersion":2,"actor":"rebaser","title":"合并后的引导","steps":[{"id":"y","title":"新步骤","action":"retry-guide"}]}`)
	if code != 200 || body["version"].(float64) != 3 || body["source"] != guide.SourceLocalEditor {
		t.Fatalf("rebased modify failed: code=%d body=%v", code, body)
	}
}

func TestSimulatorRejectsUnknownScenario(t *testing.T) {
	srv := newTestServer(t)
	code, body := doJSON(t, srv.Routes(), http.MethodPost, "/api/simulator/scenario",
		`{"workspace":"all","scenario":"bogus"}`)
	if code != http.StatusBadRequest || body["failureBranch"] != "service-error" {
		t.Fatalf("unknown scenario should 400: code=%d body=%v", code, body)
	}
}
