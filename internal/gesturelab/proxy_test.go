package gesturelab

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"
)

func newTestProxy(t *testing.T, handler http.Handler) (*RetryProxy, *httptest.Server) {
	t.Helper()
	upstream := httptest.NewServer(handler)
	t.Cleanup(upstream.Close)
	proxy := NewRetryProxy(upstream.URL)
	proxy.BackoffBase = time.Millisecond
	return proxy, upstream
}

func TestProxyRetriesTransientFailuresThenSucceeds(t *testing.T) {
	var calls int32
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		w.Header().Set("Content-Type", "application/json")
		if n <= 2 {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"ok":false,"error":"flaky"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true,"packet":{"step":"direction","verdict":"ok"}}`))
	})
	proxy, _ := newTestProxy(t, handler)

	result := proxy.Forward(context.Background(), "/upstream/coordinate", url.Values{
		"step":     []string{"direction"},
		"faultKey": []string{"k1"},
	})

	if result.Status != http.StatusOK {
		t.Fatalf("期望最终 200，实际 %d（body=%s）", result.Status, result.Body)
	}
	if result.Meta.Attempts != 3 || result.Meta.Retried != 2 {
		t.Fatalf("期望 3 次尝试 / 2 次重试，实际 attempts=%d retried=%d log=%+v",
			result.Meta.Attempts, result.Meta.Retried, result.Meta.AttemptLog)
	}
	if got := atomic.LoadInt32(&calls); got != 3 {
		t.Fatalf("上游收到 %d 次请求，期望 3", got)
	}
}

func TestProxyExhaustsRetriesOnPersistentFailure(t *testing.T) {
	var calls int32
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"ok":false,"error":"injected"}`))
	})
	proxy, _ := newTestProxy(t, handler)

	result := proxy.Forward(context.Background(), "/upstream/coordinate", url.Values{"step": []string{"direction"}})

	if result.Status != http.StatusInternalServerError {
		t.Fatalf("期望最终 500，实际 %d", result.Status)
	}
	if result.Meta.Attempts != 3 {
		t.Fatalf("期望重试到 3 次，实际 %d", result.Meta.Attempts)
	}
	if atomic.LoadInt32(&calls) != 3 {
		t.Fatalf("期望上游被调用 3 次，实际 %d", atomic.LoadInt32(&calls))
	}
}

func TestProxyDoesNotRetryClientErrors(t *testing.T) {
	var calls int32
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(http.StatusBadRequest)
	})
	proxy, _ := newTestProxy(t, handler)

	result := proxy.Forward(context.Background(), "/upstream/coordinate", url.Values{})

	if result.Status != http.StatusBadRequest {
		t.Fatalf("期望 400 透传，实际 %d", result.Status)
	}
	if result.Meta.Attempts != 1 {
		t.Fatalf("4xx 不应重试，实际尝试 %d", result.Meta.Attempts)
	}
}

func TestProxyContextCancelStopsRetry(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	proxy, _ := newTestProxy(t, handler)
	proxy.BackoffBase = 50 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	result := proxy.Forward(ctx, "/upstream/coordinate", url.Values{})

	if result.Meta.Attempts > 1 {
		t.Fatalf("上下文已取消，不应继续重试，实际 %d 次", result.Meta.Attempts)
	}
}
