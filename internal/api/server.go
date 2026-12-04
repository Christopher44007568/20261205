// Package api wires HTTP routes to the sample store and the media-query parser.
package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"mqbuilder/internal/store"
)

// Server holds shared dependencies for every handler.
type Server struct {
	Store *store.Store
	Mux   *http.ServeMux
}

// New constructs the routed HTTP server.
func New(st *store.Store) *Server {
	s := &Server{Store: st, Mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) routes() {
	s.Mux.HandleFunc("GET /api/samples", s.handleLatestSample)
	s.Mux.HandleFunc("GET /api/samples/history", s.handleHistory)
	s.Mux.HandleFunc("POST /api/samples/revision", s.handlePublishRevision)
	s.Mux.HandleFunc("POST /api/queries/validate", s.handleValidate)
	s.Mux.HandleFunc("GET /api/selections", s.handleListSelections)
	s.Mux.HandleFunc("POST /api/selections", s.handleConfirm)
	s.Mux.HandleFunc("DELETE /api/selections/{bizId}/{componentId}", s.handleRelease)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"error": code, "message": message})
}

// handleLatestSample returns the newest sample revision.
//
// 200 = sample found; 404 with "not_found" = business id exists but has zero
// records (distinct from failure); 502 with "upstream_failure" = simulated
// interface/transport failure.
func (s *Server) handleLatestSample(w http.ResponseWriter, r *http.Request) {
	bizID := strings.TrimSpace(r.URL.Query().Get("bizId"))
	if bizID == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "bizId query parameter is required")
		return
	}
	if isFailingID(bizID) || s.Store.Failing(bizID) {
		writeError(w, http.StatusBadGateway, "upstream_failure",
			"sample interface failed for "+bizID+"; this is an interface failure, not an empty record")
		return
	}
	sample, err := s.Store.Latest(bizID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found",
			"no sample record for business id "+bizID)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"sample": sample,
	})
}

// isFailingID treats the BIZ-ERR-* prefix as a permanently broken upstream,
// so the demo can show the failure branch without toggling state.
func isFailingID(bizID string) bool {
	return strings.HasPrefix(bizID, "BIZ-ERR")
}
