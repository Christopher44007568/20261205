package gesturelab

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"time"
)

// AttemptRecord 记录代理的单次上游尝试。
type AttemptRecord struct {
	Attempt int    `json:"attempt"`
	Status  int    `json:"status"`
	OK      bool   `json:"ok"`
	MS      int64  `json:"ms"`
	Error   string `json:"error,omitempty"`
}

// ProxyMeta 是回包中携带的代理重试元数据。
type ProxyMeta struct {
	Upstream    string          `json:"upstream"`
	MaxAttempts int             `json:"maxAttempts"`
	Attempts    int             `json:"attempts"`
	Retried     int             `json:"retried"`
	AttemptLog  []AttemptRecord `json:"attemptLog"`
}

// ProxyResult 是一次代理转发的最终结果。
type ProxyResult struct {
	Status     int
	Body       []byte
	Meta       ProxyMeta
	FinalError string
}

// RetryProxy 只向固定的本机模拟上游转发请求，并对
// 网络错误 / 429 / 5xx 做有限次指数式短退避重试。
// 它不接受任意目标 URL，因此不可能访问外部服务。
type RetryProxy struct {
	UpstreamBase string
	Client       *http.Client
	MaxAttempts  int
	BackoffBase  time.Duration
}

// NewRetryProxy 创建默认重试代理：最多 3 次尝试，基础退避 60ms。
func NewRetryProxy(upstreamBase string) *RetryProxy {
	return &RetryProxy{
		UpstreamBase: upstreamBase,
		Client:       &http.Client{Timeout: 5 * time.Second},
		MaxAttempts:  3,
		BackoffBase:  60 * time.Millisecond,
	}
}

// Forward 把 path 与 query 转发到本机上游并执行重试策略。
func (p *RetryProxy) Forward(ctx context.Context, path string, query url.Values) ProxyResult {
	meta := ProxyMeta{
		Upstream:    "local-flaky-upstream",
		MaxAttempts: p.MaxAttempts,
		AttemptLog:  []AttemptRecord{},
	}

	target := p.UpstreamBase + path
	if encoded := query.Encode(); encoded != "" {
		target += "?" + encoded
	}

	var lastStatus int
	var lastBody []byte
	var lastErr string

	for attempt := 1; attempt <= p.MaxAttempts; attempt++ {
		rec := AttemptRecord{Attempt: attempt}
		started := time.Now()

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			rec.Error = err.Error()
			rec.MS = time.Since(started).Milliseconds()
			meta.AttemptLog = append(meta.AttemptLog, rec)
			lastErr = err.Error()
			break
		}
		resp, err := p.Client.Do(req)
		rec.MS = time.Since(started).Milliseconds()
		if err != nil {
			rec.Error = err.Error()
			meta.AttemptLog = append(meta.AttemptLog, rec)
			lastErr = err.Error()
			lastStatus = 0
			if !p.waitBackoff(ctx, attempt) {
				break
			}
			continue
		}

		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()
		rec.Status = resp.StatusCode
		rec.OK = resp.StatusCode >= 200 && resp.StatusCode < 300
		meta.AttemptLog = append(meta.AttemptLog, rec)
		lastStatus = resp.StatusCode
		lastBody = body
		lastErr = ""

		if rec.OK {
			meta.Attempts = attempt
			meta.Retried = attempt - 1
			return ProxyResult{Status: resp.StatusCode, Body: body, Meta: meta}
		}
		if !retryableStatus(resp.StatusCode) || attempt == p.MaxAttempts {
			break
		}
		if !p.waitBackoff(ctx, attempt) {
			break
		}
	}

	meta.Attempts = len(meta.AttemptLog)
	meta.Retried = meta.Attempts - 1
	return ProxyResult{
		Status:     lastStatus,
		Body:       lastBody,
		Meta:       meta,
		FinalError: lastErr,
	}
}

func (p *RetryProxy) waitBackoff(ctx context.Context, attempt int) bool {
	wait := p.BackoffBase * time.Duration(attempt)
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func retryableStatus(status int) bool {
	return status == http.StatusTooManyRequests || status >= 500
}

// Envelope 把上游回包与代理元数据合并成对外 JSON。
func Envelope(upstreamBody []byte, meta ProxyMeta) map[string]any {
	merged := map[string]any{}
	if len(upstreamBody) > 0 {
		_ = json.Unmarshal(upstreamBody, &merged)
	}
	merged["proxy"] = meta
	return merged
}
