package server

import (
	"encoding/json"
	"errors"
	"net/http"

	"l10ncheck/internal/locale"
)

// ErrorBody 是所有失败响应的固定结构，前端据此渲染失败状态，
// 杜绝把执行失败画成成功或展示无法辨认的混合结果。
type ErrorBody struct {
	OK      bool   `json:"ok"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// RecheckRequest 只携带单个资源包及基准内容，用于修复后局部重校验。
type RecheckRequest struct {
	BaseName string              `json:"baseName"`
	Base     locale.PackageInput `json:"base"`
	Package  locale.PackageInput `json:"package"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, ErrorBody{OK: false, Code: code, Message: message})
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request",
			"request body is not valid JSON: "+err.Error())
		return false
	}
	return true
}

// HandleCompare 执行完整比较。单个包语法错误在引擎内隔离，
// HTTP 层始终返回 200 + 结构化报告；只有请求本身非法才返回 4xx/5xx。
func HandleCompare(w http.ResponseWriter, r *http.Request) {
	var req locale.CompareRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if req.Base.Content == "" {
		writeError(w, http.StatusBadRequest, "missing_base", "base package content is required")
		return
	}
	if len(req.Packages) == 0 {
		writeError(w, http.StatusBadRequest, "missing_packages", "at least one package is required")
		return
	}
	report := locale.Compare(req)
	writeJSON(w, http.StatusOK, report)
}

// HandleRecheck 只重新解析并比较单个资源包。
// 引擎层 CompareOne 不触碰其他包，因此修复一个文件只更新相关汇总。
func HandleRecheck(w http.ResponseWriter, r *http.Request) {
	var req RecheckRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if req.Base.Content == "" || req.Package.Content == "" {
		writeError(w, http.StatusBadRequest, "missing_content",
			"both base and package content are required")
		return
	}
	base, perr := locale.ParsePackage(req.Base.Content)
	if perr != nil {
		writeError(w, http.StatusUnprocessableEntity, "base_unparseable", perr.Error())
		return
	}
	report := locale.CompareOne(base, req.BaseName, req.Package)
	writeJSON(w, http.StatusOK, report)
}

// HandleDrafts 仅通过显式接口读写草稿；校验处理器不调用本存储。
func HandleDrafts(store *DraftStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			draft, err := store.Get()
			if errors.Is(err, ErrDraftNotFound) {
				writeError(w, http.StatusNotFound, "no_draft", "no draft has been saved yet")
				return
			}
			writeJSON(w, http.StatusOK, draft)
		case http.MethodPut:
			var data DraftData
			if !decodeBody(w, r, &data) {
				return
			}
			writeJSON(w, http.StatusOK, store.Save(data))
		case http.MethodDelete:
			store.Clear()
			w.WriteHeader(http.StatusNoContent)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", r.Method+" not allowed")
		}
	}
}

// HandleAudit 返回请求来源审计记录。只读审计缓冲，不接触草稿。
func HandleAudit(log *AuditLog) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", r.Method+" not allowed")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"entries": log.Entries()})
	}
}
