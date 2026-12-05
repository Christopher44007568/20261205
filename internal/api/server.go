// Package api implements the versioned JSON data service for the
// pseudo-localization preview and serves the embedded browser application.
package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"pseudoloc/internal/pseudo"
	"pseudoloc/internal/store"
)

// Service version markers carried by every response and response header so
// the preview page can compare data revisions.
const (
	ServiceName   = "pseudoloc-preview"
	ServerVersion = "1.0.0"
	APIVersion    = "v1"
)

// Handler wires the store to HTTP routes.
type Handler struct {
	Store *store.Store
}

// ErrorBody is the explicit error payload; failures never render as success.
type ErrorBody struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

// Envelope is the unified response envelope with version markers.
type Envelope struct {
	OK            bool       `json:"ok"`
	Service       string     `json:"service"`
	Version       string     `json:"version"`
	APIVersion    string     `json:"apiVersion"`
	EngineVersion string     `json:"engineVersion,omitempty"`
	DataVersion   int64      `json:"dataVersion"`
	RequestID     string     `json:"requestId,omitempty"`
	Data          any        `json:"data,omitempty"`
	Error         *ErrorBody `json:"error,omitempty"`
}

func newRequestID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (h *Handler) envelope(w http.ResponseWriter, status int, data any, errBody *ErrorBody) {
	env := Envelope{
		OK:            errBody == nil,
		Service:       ServiceName,
		Version:       ServerVersion,
		APIVersion:    APIVersion,
		EngineVersion: pseudo.EngineVersion,
		DataVersion:   h.Store.DataVersion(),
		RequestID:     newRequestID(),
		Data:          data,
		Error:         errBody,
	}
	// Set the data-version header at response time so a committing request
	// advertises the new revision, not the pre-request value.
	w.Header().Set("X-PseudoLoc-Data-Version", strconv.FormatInt(h.Store.DataVersion(), 10))
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(env)
}

func (h *Handler) writeError(w http.ResponseWriter, status int, code, message string, details map[string]any) {
	h.envelope(w, status, nil, &ErrorBody{Code: code, Message: message, Details: details})
}

// VersionMiddleware adds explicit version headers to every response, including
// static assets, for page/tooling comparison.
func (h *Handler) VersionMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-PseudoLoc-Service", ServiceName+"/"+ServerVersion)
		w.Header().Set("X-PseudoLoc-Version", ServerVersion)
		w.Header().Set("X-PseudoLoc-API", APIVersion)
		w.Header().Set("X-PseudoLoc-Data-Version", strconv.FormatInt(h.Store.DataVersion(), 10))
		next.ServeHTTP(w, r)
	})
}

// Routes registers all API routes on mux.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/health", h.handleHealth)
	mux.HandleFunc("GET /api/version", h.handleVersion)
	mux.HandleFunc("GET /api/catalog", h.handleCatalog)
	mux.HandleFunc("POST /api/pseudo/preview", h.handlePreview)
	mux.HandleFunc("GET /api/commits", h.handleListCommits)
	mux.HandleFunc("GET /api/commits/{version}", h.handleGetCommit)
	mux.HandleFunc("POST /api/commits", h.handleCreateCommit)
}

func (h *Handler) handleHealth(w http.ResponseWriter, r *http.Request) {
	h.envelope(w, http.StatusOK, map[string]any{
		"status":        "ok",
		"service":       ServiceName,
		"version":       ServerVersion,
		"apiVersion":    APIVersion,
		"engineVersion": pseudo.EngineVersion,
		"dataVersion":   h.Store.DataVersion(),
	}, nil)
}

func (h *Handler) handleVersion(w http.ResponseWriter, r *http.Request) {
	h.envelope(w, http.StatusOK, map[string]any{
		"service":          ServiceName,
		"serverVersion":    ServerVersion,
		"apiVersion":       APIVersion,
		"engineVersion":    pseudo.EngineVersion,
		"algorithmVersion": pseudo.AlgorithmVersion,
		"dataVersion":      h.Store.DataVersion(),
		"commitCount":      len(h.Store.CommitSummaries()),
		"ratios":           pseudo.Ratios,
	}, nil)
}

func (h *Handler) handleCatalog(w http.ResponseWriter, r *http.Request) {
	h.envelope(w, http.StatusOK, map[string]any{
		"catalogRevision": 1,
		"entries":         h.Store.Catalog(),
	}, nil)
}

type previewItemRequest struct {
	ID     string   `json:"id"`
	Source string   `json:"source"`
	Ratio  *float64 `json:"ratio"`
}

