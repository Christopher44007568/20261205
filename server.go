package main

import (
	"embed"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

//go:embed web/*
var webAssets embed.FS

type App struct {
	store *Store
}

func NewApp() *App {
	return &App{store: NewStore()}
}

func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/proxy/documents", a.handleProxyDocuments)
	mux.HandleFunc("GET /api/state", a.handleState)
	mux.HandleFunc("POST /api/publish", a.handlePublish)
	mux.HandleFunc("POST /api/reset", a.handleReset)
	mux.HandleFunc("PATCH /api/sections/{id}", a.handleUpdateSection)
	mux.HandleFunc("DELETE /api/sections/{id}", a.handleDeleteSection)
	mux.HandleFunc("POST /api/links/{id}/repair", a.handleRepairLink)
	mux.HandleFunc("GET /api/health", a.handleHealth)
	mux.HandleFunc("GET /styles.css", a.handleAsset("web/styles.css", "text/css; charset=utf-8"))
	mux.HandleFunc("GET /app.js", a.handleAsset("web/app.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /", a.handleIndex)
	return withHeaders(mux)
}

func withHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self'; img-src 'self' data:")
		next.ServeHTTP(w, r)
	})
}

func (a *App) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.store.Snapshot(r.URL.Query().Get("lang")))
}

func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":    "ok",
		"service":   "crosslang-anchor-mapper",
		"proxy":     "go-request-proxy",
		"checkedAt": nowISO(),
	})
}

func (a *App) handlePublish(w http.ResponseWriter, r *http.Request) {
	result := a.store.Publish()
	if result.Status != "published" {
		writeJSON(w, http.StatusConflict, result)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a *App) handleReset(w http.ResponseWriter, r *http.Request) {
	snapshot := a.store.Reset()
	writeJSON(w, http.StatusOK, MutationResponse{
		Status:   "reset",
		Message:  "模拟数据已恢复到初始状态",
		Snapshot: snapshot,
	})
}

type updateSectionRequest struct {
	ConceptID *string `json:"conceptId"`
	Title     *string `json:"title"`
}

func (a *App) handleUpdateSection(w http.ResponseWriter, r *http.Request) {
	var request updateSectionRequest
	if err := decodeJSON(r, &request); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_json", "请求体不是有效的 JSON")
		return
	}
	if request.ConceptID == nil && request.Title == nil {
		writeAPIError(w, http.StatusBadRequest, "empty_update", "至少需要修改概念 ID 或标题")
		return
	}
	conceptID := ""
	if request.ConceptID != nil {
		conceptID = strings.TrimSpace(*request.ConceptID)
		if conceptID == "" {
			writeAPIError(w, http.StatusUnprocessableEntity, "empty_concept_id", "概念 ID 不能为空")
			return
		}
	}
	title := ""
	if request.Title != nil {
		title = *request.Title
	}
	snapshot, err := a.store.UpdateSection(r.PathValue("id"), conceptID, title, request.Title != nil)
	if err != nil {
		a.writeMutationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, MutationResponse{
		Status:   "updated",
		Message:  "章节映射已更新；标题变化不会改变锚点",
		Snapshot: snapshot,
	})
}

func (a *App) handleDeleteSection(w http.ResponseWriter, r *http.Request) {
	snapshot, affected, err := a.store.DeleteSection(r.PathValue("id"))
	if err != nil {
		a.writeMutationError(w, err)
		return
	}
	message := "章节已删除"
	if len(affected) > 0 {
		message = "章节已删除，受影响的旧链接已进入待处理（未匹配相近标题）"
	}
	writeJSON(w, http.StatusOK, MutationResponse{
		Status:        "deleted",
		Message:       message,
		Snapshot:      snapshot,
		AffectedLinks: affected,
	})
}

type repairLinkRequest struct {
	ConceptID string `json:"conceptId"`
}

func (a *App) handleRepairLink(w http.ResponseWriter, r *http.Request) {
	var request repairLinkRequest
	if err := decodeJSON(r, &request); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_json", "请求体不是有效的 JSON")
		return
	}
	snapshot, err := a.store.RepairLink(r.PathValue("id"), strings.TrimSpace(request.ConceptID))
	if err != nil {
		a.writeMutationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, MutationResponse{
		Status:   "repaired",
		Message:  "旧链接已重新映射，原始来源与 URL 保持不变",
		Snapshot: snapshot,
	})
}

func (a *App) writeMutationError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errSectionNotFound), errors.Is(err, errLinkNotFound):
		writeAPIError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, errInvalidConcept):
		writeAPIError(w, http.StatusUnprocessableEntity, "invalid_concept_id", "概念 ID 仅允许小写字母、数字、连字符和下划线")
	case errors.Is(err, errConceptMissing):
		writeAPIError(w, http.StatusConflict, "concept_unavailable", "目标概念在当前语言版本中不存在，无法解析")
	default:
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "操作失败")
	}
}

func decodeJSON(r *http.Request, target any) error {
	defer r.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(r.Body, 64<<10))
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}

func (a *App) handleAsset(path, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, err := webAssets.ReadFile(path)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeContent(w, r, path, time.Time{}, strings.NewReader(string(data)))
	}
}

func (a *App) handleIndex(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeAPIError(w, http.StatusNotFound, "api_not_found", "接口不存在")
		return
	}
	data, err := webAssets.ReadFile("web/index.html")
	if err != nil {
		http.Error(w, "web assets unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, "index.html", time.Time{}, strings.NewReader(string(data)))
}
