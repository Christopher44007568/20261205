package api

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"fontfallback/internal/fallback"
	"fontfallback/internal/manifest"
	"fontfallback/internal/store"
)

const ServiceVersion = "1.0.0"

type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type Envelope struct {
	Ok              bool         `json:"ok"`
	Service         string       `json:"service"`
	APIVersion      string       `json:"apiVersion"`
	RequestVersion  string       `json:"requestVersion,omitempty"`
	ResponseVersion string       `json:"responseVersion"`
	RequestID       string       `json:"requestId,omitempty"`
	RunID           string       `json:"runId,omitempty"`
	Data            any          `json:"data,omitempty"`
	Persistence     *store.Proof `json:"persistence,omitempty"`
	Error           *ErrorBody   `json:"error,omitempty"`
}

type Server struct {
	bundle   *manifest.Bundle
	analyzer *fallback.Analyzer
	store    *store.Store
	web      http.Handler
	started  time.Time
}

func NewServer(bundle *manifest.Bundle, runStore *store.Store, web http.Handler) *Server {
	return &Server{
		bundle:   bundle,
		analyzer: fallback.NewAnalyzer(bundle),
		store:    runStore,
		web:      web,
		started:  time.Now().UTC(),
	}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", s.handleHealth)
	mux.HandleFunc("GET /api/v1/version", s.handleVersion)
	mux.HandleFunc("GET /api/v1/manifest", s.handleManifest)
	mux.HandleFunc("POST /api/v1/fallback/analyze", s.handleAnalyze)
	mux.HandleFunc("GET /api/v1/runs/{runId}", s.handleRun)
	mux.HandleFunc("GET /api/v1/fonts/{fontId}/file", s.handleFontFile)
	if s.web != nil {
		mux.Handle("GET /", s.web)
	}
	return s.recoverer(s.logger(mux))
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeEnvelope(w, http.StatusOK, Envelope{
		Ok:              true,
		Service:         fallback.ServiceName,
		APIVersion:      fallback.APIVersion,
		RequestVersion:  fallback.RequestVersion,
		ResponseVersion: fallback.ResponseVersion,
		Data: map[string]any{
			"serviceVersion":  ServiceVersion,
			"manifestVersion": s.bundle.Manifest.ManifestVersion,
			"stringsVersion":  s.bundle.Strings.StringsVersion,
			"startedAt":       s.started,
			"time":            time.Now().UTC(),
			"persistence":     "atomic-json-readback",
		},
	})
}

func (s *Server) handleVersion(w http.ResponseWriter, r *http.Request) {
	writeEnvelope(w, http.StatusOK, Envelope{
		Ok:              true,
		Service:         fallback.ServiceName,
		APIVersion:      fallback.APIVersion,
		RequestVersion:  fallback.RequestVersion,
		ResponseVersion: fallback.ResponseVersion,
		Data: map[string]any{
			"serviceVersion":           ServiceVersion,
			"supportedRequestVersions": []string{fallback.RequestVersion, "v1", "font-fallback-request/v1"},
			"endpoints": []string{
				"GET /api/v1/health",
				"GET /api/v1/version",
				"GET /api/v1/manifest",
				"POST /api/v1/fallback/analyze",
				"GET /api/v1/runs/{runId}",
				"GET /api/v1/fonts/{fontId}/file",
			},
		},
	})
}

func (s *Server) handleManifest(w http.ResponseWriter, r *http.Request) {
	writeEnvelope(w, http.StatusOK, Envelope{
		Ok:              true,
		Service:         fallback.ServiceName,
		APIVersion:      fallback.APIVersion,
		RequestVersion:  fallback.RequestVersion,
		ResponseVersion: fallback.ResponseVersion,
		Data: fallback.ManifestView{
			Manifest:        *s.bundle.Manifest,
			Strings:         *s.bundle.Strings,
			RequestVersion:  fallback.RequestVersion,
			ResponseVersion: fallback.ResponseVersion,
		},
	})
}

func writeEnvelope(w http.ResponseWriter, status int, envelope Envelope) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Fallback-Service", envelope.Service)
	w.Header().Set("X-API-Version", envelope.APIVersion)
	w.Header().Set("X-Response-Version", envelope.ResponseVersion)
	if envelope.RequestID != "" {
		w.Header().Set("X-Request-Id", envelope.RequestID)
	}
	if envelope.RunID != "" {
		w.Header().Set("X-Run-Id", envelope.RunID)
	}
	if envelope.Persistence != nil && envelope.Persistence.Persisted && envelope.Persistence.ReadBack {
		w.Header().Set("X-Persistence", "persisted-readback")
	}
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(envelope)
}

func writeAPIError(w http.ResponseWriter, status int, code, message string) {
	writeEnvelope(w, status, Envelope{
		Ok:              false,
		Service:         fallback.ServiceName,
		APIVersion:      fallback.APIVersion,
		ResponseVersion: fallback.ResponseVersion,
		Error:           &ErrorBody{Code: code, Message: message},
	})
}

func (s *Server) logger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.Printf("%s %s -> %d (%s)", r.Method, r.URL.Path, rec.status, time.Since(start).Round(time.Millisecond))
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				log.Printf("panic serving %s: %v", r.URL.Path, recovered)
				writeAPIError(w, http.StatusInternalServerError, "internal_panic", fmt.Sprintf("服务内部错误: %v", recovered))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}
