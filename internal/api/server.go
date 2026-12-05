// Package api wires the domain data, simulator and guide store into the
// local HTTP service and serves the embedded web frontend.
package api

import (
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"uid5-0055/internal/guide"
	"uid5-0055/internal/simulator"
)

// ServiceName is reported by the health endpoint.
const ServiceName = "uid5-0055-local-state-service"

// Server bundles all dependencies for the HTTP handlers.
type Server struct {
	Sim    *simulator.Simulator
	Guide  *guide.Store
	Data   *DataStore
	WebFS  fs.FS
	Logger *slog.Logger
	Start  time.Time
}

// New constructs a Server with a default logger.
func New(sim *simulator.Simulator, gs *guide.Store, ds *DataStore, webFS fs.FS) *Server {
	return &Server{
		Sim:    sim,
		Guide:  gs,
		Data:   ds,
		WebFS:  webFS,
		Logger: slog.Default(),
		Start:  time.Now(),
	}
}

// Routes builds the root http.Handler with all API and static routes.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/workspaces", s.handleListWorkspaces)
	mux.HandleFunc("GET /api/workspaces/{id}/items", s.handleItems)
	mux.HandleFunc("POST /api/workspaces/{id}/items", s.handleCreateItem)
	mux.HandleFunc("POST /api/workspaces/{id}/import-sample", s.handleImportSample)
	mux.HandleFunc("POST /api/workspaces/{id}/access-requests", s.handleAccessRequest)

	mux.HandleFunc("GET /api/simulator", s.handleSimulatorState)
	mux.HandleFunc("POST /api/simulator/scenario", s.handleSetScenario)
	mux.HandleFunc("POST /api/simulator/guide-mode", s.handleSetGuideMode)
	mux.HandleFunc("POST /api/simulator/reset", s.handleSimulatorReset)

	mux.HandleFunc("GET /api/action-guide", s.handleGetGuide)
	mux.HandleFunc("POST /api/action-guide/modify", s.handleModifyGuide)
	mux.HandleFunc("GET /api/action-guide/history", s.handleGuideHistory)

	if s.WebFS != nil {
		fileServer := http.FileServer(http.FS(s.WebFS))
		mux.Handle("GET /", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/" || r.URL.Path == "/index.html" {
				w.Header().Set("Cache-Control", "no-cache")
			}
			fileServer.ServeHTTP(w, r)
		}))
	}

	return s.recoverer(s.logger(mux))
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"service":       ServiceName,
		"uptimeSeconds": int(time.Since(s.Start).Seconds()),
		"serverTime":    time.Now(),
	})
}

// ErrorBody is the machine-readable error summary shared by all endpoints.
type ErrorBody struct {
	Code          string         `json:"code"`
	Message       string         `json:"message"`
	Reason        string         `json:"reason"`
	NextAction    string         `json:"nextAction"`
	NextLabel     string         `json:"nextLabel,omitempty"`
	Retryable     bool           `json:"retryable"`
	FailureBranch string         `json:"failureBranch"`
	NextSteps     []any          `json:"nextSteps,omitempty"`
	Details       map[string]any `json:"details,omitempty"`
}

// ErrorEnvelope is the uniform error response. Every guide-related error also
// carries source/version/failureBranch at the top level.
type ErrorEnvelope struct {
	OK            bool      `json:"ok"`
	Source        string    `json:"source"`
	Version       int64     `json:"version"`
	FailureBranch string    `json:"failureBranch"`
	Scenario      string    `json:"scenario,omitempty"`
	ServerTime    time.Time `json:"serverTime"`
	Error         ErrorBody `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func writeAPIError(w http.ResponseWriter, status int, source string, version int64, branch, scenario string, body ErrorBody) {
	body.FailureBranch = branch
	writeJSON(w, status, ErrorEnvelope{
		OK: false, Source: source, Version: version, FailureBranch: branch,
		Scenario: scenario, ServerTime: time.Now(), Error: body,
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
		if s.Logger != nil {
			s.Logger.Info("http",
				"method", r.Method, "path", r.URL.Path,
				"query", r.URL.RawQuery, "status", rec.status,
				"duration_ms", time.Since(start).Milliseconds(),
			)
		}
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				if s.Logger != nil {
					s.Logger.Error("panic recovered", "panic", rec, "stack", string(debug.Stack()))
				}
				writeAPIError(w, http.StatusInternalServerError, ServiceName, s.Data.Revision(), "service-error", "", ErrorBody{
					Code: "INTERNAL_PANIC", Message: "本地服务发生未预期错误",
					Reason:     "处理请求时 Go 服务内部 panic，已被恢复中间件捕获。",
					NextAction: "retry", Retryable: true,
				})
			}
		}()
		next.ServeHTTP(w, r)
	})
}
