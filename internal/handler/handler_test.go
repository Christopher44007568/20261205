package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"fontflicker/internal/store"
)

func newTestServer(t *testing.T) (*httptest.Server, *store.Store, string) {
	t.Helper()
	base := t.TempDir()
	fontDir := filepath.Join(base, "fonts")
	if err := os.MkdirAll(fontDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Seed one real font and one intentionally absent id.
	src := "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"
	data, err := os.ReadFile(src)
	if err != nil {
		t.Skipf("system font unavailable: %v", err)
	}
	if err := os.WriteFile(filepath.Join(fontDir, "present.ttf"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(base, "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	h := New(st, fontDir)
	mux := http.NewServeMux()
	h.Register(mux)
	return httptest.NewServer(mux), st, fontDir
}

func TestServeFontOKAndMissing(t *testing.T) {
	srv, _, _ := newTestServer(t)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/fonts/present.ttf/raw")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "font/ttf" {
		t.Fatalf("unexpected content type %q", ct)
	}
	if resp.Header.Get("X-Font-Sha256") == "" {
		t.Fatal("font response must carry a checksum header")
	}

	missing, err := http.Get(srv.URL + "/api/fonts/ghost.ttf/raw")
	if err != nil {
		t.Fatal(err)
	}
	defer missing.Body.Close()
	if missing.StatusCode != http.StatusNotFound {
		t.Fatalf("missing font must be 404, got %d", missing.StatusCode)
	}
	body, _ := io.ReadAll(missing.Body)
	var decoded map[string]map[string]any
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatalf("error body should be JSON: %v", err)
	}
	if decoded["error"]["code"] != store.DiagnosticMissingFont {
		t.Fatalf("diagnostic code mismatch: %v", decoded)
	}
}

func TestTimeoutRetryEndpointResendSucceeds(t *testing.T) {
	srv, _, _ := newTestServer(t)
	defer srv.Close()

	client := &http.Client{Timeout: 600 * time.Millisecond}
	start := time.Now()
	_, err := client.Get(srv.URL + "/api/test/timeout-retry?token=abc&timeoutMs=200")
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("first attempt must exceed the client timeout")
	}
	if elapsed > 900*time.Millisecond {
		t.Fatalf("first attempt should fail fast via context, took %v", elapsed)
	}

	// Resend with the same token now succeeds (attempt 2 on the server).
	resp, err := http.Get(srv.URL + "/api/test/timeout-retry?token=abc&timeoutMs=200")
	if err != nil {
		t.Fatalf("resend should succeed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("resend expected 200, got %d", resp.StatusCode)
	}
	var payload map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	meta, ok := payload["metadata"].(map[string]any)
	if !ok || meta["idempotency"] != "token" {
		t.Fatalf("response must carry endpoint metadata, got %v", payload)
	}
	result := payload["result"].(map[string]any)
	if int(result["attempt"].(float64)) != 2 || result["token"] != "abc" {
		t.Fatalf("resend metadata mismatch: %v", result)
	}

	// A fresh token times out again; sim=timeout never recovers.
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet,
		srv.URL+"/api/test/timeout-retry?token=zzz&sim=timeout&timeoutMs=100", nil)
	if _, err := http.DefaultClient.Do(req); err == nil {
		t.Fatal("sim=timeout must keep failing")
	}
}

func TestEndpointRequiresToken(t *testing.T) {
	srv, _, _ := newTestServer(t)
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/api/test/timeout-retry")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("missing token should be 400, got %d", resp.StatusCode)
	}
}

func TestStallReturnsGatewayTimeoutDiagnostic(t *testing.T) {
	srv, _, _ := newTestServer(t)
	defer srv.Close()

	// Client out-waits the short stall; server must still answer 504 with the
	// timeout diagnostic rather than silently succeeding.
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(srv.URL + "/api/test/timeout-retry?token=wait-it-out&timeoutMs=50")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusGatewayTimeout {
		t.Fatalf("expected 504 after stall, got %d", resp.StatusCode)
	}
	var payload map[string]map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload["error"]["code"] != store.DiagnosticTimeout {
		t.Fatalf("expected timeout diagnostic, got %v", payload["error"])
	}
	if payload["error"]["endpoint"] != "timeout-retry" || payload["error"]["idempotencyKey"] != "token" {
		t.Fatalf("504 response must carry endpoint metadata: %v", payload["error"])
	}
}

func TestFontJitterDeliversOnSecondAttempt(t *testing.T) {
	srv, _, _ := newTestServer(t)
	defer srv.Close()

	fast := &http.Client{Timeout: 150 * time.Millisecond}
	_, err := fast.Get(srv.URL + "/api/fonts/present.ttf/raw?sim=jitter&stallMs=2000")
	if err == nil {
		t.Fatal("first jitter attempt must time out")
	}
	resp, err := http.Get(srv.URL + "/api/fonts/present.ttf/raw?sim=jitter&stallMs=2000")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("second jitter attempt must deliver the font, got %d", resp.StatusCode)
	}
}

func TestDeleteResourceKeepsMeasurementsAndStepDedup(t *testing.T) {
	srv, st, _ := newTestServer(t)
	defer srv.Close()

	post := func(path string, v any) map[string]any {
		raw, _ := json.Marshal(v)
		resp, err := http.Post(srv.URL+path, "application/json", bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		out := map[string]any{}
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return out
	}

	post("/api/resources", map[string]any{
		"id": "f1", "family": "Test Sans", "url": "/api/fonts/present.ttf/raw", "format": "truetype",
	})
	_, err := st.UpsertMeasurement(store.Measurement{
		ResourceID: "f1", Strategy: "swap", RegionID: "r1", Diagnostic: store.DiagnosticOK,
	})
	if err != nil {
		t.Fatal(err)
	}

	req, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/resources/f1", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete status = %d", resp.StatusCode)
	}
	var del map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&del)
	if del["measurementsRetained"] != true {
		t.Fatalf("delete must promise retained measurements: %v", del)
	}
	if got := st.ListMeasurements("f1"); len(got) != 1 {
		t.Fatalf("measurement removed by delete: %+v", got)
	}

	step := map[string]any{"runId": "run-9", "resourceId": "f1", "stepKey": "probe",
		"status": "failure", "attempt": 1, "errorCode": "timeout", "durationMs": 1200}
	first := post("/api/steps", step)
	second := post("/api/steps", step)
	if first["deduplicated"] != false || second["deduplicated"] != true {
		t.Fatalf("step append must dedupe retries: first=%v second=%v", first, second)
	}
}
