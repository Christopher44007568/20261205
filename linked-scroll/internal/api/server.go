// Package api exposes the linked-scroll controller over HTTP. Every response
// carries a request id so concurrent callers can correlate their own output.
package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"linkedscroll/internal/mapping"
	"linkedscroll/internal/model"
	"linkedscroll/internal/service"
)

// Server wires the service manager to HTTP handlers.
type Server struct {
	manager *service.Manager
	mux     *http.ServeMux
	webDir  string
}

// NewServer creates the API server and registers all routes.
func NewServer(manager *service.Manager, webDir string) *Server {
	server := &Server{manager: manager, mux: http.NewServeMux(), webDir: webDir}
	server.routes()
	return server
}

// Handler returns the root HTTP handler.
func (s *Server) Handler() http.Handler {
	return s.mux
}

// envelope is the common response wrapper used for request isolation.
type envelope struct {
	RequestID string      `json:"requestId"`
	SessionID string      `json:"sessionId,omitempty"`
	OK        bool        `json:"ok"`
	Data      interface{} `json:"data,omitempty"`
	Error     string      `json:"error,omitempty"`
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/docs", s.handleDocs)
	s.mux.HandleFunc("POST /api/sessions", s.handleCreateSession)
	s.mux.HandleFunc("GET /api/sessions/{id}", s.handleSession)
	s.mux.HandleFunc("GET /api/sessions/{id}/traces", s.handleTraces)
	s.mux.HandleFunc("PUT /api/sessions/{id}/strategy", s.handleStrategy)
	s.mux.HandleFunc("PUT /api/sessions/{id}/object", s.handleObject)
	s.mux.HandleFunc("PUT /api/sessions/{id}/pause", s.handlePause)
	s.mux.HandleFunc("PUT /api/sessions/{id}/collapse", s.handleCollapse)
	s.mux.HandleFunc("POST /api/sessions/{id}/map-offset", s.handleMapOffset)
	s.mux.HandleFunc("POST /api/sessions/{id}/jump", s.handleJump)
	s.mux.HandleFunc("POST /api/sessions/{id}/footnote", s.handleFootnote)
	s.mux.HandleFunc("POST /api/sessions/{id}/search", s.handleSearch)
	s.mux.HandleFunc("GET /api/sessions/{id}/search", s.handleSearchStatus)

	if s.webDir != "" {
		s.mux.Handle("GET /", http.FileServer(http.Dir(s.webDir)))
	}
}

func requestID(r *http.Request) string {
	if id := r.Header.Get("X-Request-ID"); id != "" {
		return id
	}
	return "req-" + strconv.FormatInt(time.Now().UnixNano(), 36)
}

func writeJSON(w http.ResponseWriter, status int, body envelope) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, r *http.Request, status int, sessionID, message string) {
	writeJSON(w, status, envelope{RequestID: requestID(r), SessionID: sessionID, OK: false, Error: message})
}

func decode(r *http.Request, target interface{}) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}

func (s *Server) session(w http.ResponseWriter, r *http.Request) (*service.Session, bool) {
	id := r.PathValue("id")
	session, ok := s.manager.Session(id)
	if !ok {
		writeError(w, r, http.StatusNotFound, id, "session not found")
		return nil, false
	}
	return session, true
}

func (s *Server) handleDocs(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, envelope{RequestID: requestID(r), OK: true, Data: s.manager.Catalog()})
}

type createSessionRequest struct {
	ID      string `json:"id"`
	LeftID  string `json:"leftDocId"`
	RightID string `json:"rightDocId"`
}

func (s *Server) handleCreateSession(w http.ResponseWriter, r *http.Request) {
	var req createSessionRequest
	if err := decode(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "", "invalid JSON: "+err.Error())
		return
	}
	if req.ID == "" {
		writeError(w, r, http.StatusBadRequest, "", "session id is required")
		return
	}
	session, err := s.manager.CreateSession(req.ID, req.LeftID, req.RightID)
	if err != nil {
		writeError(w, r, http.StatusConflict, req.ID, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, envelope{
		RequestID: requestID(r), SessionID: session.ID(), OK: true, Data: session.Snapshot(),
	})
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	session, ok := s.session(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, envelope{
		RequestID: requestID(r), SessionID: session.ID(), OK: true, Data: session.Snapshot(),
	})
}

func (s *Server) handleTraces(w http.ResponseWriter, r *http.Request) {
	sessionID := r.PathValue("id")
	traces, err := s.manager.Traces(sessionID)
	if err != nil {
		writeError(w, r, http.StatusNotFound, sessionID, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, envelope{RequestID: requestID(r), SessionID: sessionID, OK: true, Data: traces})
}

type strategyRequest struct {
	Strategy model.Strategy `json:"strategy"`
}

func (s *Server) handleStrategy(w http.ResponseWriter, r *http.Request) {
	session, ok := s.session(w, r)
	if !ok {
		return
	}
	var req strategyRequest
	if err := decode(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, session.ID(), err.Error())
		return
	}
	view, err := session.SetStrategy(req.Strategy)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, session.ID(), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, envelope{RequestID: requestID(r), SessionID: session.ID(), OK: true, Data: view})
}

