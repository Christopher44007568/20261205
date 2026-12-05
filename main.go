package main

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

//go:embed web
var webFiles embed.FS

type scenarioMode string

const (
	modeNormal  scenarioMode = "normal"
	modeDelayed scenarioMode = "delayed"
	modeFault   scenarioMode = "fault"
)

type sceneConfig struct {
	Mode      scenarioMode `json:"mode"`
	DelayMS   int          `json:"delayMs"`
	FaultCode string       `json:"faultCode"`
}

type resolveRequest struct {
	Source         string          `json:"source"`
	IdempotencyKey string          `json:"idempotencyKey"`
	Revision       int             `json:"revision"`
	Viewport       json.RawMessage `json:"viewport,omitempty"`
	Stack          json.RawMessage `json:"stack,omitempty"`
	Decision       string          `json:"decision,omitempty"`
}

type resolveResult struct {
	OK          bool         `json:"ok"`
	Source      string       `json:"source"`
	Idempotency string       `json:"idempotencyKey"`
	Revision    int          `json:"revision"`
	Mode        scenarioMode `json:"mode"`
	Fingerprint string       `json:"fingerprint"`
	Cached      bool         `json:"cached"`
	StatusCode  int          `json:"-"`
	CompletedAt time.Time    `json:"completedAt"`
	Error       *apiError    `json:"error,omitempty"`
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type cacheEntry struct {
	ready  chan struct{}
	result resolveResult
}

type simulator struct {
	mu      sync.Mutex
	scene   sceneConfig
	cache   map[string]*cacheEntry
	version uint64
	now     func() time.Time
}

func newSimulator() *simulator {
	return &simulator{
		scene: sceneConfig{Mode: modeNormal, DelayMS: 0, FaultCode: "UPSTREAM_UNAVAILABLE"},
		cache: make(map[string]*cacheEntry),
		now:   time.Now,
	}
}

func (s *simulator) config() (sceneConfig, uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.scene, s.version
}

func (s *simulator) setScene(next sceneConfig) (sceneConfig, uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scene = next
	s.version++
	s.cache = make(map[string]*cacheEntry)
	return s.scene, s.version
}

func (s *simulator) resolve(req resolveRequest) resolveResult {
	key := req.IdempotencyKey
	if key == "" {
		key = "source:" + req.Source
	}
	fingerprint := requestFingerprint(req)

	s.mu.Lock()
	version := s.version
	mode := s.scene.Mode
	delay := time.Duration(s.scene.DelayMS) * time.Millisecond
	faultCode := s.scene.FaultCode
	if entry, ok := s.cache[key]; ok {
		s.mu.Unlock()
		<-entry.ready
		result := entry.result
		result.Cached = true
		return result
	}
	entry := &cacheEntry{ready: make(chan struct{})}
	s.cache[key] = entry
	s.mu.Unlock()

	result := resolveResult{
		OK:          true,
		Source:      req.Source,
		Idempotency: key,
		Revision:    req.Revision,
		Mode:        mode,
		Fingerprint: fingerprint,
		StatusCode:  http.StatusOK,
	}
	if mode == modeDelayed && delay > 0 {
		time.Sleep(delay)
	}
	if mode == modeFault {
		result.OK = false
		result.StatusCode = http.StatusServiceUnavailable
		result.Error = &apiError{
			Code:    faultCode,
			Message: "协调器暂时不可用；本地布局已保留，稍后可重试。",
		}
	}

	s.mu.Lock()
	current := s.cache[key]
	stale := s.version != version || current != entry
	result.CompletedAt = s.now().UTC()
	entry.result = result
	close(entry.ready)
	if stale && current == entry {
		delete(s.cache, key)
	}
	s.mu.Unlock()
	return result
}

func requestFingerprint(req resolveRequest) string {
	payload, _ := json.Marshal(struct {
		Source   string          `json:"source"`
		Revision int             `json:"revision"`
		Viewport json.RawMessage `json:"viewport,omitempty"`
		Stack    json.RawMessage `json:"stack,omitempty"`
		Decision string          `json:"decision,omitempty"`
	}{req.Source, req.Revision, req.Viewport, req.Stack, req.Decision})
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:8])
}

type appServer struct {
	sim    *simulator
	assets fs.FS
}

func newAppServer() (*appServer, error) {
	assets, err := fs.Sub(webFiles, "web")
	if err != nil {
		return nil, fmt.Errorf("open embedded web assets: %w", err)
	}
	return &appServer{sim: newSimulator(), assets: assets}, nil
}

