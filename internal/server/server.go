package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"locale-match-explainer/internal/search"
)

const (
	ServiceName = "Locale 搜索匹配解释器"
	Version     = "1.3.0"
	APIVersion  = "v1"
)

type APIError struct {
	Code      string          `json:"code"`
	Message   string          `json:"message"`
	Retryable bool            `json:"retryable"`
	RequestID string          `json:"requestId,omitempty"`
	Candidate *ErrorCandidate `json:"candidate,omitempty"`
}

type ErrorCandidate struct {
	Name         string `json:"name"`
	Scenario     string `json:"scenario"`
	Hint         string `json:"hint"`
	RetryLocally bool   `json:"retryLocally"`
}

type Envelope struct {
	OK         bool        `json:"ok"`
	Service    string      `json:"service"`
	Version    string      `json:"version"`
	APIVersion string      `json:"apiVersion"`
	Data       interface{} `json:"data,omitempty"`
	Error      *APIError   `json:"error,omitempty"`
}

type Server struct {
	mu             sync.RWMutex
	engine         *search.Engine
	records        []search.Record
	revision       int
	mergeCounter   int
	requestCounter atomic.Uint64
	webDir         string
	handler        http.Handler
}

func New(webDir string) *Server {
	records := search.BaseRecords()
	s := &Server{
		records:  records,
		revision: 1,
		engine:   search.NewEngine(records, 1),
		webDir:   webDir,
	}
	s.handler = s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.handler.ServeHTTP(w, r)
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", s.handleHealth)
	mux.HandleFunc("/api/bootstrap", s.handleBootstrap)
	mux.HandleFunc("/api/search", s.handleSearch)
	mux.HandleFunc("/api/records", s.handleRecords)
	mux.HandleFunc("/api/merge", s.handleMerge)
	mux.HandleFunc("/api/stub/error-candidates", s.handleErrorCandidates)
	mux.HandleFunc("/api/stub/fail", s.handleStubFailure)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeAPIError(w, http.StatusNotFound, APIError{
			Code: "api_not_found", Message: "未知接口：" + r.URL.Path,
		}, s.nextRequestID())
	})
	mux.HandleFunc("/api", func(w http.ResponseWriter, r *http.Request) {
		writeAPIError(w, http.StatusNotFound, APIError{
			Code: "api_not_found", Message: "未知接口：/api",
		}, s.nextRequestID())
	})
	mux.Handle("/", s.staticHandler())
	return s.middleware(mux)
}

func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				log.Printf("panic serving %s: %v", r.URL.Path, recovered)
				writeAPIError(w, http.StatusInternalServerError, APIError{
					Code: "internal_error", Message: "本地服务发生错误，可重试。", Retryable: true,
				}, s.nextRequestID())
			}
		}()
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; "+
				"connect-src 'self'; font-src 'self'; base-uri 'none'; form-action 'self'")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) staticHandler() http.Handler {
	if s.webDir == "" {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.NotFound(w, r)
		})
	}
	root, err := filepath.Abs(s.webDir)
	if err != nil {
		log.Printf("resolve web dir: %v", err)
		return http.NotFoundHandler()
	}
	fileServer := http.FileServer(http.Dir(root))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeAPIError(w, http.StatusMethodNotAllowed, APIError{
				Code:    "method_not_allowed",
				Message: "仅支持 GET 或 HEAD",
			}, "")
			return
		}
		requested := filepath.Join(root, filepath.Clean("/"+r.URL.Path))
		if info, err := os.Stat(requested); err == nil && !info.IsDir() {
			fileServer.ServeHTTP(w, r)
			return
		}
		http.ServeFile(w, r, filepath.Join(root, "index.html"))
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, APIError{Code: "method_not_allowed", Message: "健康检查仅支持 GET"}, "")
		return
	}
	s.mu.RLock()
	revision := s.revision
	count := len(s.records)
	s.mu.RUnlock()
	writeOK(w, http.StatusOK, map[string]interface{}{
		"status":          "ok",
		"records":         count,
		"recordsRevision": revision,
	})
}

func (s *Server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, APIError{Code: "method_not_allowed", Message: "引导接口仅支持 GET"}, "")
		return
	}
	s.mu.RLock()
	revision := s.revision
	count := len(s.records)
	s.mu.RUnlock()
	writeOK(w, http.StatusOK, map[string]interface{}{
		"service":         ServiceName,
		"version":         Version,
		"apiVersion":      APIVersion,
		"defaultQuery":    "Cafe",
		"defaultLocale":   "fr-FR",
		"locales":         localeOptions(),
		"factors":         search.FactorSpecs,
		"priority":        prioritySteps(),
		"records":         count,
		"recordsRevision": revision,
		"examples":        examples(),
		"errorCandidates": errorCandidates(),
	})
}

func localeOptions() []map[string]string {
	return []map[string]string{
		{"code": "fr-FR", "label": "Français", "region": "法国", "example": "Café"},
		{"code": "en-US", "label": "English", "region": "美国", "example": "New York"},
		{"code": "de-DE", "label": "Deutsch", "region": "德国", "example": "Zürich"},
		{"code": "pt-BR", "label": "Português", "region": "巴西", "example": "São Paulo"},
		{"code": "es-ES", "label": "Español", "region": "西班牙", "example": "José"},
	}
}

func prioritySteps() []map[string]interface{} {
	steps := make([]map[string]interface{}, 0, len(search.FactorSpecs))
	for _, spec := range search.FactorSpecs {
		steps = append(steps, map[string]interface{}{
			"key":      spec.Key,
			"label":    spec.Label,
			"priority": spec.Priority,
			"hint":     spec.Hint,
		})
	}
	return steps
}

func examples() []map[string]string {
	return []map[string]string{
		{"label": "重音", "query": "Cafe", "locale": "fr-FR", "note": "Café 命中，仅重音折叠"},
		{"label": "重音+大小写", "query": "CAFE", "locale": "fr-FR", "note": "两个因素同时命中"},
		{"label": "词序", "query": "York New", "locale": "en-US", "note": "New York 靠词序命中"},
		{"label": "前缀", "query": "Zur", "locale": "de-DE", "note": "Zürich 靠前缀命中"},
		{"label": "别名", "query": "NYC", "locale": "en-US", "note": "New York 靠别名命中"},
	}
}

func errorCandidates() []ErrorCandidate {
	return []ErrorCandidate{
		{
			Name:         "重音匹配解释器",
			Scenario:     "accent_interpreter_partial_result",
			Hint:         "接口桩返回可重试的错误，用于验证本地重试不会丢失查询与过滤状态。",
			RetryLocally: true,
		},
	}
}

func writeOK(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(Envelope{
		OK:         true,
		Service:    ServiceName,
		Version:    Version,
		APIVersion: APIVersion,
		Data:       data,
	})
}

func writeAPIError(w http.ResponseWriter, status int, apiErr APIError, requestID string) {
	if apiErr.RequestID == "" {
		apiErr.RequestID = requestID
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(Envelope{
		OK:         false,
		Service:    ServiceName,
		Version:    Version,
		APIVersion: APIVersion,
		Error:      &apiErr,
	})
}

func (s *Server) nextRequestID() string {
	return fmt.Sprintf("req-%d", s.requestCounter.Add(1))
}

func decodeJSON(r *http.Request, target interface{}) error {
	defer r.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var extra interface{}
	if err := decoder.Decode(&extra); err != io.EOF {
		return errors.New("请求体只能包含一个 JSON 对象")
	}
	return nil
}
