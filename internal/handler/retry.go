package handler

import (
	"net/http"
	"time"

	"fontflicker/internal/store"
)

// TestEndpointMeta documents the contract of the timeout-retry test endpoint.
type TestEndpointMeta struct {
	Name        string `json:"name"`
	Purpose     string `json:"purpose"`
	MaxAttempts int    `json:"maxAttempts"`
	TimeoutMs   int64  `json:"timeoutMs"`
	Idempotency string `json:"idempotency"`
	SimParam    string `json:"simParam"`
	RetryHeader string `json:"retryHeader"`
}

// timeoutRetry is the Go-written test endpoint that simulates a timed-out
// font delivery followed by a successful resend. It is driven entirely by the
// request token so retries are deterministic and idempotent.
//
// Query params:
//
//	token    - stable idempotency key for one logical font request
//	sim      - "timeout" forces every attempt to time out; default jitters
//	timeoutMs - client-side budget; the server stalls beyond it on attempt 1
func (h *Handler) timeoutRetry(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if token == "" {
		writeErr(w, http.StatusBadRequest, "missing-token",
			"query param token is required for idempotent retries", nil)
		return
	}
	sim := r.URL.Query().Get("sim")
	timeoutMs := parseDurationMs(r.URL.Query().Get("timeoutMs"), 1500).Milliseconds()
	key := "retry:" + token
	attempt := h.bumpAttempt(key)

	meta := TestEndpointMeta{
		Name:        "timeout-retry",
		Purpose:     "simulate font delivery timeout and verify the resend path",
		MaxAttempts: 3,
		TimeoutMs:   timeoutMs,
		Idempotency: "token",
		SimParam:    sim,
		RetryHeader: "X-Retry-Attempt",
	}

	if sim == simTimeout || attempt == 1 {
		select {
		case <-r.Context().Done():
		case <-time.After(time.Duration(timeoutMs+500) * time.Millisecond):
		}
		writeRetryErr(w, attempt, meta, store.DiagnosticTimeout,
			"delivery window elapsed; resend with the same token to trigger delivery")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"metadata": meta,
		"result": map[string]any{
			"token":       token,
			"attempt":     attempt,
			"delivered":   true,
			"diagnostic":  store.DiagnosticOK,
			"serverTime":  time.Now().UTC().Format(time.RFC3339Nano),
			"retryBudget": meta.MaxAttempts - attempt,
		},
	})
}

func writeRetryErr(w http.ResponseWriter, attempt int, meta TestEndpointMeta, code, msg string) {
	writeErr(w, http.StatusGatewayTimeout, code, msg, map[string]any{
		"attempt":        attempt,
		"retryAfterMs":   meta.TimeoutMs,
		"maxAttempts":    meta.MaxAttempts,
		"idempotencyKey": meta.Idempotency,
		"endpoint":       meta.Name,
	})
}
