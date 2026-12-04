// Package api exposes the localized date-range service over HTTP. Every
// failure uses a stable JSON envelope so the frontend can reconcile against
// the same field-level codes it uses locally.
package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"localdaterange/internal/daterange"
	"localdaterange/internal/store"
)

const (
	codeOwnerMismatch = "OWNER_MISMATCH"
	codeNotFound      = "NOT_FOUND"
	codeBadJSON       = "BAD_JSON"
	codeMissingOwner  = "MISSING_OWNER"
)

// Handler wires the store into HTTP routes.
type Handler struct {
	Store *store.Store
}

// Routes builds the service mux.
func (h *Handler) Routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/daterange/query", h.query)
	mux.HandleFunc("POST /api/daterange/validate", h.validate)
	mux.HandleFunc("GET /api/daterange/history", h.history)
	mux.HandleFunc("POST /api/daterange/drafts", h.saveDraft)
	mux.HandleFunc("GET /api/daterange/drafts/{id}", h.getDraft)
	mux.HandleFunc("POST /api/daterange/import", h.importLegacy)
	mux.HandleFunc("GET /api/daterange/meta", h.meta)
	return mux
}

type queryResponse struct {
	StartDate string               `json:"startDate"`
	EndDate   string               `json:"endDate"`
	Timezone  string               `json:"timezone"`
	Locale    string               `json:"locale"`
	Boundary  daterange.Boundaries `json:"boundary"`
	RecordID  string               `json:"recordId"`
}

func (h *Handler) query(w http.ResponseWriter, r *http.Request) {
	owner, ok := requireOwner(w, r)
	if !ok {
		return
	}
	var req daterange.Request
	if !decode(w, r, &req) {
		return
	}
	boundary, err := daterange.Compute(req)
	if err != nil {
		writeValidationError(w, err)
		return
	}
	record := h.Store.AddRecord(owner, store.Record{
		StartDate: req.StartDate,
		EndDate:   req.EndDate,
		Timezone:  req.Timezone,
		Locale:    daterange.CanonicalLocale(req.Locale),
		StartUTC:  boundary.StartString,
		EndUTC:    boundary.EndString,
	})
	writeJSON(w, http.StatusOK, queryResponse{
		StartDate: req.StartDate,
		EndDate:   req.EndDate,
		Timezone:  req.Timezone,
		Locale:    daterange.CanonicalLocale(req.Locale),
		Boundary:  *boundary,
		RecordID:  record.ID,
	})
}

func (h *Handler) validate(w http.ResponseWriter, r *http.Request) {
	var req daterange.Request
	if !decode(w, r, &req) {
		return
	}
	boundary, err := daterange.Compute(req)
	if err != nil {
		writeValidationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"valid":    true,
		"boundary": boundary,
	})
}

func (h *Handler) history(w http.ResponseWriter, r *http.Request) {
	owner, ok := requireOwner(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"records": h.Store.History(owner),
	})
}

func (h *Handler) saveDraft(w http.ResponseWriter, r *http.Request) {
	owner, ok := requireOwner(w, r)
	if !ok {
		return
	}
	var in store.Draft
	if !decode(w, r, &in) {
		return
	}
	draft := h.Store.SaveDraft(owner, in)
	writeJSON(w, http.StatusOK, draft)
}

func (h *Handler) getDraft(w http.ResponseWriter, r *http.Request) {
	owner, ok := requireOwner(w, r)
	if !ok {
		return
	}
	draft, err := h.Store.GetDraft(owner, r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, draft)
}

func (h *Handler) importLegacy(w http.ResponseWriter, r *http.Request) {
	owner, ok := requireOwner(w, r)
	if !ok {
		return
	}
	var op store.LegacyOperation
	if !decode(w, r, &op) {
		return
	}
	draft, err := h.Store.ImportLegacy(owner, op)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"restored": true,
		"draft":    draft,
	})
}

func (h *Handler) meta(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"locales": daterange.SupportedLocales(),
	})
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": "request body must be valid JSON",
			"code":  codeBadJSON,
		})
		return false
	}
	return true
}

func requireOwner(w http.ResponseWriter, r *http.Request) (string, bool) {
	owner := r.Header.Get("X-User-Id")
	if owner == "" {
		owner = r.URL.Query().Get("owner")
	}
	if owner == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]any{
			"error": "missing owner identity",
			"code":  codeMissingOwner,
		})
		return "", false
	}
	return owner, true
}

func writeValidationError(w http.ResponseWriter, err error) {
	var verr *daterange.ValidationError
	if errors.As(err, &verr) {
		writeJSON(w, http.StatusBadRequest, verr)
		return
	}
	writeJSON(w, http.StatusBadRequest, map[string]any{
		"error": err.Error(),
		"code":  "VALIDATION_FAILED",
	})
}

func writeStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrOwnerMismatch):
		writeJSON(w, http.StatusForbidden, map[string]any{
			"error": "record belongs to another user; restore refused",
			"code":  codeOwnerMismatch,
		})
	case errors.Is(err, store.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error": "record not found",
			"code":  codeNotFound,
		})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"error": err.Error(),
			"code":  "INTERNAL",
		})
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
