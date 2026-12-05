package service

import (
	"net/http"

	"treetable/internal/treetbl"
)

// Handler exposes the store over a small JSON API and records every call in
// arrival order, including failed ones.
type Handler struct {
	Store *treetbl.Store
}

// New wires the handler and registers routes on the given mux.
func New(store *treetbl.Store, mux *http.ServeMux) *Handler {
	h := &Handler{Store: store}
	mux.HandleFunc("GET /api/state", h.getState)
	mux.HandleFunc("GET /api/audit", h.getAudit)
	mux.HandleFunc("GET /api/nodes/{id}/state", h.nodeState)
	mux.HandleFunc("POST /api/filter", h.setFilter)
	mux.HandleFunc("POST /api/navigate", h.navigate)
	mux.HandleFunc("POST /api/expand", h.expand)
	mux.HandleFunc("POST /api/toggle", h.toggle)
	mux.HandleFunc("POST /api/batch", h.batch)
	mux.HandleFunc("POST /api/batch/undo", h.undoBatch)
	mux.HandleFunc("POST /api/nodes", h.addNode)
	mux.HandleFunc("PUT /api/nodes/{id}", h.updateNode)
	mux.HandleFunc("DELETE /api/nodes/{id}", h.deleteNode)
	mux.HandleFunc("POST /api/stage", h.stage)
	mux.HandleFunc("GET /api/stage", h.getStage)
	mux.HandleFunc("DELETE /api/stage", h.discardStage)
	mux.HandleFunc("POST /api/stage/commit", h.commitStage)
	return h
}

type stateResponse struct {
	Version int             `json:"version"`
	Rows    []treetbl.Row   `json:"rows"`
	Focus   string          `json:"focus"`
	Filter  string          `json:"filter"`
	Stage   *treetbl.Stage  `json:"stage"`
	Checked map[string]bool `json:"explicitChecked"`
}

func (h *Handler) getState(w http.ResponseWriter, r *http.Request) {
	h.readView(func() {
		h.guardedRespond(w, r, "state", http.StatusOK, stateResponse{
			Version: h.Store.Version,
			Rows:    h.Store.View.Rows(),
			Focus:   h.Store.View.Focus,
			Filter:  h.Store.View.Filter,
			Stage:   h.Store.Stage,
			Checked: h.Store.Selection.Checked,
		})
	})
}

func (h *Handler) getAudit(w http.ResponseWriter, r *http.Request) {
	h.readView(func() {
		entries := h.Store.Audit()
		h.guardedRespond(w, r, "audit", http.StatusOK, map[string]any{
			"entries": entries,
			"count":   len(entries),
		})
	})
}

func (h *Handler) setFilter(w http.ResponseWriter, r *http.Request) {
	var req filterReq
	if err := decode(r, &req); err != nil {
		h.mutate(func() { h.guardedFail(w, r, "filter", err) })
		return
	}
	h.mutate(func() {
		focus := h.Store.View.SetFilter(req.Filter)
		h.guardedRespond(w, r, "filter", http.StatusOK, map[string]any{"focus": focus})
	})
}

type filterReq struct {
	Filter string `json:"filter"`
}

type keyReq struct {
	Key string `json:"key"`
	ID  string `json:"id"`
}

func (h *Handler) navigate(w http.ResponseWriter, r *http.Request) {
	var req keyReq
	if err := decode(r, &req); err != nil {
		h.mutate(func() { h.guardedFail(w, r, "navigate", err) })
		return
	}
	h.mutate(func() {
		focus := h.Store.View.Navigate(req.Key)
		h.guardedRespond(w, r, "navigate", http.StatusOK, map[string]any{"focus": focus})
	})
}

func (h *Handler) expand(w http.ResponseWriter, r *http.Request) {
	var req keyReq
	if err := decode(r, &req); err != nil {
		h.mutate(func() { h.guardedFail(w, r, "expand", err) })
		return
	}
	h.mutate(func() {
		open := h.Store.View.ToggleExpand(req.ID)
		h.guardedRespond(w, r, "expand", http.StatusOK, map[string]any{"expanded": open})
	})
}

type idReq struct {
	ID string `json:"id"`
}

func (h *Handler) toggle(w http.ResponseWriter, r *http.Request) {
	var req idReq
	if err := decode(r, &req); err != nil {
		h.mutate(func() { h.guardedFail(w, r, "toggle", err) })
		return
	}
	h.mutate(func() {
		state, err := h.Store.Toggle(req.ID)
		if err != nil {
			h.guardedFail(w, r, "toggle", err)
			return
		}
		h.guardedRespond(w, r, "toggle", http.StatusOK, map[string]any{"state": state})
	})
}

type batchReq struct {
	BatchID string   `json:"batchId"`
	IDs     []string `json:"ids"`
	Target  bool     `json:"target"`
}

type batchIDReq struct {
	BatchID string `json:"batchId"`
}

func (h *Handler) batch(w http.ResponseWriter, r *http.Request) {
	var req batchReq
	if err := decode(r, &req); err != nil {
		h.mutate(func() { h.guardedFail(w, r, "batch", err) })
		return
	}
	h.mutate(func() {
		if err := h.Store.Batch(req.BatchID, req.IDs, req.Target); err != nil {
			h.guardedFail(w, r, "batch", err)
			return
		}
		h.guardedRespond(w, r, "batch", http.StatusOK, map[string]any{"batchId": req.BatchID})
	})
}

func (h *Handler) undoBatch(w http.ResponseWriter, r *http.Request) {
	var req batchIDReq
	if err := decode(r, &req); err != nil {
		h.mutate(func() { h.guardedFail(w, r, "batch.undo", err) })
		return
	}
	h.mutate(func() {
		if err := h.Store.UndoBatch(req.BatchID); err != nil {
			h.guardedFail(w, r, "batch.undo", err)
			return
		}
		h.guardedRespond(w, r, "batch.undo", http.StatusOK, map[string]any{"restored": true})
	})
}
