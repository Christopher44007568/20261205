package gridflow

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRoundSuccessEnvelopeMetadata(t *testing.T) {
	h := NewHandler(NewProxy())
	req := httptest.NewRequest(http.MethodGet, "/api/grid-flow/round?round=2", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("X-Grid-Flow-Request-Id"); got == "" || !strings.HasPrefix(got, "req-") {
		t.Fatalf("missing request id header: %q", got)
	}
	var env Envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if env.Status != "ok" || env.Schema != Schema {
		t.Fatalf("unexpected envelope: %+v", env)
	}
	if env.Meta.FlowID != FlowID || env.Meta.RequestID == "" || env.Meta.Round != 2 {
		t.Fatalf("metadata not retained: %+v", env.Meta)
	}
	if env.Round == nil || env.Round.ID != "round-sidebar-console" {
		t.Fatalf("round payload missing: %+v", env.Round)
	}
	if len(env.Round.Layout.Areas) != 4 {
		t.Fatalf("round 2 should have 4 areas, got %d", len(env.Round.Layout.Areas))
	}
}

func TestFailureQueryOverrideRetainsMetadata(t *testing.T) {
	h := NewHandler(NewProxy())
	for _, tc := range []struct {
		fail       string
		wantStatus int
		wantCode   string
		retryable  bool
	}{
		{ModeBadGateway, http.StatusBadGateway, "GRID_FLOW_UPSTREAM_BAD_GATEWAY", true},
		{ModeUnavailable, http.StatusServiceUnavailable, "GRID_FLOW_UPSTREAM_UNAVAILABLE", true},
		{ModeTimeout, http.StatusGatewayTimeout, "GRID_FLOW_UPSTREAM_TIMEOUT", true},
		{ModeConflict, http.StatusConflict, "GRID_FLOW_ROUND_CONFLICT", false},
		{ModeProxy500, http.StatusInternalServerError, "GRID_FLOW_PROXY_ERROR", true},
	} {
		t.Run(tc.fail, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/grid-flow/round?round=1&fail="+tc.fail, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d, body=%s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			var env Envelope
			if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if env.Status != "error" || env.Error == nil {
				t.Fatalf("expected error envelope, got %+v", env)
			}
			if env.Error.Code != tc.wantCode {
				t.Fatalf("code = %q want %q", env.Error.Code, tc.wantCode)
			}
			if env.Error.Retryable != tc.retryable {
				t.Fatalf("retryable = %v want %v", env.Error.Retryable, tc.retryable)
			}
			if env.Meta.FlowID != FlowID || env.Meta.RequestID == "" {
				t.Fatalf("meta missing correlation: %+v", env.Meta)
			}
			if env.Error.Details["requestId"] != env.Meta.RequestID {
				t.Fatalf("details requestId %v != meta %q", env.Error.Details["requestId"], env.Meta.RequestID)
			}
			if env.Error.Details["mode"] != tc.fail {
				t.Fatalf("details mode = %v", env.Error.Details["mode"])
			}
			if rec.Header().Get("X-Request-Id") == "" {
				t.Fatal("failure response must still carry request id header")
			}
		})
	}
}

func TestServerFailureSwitchAndClear(t *testing.T) {
	proxy := NewProxy()
	h := NewHandler(proxy)

	body := strings.NewReader(`{"mode":"unavailable"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/grid-flow/failure", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("set failure status = %d body=%s", rec.Code, rec.Body.String())
	}
	if proxy.FailureMode() != ModeUnavailable {
		t.Fatalf("mode = %q", proxy.FailureMode())
	}

	req2 := httptest.NewRequest(http.MethodGet, "/api/grid-flow/round?round=1", nil)
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusServiceUnavailable {
		t.Fatalf("injected failure status = %d", rec2.Code)
	}

	clearReq := httptest.NewRequest(http.MethodPost, "/api/grid-flow/failure", strings.NewReader(`{"mode":"none"}`))
	clearReq.Header.Set("Content-Type", "application/json")
	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, clearReq)
	if rec3.Code != http.StatusOK {
		t.Fatalf("clear status = %d", rec3.Code)
	}
	rec4 := httptest.NewRecorder()
	h.ServeHTTP(rec4, httptest.NewRequest(http.MethodGet, "/api/grid-flow/round", nil))
	if rec4.Code != http.StatusOK {
		t.Fatalf("after clear status = %d body=%s", rec4.Code, rec4.Body.String())
	}
}

func TestAliasesServeSameContract(t *testing.T) {
	h := NewHandler(NewProxy())
	for _, path := range []string{
		"/api/grid-area-flow/round?round=3",
		"/api/grid-region-flow/round?round=3",
		"/api/grid/flow/round?round=3",
		"/api/grid/round?round=3",
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s -> %d body=%s", path, rec.Code, rec.Body.String())
			continue
		}
		var env Envelope
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Errorf("%s decode: %v", path, err)
		}
		if env.Round == nil || env.Round.ID != "round-dashboard-grid" {
			t.Errorf("%s unexpected round: %+v", path, env.Round)
		}
	}
}

type failingUpstream struct{ err error }

func (f failingUpstream) FetchRound(context.Context, int) (*Round, error) { return nil, f.err }

func TestUpstreamErrorMappedToFailureEnvelope(t *testing.T) {
	p := NewProxyWithUpstream(failingUpstream{err: errors.New("connection refused")})
	result := p.FetchRound(context.Background(), 1, "", 0)
	if result.HTTPStatus != http.StatusBadGateway || result.Failure == nil {
		t.Fatalf("unexpected result: %+v", result)
	}
	if result.Failure.Code != "GRID_FLOW_UPSTREAM_ERROR" || !result.Failure.Retryable {
		t.Fatalf("bad failure body: %+v", result.Failure)
	}
	if result.Meta.RequestID == "" {
		t.Fatal("metadata request id missing")
	}
}

func TestRoundCyclesDeterministically(t *testing.T) {
	if got := RoundFor(4).ID; got != "round-classic-five" {
		t.Fatalf("round 4 should cycle to classic, got %q", got)
	}
	if got := RoundFor(0).Round; got != 1 {
		t.Fatalf("round <=0 normalized to 1, got %d", got)
	}
}

func TestDelayDoesNotBreakSuccess(t *testing.T) {
	p := NewProxy()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	result := p.FetchRound(ctx, 1, "", 20*time.Millisecond)
	if result.HTTPStatus != 200 || result.Round == nil {
		t.Fatalf("delayed fetch failed: %+v", result)
	}
}
