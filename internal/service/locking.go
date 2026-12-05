package service

import "net/http"

import "treetable/internal/treetbl"

// readView runs a GET handler under the store's read lock.
func (h *Handler) readView(fn func()) {
	h.Store.Mu.RLock()
	defer h.Store.Mu.RUnlock()
	fn()
}

// mutate runs a state-changing handler under the store's write lock.
func (h *Handler) mutate(fn func()) {
	h.Store.Mu.Lock()
	defer h.Store.Mu.Unlock()
	fn()
}

// guardedRespond / guardedFail record audit while the store lock is held.
func (h *Handler) guardedRespond(w http.ResponseWriter, r *http.Request, action string, status int, payload any) {
	h.Store.Record(treetbl.AuditEntry{
		Method: r.Method, Path: r.URL.Path, Action: action, OK: true,
		Status: status, ClientReq: r.Header.Get("X-Request-Id"),
	})
	writeJSON(w, status, payload)
}

func (h *Handler) guardedFail(w http.ResponseWriter, r *http.Request, action string, err error) {
	status := statusForErr(err)
	h.Store.Record(treetbl.AuditEntry{
		Method: r.Method, Path: r.URL.Path, Action: action, OK: false,
		Status: status, Detail: err.Error(),
		ClientReq: r.Header.Get("X-Request-Id"),
	})
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
