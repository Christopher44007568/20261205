package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"uid5-0055/internal/domain"
	"uid5-0055/internal/guide"
	"uid5-0055/internal/simulator"
)

// guideResult is the uniform action-guide payload. Every branch (success,
// empty sample, service error, version conflict) carries source, version
// and failureBranch so clients and auditors can tell where the result came
// from, which revision it is based on and which failure branch was taken.
type guideResult struct {
	OK            bool                  `json:"ok"`
	Source        string                `json:"source"`
	Version       int64                 `json:"version"`
	FailureBranch string                `json:"failureBranch"`
	WorkspaceID   string                `json:"workspaceId"`
	Mode          string                `json:"mode"`
	ServerTime    time.Time             `json:"serverTime"`
	Guide         *guide.Document       `json:"guide,omitempty"`
	EmptySample   *guide.EmptySample    `json:"emptySample,omitempty"`
	Error         *ErrorBody            `json:"error,omitempty"`
	Conflict      *guide.ConflictInfo   `json:"conflict,omitempty"`
	Revision      *guide.RevisionRecord `json:"revision,omitempty"`
}

func (s *Server) handleGetGuide(w http.ResponseWriter, r *http.Request) {
	wsID := r.URL.Query().Get("workspace")
	if wsID == "" {
		wsID = "projects"
	}
	if _, ok := domain.Find(wsID); !ok {
		writeGuideError(w, http.StatusNotFound, guide.SourceService, 0, guide.BranchServiceError, wsID, "unknown", ErrorBody{
			Code: "UNKNOWN_WORKSPACE", Message: fmt.Sprintf("未知工作区：%q", wsID),
			Reason: "行动引导只能为已注册的本地工作区生成。", NextAction: "switch-workspace",
		})
		return
	}

	mode := r.URL.Query().Get("mode")
	if mode == "" {
		mode = string(s.Sim.GuideMode())
	}
	if mode != string(simulator.GuideModeNormal) && mode != string(simulator.GuideModeEmpty) && mode != string(simulator.GuideModeError) {
		writeGuideError(w, http.StatusBadRequest, guide.SourceService, 0, guide.BranchServiceError, wsID, mode, ErrorBody{
			Code: "UNKNOWN_GUIDE_MODE", Message: "未知引导模式：" + mode,
			Reason: "mode 仅支持 normal、empty、error。", NextAction: "retry-guide", Retryable: true,
		})
		return
	}

	doc := s.Guide.Get(wsID)
	now := time.Now()

	switch mode {
	case string(simulator.GuideModeError):
		writeJSON(w, http.StatusInternalServerError, guideResult{
			OK: false, Source: guide.SourceService, Version: doc.Version,
			FailureBranch: guide.BranchServiceError, WorkspaceID: wsID, Mode: mode, ServerTime: now,
			Error: &ErrorBody{
				Code:       "GUIDE_SAMPLE_FAILURE",
				Message:    "行动引导样例源返回错误（Go 服务注入 mode=error）",
				Reason:     "空状态行动引导在向本地样例提供器请求空结果样例时收到错误，引导内容未能组装；已进入 service-error 失败分支。",
				NextAction: "retry-guide", NextLabel: "重新获取行动引导", Retryable: true,
				Details: map[string]any{"workspaceId": wsID, "upstream": "go-empty-sample-provider", "injected": true},
			},
		})
		return

	case string(simulator.GuideModeEmpty):
		fallback := guide.FallbackGuide(wsID)
		fallback.Version = doc.Version
		sample := guide.EmptySampleFor(wsID, string(simulator.GuideModeEmpty))
		writeJSON(w, http.StatusOK, guideResult{
			OK: true, Source: guide.SourceEmptySample, Version: doc.Version,
			FailureBranch: guide.BranchEmptyResult, WorkspaceID: wsID, Mode: mode, ServerTime: now,
			Guide: fallback, EmptySample: &sample,
		})
		return
	}

	sample := guide.EmptySampleFor(wsID, string(simulator.GuideModeNormal))
	writeJSON(w, http.StatusOK, guideResult{
		OK: true, Source: doc.Source, Version: doc.Version,
		FailureBranch: guide.BranchNone, WorkspaceID: wsID, Mode: mode, ServerTime: now,
		Guide: doc, EmptySample: &sample,
	})
}

