// Package server wires the inheritance domain to the local HTTP API and the
// embedded static web UI.
package server

import (
	"io/fs"
	"log"
	"net/http"
	"time"

	"lang-preference-inheritor/internal/inherit"
)

const (
	serviceName = inherit.ServiceName
	version     = inherit.Version
	apiVersion  = inherit.APIVersion
)

// Server hosts the API and static assets.
type Server struct {
	addr  string
	store *inherit.Store
	web   fs.FS
	mux   *http.ServeMux
}

// New opens the local store and builds the router.
func New(addr, dataDir string, web fs.FS) (*Server, error) {
	store, err := inherit.NewStore(dataDir)
	if err != nil {
		return nil, err
	}
	return NewFromStore(addr, store, web), nil
}

// NewFromStore builds a server around an existing store (used by tests).
func NewFromStore(addr string, store *inherit.Store, web fs.FS) *Server {
	s := &Server{addr: addr, store: store, web: web, mux: http.NewServeMux()}
	s.routes()
	return s
}

// Handler exposes the root handler (useful for in-process tests).
func (s *Server) Handler() http.Handler { return s.mux }

// Store exposes the persistence layer.
func (s *Server) Store() *inherit.Store { return s.store }

// ListenAndServe starts the HTTP server.
func (s *Server) ListenAndServe() error {
	srv := &http.Server{
		Addr:              s.addr,
		Handler:           s.mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("%s %s listening on http://%s (data=%s)", serviceName, version, s.addr, s.store.Dir())
	return srv.ListenAndServe()
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/health", s.handleHealth)

	s.mux.HandleFunc("GET /api/v1/inherit/state", s.handleState)
	s.mux.HandleFunc("POST /api/v1/inherit/run", s.handleRun)
	s.mux.HandleFunc("POST /api/v1/inherit/retry", s.handleRetry)
	s.mux.HandleFunc("POST /api/v1/inherit/resolve", s.handleResolve)
	s.mux.HandleFunc("POST /api/v1/inherit/reset", s.handleReset)
	s.mux.HandleFunc("GET /api/v1/inherit/scenarios", s.handleScenarios)
	s.mux.HandleFunc("GET /api/v1/inherit/sample", s.handleSample)
	s.mux.HandleFunc("POST /api/v1/inherit/sample", s.handleSample)
	s.mux.HandleFunc("GET /api/v1/inherit/preview", s.handleSample)
	s.mux.HandleFunc("GET /api/v1/test/language-inheritance", s.handleSample)

	s.mux.HandleFunc("POST /api/v1/preferences/writeback", s.handleWriteback)

	s.mux.HandleFunc("GET /api/v1/migration/plan", s.handleMigrationPlan)
	s.mux.HandleFunc("POST /api/v1/migration/run", s.handleMigrationRun)
	s.mux.HandleFunc("POST /api/v1/migration/retry", s.handleMigrationRetry)

	s.mux.HandleFunc("GET /api/v1/tasks", s.handleTasks)

	s.mux.HandleFunc("GET /api/v1/i18n/languages", s.handleI18nLanguages)
	s.mux.HandleFunc("GET /api/v1/i18n/bundle", s.handleI18nBundle)

	if s.web != nil {
		s.mux.Handle("/", http.FileServer(http.FS(s.web)))
	} else {
		s.mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
			http.NotFound(w, r)
		})
	}
}
