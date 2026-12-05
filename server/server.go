package server

import (
	"encoding/json"
	"errors"
	"net/http"

	"readingreturn/rrm"
)

// Server 把 rrm.Manager 包装为 HTTP 数据服务。
type Server struct {
	Manager *rrm.Manager
}

func New(mgr *rrm.Manager) *Server {
	return &Server{Manager: mgr}
}

// Handler 注册全部路由，仅依赖标准库，保证样例可复现。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.health)
	mux.HandleFunc("GET /state", s.getState)

	mux.HandleFunc("PUT /books/{bookID}", s.upsertBook)
	mux.HandleFunc("GET /books/{bookID}", s.getBook)
	mux.HandleFunc("PUT /books/{bookID}/chapters/{chapterID}", s.putChapter)
	mux.HandleFunc("DELETE /books/{bookID}/chapters/{chapterID}", s.deleteChapter)

	mux.HandleFunc("POST /books/{bookID}/points", s.createPoint)
	mux.HandleFunc("GET /books/{bookID}/points", s.listPoints)
	mux.HandleFunc("GET /points/{id}", s.getPoint)
	mux.HandleFunc("POST /points/{id}/consume", s.consumePoint)
	mux.HandleFunc("POST /points/{id}/dismiss", s.dismissPoint)
	mux.HandleFunc("POST /points/clear-invalid", s.clearInvalid)

	mux.HandleFunc("PUT /books/{bookID}/progress/{chapterID}", s.saveProgress)
	mux.HandleFunc("GET /books/{bookID}/progress", s.listProgress)
	mux.HandleFunc("DELETE /books/{bookID}/progress/{chapterID}", s.dismissProgress)

	mux.HandleFunc("POST /books/{bookID}/restore/bundle", s.buildBundle)
	mux.HandleFunc("GET /restore/{snapshotID}", s.getSnapshot)
	mux.HandleFunc("POST /restore/{snapshotID}/visible", s.markVisible)
	mux.HandleFunc("POST /restore/{snapshotID}/items/{itemID}/restore", s.restoreItem)
	mux.HandleFunc("POST /restore/{snapshotID}/items/{itemID}/dismiss", s.dismissItem)
	mux.HandleFunc("POST /restore/{snapshotID}/close", s.closeBundle)

	return mux
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) getState(w http.ResponseWriter, _ *http.Request) {
	state := s.Manager.Snapshot()
	writeJSON(w, http.StatusOK, state)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	if errors.Is(err, rrm.ErrNotFound) {
		status = http.StatusNotFound
	} else {
		status = http.StatusBadRequest
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json: " + err.Error()})
		return false
	}
	return true
}