func (a *appServer) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", a.handleHealth)
	mux.HandleFunc("GET /api/catalog", a.handleCatalog)
	mux.HandleFunc("GET /api/simulator/scene", a.handleGetScene)
	mux.HandleFunc("POST /api/simulator/scene", a.handleSetScene)
	mux.HandleFunc("POST /api/coordinator/resolve", a.handleResolve)
	mux.Handle("GET /", http.FileServer(http.FS(a.assets)))
	return withHeaders(mux)
}

func withHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Solutions-Simulation", "local")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func (a *appServer) handleHealth(w http.ResponseWriter, _ *http.Request) {
	scene, version := a.sim.config()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"service": "sticky-nav-coordinator",
		"scene":   scene.Mode,
		"version": version,
		"time":    a.sim.now().UTC(),
	})
}

func (a *appServer) handleCatalog(w http.ResponseWriter, _ *http.Request) {
	payload, err := fs.ReadFile(a.assets, "data/catalog.json")
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "CATALOG_UNAVAILABLE", "本地页面目录读取失败。")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(payload)
}

type sceneDescription struct {
	ID          scenarioMode `json:"id"`
	Label       string       `json:"label"`
	Description string       `json:"description"`
	DelayMS     int          `json:"delayMs"`
}

func scenarioDescriptions() []sceneDescription {
	return []sceneDescription{
		{ID: modeNormal, Label: "正常", Description: "本地协调结果即时确认，适合常规验证。", DelayMS: 0},
		{ID: modeDelayed, Label: "延迟", Description: "接口延迟返回，用于观察等待与本地回退。", DelayMS: 1200},
		{ID: modeFault, Label: "故障", Description: "接口返回 503，页面保留本地协调结果。", DelayMS: 180},
	}
}

func (a *appServer) handleGetScene(w http.ResponseWriter, _ *http.Request) {
	scene, version := a.sim.config()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"scene":     scene,
		"version":   version,
		"scenarios": scenarioDescriptions(),
	})
}

func (a *appServer) handleSetScene(w http.ResponseWriter, r *http.Request) {
	var update sceneConfig
	if err := decodeJSONBody(r, &update); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_SCENE", err.Error())
		return
	}
	if update.Mode != modeNormal && update.Mode != modeDelayed && update.Mode != modeFault {
		writeAPIError(w, http.StatusBadRequest, "INVALID_SCENE", "mode 必须是 normal、delayed 或 fault。")
		return
	}
	if update.DelayMS < 0 || update.DelayMS > 5000 {
		writeAPIError(w, http.StatusBadRequest, "INVALID_DELAY", "delayMs 必须在 0 到 5000 之间。")
		return
	}
	if update.Mode == modeDelayed && update.DelayMS == 0 {
		update.DelayMS = 1200
	}
	if update.Mode != modeFault {
		update.FaultCode = ""
	} else if update.FaultCode == "" {
		update.FaultCode = "UPSTREAM_UNAVAILABLE"
	}
	scene, version := a.sim.setScene(update)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"scene":     scene,
		"version":   version,
		"scenarios": scenarioDescriptions(),
	})
}

func (a *appServer) handleResolve(w http.ResponseWriter, r *http.Request) {
	var req resolveRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error())
		return
	}
	if strings.TrimSpace(req.Source) == "" {
		writeAPIError(w, http.StatusBadRequest, "MISSING_SOURCE", "source 不能为空。")
		return
	}
	result := a.sim.resolve(req)
	w.Header().Set("X-Simulator-Mode", string(result.Mode))
	w.Header().Set("X-Simulator-Cached", fmt.Sprintf("%t", result.Cached))
	if !result.OK {
		status := result.StatusCode
		if status == 0 {
			status = http.StatusServiceUnavailable
		}
		writeJSON(w, status, result)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func decodeJSONBody(r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return errors.New("请求体超过 1 MB 限制。")
		}
		return fmt.Errorf("JSON 请求格式无效: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("请求体必须只包含一个 JSON 对象。")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeAPIError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"ok":    false,
		"error": apiError{Code: code, Message: message},
	})
}

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	flag.Parse()
	app, err := newAppServer()
	if err != nil {
		log.Fatal(err)
	}
	server := &http.Server{
		Addr:              *addr,
		Handler:           app.handler(),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("sticky nav coordinator listening on %s", *addr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
