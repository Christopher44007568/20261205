package nrpa

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"
)

// Server bundles the mock API dependencies.
type Server struct {
	Ledger  *Ledger
	started time.Time
}

// NewServer creates a mock API server with a fresh ledger.
func NewServer() *Server {
	return &Server{Ledger: NewLedger(), started: time.Now()}
}

// Handler returns the HTTP mux with all API routes. Static assets are wired
// by the cmd/server entrypoint via SetStaticHandler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/nrpa/version", s.handleVersion)
	mux.HandleFunc("POST /api/nrpa/batches", s.handleCreateBatch)
	mux.HandleFunc("POST /api/nrpa/branches/resolve", s.handleResolveBranch)
	mux.HandleFunc("GET /api/nrpa/batches", s.handleListBatches)
	mux.HandleFunc("GET /api/nrpa/batches/{id}", s.handleGetBatch)
	return mux
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	s.writeOK(w, r, map[string]any{
		"status": "ok",
		"uptimeSeconds": int(time.Since(s.started).Seconds()),
		"version":       NewVersionInfo(),
	})
}

func (s *Server) handleVersion(w http.ResponseWriter, r *http.Request) {
	s.writeOK(w, r, NewVersionInfo())
}

type createBatchRequest struct {
	BatchID  string        `json:"batchId"`
	Epoch    int           `json:"epoch"`
	Trigger  string        `json:"trigger"`
	Branches []BranchSpec  `json:"branches"`
}

func (s *Server) handleCreateBatch(w http.ResponseWriter, r *http.Request) {
	var req createBatchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.writeError(w, r, http.StatusBadRequest, "bad_request", "请求体不是合法 JSON", nil)
		return
	}
	if req.BatchID == "" {
		req.BatchID = "batch-" + newRequestID()
	}
	if len(req.Branches) == 0 {
		s.writeError(w, r, http.StatusBadRequest, "empty_branches", "批次至少包含一个动画分支", nil)
		return
	}
	snap := s.Ledger.CreateBatch(req.BatchID, req.Epoch, req.Trigger, req.Branches)
	s.writeOK(w, r, map[string]any{"batch": snap})
}

type resolveRequest struct {
	BatchID   string         `json:"batchId"`
	BranchID  string         `json:"branchId"`
	DelayMS   int            `json:"delayMs"`
	Fail      bool           `json:"fail"`
	Epoch     int            `json:"epoch"`
	Attempt   int            `json:"attempt"`
	ErrorCode string         `json:"errorCode"`
	Message   string         `json:"message"`
	Details   map[string]any `json:"details"`
}

func (s *Server) handleResolveBranch(w http.ResponseWriter, r *http.Request) {
	var req resolveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.writeError(w, r, http.StatusBadRequest, "bad_request", "请求体不是合法 JSON", nil)
		return
	}
	if req.BatchID == "" || req.BranchID == "" {
		s.writeError(w, r, http.StatusBadRequest, "missing_branch", "batchId 与 branchId 必填",
			map[string]any{"batchId": req.BatchID, "branchId": req.BranchID})
		return
	}
	if req.DelayMS < 0 {
		req.DelayMS = 0
	}
	if req.DelayMS > 4000 {
		req.DelayMS = 4000
	}
	// Simulated branch latency: this is what makes "late results" observable.
	if req.DelayMS > 0 {
		select {
		case <-time.After(time.Duration(req.DelayMS) * time.Millisecond):
		case <-r.Context().Done():
			return
		}
	}

	rec, snap, _ := s.Ledger.ResolveBranch(
		req.BatchID, req.BranchID, req.Fail, req.DelayMS,
		req.ErrorCode, req.Message, req.Details,
	)
	s.writeOK(w, r, BranchResult{BatchID: req.BatchID, Branch: rec, Batch: &snap})
}

func (s *Server) handleListBatches(w http.ResponseWriter, r *http.Request) {
	s.writeOK(w, r, map[string]any{"batches": s.Ledger.ListBatches()})
}

func (s *Server) handleGetBatch(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	snap, ok := s.Ledger.GetBatch(id)
	if !ok {
		s.writeError(w, r, http.StatusNotFound, "batch_not_found", "动画批次不存在",
			map[string]any{"batchId": id})
		return
	}
	s.writeOK(w, r, map[string]any{"batch": snap})
}

// writeOK serializes the versioned envelope and reconciliation headers.
func (s *Server) writeOK(w http.ResponseWriter, r *http.Request, data any) {
	info := NewVersionInfo()
	seq := s.Ledger.NextSeq()
	env := Envelope{
		OK:              true,
		Service:         info.Service,
		Version:         info.ServiceVersion,
		APIVersion:      info.APIVersion,
		ResponseVersion: info.ResponseVersion,
		ResponseSeq:     seq,
		RequestID:       newRequestID(),
		Data:            data,
	}
	writeEnvelope(w, http.StatusOK, env)
}

func (s *Server) writeError(w http.ResponseWriter, r *http.Request, status int, code, msg string, details map[string]any) {
	info := NewVersionInfo()
	env := Envelope{
		OK:              false,
		Service:         info.Service,
		Version:         info.ServiceVersion,
		APIVersion:      info.APIVersion,
		ResponseVersion: info.ResponseVersion,
		ResponseSeq:     s.Ledger.NextSeq(),
		RequestID:       newRequestID(),
		Error:           &APIError{Code: code, Message: msg, Details: details},
	}
	writeEnvelope(w, status, env)
}

func writeEnvelope(w http.ResponseWriter, status int, env Envelope) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set(HeaderService, env.Service)
	w.Header().Set(HeaderVersion, env.Version)
	w.Header().Set(HeaderAPIVersion, env.APIVersion)
	w.Header().Set(HeaderResponseVer, env.ResponseVersion)
	w.Header().Set(HeaderResponseSeq, strconv.FormatUint(env.ResponseSeq, 10))
	w.Header().Set(HeaderRequestID, env.RequestID)
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(env); err != nil {
		log.Printf("nrpa: encode envelope: %v", err)
	}
}

// NextSeq exposes the ledger monotonic counter for envelope sequencing.
func (l *Ledger) NextSeq() uint64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.nextSeq()
}

func newRequestID() string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return time.Now().Format("150405.000000")
	}
	return hex.EncodeToString(b)
}

// ErrShutdown is returned by Run when the listener is closed.
var ErrShutdown = errors.New("server shutdown")
