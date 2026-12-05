package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"
)

type Options struct {
	DefaultDelay time.Duration
	MaxDelay     time.Duration
}

type service struct {
	assets fs.FS
	opts   Options
	seq    atomic.Int64
}

// New returns the local HTTP service used by the RTL flow designer shell.
func New(assets fs.FS, opts Options) http.Handler {
	if opts.MaxDelay <= 0 {
		opts.MaxDelay = 3 * time.Second
	}
	s := &service{assets: assets, opts: opts}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/flow-skeleton", s.skeleton)
	mux.HandleFunc("GET /api/flow", s.skeleton)
	mux.HandleFunc("GET /api/diagram", s.skeleton)
	mux.HandleFunc("GET /api/designer/skeleton", s.skeleton)
	mux.HandleFunc("GET /api/mock/flow-skeleton", s.skeleton)
	mux.HandleFunc("GET /api/skeleton", s.skeleton)
	mux.HandleFunc("GET /api/bootstrap", s.skeleton)
	mux.HandleFunc("GET /", s.static)
	return mux
}

func (s *service) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"service":       "flow-designer-mock",
		"serverTime":    time.Now().UTC().Format(time.RFC3339Nano),
		"responseShape": "flow-skeleton.v1",
	})
}

func (s *service) static(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-cache")
	sub, err := fs.Sub(s.assets, ".")
	if err != nil {
		http.Error(w, "asset root unavailable", http.StatusInternalServerError)
		return
	}
	http.FileServer(http.FS(sub)).ServeHTTP(w, r)
}

func (s *service) skeleton(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	delay := s.parseDelay(r)
	if delay > 0 {
		timer := time.NewTimer(delay)
		select {
		case <-timer.C:
		case <-r.Context().Done():
			timer.Stop()
			return
		}
	}

	direction := "ltr"
	if r.URL.Query().Get("direction") == "rtl" {
		direction = "rtl"
	}
	responseTime := math.Round(float64(time.Since(started).Microseconds())/1000*1000) / 1000
	requestID := s.nextRequestID()
	now := time.Now().UTC().Format(time.RFC3339Nano)

	envelope := SkeletonEnvelope{
		SchemaVersion:  "flow-skeleton.v1",
		RequestID:      requestID,
		Direction:      direction,
		ResponseTimeMs: responseTime,
		ServerTime:     now,
		Skeleton:       fixedSkeleton(),
		Canvas:         fixedCanvas(),
		Nodes:          fixedNodes(),
		Edges:          fixedEdges(),
		Panels:         fixedPanels(),
		Menus:          fixedMenus(),
		Statuses:       fixedStatuses(),
	}

	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Request-Id", requestID)
	w.Header().Set("X-Response-Time-Ms", strconv.FormatFloat(responseTime, 'f', 3, 64))
	w.Header().Set("X-Response-Time", strconv.FormatFloat(responseTime, 'f', 3, 64))
	w.Header().Set("Server-Timing", fmt.Sprintf("mock;dur=%.3f", responseTime))
	writeJSON(w, http.StatusOK, envelope)
}

func (s *service) parseDelay(r *http.Request) time.Duration {
	raw := r.URL.Query().Get("delayMs")
	if raw == "" {
		raw = r.URL.Query().Get("responseDelayMs")
	}
	if raw == "" {
		raw = r.URL.Query().Get("delay")
	}
	if raw == "" {
		return s.opts.DefaultDelay
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 0 {
		return s.opts.DefaultDelay
	}
	delay := time.Duration(n) * time.Millisecond
	if delay > s.opts.MaxDelay {
		return s.opts.MaxDelay
	}
	return delay
}

func (s *service) nextRequestID() string {
	buf := make([]byte, 4)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("mock-%d-%d", time.Now().UnixNano(), s.seq.Add(1))
	}
	return fmt.Sprintf("mock-%s-%04d", hex.EncodeToString(buf), s.seq.Add(1)%10000)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(value)
}
