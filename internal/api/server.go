package api

import (
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"language-negotiation-sim/internal/gitinfo"
	"language-negotiation-sim/internal/negotiate"
)

// Server wires the negotiation engine, git console and refresh jobs to HTTP.
type Server struct {
	Engine     *negotiate.Engine
	Git        *gitinfo.Service
	Jobs       *RefreshManager
	WebDir     string
	EmbeddedFS fs.FS
}

// NewServer creates an API server with its own refresh job manager.
func NewServer(engine *negotiate.Engine, gitSvc *gitinfo.Service) *Server {
	return &Server{
		Engine: engine,
		Git:    gitSvc,
		Jobs:   NewRefreshManager(engine),
	}
}

// Handler builds the routed HTTP handler with logging and panic recovery.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/versions", s.handleVersions)
	mux.HandleFunc("GET /api/catalog", s.handleCatalog)
	mux.HandleFunc("POST /api/negotiate", s.handleNegotiate)
	mux.HandleFunc("POST /api/refresh", s.handleRefreshStart)
	mux.HandleFunc("GET /api/refresh/jobs/{id}", s.handleRefreshJob)
	mux.HandleFunc("GET /api/git/overview", s.handleGitOverview)
	mux.HandleFunc("GET /api/git/compare", s.handleGitCompare)
	mux.HandleFunc("POST /api/git/restore", s.handleGitRestore)
	mux.Handle("GET /", s.staticHandler())

	return s.recoverer(s.logger(mux))
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeData(w, http.StatusOK, map[string]any{
		"service":  "language-negotiation-sim",
		"status":   "ok",
		"time":     time.Now().Format(time.RFC3339),
		"versions": negotiate.SupportedVersions(),
	})
}

func (s *Server) handleVersions(w http.ResponseWriter, r *http.Request) {
	writeData(w, http.StatusOK, map[string]any{
		"versions":       negotiate.Versions,
		"defaultVersion": negotiate.VersionV2,
		"supported":      negotiate.SupportedVersions(),
	})
}

func (s *Server) handleCatalog(w http.ResponseWriter, r *http.Request) {
	writeData(w, http.StatusOK, map[string]any{
		"catalogOrder": negotiate.CatalogOrder,
		"labels":       negotiate.CatalogLabels,
		"presets":      negotiate.PresetSets,
		"presetLabels": negotiate.PresetLabels,
		"levelLabels":  levelLabels,
	})
}

// levelLabels translates trace level codes into Chinese explanations.
var levelLabels = map[string]string{
	"exact":    "精确匹配：偏好标记与本地语言完全一致",
	"region":   "地区/变体回退：去掉地区或变体子标签后重试",
	"script":   "脚本回退：去掉脚本子标签后重试",
	"primary":  "主语言回退：仅保留主语言子标签",
	"wildcard": "通配匹配",
	"default":  "本地默认：所有偏好均未命中后的兜底语言",
}

// staticHandler prefers the on-disk web/ directory (live edits) and falls
// back to the embedded frontend when the working tree is not available.
func (s *Server) staticHandler() http.Handler {
	var fileHandler http.Handler
	if s.WebDir != "" {
		if info, err := os.Stat(filepath.Join(s.WebDir, "index.html")); err == nil && !info.IsDir() {
			log.Printf("serving frontend from disk: %s", s.WebDir)
			fileHandler = http.FileServer(http.Dir(s.WebDir))
		}
	}
	if fileHandler == nil && s.EmbeddedFS != nil {
		log.Printf("serving frontend from embedded assets")
		fileHandler = http.FileServer(http.FS(s.EmbeddedFS))
	}
	if fileHandler == nil {
		return http.NotFoundHandler()
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch filepath.Ext(r.URL.Path) {
		case ".js", ".mjs":
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		case ".css":
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
		case ".html":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
		}
		fileHandler.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (s *Server) logger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.Printf("%s %s -> %d (%s)", r.Method, r.URL.RequestURI(), rec.status, time.Since(start).Round(time.Millisecond))
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic serving %s: %v", r.URL.Path, rec)
				writeAPIError(w, http.StatusInternalServerError, "INTERNAL_PANIC",
					fmt.Sprintf("服务内部错误: %v", rec), "", true)
			}
		}()
		next.ServeHTTP(w, r)
	})
}
