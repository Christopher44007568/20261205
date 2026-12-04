// Package server exposes the converter over HTTP. Conversion is two-phase:
// POST /api/convert plans and returns a job with its loss report; POST
// /api/export confirms or cancels it. The convert endpoint accepts an
// idempotency key so that clients retrying after a timeout receive the same
// job instead of a duplicate, and an optional artificial delay to exercise
// those retry paths.
package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"i18nconv/internal/convert"
)

// Server is the HTTP API.
type Server struct {
	mgr       *convert.Manager
	exportDir string
	mux       *http.ServeMux
}

// New builds a Server. exportDir confines all exported files.
func New(mgr *convert.Manager, exportDir string) *Server {
	s := &Server{mgr: mgr, exportDir: exportDir, mux: http.NewServeMux()}
	s.mux.HandleFunc("GET /api/matrix", s.handleMatrix)
	s.mux.HandleFunc("POST /api/convert", s.handleConvert)
	s.mux.HandleFunc("POST /api/export", s.handleExport)
	s.mux.HandleFunc("POST /api/roundtrip", s.handleRoundtrip)
	return s
}

// Handler returns the root HTTP handler.
func (s *Server) Handler() http.Handler { return s.mux }

type convertRequest struct {
	SourceFormat   string `json:"source_format"`
	TargetFormat   string `json:"target_format"`
	SourceName     string `json:"source_name"`
	Content        string `json:"content"`
	OutputName     string `json:"output_name"`
	IdempotencyKey string `json:"idempotency_key"`
	DelayMillis    int    `json:"delay_ms"` // simulate latency to exercise client retries
}

type convertResponse struct {
	Job      *convert.Job `json:"job"`
	Replayed bool         `json:"replayed"` // true when an idempotent retry returned the existing job
}

func (s *Server) handleMatrix(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, convert.CapabilityMatrix())
}

func (s *Server) handleConvert(w http.ResponseWriter, r *http.Request) {
	var req convertRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if req.DelayMillis > 0 {
		select {
		case <-time.After(time.Duration(req.DelayMillis) * time.Millisecond):
		case <-r.Context().Done():
			return // client gave up; its retry will reuse the idempotency key
		}
	}
	outputName := req.OutputName
	if outputName == "" {
		base := strings.TrimSuffix(filepath.Base(req.SourceName), filepath.Ext(req.SourceName))
		outputName = base + "." + req.TargetFormat
	}
	job, created, err := s.mgr.Plan(convert.PlanRequest{
		SourceFormat:   req.SourceFormat,
		TargetFormat:   req.TargetFormat,
		SourceName:     req.SourceName,
		Content:        []byte(req.Content),
		OutputPath:     filepath.Join(s.exportDir, filepath.Clean(outputName)),
		IdempotencyKey: req.IdempotencyKey,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, convertResponse{Job: job, Replayed: !created})
}

type exportRequest struct {
	JobID   string `json:"job_id"`
	Confirm bool   `json:"confirm"`
	Content string `json:"content"` // original source content, for checkpoint hashing
}

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	var req exportRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if !req.Confirm {
		if err := s.mgr.Cancel(req.JobID); err != nil {
			writeError(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "cancelled"})
		return
	}
	path, err := s.mgr.Confirm(req.JobID, []byte(req.Content))
	if errors.Is(err, convert.ErrExists) {
		writeError(w, http.StatusConflict, err)
		return
	}
	if errors.Is(err, convert.ErrUnknownJob) {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "exported", "path": path})
}

type roundtripRequest struct {
	SourceFormat string `json:"source_format"`
	TargetFormat string `json:"target_format"`
	Content      string `json:"content"`
}

func (s *Server) handleRoundtrip(w http.ResponseWriter, r *http.Request) {
	var req roundtripRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	report, err := convert.RoundTripContent(req.SourceFormat, req.TargetFormat, []byte(req.Content))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
