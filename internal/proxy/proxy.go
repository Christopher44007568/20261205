// Package proxy exposes the sample-data endpoints consumed by the layout
// shift observatory dashboard and serves the static UI.
package proxy

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"layoutshift-observatory/internal/sample"
)

// Server wires the observatory HTTP routes.
type Server struct {
	now       func() time.Time
	staticDir http.Handler
	client    *http.Client
}

// NewServer creates a proxy server. staticDir serves the browser UI; pass nil
// to disable static serving in tests.
func NewServer(staticFS http.Handler) *Server {
	return &Server{
		now:       time.Now,
		staticDir: staticFS,
		client:    &http.Client{Timeout: 10 * time.Second},
	}
}

// Routes returns the configured mux.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/version", s.handleVersion)
	mux.HandleFunc("GET /api/samples", s.handleSamples)
	mux.HandleFunc("GET /api/proxy", s.handleProxy)
	if s.staticDir != nil {
		mux.Handle("/", s.staticDir)
	}
	return mux
}

func (s *Server) handleVersion(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"schemaVersion": sample.SchemaVersion,
		"generator":     "go-proxy",
		"servedAt":      s.now().UTC().Format(time.RFC3339Nano),
		"causes":        []string{sample.CauseInsertion, sample.CauseFont, sample.CauseImage, sample.CauseUnknown},
	})
}

func (s *Server) handleSamples(w http.ResponseWriter, req *http.Request) {
	seed := parseIntDefault(req.URL.Query().Get("seed"), 42)
	count := parseIntDefault(req.URL.Query().Get("count"), 12)

	payload := sample.Generate(seed, int(count), s.now())
	// ServedAt is transport metadata only and stays outside the deterministic
	// checksum, keeping before/after comparison reproducible.
	envelope := map[string]any{
		"metadata": payload.Metadata,
		"records":  payload.Records,
		"servedAt": s.now().UTC().Format(time.RFC3339Nano),
		"source":   "go-proxy",
	}
	writeJSON(w, http.StatusOK, envelope)
}

func (s *Server) handleProxy(w http.ResponseWriter, req *http.Request) {
	raw := req.URL.Query().Get("url")
	if raw == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing url query parameter"})
		return
	}
	target, err := url.Parse(raw)
	if err != nil || (target.Scheme != "http" && target.Scheme != "https") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid target url"})
		return
	}

	ctx, cancel := context.WithTimeout(req.Context(), 10*time.Second)
	defer cancel()
	upstream, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	upstream.Header.Set("Accept", "application/json, text/html")
	resp, err := s.client.Do(upstream)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}

	// Preserve necessary metadata while returning page-consumable bytes.
	w.Header().Set("Content-Type", resp.Header.Get("Content-Type"))
	if ct := resp.Header.Get("Content-Type"); ct == "" || !strings.Contains(ct, "application/json") {
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	w.Header().Set("X-Proxied-Url", target.String())
	w.Header().Set("X-Upstream-Status", strconv.Itoa(resp.StatusCode))
	w.Header().Set("X-Proxied-At", s.now().UTC().Format(time.RFC3339Nano))
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(body)
}

func parseIntDefault(raw string, fallback int64) int64 {
	if raw == "" {
		return fallback
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return fallback
	}
	return v
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
