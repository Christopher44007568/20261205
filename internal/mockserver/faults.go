package mockserver

import (
	"sync"
	"time"
)

// Fault configures repeatable mock behavior for one module resource key,
// addressed as "<lang>/<module>" (e.g. "zh-CN/editor").
type Fault struct {
	Resource  string `json:"resource"`
	FailTimes int    `json:"failTimes,omitempty"` // fail the next N requests once per configure
	Status    int    `json:"status,omitempty"`
	Code      string `json:"code,omitempty"`
	Missing   bool   `json:"missing,omitempty"` // persistent 404 until reset/reconfigure
}

// RequestRecord is one observed module request for repeatable test assertions
// (e.g. proving retry touches only the failed module).
type RequestRecord struct {
	Seq      int    `json:"seq"`
	Time     string `json:"time"`
	Method   string `json:"method"`
	Path     string `json:"path"`
	Resource string `json:"resource"`
	Outcome  string `json:"outcome"` // ok | fail | missing | not-found
	Status   int    `json:"status"`
}

// FaultView is the observable fault state.
type FaultView struct {
	Resource  string `json:"resource"`
	FailTimes int    `json:"failTimes"`
	Remaining int    `json:"remaining"`
	Status    int    `json:"status"`
	Code      string `json:"code"`
	Missing   bool   `json:"missing"`
}

type faultState struct {
	cfg       Fault
	remaining int
}

// FaultController is a concurrency-safe in-memory fault + request log.
type FaultController struct {
	mu      sync.Mutex
	faults  map[string]*faultState
	records []RequestRecord
	seq     int
	now     func() time.Time
}

// NewFaultController creates an empty controller.
func NewFaultController() *FaultController {
	return &FaultController{
		faults: make(map[string]*faultState),
		now:    time.Now,
	}
}

// SetClock overrides the timestamp clock (tests).
func (c *FaultController) SetClock(now func() time.Time) { c.now = now }

// Configure upserts faults by resource key. FailTimes defaults to 1 for a
// non-missing fault so a single injection reproduces fail-once retry tests.
func (c *FaultController) Configure(faults []Fault) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, f := range faults {
		key := NormalizeKey(f.Resource)
		if key == "" {
			continue
		}
		remaining := f.FailTimes
		if !f.Missing && remaining <= 0 {
			remaining = 1
		}
		c.faults[key] = &faultState{cfg: f, remaining: remaining}
	}
}

// Reset clears all faults and the request log.
func (c *FaultController) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.faults = make(map[string]*faultState)
	c.records = nil
	c.seq = 0
}

// Evaluate decides the response action for a resource key and consumes one
// fail-once token. Returns action "ok", "fail" or "missing".
func (c *FaultController) Evaluate(key string) (action string, status int, code string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	f, ok := c.faults[NormalizeKey(key)]
	if !ok {
		return "ok", 0, ""
	}
	if f.cfg.Missing {
		return "missing", 404, "MODULE_NOT_FOUND"
	}
	if f.remaining > 0 {
		f.remaining--
		status := f.cfg.Status
		if status == 0 {
			status = 500
		}
		code := f.cfg.Code
		if code == "" {
			code = "MODULE_FETCH_FAILED"
		}
		return "fail", status, code
	}
	return "ok", 0, ""
}

// Record appends a request record, keeping the last 200.
func (c *FaultController) Record(rec RequestRecord) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.seq++
	rec.Seq = c.seq
	if rec.Time == "" {
		rec.Time = c.now().UTC().Format(time.RFC3339Nano)
	}
	c.records = append(c.records, rec)
	if len(c.records) > 200 {
		c.records = c.records[len(c.records)-200:]
	}
}

// Snapshot returns fault views and a copy of the request log.
func (c *FaultController) Snapshot() ([]FaultView, []RequestRecord) {
	c.mu.Lock()
	defer c.mu.Unlock()
	views := make([]FaultView, 0, len(c.faults))
	for _, f := range c.faults {
		views = append(views, FaultView{
			Resource: f.cfg.Resource, FailTimes: f.cfg.FailTimes, Remaining: f.remaining,
			Status: f.cfg.Status, Code: f.cfg.Code, Missing: f.cfg.Missing,
		})
	}
	records := make([]RequestRecord, len(c.records))
	copy(records, c.records)
	return views, records
}

// NormalizeKey accepts "zh-CN/editor" or a full resource path and returns the
// "<lang>/<module>" fault key.
func NormalizeKey(resource string) string {
	r := resource
	if i := indexLast(r, "langpack/"); i >= 0 {
		r = r[i+len("langpack/"):]
	}
	parts := splitSlash(r)
	if len(parts) >= 2 {
		lang := parts[0]
		module := parts[len(parts)-1]
		module = trimSuffixDotJSON(module)
		// Path shape: <version>/<lang>/<module>.json -> take lang as second.
		if len(parts) >= 3 {
			lang = parts[1]
		}
		return lang + "/" + module
	}
	return r
}

func indexLast(s, sub string) int {
	idx := -1
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			idx = i
		}
	}
	return idx
}

func splitSlash(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '/' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	out = append(out, s[start:])
	return out
}

func trimSuffixDotJSON(s string) string {
	if len(s) > 5 && s[len(s)-5:] == ".json" {
		return s[:len(s)-5]
	}
	return s
}
