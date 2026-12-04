package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"icuwb/internal/icu"
	"icuwb/internal/store"
)

// Handler wires the in-memory store and static sample parameters to HTTP.
type Handler struct {
	Store  *store.Store
	Params []store.ParamSet
}

type documentResponse struct {
	Document       *store.Document  `json:"document"`
	SampleParamSet []store.ParamSet `json:"sampleParamSets"`
}

type commitRequest struct {
	BaseVersion   int             `json:"baseVersion"`
	DefaultLocale string          `json:"defaultLocale"`
	Messages      []store.Message `json:"messages"`
}

type validateRequest struct {
	Locale string   `json:"locale"`
	Source string   `json:"source"`
	Params []string `json:"params"`
}

type previewRequest struct {
	Locale string     `json:"locale"`
	Source string     `json:"source"`
	Params icu.Params `json:"params"`
}

// Routes registers every JSON endpoint.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/messages", h.getMessages)
	mux.HandleFunc("POST /api/messages", h.commitMessages)
	mux.HandleFunc("POST /api/validate", h.validate)
	mux.HandleFunc("POST /api/preview", h.preview)
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
}

func (h *Handler) getMessages(w http.ResponseWriter, r *http.Request) {
	version := 0
	if raw := r.URL.Query().Get("version"); raw != "" {
		version, _ = strconv.Atoi(raw)
	}
	doc, err := h.Store.At(version)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, documentResponse{Document: doc, SampleParamSet: h.Params})
}

func (h *Handler) commitMessages(w http.ResponseWriter, r *http.Request) {
	var req commitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}
	doc, err := h.Store.Commit(req.BaseVersion, req.DefaultLocale, req.Messages)
	if err != nil {
		var conflict store.ErrConflict
		if errors.As(err, &conflict) {
			writeJSON(w, http.StatusConflict, map[string]any{
				"error":          err.Error(),
				"currentVersion": conflict.Have,
			})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, documentResponse{Document: doc, SampleParamSet: h.Params})
}

func (h *Handler) validate(w http.ResponseWriter, r *http.Request) {
	var req validateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, icu.Validate(req.Source, req.Locale, req.Params))
}

func (h *Handler) preview(w http.ResponseWriter, r *http.Request) {
	var req previewRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, icu.Format(req.Source, req.Locale, req.Params))
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
