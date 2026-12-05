package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"
)

// StubMode controls how the API stub answers requests.
type StubMode string

const (
	ModeSuccess StubMode = "success"
	ModeOffline StubMode = "offline"
	ModeTimeout StubMode = "timeout"
)

// SessionDoc is the persisted presentation session kept server side.
// Timer state and fullscreen state live in independent sections so a
// paused timer can never be implicitly reset by a fullscreen transition.
type SessionDoc struct {
	LastPage    int    `json:"lastPage"`
	NotesOpen   bool   `json:"notesOpen"`
	TimerPaused bool   `json:"timerPaused"`
	ElapsedMs   int64  `json:"elapsedMs"`
	Fullscreen  bool   `json:"fullscreen"`
	UpdatedAt   string `json:"updatedAt"`
}

type stubStore struct {
	mu      sync.RWMutex
	mode    StubMode
	session SessionDoc
}

func newStubStore() *stubStore {
	return &stubStore{
		mode: ModeSuccess,
		session: SessionDoc{
			LastPage:  1,
			UpdatedAt: time.Now().UTC().Format(time.RFC3339),
		},
	}
}

// envelope is the common response shape. Metadata is always present, even
// on failures, so the client can distinguish offline / timeout / success.
type envelope struct {
	OK       bool            `json:"ok"`
	Mode     StubMode        `json:"mode"`
	Data     json.RawMessage `json:"data,omitempty"`
	Error    *stubError      `json:"error,omitempty"`
	Metadata stubMetadata    `json:"metadata"`
}

type stubError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type stubMetadata struct {
	ServerTime string `json:"serverTime"`
	RequestID  string `json:"requestId"`
	Mode       string `json:"mode"`
	LatencyMs  int64  `json:"latencyMs"`
	Path       string `json:"path"`
}

func (s *stubStore) writeJSON(w http.ResponseWriter, status int, env envelope) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(env)
}

func (s *stubStore) currentMode() StubMode {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.mode
}

// applyMode handles the shared offline / timeout behavior for every data
// endpoint. It returns false when the caller must stop processing.
func (s *stubStore) applyMode(w http.ResponseWriter, r *http.Request, start time.Time, reqID string) bool {
	mode := s.currentMode()
	meta := stubMetadata{
		ServerTime: time.Now().UTC().Format(time.RFC3339),
		RequestID:  reqID,
		Mode:       string(mode),
		LatencyMs:  time.Since(start).Milliseconds(),
		Path:       r.URL.Path,
	}
	switch mode {
	case ModeOffline:
		s.writeJSON(w, http.StatusServiceUnavailable, envelope{
			OK:       false,
			Mode:     mode,
			Error:    &stubError{Code: "OFFLINE", Message: "接口已切换到离线模式"},
			Metadata: meta,
		})
		return false
	case ModeTimeout:
		// Simulate a gateway timeout rather than hanging forever so test
		// suites stay fast; the client also enforces its own deadline.
		s.writeJSON(w, http.StatusGatewayTimeout, envelope{
			OK:       false,
			Mode:     mode,
			Error:    &stubError{Code: "TIMEOUT", Message: "接口桩模拟超时"},
			Metadata: meta,
		})
		return false
	}
	return true
}

func validMode(mode StubMode) bool {
	switch mode {
	case ModeSuccess, ModeOffline, ModeTimeout:
		return true
	}
	return false
}

func (s *stubStore) handleMode(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	reqID := requestID(r)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	switch r.Method {
	case http.MethodGet:
		mode := s.currentMode()
		raw, _ := json.Marshal(map[string]string{"mode": string(mode)})
		s.writeJSON(w, http.StatusOK, envelope{
			OK:   true,
			Mode: mode,
			Data: raw,
			Metadata: stubMetadata{
				ServerTime: time.Now().UTC().Format(time.RFC3339),
				RequestID:  reqID,
				Mode:       string(mode),
				LatencyMs:  time.Since(start).Milliseconds(),
				Path:       r.URL.Path,
			},
		})
	case http.MethodPut, http.MethodPost:
		var body struct {
			Mode StubMode `json:"mode"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || !validMode(body.Mode) {
			s.writeJSON(w, http.StatusBadRequest, envelope{
				OK:    false,
				Mode:  s.currentMode(),
				Error: &stubError{Code: "BAD_REQUEST", Message: "mode 必须是 success、offline 或 timeout"},
				Metadata: stubMetadata{
					ServerTime: time.Now().UTC().Format(time.RFC3339),
					RequestID: reqID, Path: r.URL.Path,
					LatencyMs: time.Since(start).Milliseconds(),
				},
			})
			return
		}
		s.mu.Lock()
		s.mode = body.Mode
		s.mu.Unlock()
		raw, _ := json.Marshal(map[string]string{"mode": string(body.Mode)})
		s.writeJSON(w, http.StatusOK, envelope{
			OK:   true,
			Mode: body.Mode,
			Data: raw,
			Metadata: stubMetadata{
				ServerTime: time.Now().UTC().Format(time.RFC3339),
				RequestID: reqID, Mode: string(body.Mode),
				Path: r.URL.Path, LatencyMs: time.Since(start).Milliseconds(),
			},
		})
	default:
	w.Header().Set("Allow", "GET, PUT, POST, OPTIONS")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func requestID(r *http.Request) string {
	if id := strings.TrimSpace(r.Header.Get("X-Request-ID")); id != "" {
		return id
	}
	return time.Now().UTC().Format("20060102T150405.000000000")
}
