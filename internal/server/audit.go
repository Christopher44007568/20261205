package server

import (
	"net"
	"net/http"
	"sync"
	"time"
)

// AuditEntry 记录一次请求的来源信息。
// 审计数据与用户草稿存储完全隔离：审计中间件只追加审计记录，
// 任何校验请求都不会读取或改写草稿。
type AuditEntry struct {
	Time       time.Time `json:"time"`
	Method     string    `json:"method"`
	Path       string    `json:"path"`
	RemoteAddr string    `json:"remoteAddr"`
	UserAgent  string    `json:"userAgent"`
	Referer    string    `json:"referer"`
}

// AuditLog 是固定容量的内存环形缓冲，避免本地测试时无限增长。
type AuditLog struct {
	mu      sync.Mutex
	entries []AuditEntry
	limit   int
}

func NewAuditLog(limit int) *AuditLog {
	if limit <= 0 {
		limit = 500
	}
	return &AuditLog{entries: make([]AuditEntry, 0, limit), limit: limit}
}

func (l *AuditLog) Add(e AuditEntry) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.entries) >= l.limit {
		l.entries = l.entries[1:]
	}
	l.entries = append(l.entries, e)
}

// Entries 返回按时间倒序的副本（最新在前）。
func (l *AuditLog) Entries() []AuditEntry {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]AuditEntry, len(l.entries))
	for i, e := range l.entries {
		out[len(l.entries)-1-i] = e
	}
	return out
}

// Middleware 为每个请求记录来源信息。它不包装业务处理逻辑，
// 也不接触草稿存储，保证审计行为对草稿零影响。
func (l *AuditLog) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}
		l.Add(AuditEntry{
			Time:       time.Now().UTC(),
			Method:     r.Method,
			Path:       r.URL.Path,
			RemoteAddr: host,
			UserAgent:  r.UserAgent(),
			Referer:    r.Referer(),
		})
		next.ServeHTTP(w, r)
	})
}