type objectRequest struct {
	Side model.Side `json:"side"`
	Doc  string     `json:"docId"`
}

func (s *Server) handleObject(w http.ResponseWriter, r *http.Request) {
	session, ok := s.session(w, r)
	if !ok {
		return
	}
	var req objectRequest
	if err := decode(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, session.ID(), err.Error())
		return
	}
	view, err := session.SetObject(req.Side, req.Doc)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, session.ID(), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, envelope{RequestID: requestID(r), SessionID: session.ID(), OK: true, Data: view})
}

type pauseRequest struct {
	Paused bool `json:"paused"`
}

func (s *Server) handlePause(w http.ResponseWriter, r *http.Request) {
	session, ok := s.session(w, r)
	if !ok {
		return
	}
	var req pauseRequest
	if err := decode(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, session.ID(), err.Error())
		return
	}
	view := session.SetPaused(req.Paused)
	writeJSON(w, http.StatusOK, envelope{RequestID: requestID(r), SessionID: session.ID(), OK: true, Data: view})
}

type collapseRequest struct {
	Side      model.Side `json:"side"`
	BlockID   string     `json:"blockId"`
	Collapsed bool       `json:"collapsed"`
}

func (s *Server) handleCollapse(w http.ResponseWriter, r *http.Request) {
	session, ok := s.session(w, r)
	if !ok {
		return
	}
	var req collapseRequest
	if err := decode(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, session.ID(), err.Error())
		return
	}
	view, err := session.SetCollapsed(req.Side, req.BlockID, req.Collapsed)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, session.ID(), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, envelope{RequestID: requestID(r), SessionID: session.ID(), OK: true, Data: view})
}

type mapOffsetRequest struct {
	Side   model.Side `json:"side"`
	Offset float64    `json:"offset"`
}

func (s *Server) handleMapOffset(w http.ResponseWriter, r *http.Request) {
	session, ok := s.session(w, r)
	if !ok {
		return
	}
	var req mapOffsetRequest
	if err := decode(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, session.ID(), err.Error())
		return
	}
	position, skipEvent := session.MapOffset(req.Side, req.Offset)
	writeJSON(w, http.StatusOK, envelope{
		RequestID: requestID(r), SessionID: session.ID(), OK: true,
		Data: map[string]interface{}{"position": position, "skipped": skipEvent},
	})
}

type jumpRequest struct {
	Side    model.Side `json:"side"`
	BlockID string     `json:"blockId"`
}

func (s *Server) handleJump(w http.ResponseWriter, r *http.Request) {
	session, ok := s.session(w, r)
	if !ok {
		return
	}
	var req jumpRequest
	if err := decode(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, session.ID(), err.Error())
		return
	}
	position := session.ResolveJump(req.Side, req.BlockID)
	writeJSON(w, http.StatusOK, envelope{
		RequestID: requestID(r), SessionID: session.ID(), OK: true, Data: position,
	})
}

func (s *Server) handleFootnote(w http.ResponseWriter, r *http.Request) {
	session, ok := s.session(w, r)
	if !ok {
		return
	}
	var req jumpRequest
	if err := decode(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, session.ID(), err.Error())
		return
	}
	position, err := session.ResolveFootnote(req.Side, req.BlockID)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, session.ID(), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, envelope{
		RequestID: requestID(r), SessionID: session.ID(), OK: true,
		Data: map[string]interface{}{"position": position, "target": mapping.Position(position)},
	})
}

type searchRequest struct {
	RequestID string     `json:"requestId"`
	Side      model.Side `json:"side"`
	Query     string     `json:"query"`
	DelayMS   int        `json:"delayMs"`
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	session, ok := s.session(w, r)
	if !ok {
		return
	}
	var req searchRequest
	if err := decode(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, session.ID(), err.Error())
		return
	}
	if req.RequestID == "" {
		req.RequestID = requestID(r)
	}
	delay := time.Duration(req.DelayMS) * time.Millisecond
	if delay <= 0 {
		delay = 250 * time.Millisecond
	}
	start, err := session.StartSearch(req.RequestID, req.Side, req.Query, delay)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, session.ID(), err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, envelope{
		RequestID: requestID(r), SessionID: session.ID(), OK: true, Data: start,
	})
}

func (s *Server) handleSearchStatus(w http.ResponseWriter, r *http.Request) {
	session, ok := s.session(w, r)
	if !ok {
		return
	}
	reqID := r.URL.Query().Get("requestId")
	if reqID != "" {
		outcome := session.WaitForSearch(reqID)
		writeJSON(w, http.StatusOK, envelope{
			RequestID: requestID(r), SessionID: session.ID(), OK: true, Data: outcome,
		})
		return
	}
	activeID, running := session.ActiveSearch()
	writeJSON(w, http.StatusOK, envelope{
		RequestID: requestID(r), SessionID: session.ID(), OK: true,
		Data: map[string]interface{}{"activeRequestId": activeID, "running": running,
			"lastResult": session.LastResult()},
	})
}
