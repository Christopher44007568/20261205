package main

import (
	"encoding/json"
	"net/http"
)

type Server struct {
	store *Store
	mux   *http.ServeMux
}

func NewServer(store *Store) *Server {
	s := &Server{store: store, mux: http.NewServeMux()}
	s.mux.HandleFunc("GET /api/orchestrator/actions", s.handleGetActions)
	s.mux.HandleFunc("GET /api/orchestrator/versions", s.handleVersions)
	s.mux.HandleFunc("POST /api/orchestrator/sync", s.handleSync)
	s.mux.HandleFunc("POST /api/orchestrator/import", s.handleImport)
	s.mux.Handle("/", http.FileServer(http.Dir("web")))
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// handleGetActions 按版本返回键盘演示动作数据，?version=vN 指定版本，缺省为当前版本。
func (s *Server) handleGetActions(w http.ResponseWriter, r *http.Request) {
	a, ok := s.store.Get(r.URL.Query().Get("version"))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "version_not_found"})
		return
	}
	w.Header().Set("X-Action-Version", a.Version)
	w.Header().Set("X-Action-Checkpoint", a.Checkpoint)
	writeJSON(w, http.StatusOK, a)
}

func (s *Server) handleVersions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"current":  s.store.Current(),
		"versions": s.store.Versions(),
	})
}

// handleSync 同步两个视图：双方相对同一基线都有改动时返回 409 冲突，
// 同时携带服务端版本，绝不悄悄选择一个版本。
func (s *Server) handleSync(w http.ResponseWriter, r *http.Request) {
	var req SyncRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_request"})
		return
	}
	base, ok := s.store.Get(req.BaseVersion)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "base_version_not_found"})
		return
	}
	current, _ := s.store.Get("")
	clientChanged := checkpointOf(&req.View) != base.Checkpoint
	serverChanged := current.Version != base.Version

	switch {
	case serverChanged && clientChanged:
		if checkpointOf(&req.View) == current.Checkpoint {
			writeJSON(w, http.StatusOK, SyncResponse{Status: "noop", Version: current.Version})
			return
		}
		writeJSON(w, http.StatusConflict, SyncResponse{
			Status:        "conflict",
			ServerVersion: current.Version,
			ServerView:    current,
			ClientBase:    req.BaseVersion,
		})
	case clientChanged:
		req.View.Name = base.Name
		stored := s.store.Put(req.View)
		writeJSON(w, http.StatusOK, SyncResponse{Status: "synced", Version: stored.Version})
	default:
		writeJSON(w, http.StatusOK, SyncResponse{Status: "noop", Version: current.Version})
	}
}

// handleImport 导入旧数据：旧检查点与当前版本冲突时先核对（409），
// 客户端确认后可带 ?force=true 强制导入。
func (s *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	var incoming ActionSet
	if err := json.NewDecoder(r.Body).Decode(&incoming); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_request"})
		return
	}
	current, _ := s.store.Get("")
	stale := incoming.Checkpoint != "" && incoming.Checkpoint != current.Checkpoint
	if stale && r.URL.Query().Get("force") != "true" {
		writeJSON(w, http.StatusConflict, ImportResponse{
			Status:            "checkpoint_conflict",
			CurrentVersion:    current.Version,
			CurrentCheckpoint: current.Checkpoint,
		})
		return
	}
	incoming.Name = current.Name
	stored := s.store.Put(incoming)
	writeJSON(w, http.StatusOK, ImportResponse{Status: "imported", Version: stored.Version})
}
