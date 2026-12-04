package share

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

type Handler struct {
	store       *Store
	constructor *Constructor
	mux         *http.ServeMux
}

func NewHandler(store *Store, constructor *Constructor) *Handler {
	h := &Handler{store: store, constructor: constructor}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", h.health)
	mux.HandleFunc("POST /api/share-tasks", h.createTask)
	mux.HandleFunc("GET /api/share-tasks/{id}", h.getTask)
	mux.HandleFunc("PATCH /api/share-tasks/{id}", h.updateTask)
	mux.HandleFunc("POST /api/share-tasks/{id}/construct", h.construct)
	mux.HandleFunc("POST /api/share-tasks/{id}/checkpoints", h.addCheckpoint)
	mux.HandleFunc("GET /api/share-tasks/{id}/checkpoints", h.listCheckpoints)
	mux.HandleFunc("POST /api/share-tasks/{id}/rollback", h.rollback)
	mux.HandleFunc("GET /api/share-tasks/{id}/history", h.listHistory)

	h.mux = mux
	return h
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mux.ServeHTTP(w, r)
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) createTask(w http.ResponseWriter, r *http.Request) {
	var req ConstructRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "请求体不是合法 JSON")
		return
	}
	if strings.TrimSpace(req.Title) == "" || strings.TrimSpace(req.Summary) == "" {
		writeError(w, http.StatusBadRequest, "invalid_field", "标题和摘要不能为空")
		return
	}
	task, reused, err := h.store.CreateTask(req)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "store_error", err.Error())
		return
	}
	status := http.StatusCreated
	if reused {
		// 幂等命中：重复点击拿到同一任务，而不是新建第二个。
		status = http.StatusOK
	}
	writeJSON(w, status, map[string]any{"task": task, "reused": reused})
}

func (h *Handler) getTask(w http.ResponseWriter, r *http.Request) {
	task, err := h.store.GetTask(r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"task": task})
}

func (h *Handler) updateTask(w http.ResponseWriter, r *http.Request) {
	var req UpdateRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "请求体不是合法 JSON")
		return
	}
	task, err := h.store.UpdateTask(r.PathValue("id"), req)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"task": task})
}

func (h *Handler) construct(w http.ResponseWriter, r *http.Request) {
	taskID := r.PathValue("id")
	task, err := h.constructor.Construct(r.Context(), taskID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			writeStoreError(w, err)
			return
		}
		writeError(w, http.StatusServiceUnavailable, "construct_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"task":    task,
		"payload": BuildPayload(task),
	})
}

func (h *Handler) addCheckpoint(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Reason string `json:"reason"`
	}
	if err := decode(r, &body); err != nil {
		body.Reason = "手动检查点"
	}
	cp, err := h.store.AddCheckpoint(r.PathValue("id"), body.Reason)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"checkpoint": cp})
}

func (h *Handler) listCheckpoints(w http.ResponseWriter, r *http.Request) {
	cps, err := h.store.ListCheckpoints(r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"checkpoints": cps})
}

func (h *Handler) rollback(w http.ResponseWriter, r *http.Request) {
	var req RollbackRequest
	if err := decode(r, &req); err != nil || strings.TrimSpace(req.CheckpointID) == "" {
		writeError(w, http.StatusBadRequest, "invalid_body", "需要提供 checkpointId")
		return
	}
	task, err := h.store.Rollback(r.PathValue("id"), req.CheckpointID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"task": task})
}

func (h *Handler) listHistory(w http.ResponseWriter, r *http.Request) {
	events, err := h.store.ListHistory(r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	// 历史仅作查看：该端点只有 GET，不提供任何修改入口。
	writeJSON(w, http.StatusOK, map[string]any{"history": events, "readOnly": true})
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func writeStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "资源不存在")
	case errors.Is(err, ErrVersionConflict):
		writeError(w, http.StatusConflict, "version_conflict", "版本已变化，请刷新后基于最新版本继续操作")
	default:
		writeError(w, http.StatusInternalServerError, "store_error", err.Error())
	}
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, APIError{Code: code, Message: msg})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
