package gesturelab

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"sync"
	"time"
)

// Upstream 是本地模拟的“指针手势协调回执服务”。
// 它只绑定 127.0.0.1 随机端口，不访问任何外部服务；
// 可按 faultKey 注入前 N 次失败，供 Go 请求代理演练失败重试。
type Upstream struct {
	addr      string
	server    *http.Server
	mu        sync.Mutex
	calls     map[string]int
	startedAt time.Time
}

// NewUpstream 启动一个仅本机可达的模拟上游。
func NewUpstream() (*Upstream, error) {
	u := &Upstream{calls: make(map[string]int), startedAt: time.Now()}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /upstream/health", u.handleHealth)
	mux.HandleFunc("GET /upstream/coordinate", u.handleCoordinate)
	mux.HandleFunc("GET /upstream/packet", u.handlePacket)
	mux.HandleFunc("POST /upstream/reset", u.handleReset)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	u.addr = ln.Addr().String()
	u.server = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	go func() { _ = u.server.Serve(ln) }()
	return u, nil
}

// BaseURL 返回模拟上游的本机基址。
func (u *Upstream) BaseURL() string { return "http://" + u.addr }

// Close 关闭模拟上游。
func (u *Upstream) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	return u.server.Shutdown(ctx)
}

func (u *Upstream) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"service":   "local-flaky-upstream",
		"startedAt": u.startedAt.Format(time.RFC3339Nano),
	})
}

// handleCoordinate 返回某个协调步骤的回执。
// 参数：
//   - step:       协调步骤 id
//   - faultKey:   故障计数键（通常是 运行令牌|步骤 id）
//   - flaky:      该键前 flaky 次请求返回 503
//   - forceFail:  为 1/true 时该键始终返回 500（模拟步骤永久失败）
//   - delayMs:    每次请求注入的延迟（上限 1500ms）
func (u *Upstream) handleCoordinate(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	step := q.Get("step")
	if step == "" {
		step = "unknown"
	}
	key := q.Get("faultKey")
	if key == "" {
		key = "default"
	}
	flaky := clampInt(q.Get("flaky"), 0, 5)
	delayMS := clampInt(q.Get("delayMs"), 0, 1500)
	forceFail := isTruthy(q.Get("forceFail"))

	u.mu.Lock()
	u.calls[key]++
	attempt := u.calls[key]
	u.mu.Unlock()

	if delayMS > 0 {
		time.Sleep(time.Duration(delayMS) * time.Millisecond)
	}

	if forceFail {
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"ok":       false,
			"error":    "injected-step-failure",
			"step":     step,
			"faultKey": key,
			"attempt":  attempt,
		})
		return
	}
	if attempt <= flaky {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"ok":       false,
			"error":    "flaky-upstream-transient",
			"step":     step,
			"faultKey": key,
			"attempt":  attempt,
			"flaky":    flaky,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true,
		"packet": map[string]any{
			"step":            step,
			"verdict":         verdictForStep(step),
			"upstreamAttempt": attempt,
			"faultKey":        key,
			"deliveredAt":     time.Now().Format(time.RFC3339Nano),
		},
	})
}

// handlePacket 是一个始终成功、可带延迟的通用回包，
// 用于演练“协调器关闭后才到达的回包必须被忽略”。
func (u *Upstream) handlePacket(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	label := q.Get("label")
	if label == "" {
		label = "late-packet"
	}
	delayMS := clampInt(q.Get("delayMs"), 0, 3000)
	if delayMS > 0 {
		time.Sleep(time.Duration(delayMS) * time.Millisecond)
	}
	u.mu.Lock()
	u.calls["packet:"+label]++
	seq := u.calls["packet:"+label]
	u.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true,
		"packet": map[string]any{
			"label":       label,
			"seq":         seq,
			"deliveredAt": time.Now().Format(time.RFC3339Nano),
		},
	})
}

func (u *Upstream) handleReset(w http.ResponseWriter, _ *http.Request) {
	u.mu.Lock()
	u.calls = make(map[string]int)
	u.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func verdictForStep(step string) string {
	switch step {
	case "capture-begin":
		return "candidate-chain-recorded"
	case "threshold":
		return "move-threshold-crossed"
	case "direction":
		return "axis-and-hierarchy-negotiated"
	case "capture-claim":
		return "pointer-capture-claimed"
	case "cleanup":
		return "capture-released-and-state-restored"
	default:
		return "acknowledged"
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func clampInt(raw string, min, max int) int {
	if raw == "" {
		return 0
	}
	v := 0
	for _, c := range raw {
		if c < '0' || c > '9' {
			return min
		}
		v = v*10 + int(c-'0')
	}
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

func isTruthy(raw string) bool {
	switch raw {
	case "1", "true", "TRUE", "yes", "on":
		return true
	default:
		return false
	}
}
