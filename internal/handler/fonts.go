// Package handler exposes the font-flicker detector HTTP API.
package handler

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"fontflicker/internal/store"
)

// FontRegistry maps logical font ids to files inside web/assets/fonts.
type FontRegistry struct {
	Dir string
}

// SimFailure modes accepted on /api/fonts/{id}/raw.
const (
	simMissing = "missing" // 404 — font file cannot be found
	simTimeout = "timeout" // server stalls past the client timeout
	simJitter  = "jitter"  // first attempt stalls, retry succeeds
)

// retryState tracks server-side attempts for the jitter simulation.
type retryState struct {
	mu       sync.Mutex
	attempts map[string]int
}

// Handler bundles API dependencies.
type Handler struct {
	Store   *store.Store
	Fonts   FontRegistry
	retries *retryState
}

// New builds a Handler.
func New(st *store.Store, fontDir string) *Handler {
	return &Handler{
		Store:   st,
		Fonts:   FontRegistry{Dir: fontDir},
		retries: &retryState{attempts: map[string]int{}},
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, code, msg string, meta map[string]any) {
	body := map[string]any{"error": map[string]any{"code": code, "message": msg}}
	for k, v := range meta {
		body["error"].(map[string]any)[k] = v
	}
	writeJSON(w, status, body)
}

// Register attaches every route to mux.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/resources", h.listResources)
	mux.HandleFunc("POST /api/resources", h.createResource)
	mux.HandleFunc("DELETE /api/resources/{id}", h.deleteResource)
	mux.HandleFunc("GET /api/measurements", h.listMeasurements)
	mux.HandleFunc("POST /api/measurements", h.upsertMeasurement)
	mux.HandleFunc("PUT /api/measurements/{id}/confirm", h.confirmMeasurement)
	mux.HandleFunc("GET /api/steps", h.listSteps)
	mux.HandleFunc("POST /api/steps", h.appendStep)
	mux.HandleFunc("GET /api/fonts/{id}/raw", h.serveFont)
	mux.HandleFunc("GET /api/test/timeout-retry", h.timeoutRetry)
}

func (h *Handler) listResources(w http.ResponseWriter, r *http.Request) {
	includeDeleted := r.URL.Query().Get("includeDeleted") == "1"
	writeJSON(w, http.StatusOK, map[string]any{"resources": h.Store.ListResources(includeDeleted)})
}

func (h *Handler) createResource(w http.ResponseWriter, r *http.Request) {
	var res store.FontResource
	if err := json.NewDecoder(r.Body).Decode(&res); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid-json", err.Error(), nil)
		return
	}
	if res.ID == "" || res.Family == "" || res.URL == "" {
		writeErr(w, http.StatusBadRequest, "missing-field", "id, family and url are required", nil)
		return
	}
	saved, err := h.Store.CreateResource(res)
	if err != nil {
		writeErr(w, http.StatusConflict, "duplicate-resource", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusCreated, saved)
}

func (h *Handler) deleteResource(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	saved, err := h.Store.SoftDeleteResource(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not-found", err.Error(), map[string]any{"resourceId": id})
		return
	}
	// Measurements are intentionally left untouched.
	writeJSON(w, http.StatusOK, map[string]any{"resource": saved, "measurementsRetained": true})
}

func (h *Handler) listMeasurements(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"measurements": h.Store.ListMeasurements(r.URL.Query().Get("resourceId")),
	})
}

func (h *Handler) upsertMeasurement(w http.ResponseWriter, r *http.Request) {
	var m store.Measurement
	if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid-json", err.Error(), nil)
		return
	}
	if m.ResourceID == "" || m.Strategy == "" || m.RegionID == "" {
		writeErr(w, http.StatusBadRequest, "missing-field",
			"resourceId, strategy and regionId are required", nil)
		return
	}
	saved, err := h.Store.UpsertMeasurement(m)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "store-failure", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (h *Handler) confirmMeasurement(w http.ResponseWriter, r *http.Request) {
	saved, err := h.Store.Confirm(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "not-found", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (h *Handler) listSteps(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"steps": h.Store.ListSteps(r.URL.Query().Get("runId"))})
}

func (h *Handler) appendStep(w http.ResponseWriter, r *http.Request) {
	var rec store.StepRecord
	if err := json.NewDecoder(r.Body).Decode(&rec); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid-json", err.Error(), nil)
		return
	}
	saved, duplicated, err := h.Store.AppendStep(rec)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "store-failure", err.Error(), nil)
		return
	}
	status := http.StatusCreated
	if duplicated {
		status = http.StatusOK
	}
	writeJSON(w, status, map[string]any{"step": saved, "deduplicated": duplicated})
}

// serveFont streams a font file while honouring the ?sim= failure mode used by
// the detector UI to exercise every diagnostic branch.
func (h *Handler) serveFont(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	sim := r.URL.Query().Get("sim")
	delay := parseDurationMs(r.URL.Query().Get("delayMs"), 0)

	if sim == simTimeout {
		h.simulateStall(w, r, parseDurationMs(r.URL.Query().Get("stallMs"), 30000))
		return
	}
	if sim == simJitter {
		attempt := h.bumpAttempt("font:" + id)
		if attempt == 1 {
			h.simulateStall(w, r, parseDurationMs(r.URL.Query().Get("stallMs"), 30000))
			return
		}
	}

	name := filepath.Base(id)
	if strings.Contains(name, "..") {
		writeErr(w, http.StatusBadRequest, "bad-id", "invalid font id", nil)
		return
	}
	data, err := os.ReadFile(filepath.Join(h.Fonts.Dir, name))
	if err != nil {
		writeErr(w, http.StatusNotFound, store.DiagnosticMissingFont,
			"font resource is missing on the server", map[string]any{"fontId": id, "sim": sim})
		return
	}
	if delay > 0 {
		select {
		case <-r.Context().Done():
			return
		case <-time.After(delay):
		}
	}
	sum := sha256.Sum256(data)
	w.Header().Set("Content-Type", "font/ttf")
	w.Header().Set("X-Font-Id", id)
	w.Header().Set("X-Font-Sha256", hex.EncodeToString(sum[:]))
	w.Header().Set("X-Sim", sim)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

func (h *Handler) bumpAttempt(key string) int {
	h.retries.mu.Lock()
	defer h.retries.mu.Unlock()
	h.retries.attempts[key]++
	return h.retries.attempts[key]
}

func (h *Handler) simulateStall(w http.ResponseWriter, r *http.Request, stall time.Duration) {
	select {
	case <-r.Context().Done():
	case <-time.After(stall):
	}
	// Reaching here means the client out-waited the stall; report a 504 so the
	// diagnostic is still "timeout" rather than a silent success.
	writeErr(w, http.StatusGatewayTimeout, store.DiagnosticTimeout,
		"font delivery exceeded the allowed window", map[string]any{"stallMs": stall.Milliseconds()})
}

func parseDurationMs(raw string, fallback int64) time.Duration {
	if raw == "" {
		return time.Duration(fallback) * time.Millisecond
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return time.Duration(fallback) * time.Millisecond
	}
	return time.Duration(v) * time.Millisecond
}
