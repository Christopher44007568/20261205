// Package server wires the local focus-visibility editor HTTP API.
package server

import (
	"encoding/json"
	"io"
	"net/http"

	"focuseditor/internal/policy"
)

// Server holds the API dependencies.
type Server struct {
	Store    *policy.Store
	StaticFS http.Handler
	mux      *http.ServeMux
}

// New builds a mux exposing the editor API and static assets.
func New(store *policy.Store, staticFS http.Handler) *Server {
	s := &Server{Store: store, StaticFS: staticFS}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/policy", s.handleGetPolicy)
	mux.HandleFunc("PUT /api/policy", s.handlePutPolicy)
	mux.HandleFunc("POST /api/policy/import", s.handleImport)
	mux.HandleFunc("POST /api/policy/reset", s.handleReset)
	mux.HandleFunc("GET /api/themes", s.handleThemes)
	mux.Handle("/", staticFS)
	s.mux = mux
	return s
}

// Handler returns the root http.Handler.
func (s *Server) Handler() http.Handler { return s.mux }

// response is the fixed-order envelope for every API reply.
type response struct {
	Status  string         `json:"status"`
	Code    int            `json:"code"`
	Message string         `json:"message"`
	Policy  *policy.Policy `json:"policy,omitempty"`
	Themes  []policy.Theme `json:"themes,omitempty"`
	Issues  []policy.Issue `json:"issues,omitempty"`
}

func writeJSON(w http.ResponseWriter, code int, resp response) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, response{Status: "ok", Code: http.StatusOK, Message: "focus-visibility editor is running"})
}

func (s *Server) handleGetPolicy(w http.ResponseWriter, _ *http.Request) {
	active := s.Store.Active()
	writeJSON(w, http.StatusOK, response{
		Status: "ok", Code: http.StatusOK, Message: "active policy", Policy: &active,
	})
}

func (s *Server) handlePutPolicy(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, response{Status: "error", Code: http.StatusBadRequest, Message: "unreadable request body"})
		return
	}
	var candidate policy.Policy
	if err := json.Unmarshal(body, &candidate); err != nil {
		writeJSON(w, http.StatusBadRequest, response{Status: "error", Code: http.StatusBadRequest, Message: "invalid policy document: " + err.Error()})
		return
	}
	active, issues, err := s.Store.Replace(candidate)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, response{
			Status: "error", Code: http.StatusUnprocessableEntity,
			Message: "policy rejected; previous strategy retained", Issues: issues, Policy: &active,
		})
		return
	}
	writeJSON(w, http.StatusOK, response{Status: "ok", Code: http.StatusOK, Message: "policy applied", Policy: &active})
}

func (s *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, response{Status: "error", Code: http.StatusBadRequest, Message: "unreadable import body"})
		return
	}
	active, issues, err := s.Store.Import(body)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, response{
			Status: "error", Code: http.StatusUnprocessableEntity,
			Message: "import failed; old strategy retained: " + err.Error(),
			Issues:  issues, Policy: &active,
		})
		return
	}
	writeJSON(w, http.StatusOK, response{Status: "ok", Code: http.StatusOK, Message: "strategy imported atomically", Policy: &active})
}

func (s *Server) handleReset(w http.ResponseWriter, _ *http.Request) {
	active, err := s.Store.Reset()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Status: "error", Code: http.StatusInternalServerError, Message: err.Error(), Policy: &active})
		return
	}
	writeJSON(w, http.StatusOK, response{Status: "ok", Code: http.StatusOK, Message: "reset to startup policy", Policy: &active})
}

func (s *Server) handleThemes(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, response{
		Status: "ok", Code: http.StatusOK, Message: "local read-only themes", Themes: s.Store.Themes(),
	})
}
