package gesturelab

import (
	"net/http"
	"net/url"
)

// Server 承载协调台的同源 API 与代理入口。
type Server struct {
	Proxy     *RetryProxy
	Plan      []PlanStep
	Regions   []RegionDescriptor
	Threshold Thresholds
}

// NewServer 组装 API 服务器。
func NewServer(proxy *RetryProxy) *Server {
	return &Server{
		Proxy:   proxy,
		Plan:    DefaultPlan(),
		Regions: DefaultRegions(),
		Threshold: Thresholds{
			MoveThresholdPx: 8,
			LongPressMS:     420,
			LongPressSlopPx: 10,
		},
	}
}

// Routes 注册全部 API 路由。
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/coordinator/plan", s.handlePlan)
	mux.HandleFunc("GET /api/regions", s.handleRegions)
	mux.HandleFunc("GET /api/coordinator/thresholds", s.handleThresholds)
	mux.HandleFunc("GET /api/proxy/coordinate", s.handleCoordinateProxy)
	mux.HandleFunc("GET /api/proxy/packet", s.handlePacketProxy)
	return logRequests(mux)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"service": "pointer-gesture-conflict-coordinator",
		"mode":    "local-only",
	})
}

func (s *Server) handlePlan(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"plan":       s.Plan,
		"thresholds": s.Threshold,
		"proxy": map[string]any{
			"maxAttempts":   s.Proxy.MaxAttempts,
			"backoffBaseMs": s.Proxy.BackoffBase.Milliseconds(),
			"upstream":      "local-flaky-upstream",
			"external":      false,
		},
	})
}

func (s *Server) handleRegions(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"regions": s.Regions})
}

func (s *Server) handleThresholds(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.Threshold)
}

// handleCoordinateProxy 把协调步骤请求交给 Go 重试代理。
// 允许的故障参数：token / step / faultKey / flaky / forceFail / delayMs。
func (s *Server) handleCoordinateProxy(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	step := q.Get("step")
	if step == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "missing step"})
		return
	}

	upstreamQuery := url.Values{}
	copyParam(upstreamQuery, q, "step")
	copyParam(upstreamQuery, q, "faultKey")
	copyParam(upstreamQuery, q, "flaky")
	copyParam(upstreamQuery, q, "forceFail")
	copyParam(upstreamQuery, q, "delayMs")
	if upstreamQuery.Get("faultKey") == "" {
		upstreamQuery.Set("faultKey", q.Get("token")+"|"+step)
	}

	result := s.Proxy.Forward(r.Context(), "/upstream/coordinate", upstreamQuery)
	s.writeProxyResult(w, result)
}

// handlePacketProxy 转发迟到回包探针。
func (s *Server) handlePacketProxy(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	upstreamQuery := url.Values{}
	copyParam(upstreamQuery, q, "label")
	copyParam(upstreamQuery, q, "delayMs")
	result := s.Proxy.Forward(r.Context(), "/upstream/packet", upstreamQuery)
	s.writeProxyResult(w, result)
}

func (s *Server) writeProxyResult(w http.ResponseWriter, result ProxyResult) {
	envelope := Envelope(result.Body, result.Meta)
	if result.Status >= 200 && result.Status < 300 {
		writeJSON(w, http.StatusOK, envelope)
		return
	}
	envelope["ok"] = false
	if result.FinalError != "" {
		envelope["error"] = "proxy_transport_error: " + result.FinalError
	} else {
		envelope["error"] = "proxy_retries_exhausted"
	}
	status := http.StatusBadGateway
	if result.Status == http.StatusBadRequest {
		status = http.StatusBadRequest
	}
	writeJSON(w, status, envelope)
}

func copyParam(dst url.Values, src url.Values, key string) {
	if v := src.Get(key); v != "" {
		dst.Set(key, v)
	}
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
	})
}
