package server

import (
	"net/http"
	"os"
	"path/filepath"
)

// Config 是服务配置。
type Config struct {
	WebDir   string // 前端静态目录
	AuditCap int    // 审计环形缓冲容量
}

// New 构建带请求来源审计的 HTTP 处理器。
// 路由分组清晰：/api/validate* 为校验路径（不接触草稿），
// /api/drafts 为草稿路径，/api/audit 为审计只读路径。
func New(cfg Config) (http.Handler, *AuditLog, *DraftStore) {
	auditCap := cfg.AuditCap
	if auditCap <= 0 {
		auditCap = 500
	}
	audit := NewAuditLog(auditCap)
	drafts := NewDraftStore()

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/validate", HandleCompare)
	mux.HandleFunc("POST /api/recheck", HandleRecheck)
	mux.Handle("/api/drafts", HandleDrafts(drafts))
	mux.Handle("/api/audit", HandleAudit(audit))
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	handler := audit.Middleware(mux)
	if cfg.WebDir != "" {
		handler = staticSpa(cfg.WebDir, handler)
	}
	return handler, audit, drafts
}

// staticSpa 提供 web/ 静态资源；不存在的非 API 路径回退到 index.html，
// 便于直接刷新前端页面。
func staticSpa(webDir string, api http.Handler) http.Handler {
	fileServer := http.FileServer(http.Dir(webDir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(r.URL.Path) >= 5 && r.URL.Path[:5] == "/api/" {
			api.ServeHTTP(w, r)
			return
		}
		rel := filepath.Clean(r.URL.Path)
		if rel == "/" || rel == "." {
			http.ServeFile(w, r, filepath.Join(webDir, "index.html"))
			return
		}
		full := filepath.Join(webDir, rel)
		if info, err := os.Stat(full); err == nil && !info.IsDir() {
			fileServer.ServeHTTP(w, r)
			return
		}
		http.ServeFile(w, r, filepath.Join(webDir, "index.html"))
	})
}
