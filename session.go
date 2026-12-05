package main

import (
	"encoding/json"
	"net/http"
	"time"
)

func (s *stubStore) handleSession(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	reqID := requestID(r)
	if !s.applyMode(w, r, start, reqID) {
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.mu.RLock()
		session := s.session
		s.mu.RUnlock()
		raw, _ := json.Marshal(session)
		s.writeJSON(w, http.StatusOK, envelope{
			OK:       true,
			Mode:     s.currentMode(),
			Data:     raw,
			Metadata: s.meta(r, start, reqID),
		})
	case http.MethodPut:
		var patch SessionDoc
		if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
			s.writeJSON(w, http.StatusBadRequest, envelope{
				OK:       false,
				Mode:     s.currentMode(),
				Error:    &stubError{Code: "BAD_REQUEST", Message: "会话数据不是合法 JSON"},
				Metadata: s.meta(r, start, reqID),
			})
			return
		}
		patch.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		s.mu.Lock()
		s.session = patch
		s.mu.Unlock()
		raw, _ := json.Marshal(patch)
		s.writeJSON(w, http.StatusOK, envelope{
			OK:       true,
			Mode:     s.currentMode(),
			Data:     raw,
			Metadata: s.meta(r, start, reqID),
		})
	default:
		w.Header().Set("Allow", "GET, PUT, OPTIONS")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *stubStore) meta(r *http.Request, start time.Time, reqID string) stubMetadata {
	mode := s.currentMode()
	return stubMetadata{
		ServerTime: time.Now().UTC().Format(time.RFC3339),
		RequestID:  reqID,
		Mode:       string(mode),
		LatencyMs:  time.Since(start).Milliseconds(),
		Path:       r.URL.Path,
	}
}

// handleHealth is always available, even in offline mode, so the UI can
// tell "network down" apart from "stub switched to offline".
func (s *stubStore) handleHealth(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	s.writeJSON(w, http.StatusOK, envelope{
		OK:   true,
		Mode: s.currentMode(),
		Data: json.RawMessage(`{"status":"up"}`),
		Metadata: stubMetadata{
			ServerTime: time.Now().UTC().Format(time.RFC3339),
			RequestID: requestID(r),
			Mode:      string(s.currentMode()),
			LatencyMs: time.Since(start).Milliseconds(),
			Path:      r.URL.Path,
		},
	})
}
