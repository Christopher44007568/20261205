package gridflow

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// Upstream is the data source behind the proxy. The default implementation is
// the deterministic seed dataset; tests may substitute a failing upstream.
type Upstream interface {
	FetchRound(ctx context.Context, round int) (*Round, error)
}

type seedUpstream struct{}

func (seedUpstream) FetchRound(_ context.Context, round int) (*Round, error) {
	r := RoundFor(round)
	return &r, nil
}

// Proxy is the Go request proxy for the Grid 区域流程.
type Proxy struct {
	upstream Upstream
	now      func() time.Time

	mu           sync.Mutex
	failureMode  string
	requestCount atomic.Int64
	idCounter    atomic.Uint64
}

// NewProxy creates a proxy backed by the deterministic seed upstream.
func NewProxy() *Proxy {
	return &Proxy{
		upstream:    seedUpstream{},
		now:         time.Now,
		failureMode: ModeNone,
	}
}

// NewProxyWithUpstream is used by tests.
func NewProxyWithUpstream(upstream Upstream) *Proxy {
	p := NewProxy()
	p.upstream = upstream
	return p
}

func (p *Proxy) SetFailureMode(mode string) error {
	normalized := NormalizeFailureMode(mode)
	if normalized != ModeNone {
		if _, ok := FailureModeSpecFor(normalized); !ok {
			return fmt.Errorf("unknown failure mode: %q", mode)
		}
	}
	p.mu.Lock()
	p.failureMode = normalized
	p.mu.Unlock()
	return nil
}

func (p *Proxy) FailureMode() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.failureMode
}

func (p *Proxy) RequestCount() int64 { return p.requestCount.Load() }

// NewRequestID returns a correlation id such as "req-000001-9f3a2c".
func (p *Proxy) NewRequestID() string {
	n := p.idCounter.Add(1)
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	return fmt.Sprintf("req-%06d-%s", n, hex.EncodeToString(b))
}

// FetchResult is the proxy outcome. On failure, Failure is populated and
// HTTPStatus carries the status the handler should write.
type FetchResult struct {
	Round      *Round
	Failure    *FailureBody
	HTTPStatus int
	Meta       Meta
}

// FetchRound performs the proxied round request. The per-request fail override
// (query parameter) takes precedence over the server-side injected mode.
// All metadata required for correlation is attached to both success and failure.
func (p *Proxy) FetchRound(ctx context.Context, round int, failOverride string, delay time.Duration) FetchResult {
	requestID := p.NewRequestID()
	p.requestCount.Add(1)
	started := p.now().UTC()

	if delay > 0 {
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return FetchResult{
				HTTPStatus: 499,
				Failure: &FailureBody{
					Code: "GRID_FLOW_CLIENT_CANCELLED", Message: "请求已被客户端取消。", Retryable: false,
					Details: map[string]any{"requestId": requestID},
				},
				Meta: p.meta(requestID, round, ModeNone, started, started),
			}
		}
	}

	mode := NormalizeFailureMode(failOverride)
	if mode == ModeNone {
		mode = p.FailureMode()
	}

	meta := p.meta(requestID, round, mode, started, p.now().UTC())
	meta.Attempt = 1
	meta.Upstream = "seed-round-provider"

	if mode != ModeNone {
		spec, ok := FailureModeSpecFor(mode)
		if !ok {
			spec = FailureModeSpec{Mode: mode, HTTPStatus: 500, Code: "GRID_FLOW_UNKNOWN_FAILURE_MODE", Message: "未知的故障模式。", Retryable: true}
		}
		meta.Retryable = spec.Retryable
		details := map[string]any{
			"flowId":     FlowID,
			"requestId":  requestID,
			"round":      round,
			"mode":       spec.Mode,
			"injectedBy": failureSource(failOverride),
			"upstream":   meta.Upstream,
			"elapsedMs":  p.now().UTC().Sub(started).Milliseconds(),
			"serverTime": p.now().UTC().Format(time.RFC3339Nano),
		}
		return FetchResult{
			HTTPStatus: spec.HTTPStatus,
			Failure: &FailureBody{
				Code: spec.Code, Message: spec.Message, Retryable: spec.Retryable, Details: details,
			},
			Meta: meta,
		}
	}

	upstreamRound, err := p.upstream.FetchRound(ctx, round)
	if err != nil {
		body := &FailureBody{
			Code: "GRID_FLOW_UPSTREAM_ERROR", Message: "代理转发上游请求失败：" + err.Error(), Retryable: true,
			Details: map[string]any{
				"flowId": FlowID, "requestId": requestID, "round": round,
				"upstream": meta.Upstream, "error": err.Error(),
			},
		}
		meta.Retryable = true
		return FetchResult{HTTPStatus: 502, Failure: body, Meta: meta}
	}

	return FetchResult{Round: upstreamRound, HTTPStatus: 200, Meta: meta}
}

func (p *Proxy) meta(requestID string, round int, mode string, started, finished time.Time) Meta {
	return Meta{
		FlowID:      FlowID,
		RequestID:   requestID,
		Round:       round,
		Mode:        mode,
		GeneratedAt: finished.Format(time.RFC3339Nano),
		ReceivedAt:  started.Format(time.RFC3339Nano),
	}
}

func failureSource(failOverride string) string {
	if NormalizeFailureMode(failOverride) != ModeNone {
		return "query-override"
	}
	return "server-switch"
}
