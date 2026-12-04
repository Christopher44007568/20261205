package main

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Record struct {
	Key       string `json:"key"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	UpdatedAt string `json:"updatedAt"`
	Status    string `json:"status"`
}

type Transition struct {
	ID        string `json:"id"`
	View      string `json:"view"`
	RecordKey string `json:"recordKey"`
	State     string `json:"state"` // pending | committed
	UpdatedAt string `json:"updatedAt"`
}

type Server struct {
	mu          sync.Mutex
	transitions map[string]*Transition
	seq         atomic.Int64
}

func now() string { return time.Now().UTC().Format(time.RFC3339Nano) }

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func mockRecord(key string) *Record {
	titles := map[string]string{
		"alpha": "晨光笔记", "beta": "接口设计稿", "gamma": "读书清单",
		"delta": "旅行计划", "epsilon": "周报草稿", "zeta": "灵感速记",
	}
	title, ok := titles[key]
	if !ok {
		return nil
	}
	return &Record{
		Key:       key,
		Title:     title,
		Body:      "这是 " + title + " 的正文内容,由 Go 后端按业务键 " + key + " 返回的模拟记录。",
		UpdatedAt: now(),
		Status:    "ok",
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) handleRecord(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimPrefix(r.URL.Path, "/api/records/")
	rec := mockRecord(key)
	if rec == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"status": "not_found", "key": key})
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleTransitions(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.mu.Lock()
		list := make([]*Transition, 0, len(s.transitions))
		for _, t := range s.transitions {
			list = append(list, t)
		}
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "transitions": list})
	case http.MethodPost:
		var body struct {
			View      string `json:"view"`
			RecordKey string `json:"recordKey"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"status": "bad_request"})
			return
		}
		id := "t-" + time.Now().UTC().Format("20060102T150405") + "-" + itoa(s.seq.Add(1))
		t := &Transition{ID: id, View: body.View, RecordKey: body.RecordKey, State: "pending", UpdatedAt: now()}
		s.mu.Lock()
		s.transitions[id] = t
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "id": id})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"status": "method_not_allowed"})
	}
}

func (s *Server) handleTransitionAction(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/transitions/")
	parts := strings.Split(rest, "/")
	if len(parts) != 2 {
		writeJSON(w, http.StatusNotFound, map[string]string{"status": "not_found"})
		return
	}
	id, action := parts[0], parts[1]
	s.mu.Lock()
	t, ok := s.transitions[id]
	if ok {
		switch action {
		case "commit":
			t.State = "committed"
			t.UpdatedAt = now()
		case "cancel":
			delete(s.transitions, id)
		default:
			ok = false
		}
	}
	s.mu.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"status": "not_found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "id": id, "action": action})
}

// handleCleanup removes all pending transitions; called via sendBeacon on pagehide.
func (s *Server) handleCleanup(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	removed := 0
	for id, t := range s.transitions {
		if t.State == "pending" {
			delete(s.transitions, id)
			removed++
		}
	}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "removed": removed})
}

func main() {
	s := &Server{transitions: map[string]*Transition{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/records/", s.handleRecord)
	mux.HandleFunc("/api/transitions", s.handleTransitions)
	mux.HandleFunc("/api/transitions/", s.handleTransitionAction)
	mux.HandleFunc("/api/cleanup", s.handleCleanup)
	mux.Handle("/", http.FileServer(http.Dir("web")))
	addr := "127.0.0.1:8787"
	log.Printf("serving on http://%s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