type previewRequest struct {
	Ratio  float64              `json:"ratio"`
	Source string               `json:"source"`
	Items  []previewItemRequest `json:"items"`
}

func (h *Handler) handlePreview(w http.ResponseWriter, r *http.Request) {
	var req previewRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeError(w, http.StatusBadRequest, "bad_json", "request body must be valid JSON", nil)
		return
	}
	items := req.Items
	if len(items) == 0 && strings.TrimSpace(req.Source) != "" {
		items = []previewItemRequest{{Source: req.Source, Ratio: &req.Ratio}}
	}
	if len(items) == 0 {
		h.writeError(w, http.StatusBadRequest, "empty_preview", "provide source or items", nil)
		return
	}
	if len(items) > 500 {
		h.writeError(w, http.StatusBadRequest, "too_many_items", "at most 500 items per request", nil)
		return
	}
	results := make([]pseudo.Result, 0, len(items))
	for _, item := range items {
		if len(item.Source) > 20000 {
			h.writeError(w, http.StatusBadRequest, "source_too_long", "each source must be at most 20000 runes", nil)
			return
		}
		ratio := req.Ratio
		if item.Ratio != nil {
			ratio = *item.Ratio
		}
		result := pseudo.Render(item.Source, ratio)
		if item.ID != "" {
			result.Source = item.Source
		}
		results = append(results, result)
	}
	h.envelope(w, http.StatusOK, map[string]any{
		"engineVersion":    pseudo.EngineVersion,
		"algorithmVersion": pseudo.AlgorithmVersion,
		"results":          results,
	}, nil)
}

func (h *Handler) handleListCommits(w http.ResponseWriter, r *http.Request) {
	h.envelope(w, http.StatusOK, map[string]any{
		"commits": h.Store.CommitSummaries(),
	}, nil)
}

func (h *Handler) handleGetCommit(w http.ResponseWriter, r *http.Request) {
	version, err := strconv.ParseInt(r.PathValue("version"), 10, 64)
	if err != nil || version < 1 {
		h.writeError(w, http.StatusBadRequest, "bad_version", "version must be a positive integer", nil)
		return
	}
	commit, ok := h.Store.CommitAt(version)
	if !ok {
		h.writeError(w, http.StatusNotFound, "commit_not_found", "no committed revision with version "+strconv.FormatInt(version, 10), nil)
		return
	}
	h.envelope(w, http.StatusOK, map[string]any{"commit": commit}, nil)
}

type commitRequest struct {
	BaseDataVersion int64          `json:"baseDataVersion"`
	Note            string         `json:"note"`
	Ratio           float64        `json:"ratio"`
	PseudoEnabled   *bool          `json:"pseudoEnabled"`
	Records         []store.Record `json:"records"`
}

func (h *Handler) handleCreateCommit(w http.ResponseWriter, r *http.Request) {
	var req commitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeError(w, http.StatusBadRequest, "bad_json", "request body must be valid JSON", nil)
		return
	}
	if len(req.Records) == 0 {
		h.writeError(w, http.StatusBadRequest, "empty_commit", "a final submission must contain at least one record; local staging cannot be submitted empty", nil)
		return
	}
	if len(req.Records) > 500 {
		h.writeError(w, http.StatusBadRequest, "too_many_records", "at most 500 records per commit", nil)
		return
	}
	enabled := true
	if req.PseudoEnabled != nil {
		enabled = *req.PseudoEnabled
	}
	for i := range req.Records {
		if strings.TrimSpace(req.Records[i].Source) == "" {
			h.writeError(w, http.StatusBadRequest, "empty_source", "record "+strconv.Itoa(i)+" has an empty source", nil)
			return
		}
		if req.Records[i].Origin == "" {
			req.Records[i].Origin = "manual"
		}
	}
	commit, err := h.Store.Commit(req.BaseDataVersion, req.Note, pseudo.ClampRatio(req.Ratio), enabled, req.Records)
	if err != nil {
		var conflict *store.ConflictError
		if errors.As(err, &conflict) {
			h.writeError(w, http.StatusConflict, "version_conflict", err.Error(), map[string]any{
				"currentDataVersion": conflict.CurrentDataVersion,
				"baseDataVersion":    req.BaseDataVersion,
			})
			return
		}
		h.writeError(w, http.StatusInternalServerError, "commit_failed", err.Error(), nil)
		return
	}
	h.envelope(w, http.StatusCreated, map[string]any{"commit": commit}, nil)
}
