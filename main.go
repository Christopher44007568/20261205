package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"sync"
)

// Item 是滚动锁定协调器返回的受控样例条目。
type Item struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"` // "pending" 待确认 / "done" 已完成
}

type sampleResponse struct {
	Version int    `json:"version"`
	Items   []Item `json:"items"`
}

// Server 持有协调样例状态。drafts 为已有草稿，协调器只读不写。
type Server struct {
	mu      sync.Mutex
	version int
	items   []Item
	drafts  []string
}

func newServer() *Server {
	s := &Server{
		drafts: []string{"草稿-需求大纲", "草稿-接口约定", "草稿-排期备忘"},
	}
	s.regenLocked()
	return s
}

// regenLocked 生成新一轮受控样例，不触碰 drafts。
func (s *Server) regenLocked() {
	s.items = []Item{
		{ID: "item-1", Title: "弹层锁定申请", Status: "pending"},
		{ID: "item-2", Title: "抽屉锁定申请", Status: "pending"},
		{ID: "item-3", Title: "滚动条宽度补偿", Status: "pending"},
		{ID: "item-4", Title: "Esc 关闭最上层", Status: "pending"},
		{ID: "item-5", Title: "全部释放后恢复交互", Status: "pending"},
	}
}

func matchFilter(id string, filter string) bool {
	switch filter {
	case "odd":
		return id == "item-1" || id == "item-3" || id == "item-5"
	case "even":
		return id == "item-2" || id == "item-4"
	default:
		return true
	}
}

func (s *Server) handleSample(w http.ResponseWriter, r *http.Request) {
	filter := r.URL.Query().Get("filter")
	s.mu.Lock()
	resp := sampleResponse{Version: s.version}
	for _, it := range s.items {
		if matchFilter(it.ID, filter) {
			resp.Items = append(resp.Items, it)
		}
	}
	s.mu.Unlock()
	writeJSON(w, resp)
}

// handleBump 模拟后台发布新版本。
func (s *Server) handleBump(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.mu.Lock()
	s.version++
	s.regenLocked()
	v := s.version
	s.mu.Unlock()
	writeJSON(w, map[string]int{"version": v})
}

// handleConfirm 将指定条目标记为已完成。
func (s *Server) handleConfirm(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	found := false
	for i := range s.items {
		if s.items[i].ID == body.ID {
			s.items[i].Status = "done"
			found = true
		}
	}
	s.mu.Unlock()
	if !found {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

// handleDrafts 返回已有草稿，证明协调器不影响草稿。
func (s *Server) handleDrafts(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	drafts := append([]string(nil), s.drafts...)
	s.mu.Unlock()
	writeJSON(w, map[string][]string{"drafts": drafts})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}

func main() {
	s := newServer()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/coordinator/sample", s.handleSample)
	mux.HandleFunc("POST /api/coordinator/bump", s.handleBump)
	mux.HandleFunc("POST /api/coordinator/confirm", s.handleConfirm)
	mux.HandleFunc("GET /api/drafts", s.handleDrafts)
	mux.Handle("/", http.FileServer(http.Dir("static")))
	addr := ":8081"
	if p := os.Getenv("PORT"); p != "" {
		addr = ":" + p
	}
	log.Printf("滚动锁定协调器服务已启动: http://localhost%s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
