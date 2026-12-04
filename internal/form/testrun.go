package form

import (
	"sync"
	"time"
)

// TestRequest is one item of an ordered batch.
type TestRequest struct {
	Seq        int    `json:"seq"`
	Action     string `json:"action"`
	FormID     string `json:"formId,omitempty"`
	FieldID    string `json:"fieldId,omitempty"`
	Value      any    `json:"value,omitempty"`
	StepID     string `json:"stepId,omitempty"`
	DelayMS    int    `json:"delayMs,omitempty"`
	Epoch      int    `json:"epoch,omitempty"`
	CallbackID string `json:"callbackId,omitempty"`
	Payload    string `json:"payload,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

// TestResponse preserves both request order and response timing.
type TestResponse struct {
	Seq        int            `json:"seq"`
	Action     string         `json:"action"`
	Status     int            `json:"status"`
	Error      string         `json:"error,omitempty"`
	ReceivedAt string         `json:"receivedAt"`
	StartedAt  string         `json:"startedAt"`
	ElapsedMS  int64          `json:"elapsedMs"`
	Body       map[string]any `json:"body,omitempty"`
}

// TestRun is one ordered batch execution.
type TestRun struct {
	ID        string         `json:"id"`
	Responses []TestResponse `json:"responses"`
}

// OrderedRunner serializes every batch so responses are emitted in exact
// request order with measured response times.
type OrderedRunner struct {
	mu      sync.Mutex
	app     *App
	counter int
}

// NewOrderedRunner binds the runner to the application services.
func NewOrderedRunner(app *App) *OrderedRunner {
	return &OrderedRunner{app: app}
}

// Run executes the batch strictly in slice order. The mutex makes concurrent
// HTTP calls to the test endpoint deterministic across batches too.
func (r *OrderedRunner) Run(reqs []TestRequest) *TestRun {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.counter++
	run := &TestRun{ID: runID(r.counter)}
	for _, req := range reqs {
		received := time.Now()
		started := received
		if req.DelayMS > 0 {
			time.Sleep(time.Duration(req.DelayMS) * time.Millisecond)
		}
		resp := TestResponse{
			Seq: req.Seq, Action: req.Action,
			ReceivedAt: received.UTC().Format(time.RFC3339Nano),
			StartedAt:  started.UTC().Format(time.RFC3339Nano),
		}
		body, status, errMsg := r.app.Dispatch(req)
		resp.Body = body
		resp.Status = status
		resp.Error = errMsg
		resp.ElapsedMS = time.Since(started).Milliseconds()
		run.Responses = append(run.Responses, resp)
	}
	return run
}

func runID(n int) string {
	return "run-" + time.Now().UTC().Format("20060102-150405") + "-" + itoa(n)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
