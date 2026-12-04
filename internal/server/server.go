package server

import (
	"encoding/json"
	"net/http"
	"time"
)

type Server struct {
	store *Store
	mux   *http.ServeMux
}

func New() *Server {
	s := &Server{store: NewStore(), mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler { return s.mux }

// RegisterRoutes mounts the API routes on an externally owned mux.
func (s *Server) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/panel", s.handlePanel)
	mux.HandleFunc("GET /api/records", s.handleRecords)
	mux.HandleFunc("POST /api/batch", s.handleBatch)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, code, reason string) {
	writeJSON(w, status, map[string]string{"error": code, "reason": reason})
}

// PanelStatus is the data backing the reading wake-lock panel.
type PanelStatus struct {
	Policy        string `json:"policy"`
	MaxRetries    int    `json:"maxRetries"`
	ReminderEvery int    `json:"reminderEvery"`
	ServerTime    string `json:"serverTime"`
}

func (s *Server) handlePanel(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	delay := 0
	if _, fail := q["fail"]; fail {
		// Simulated slow failure response so callers can exercise cancel + error UI.
		delay = 250
	}
	if d := q.Get("delay"); d != "" {
		if parsed, err := time.ParseDuration(d); err == nil && parsed > 0 {
			delay = int(parsed / time.Millisecond)
		}
	}
	if delay > 0 {
		timer := time.NewTimer(time.Duration(delay) * time.Millisecond)
		defer timer.Stop()
		select {
		case <-r.Context().Done():
			// Request canceled independently by the caller (AbortController).
			return
		case <-timer.C:
		}
	}
	if _, fail := q["fail"]; fail {
		writeError(w, http.StatusServiceUnavailable, "panel_unavailable",
			"reading wake-lock panel data service is temporarily unavailable")
		return
	}
	writeJSON(w, http.StatusOK, PanelStatus{
		Policy:        "screen-wake-lock-on-focus-reading",
		MaxRetries:    2,
		ReminderEvery: 300,
		ServerTime:    time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *Server) handleRecords(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use GET")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"records": s.store.List()})
}

type batchRequest struct {
	Records []BatchItem `json:"records"`
}

func (s *Server) handleBatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return
	}
	var req batchRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	if len(req.Records) == 0 {
		writeError(w, http.StatusBadRequest, "empty_batch", "records must contain at least one item")
		return
	}
	result, itemErrors, contradicts := s.store.ApplyBatch(req.Records)
	if len(itemErrors) > 0 || len(contradicts) > 0 {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":          "contradictory_batch",
			"reason":         "batch rejected; no records were written",
			"itemErrors":     itemErrors,
			"contradictions": contradicts,
		})
		return
	}
	writeJSON(w, http.StatusOK, result)
}
