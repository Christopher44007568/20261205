package service

import (
	"encoding/json"
	"errors"
	"net/http"

	"treetable/internal/treetbl"
)

type nodeReq struct {
	ID       string `json:"id"`
	ParentID string `json:"parentId"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Reparent bool   `json:"reparent"`
}

func (h *Handler) addNode(w http.ResponseWriter, r *http.Request) {
	var req nodeReq
	if err := decode(r, &req); err != nil {
		h.mutate(func() { h.guardedFail(w, r, "node.add", err) })
		return
	}
	h.mutate(func() {
		err := h.Store.AddNode(treetbl.Node{ID: req.ID, ParentID: req.ParentID, Name: req.Name, Kind: req.Kind})
		if err != nil {
			h.guardedFail(w, r, "node.add", err)
			return
		}
		h.guardedRespond(w, r, "node.add", http.StatusOK, map[string]any{"id": req.ID})
	})
}

func (h *Handler) updateNode(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req nodeReq
	if err := decode(r, &req); err != nil {
		h.mutate(func() { h.guardedFail(w, r, "node.update", err) })
		return
	}
	h.mutate(func() {
		if err := h.Store.UpdateNode(id, req.Name, req.ParentID, req.Reparent); err != nil {
			h.guardedFail(w, r, "node.update", err)
			return
		}
		h.guardedRespond(w, r, "node.update", http.StatusOK, map[string]any{"id": id})
	})
}

func (h *Handler) deleteNode(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	h.mutate(func() {
		if err := h.Store.DeleteNode(id); err != nil {
			h.guardedFail(w, r, "node.delete", err)
			return
		}
		h.guardedRespond(w, r, "node.delete", http.StatusOK, map[string]any{"deleted": id})
	})
}

type stageReq struct {
	Changes []treetbl.StagedChange `json:"changes"`
}

func (h *Handler) stage(w http.ResponseWriter, r *http.Request) {
	var req stageReq
	if err := decode(r, &req); err != nil {
		h.mutate(func() { h.guardedFail(w, r, "stage.create", err) })
		return
	}
	h.mutate(func() {
		stage, err := h.Store.StageEdit(req.Changes)
		if err != nil {
			h.guardedFail(w, r, "stage.create", err)
			return
		}
		h.guardedRespond(w, r, "stage.create", http.StatusOK, stage)
	})
}

func (h *Handler) getStage(w http.ResponseWriter, r *http.Request) {
	h.readView(func() {
		h.guardedRespond(w, r, "stage.get", http.StatusOK, map[string]any{"stage": h.Store.Stage})
	})
}

func (h *Handler) discardStage(w http.ResponseWriter, r *http.Request) {
	h.mutate(func() {
		discarded := h.Store.DiscardStage()
		h.guardedRespond(w, r, "stage.discard", http.StatusOK, map[string]any{"discarded": discarded})
	})
}

func (h *Handler) commitStage(w http.ResponseWriter, r *http.Request) {
	h.mutate(func() {
		if err := h.Store.Commit(); err != nil {
			h.guardedFail(w, r, "stage.commit", err)
			return
		}
		h.guardedRespond(w, r, "stage.commit", http.StatusOK,
			map[string]any{"committed": true, "version": h.Store.Version})
	})
}

func decode(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	return nil
}

func statusForErr(err error) int {
	switch {
	case errors.Is(err, treetbl.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, treetbl.ErrStaleVersion):
		return http.StatusConflict
	case errors.Is(err, treetbl.ErrDuplicateID), errors.Is(err, treetbl.ErrStageExists),
		errors.Is(err, treetbl.ErrCycle), errors.Is(err, treetbl.ErrUnknownParent),
		errors.Is(err, treetbl.ErrInvalidID):
		return http.StatusBadRequest
	default:
		return http.StatusInternalServerError
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
