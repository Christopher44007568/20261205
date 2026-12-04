package main

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"
)

const requestIDPrefix = "req"

type Server struct {
	store    *Store
	idSeq    int
	data     map[string]any
	dataVer  int
}

func NewServer(store *Store) *Server {
	return &Server{
		store: store,
		data:  map[string]any{"items": seedItems()},
	}
}

func (s *Server) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/simulate", s.handleSimulate)
	mux.HandleFunc("GET /api/requests", s.handleRequests)
	mux.HandleFunc("POST /api/requests/reset", s.handleReset)
	mux.HandleFunc("GET /api/data", s.handleData)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleSimulate fails the first `failUntil` attempts of a given origin so
// the browser can demonstrate a bounded, locally-retryable request flow.
func (s *Server) handleSimulate(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	origin := firstNonEmpty(q.Get("origin"), r.Header.Get("X-Request-Origin"), "unknown")
	tabID := firstNonEmpty(q.Get("tabId"), r.Header.Get("X-Tab-Id"), "unknown-tab")
	attempt := atoiOr(q.Get("attempt"), 1)
	failUntil := atoiOr(q.Get("failUntil"), 2)

	s.idSeq++
	rec := SourceRecord{
		ID:        requestIDPrefix + "-" + strconv.Itoa(s.idSeq) + "-" + strconv.FormatInt(time.Now().UnixNano(), 36),
		At:        time.Now().UTC(),
		Origin:    origin,
		TabID:     tabID,
		Method:    http.MethodGet,
		Path:      "/api/simulate",
		Query:     queryMap(q),
		Attempt:   attempt,
		FailUntil: failUntil,
	}

	if attempt < failUntil {
		rec.Status = http.StatusServiceUnavailable
		rec.Result = "failed"
		rec.Note = "transient failure, retry locally"
		_ = s.store.Append(rec)
		writeJSON(w, rec.Status, map[string]any{
			"error":     rec.Note,
			"record":    rec,
			"retryable": true,
		})
		return
	}

	rec.Status = http.StatusOK
	rec.Result = "succeeded"
	rec.Note = "request accepted after " + strconv.Itoa(attempt) + " attempt(s)"
	_ = s.store.Append(rec)
	writeJSON(w, http.StatusOK, map[string]any{
		"record":     rec,
		"retryable":  false,
		"failCount":  s.store.FailCount(origin),
		"serverTime": rec.At,
	})
}

func (s *Server) handleRequests(w http.ResponseWriter, r *http.Request) {
	records := s.store.All()
	origin := r.URL.Query().Get("origin")
	if origin != "" {
		filtered := records[:0]
		for _, rec := range s.store.All() {
			if rec.Origin == origin {
				filtered = append(filtered, rec)
			}
		}
		records = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"count":   len(records),
		"records": records,
	})
}

func (s *Server) handleReset(w http.ResponseWriter, _ *http.Request) {
	if err := s.store.Reset(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "cleared"})
}

func (s *Server) handleData(w http.ResponseWriter, _ *http.Request) {
	s.dataVer++
	writeJSON(w, http.StatusOK, map[string]any{
		"version": s.dataVer,
		"items":   s.data["items"],
	})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func atoiOr(raw string, fallback int) int {
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < 1 {
		return fallback
	}
	return v
}

func queryMap(q map[string][]string) map[string]string {
	out := map[string]string{}
	for k, vals := range q {
	if len(vals) > 0 {
			out[k] = vals[0]
		}
	}
	return out
}

func seedItems() []map[string]string {
	return []map[string]string{
		{"id": "i-1", "name": "订单 #1001", "status": "open"},
		{"id": "i-2", "name": "订单 #1002", "status": "closed"},
		{"id": "i-3", "name": "订单 #1003", "status": "open"},
	}
}
