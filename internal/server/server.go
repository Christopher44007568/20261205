package server

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"
)

// Server 是本地测试 API：提供可配置的延迟响应，并在延迟后
// 依然保留并回显原请求身份。
type Server struct {
	store *store
	mux   *http.ServeMux
	delay time.Duration // 默认延迟，可被 X-Test-Delay 或 ?delay= 覆盖
}

func New(storePath string, delay time.Duration) (*Server, error) {
	st, err := openStore(storePath)
	if err != nil {
		return nil, err
	}
	s := &Server{store: st, mux: http.NewServeMux(), delay: delay}
	s.mux.HandleFunc("/api/health", s.withDelay(s.handleHealth))
	s.mux.HandleFunc("/api/theme", s.withDelay(s.handleTheme))
	s.mux.HandleFunc("/api/draft", s.withDelay(s.handleDraft))
	return s, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

// withDelay 在响应前注入延迟；身份在延迟前捕获、延迟后回显，
// 模拟真实慢网络下身份不丢失的行为。
func (s *Server) withDelay(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := identityFrom(r)
		d := s.delay
		if h := r.Header.Get(HeaderTestDelay); h != "" {
			if ms, err := strconv.Atoi(h); err == nil && ms >= 0 {
				d = time.Duration(ms) * time.Millisecond
			}
		}
		if q := r.URL.Query().Get("delay"); q != "" {
			if ms, err := strconv.Atoi(q); err == nil && ms >= 0 {
				d = time.Duration(ms) * time.Millisecond
			}
		}
		if d > 5*time.Second {
			d = 5 * time.Second
		}
		if d > 0 {
			timer := time.NewTimer(d)
			select {
			case <-timer.C:
			case <-r.Context().Done():
				timer.Stop()
				return
			}
		}
		id.applyTo(w)
		next(w, r.WithContext(withIdentity(r.Context(), id)))
	}
}

func writeJSON(w http.ResponseWriter, status int, id Identity, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"identity": id,
		"data":     payload,
	})
}

func writeErr(w http.ResponseWriter, status int, id Identity, msg string) {
	writeJSON(w, status, id, map[string]string{"error": msg})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, mustIdentity(r), map[string]string{"status": "ok"})
}
