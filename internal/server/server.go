package server

import (
	"io/fs"
	"log"
	"net/http"
	"time"

	"legacy-locale-migration/internal/migration"
)

const (
	serviceName = "遗留语言代码迁移模块"
	version     = "1.0.0"
	apiVersion  = "v1"
)

type Server struct {
	addr   string
	engine *migration.Engine
	mux    *http.ServeMux
}

func New(addr string, web fs.FS) *Server {
	s := &Server{
		addr:   addr,
		engine: migration.NewEngine(),
		mux:    http.NewServeMux(),
	}
	s.routes(web)
	return s
}

func (s *Server) Handler() http.Handler { return s.mux }

func (s *Server) Engine() *migration.Engine { return s.engine }

func (s *Server) ListenAndServe() error {
	srv := &http.Server{
		Addr:              s.addr,
		Handler:           s.mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("%s %s listening on http://%s", serviceName, version, s.addr)
	return srv.ListenAndServe()
}

func (s *Server) routes(web fs.FS) {
	s.mux.HandleFunc("GET /api/health", s.handleHealth)

	s.mux.HandleFunc("GET /api/v1/migration/state", s.handleState)
	s.mux.HandleFunc("GET /api/v1/migration/plan", s.handlePlan)
	s.mux.HandleFunc("POST /api/v1/migration/plan", s.handlePlan)
	s.mux.HandleFunc("POST /api/v1/migration/execute", s.handleExecute)
	s.mux.HandleFunc("POST /api/v1/migration/confirm", s.handleConfirm)
	s.mux.HandleFunc("POST /api/v1/migration/cancel", s.handleCancel)
	s.mux.HandleFunc("POST /api/v1/migration/reset", s.handleReset)
	s.mux.HandleFunc("GET /api/v1/migration/history", s.handleHistory)
	s.mux.HandleFunc("GET /api/v1/migration/sample", s.handleSample)
	s.mux.HandleFunc("POST /api/v1/migration/sample/retry", s.handleSampleRetry)
	s.mux.HandleFunc("GET /api/v1/migration/echo", s.handleEcho)

	s.mux.HandleFunc("GET /api/v1/legacy/entry", s.handleLegacyRead)
	s.mux.HandleFunc("POST /api/v1/legacy/entry", s.handleLegacyWrite)

	s.mux.Handle("/", http.FileServer(http.FS(web)))
}