func (s *Server) handleModifyGuide(w http.ResponseWriter, r *http.Request) {
	var req guide.ModifyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeGuideError(w, http.StatusBadRequest, guide.SourceService, 0, guide.BranchServiceError, req.WorkspaceID, "modify", ErrorBody{
			Code: "INVALID_PAYLOAD", Message: "请求体不是合法 JSON", Reason: err.Error(),
			NextAction: "retry-guide", Retryable: true,
		})
		return
	}
	if req.WorkspaceID == "" {
		req.WorkspaceID = "projects"
	}
	if _, ok := domain.Find(req.WorkspaceID); !ok {
		writeGuideError(w, http.StatusNotFound, guide.SourceService, 0, guide.BranchServiceError, req.WorkspaceID, "modify", ErrorBody{
			Code: "UNKNOWN_WORKSPACE", Message: fmt.Sprintf("未知工作区：%q", req.WorkspaceID), Reason: "无法修改未知工作区的引导。",
		})
		return
	}
	if req.Actor == "" {
		req.Actor = "guide-panel"
	}

	doc, conflict, rec := s.Guide.Modify(req)
	now := time.Now()
	if conflict != nil {
		writeJSON(w, http.StatusConflict, guideResult{
			OK: false, Source: conflict.CurrentSource, Version: conflict.CurrentVersion,
			FailureBranch: guide.BranchVersionConflict, WorkspaceID: req.WorkspaceID, Mode: "modify", ServerTime: now,
			Guide: conflict.CurrentDoc, Conflict: conflict,
			Error: &ErrorBody{
				Code:       "GUIDE_VERSION_CONFLICT",
				Message:    fmt.Sprintf("引导版本冲突：期望版本 %d，当前版本 %d", conflict.ExpectedVersion, conflict.CurrentVersion),
				Reason:     "另一个并发修改已经提交了更新（乐观版本号不匹配）；本次修改未覆盖对方内容，已进入 version-conflict 失败分支。",
				NextAction: "rebase-guide", NextLabel: "基于最新版本合并后重试", Retryable: true,
				Details: map[string]any{
					"expectedVersion": conflict.ExpectedVersion,
					"currentVersion":  conflict.CurrentVersion,
					"currentSource":   conflict.CurrentSource,
					"recordedBranch":  rec.Branch,
				},
			},
		})
		return
	}

	writeJSON(w, http.StatusOK, guideResult{
		OK: true, Source: doc.Source, Version: doc.Version,
		FailureBranch: guide.BranchNone, WorkspaceID: req.WorkspaceID, Mode: "modify", ServerTime: now,
		Guide: doc, Revision: &rec,
	})
}

func (s *Server) handleGuideHistory(w http.ResponseWriter, r *http.Request) {
	wsID := r.URL.Query().Get("workspace")
	if wsID == "" {
		wsID = "projects"
	}
	doc := s.Guide.Get(wsID)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "source": guide.SourceService, "version": doc.Version,
		"failureBranch": guide.BranchNone, "serverTime": time.Now(),
		"workspaceId": wsID, "history": s.Guide.History(wsID),
	})
}

func writeGuideError(w http.ResponseWriter, status int, source string, version int64, branch, wsID, mode string, body ErrorBody) {
	body.FailureBranch = branch
	writeJSON(w, status, guideResult{
		OK: false, Source: source, Version: version, FailureBranch: branch,
		WorkspaceID: wsID, Mode: mode, ServerTime: time.Now(), Error: &body,
	})
}
