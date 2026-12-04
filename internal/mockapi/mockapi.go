// Package mockapi provides the local mock API used by the ARIA inspector
// frontend during development. It serves an empty result sample (so the page
// can diff against a known-empty baseline) and an idempotent role-check
// endpoint.
package mockapi

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sort"
	"sync"
	"time"
)

// CheckItem is one role-check unit submitted by the page.
type CheckItem struct {
	ID         string            `json:"id"`
	Role       string            `json:"role"`
	Attributes map[string]string `json:"attributes,omitempty"`
}

// CheckRequest is the payload of POST /api/aria/role-check.
type CheckRequest struct {
	// OperationID identifies one logical check operation. Repeating the
	// same OperationID never re-executes the operation; the cached result
	// is returned instead (the operation takes effect only once).
	OperationID string `json:"operationId"`
	// Attempt is 1 for the first try and >=2 for retries. Retries are
	// expected to carry only the previously failed items.
	Attempt int         `json:"attempt"`
	Items   []CheckItem `json:"items"`
}

// ItemResult is the per-item verdict.
type ItemResult struct {
	ID     string `json:"id"`
	Role   string `json:"role"`
	Status string `json:"status"` // "ok" | "failed"
	Reason string `json:"reason,omitempty"`
}

// CheckResponse is returned by the role-check endpoint.
type CheckResponse struct {
	OperationID string       `json:"operationId"`
	Attempt     int          `json:"attempt"`
	Duplicate   bool         `json:"duplicate"` // true when the operation was already applied
	Results     []ItemResult `json:"results"`
	CheckedAt   string       `json:"checkedAt"`
}

// EmptySample is the canonical empty diagnostics sample served at
// GET /api/aria/empty-sample. The page compares its own scan output shape
// against this document.
type EmptySample struct {
	Version     int           `json:"version"`
	GeneratedBy string        `json:"generatedBy"`
	Diagnostics []interface{} `json:"diagnostics"`
	Stats       SampleStats   `json:"stats"`
}

// SampleStats mirrors the stats block the page produces for a scan.
type SampleStats struct {
	Scanned   int `json:"scanned"`
	Skipped   int `json:"skipped"`
	Invisible int `json:"invisible"`
	Errors    int `json:"errors"`
	Warnings  int `json:"warnings"`
}

// Server is the mock API handler set.
type Server struct {
	mu   sync.Mutex
	ops  map[string]*CheckResponse
	seen map[string]int // item ID -> times processed (drives mock flakiness)
	now  func() time.Time
}

// NewServer builds a Server with empty state.
func NewServer() *Server {
	return &Server{
		ops:  make(map[string]*CheckResponse),
		seen: make(map[string]int),
		now:  time.Now,
	}
}

// RegisterRoutes mounts the mock API on mux under /api/aria/.
func (s *Server) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/aria/empty-sample", s.handleEmptySample)
	mux.HandleFunc("/api/aria/role-check", s.handleRoleCheck)
}

func (s *Server) handleEmptySample(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, EmptySample{
		Version:     1,
		GeneratedBy: "mockapi/go",
		Diagnostics: []interface{}{},
		Stats:       SampleStats{},
	})
}

func (s *Server) handleRoleCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req CheckRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	if req.OperationID == "" {
		writeError(w, http.StatusBadRequest, "operationId is required")
		return
	}
	if req.Attempt < 1 {
		req.Attempt = 1
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	// Idempotency: the same operation only ever takes effect once.
	if cached, ok := s.ops[req.OperationID]; ok {
		dup := *cached
		dup.Duplicate = true
		writeJSON(w, http.StatusOK, dup)
		return
	}

	resp := &CheckResponse{
		OperationID: req.OperationID,
		Attempt:     req.Attempt,
		Results:     make([]ItemResult, 0, len(req.Items)),
		CheckedAt:   s.now().UTC().Format(time.RFC3339),
	}
	for _, item := range req.Items {
		resp.Results = append(resp.Results, s.process(item, req.Attempt))
	}
	sort.Slice(resp.Results, func(i, j int) bool { return resp.Results[i].ID < resp.Results[j].ID })
	s.ops[req.OperationID] = resp
	writeJSON(w, http.StatusOK, *resp)
}

// process evaluates one item. The mock fails an item deterministically on its
// first-ever attempt (based on a hash of the item ID) so the page can
// exercise its "retry only the failed items" flow; every item succeeds from
// its second processing onward, unless the role is unknown.
func (s *Server) process(item CheckItem, attempt int) ItemResult {
	res := ItemResult{ID: item.ID, Role: item.Role, Status: "ok"}
	if !knownRole(item.Role) {
		res.Status = "failed"
		res.Reason = "unknown role: " + item.Role
		return res
	}
	s.seen[item.ID]++
	if s.seen[item.ID] == 1 && attempt == 1 && flaky(item.ID) {
		res.Status = "failed"
		res.Reason = "transient mock failure, retry this item"
	}
	return res
}

// flaky deterministically flags roughly half of item IDs.
func flaky(id string) bool {
	sum := sha256.Sum256([]byte(id))
	n := hex.EncodeToString(sum[:1])[0]
	return n >= '8'
}

func knownRole(role string) bool {
	_, ok := knownRoles[role]
	return ok
}

var knownRoles = map[string]struct{}{
	"alert": {}, "alertdialog": {}, "application": {}, "article": {},
	"banner": {}, "button": {}, "cell": {}, "checkbox": {}, "columnheader": {},
	"combobox": {}, "complementary": {}, "contentinfo": {}, "definition": {},
	"dialog": {}, "directory": {}, "document": {}, "feed": {}, "figure": {},
	"form": {}, "generic": {}, "grid": {}, "gridcell": {}, "group": {},
	"heading": {}, "img": {}, "link": {}, "list": {}, "listbox": {},
	"listitem": {}, "log": {}, "main": {}, "marquee": {}, "math": {},
	"menu": {}, "menubar": {}, "menuitem": {}, "menuitemcheckbox": {},
	"menuitemradio": {}, "navigation": {}, "none": {}, "note": {}, "option": {},
	"presentation": {}, "progressbar": {}, "radio": {}, "radiogroup": {},
	"region": {}, "row": {}, "rowgroup": {}, "rowheader": {}, "scrollbar": {},
	"search": {}, "searchbox": {}, "separator": {}, "slider": {},
	"spinbutton": {}, "status": {}, "switch": {}, "tab": {}, "table": {},
	"tablist": {}, "tabpanel": {}, "term": {}, "textbox": {}, "timer": {},
	"toolbar": {}, "tooltip": {}, "tree": {}, "treegrid": {}, "treeitem": {},
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
