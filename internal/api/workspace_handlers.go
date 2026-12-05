package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"uid5-0055/internal/domain"
	"uid5-0055/internal/simulator"
)

type workspaceSummary struct {
	ID                string                `json:"id"`
	Name              string                `json:"name"`
	ShortName         string                `json:"shortName"`
	Description       string                `json:"description"`
	SearchPlaceholder string                `json:"searchPlaceholder"`
	EmptyTitle        string                `json:"emptyTitle"`
	StatusOptions     []domain.StatusOption `json:"statusOptions"`
	ItemCount         int                   `json:"itemCount"`
}

type notice struct {
	Code      string            `json:"code"`
	Title     string            `json:"title"`
	Reason    string            `json:"reason"`
	Branch    string            `json:"branch"`
	Injected  bool              `json:"injected"`
	NextSteps []domain.NextStep `json:"nextSteps"`
}

type itemsResponse struct {
	OK            bool             `json:"ok"`
	Source        string           `json:"source"`
	Version       int64            `json:"version"`
	FailureBranch string           `json:"failureBranch"`
	Scenario      string           `json:"scenario"`
	ServerTime    time.Time        `json:"serverTime"`
	Workspace     workspaceSummary `json:"workspace"`
	Query         domain.Query     `json:"query"`
	Items         []domain.Item    `json:"items"`
	Total         int              `json:"total"`
	Notice        *notice          `json:"notice,omitempty"`
}

func (s *Server) handleListWorkspaces(w http.ResponseWriter, _ *http.Request) {
	wsList := domain.Workspaces()
	out := make([]workspaceSummary, 0, len(wsList))
	for _, ws := range wsList {
		out = append(out, toSummary(ws, len(s.Data.All(ws.ID))))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "source": "local-seed://workspaces", "version": s.Data.Revision(),
		"failureBranch": domain.BranchOK, "serverTime": time.Now(), "workspaces": out,
	})
}

func (s *Server) handleItems(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ws, ok := domain.Find(id)
	if !ok {
		writeAPIError(w, http.StatusNotFound, "local-seed://workspaces", s.Data.Revision(), domain.BranchLoadError, "", ErrorBody{
			Code: "UNKNOWN_WORKSPACE", Message: fmt.Sprintf("未知工作区：%q", id),
			Reason: "请求的工作区标识不在本地服务注册列表中。", NextAction: "switch-workspace",
			NextLabel: "回到项目工作区", Retryable: false,
		})
		return
	}

	q := domain.Query{Q: r.URL.Query().Get("q"), Status: r.URL.Query().Get("status")}.Normalize()
	sc := s.Sim.ScenarioFor(id)
	source := "local-mutable-store://" + id
	version := s.Data.Revision()
	now := time.Now()
	summary := toSummary(ws, len(s.Data.All(id)))

	switch sc {
	case simulator.ScenarioForbidden:
		steps := domain.NextStepsFor(domain.BranchForbidden, ws)
		writeAPIError(w, http.StatusForbidden, source, version, domain.BranchForbidden, string(sc), ErrorBody{
			Code:       "WORKSPACE_FORBIDDEN",
			Message:    fmt.Sprintf("403 Forbidden：当前身份无权访问「%s」（模拟器注入）", ws.Name),
			Reason:     domain.ReasonFor(ws, domain.BranchForbidden, q),
			NextAction: "request-access", NextLabel: steps[0].Label,
			Retryable: false,
			NextSteps: stepsToAny(steps),
			Details:   map[string]any{"workspaceId": id, "simulatedRole": "guest"},
		})
		return

	case simulator.ScenarioLoadError:
		steps := domain.NextStepsFor(domain.BranchLoadError, ws)
		writeAPIError(w, http.StatusInternalServerError, source, version, domain.BranchLoadError, string(sc), ErrorBody{
			Code:       "SIMULATED_LOAD_FAILURE",
			Message:    "500 Internal Server Error：本地模拟器注入的数据加载故障",
			Reason:     domain.ReasonFor(ws, domain.BranchLoadError, q),
			NextAction: "retry", NextLabel: steps[0].Label,
			Retryable: true,
			NextSteps: stepsToAny(steps),
			Details:   map[string]any{"workspaceId": id, "errorCode": "E_SIM_LOAD_500", "retryQuery": q},
		})
		return

	case simulator.ScenarioEmpty:
		steps := domain.NextStepsFor(domain.BranchEmptyData, ws)
		writeJSON(w, http.StatusOK, itemsResponse{
			OK: true, Source: source, Version: version,
			FailureBranch: domain.BranchEmptyData, Scenario: string(sc), ServerTime: now,
			Workspace: summary, Query: q, Items: []domain.Item{}, Total: 0,
			Notice: &notice{
				Code: "WORKSPACE_EMPTY", Title: ws.EmptyTitle,
				Reason: domain.ReasonFor(ws, domain.BranchEmptyData, q),
				Branch: domain.BranchEmptyData, Injected: true, NextSteps: steps,
			},
		})
		return

	case simulator.ScenarioNoResults:
		steps := domain.NextStepsFor(domain.BranchNoResults, ws)
		writeJSON(w, http.StatusOK, itemsResponse{
			OK: true, Source: source, Version: version,
			FailureBranch: domain.BranchNoResults, Scenario: string(sc), ServerTime: now,
			Workspace: summary, Query: q, Items: []domain.Item{}, Total: 0,
			Notice: &notice{
				Code: "SEARCH_NO_RESULTS", Title: "没有搜索结果",
				Reason: domain.ReasonFor(ws, domain.BranchNoResults, q),
				Branch: domain.BranchNoResults, Injected: true, NextSteps: steps,
			},
		})
		return
	}

	// Normal scenario: real filtering over the mutable store.
	items := s.Data.Query(ws, q)
	resp := itemsResponse{
		OK: true, Source: source, Version: version,
		FailureBranch: domain.BranchOK, Scenario: string(sc), ServerTime: now,
		Workspace: summary, Query: q, Items: items, Total: len(items),
	}
	if len(items) == 0 {
		branch := domain.BranchEmptyData
		code := "WORKSPACE_EMPTY"
		title := ws.EmptyTitle
		if q.Active() {
			branch = domain.BranchNoResults
			code = "SEARCH_NO_RESULTS"
			title = "没有搜索结果"
		}
		resp.FailureBranch = branch
		resp.Notice = &notice{
			Code: code, Title: title, Reason: domain.ReasonFor(ws, branch, q),
			Branch: branch, Injected: false, NextSteps: domain.NextStepsFor(branch, ws),
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleCreateItem(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ws, ok := domain.Find(id)
	if !ok {
		writeAPIError(w, http.StatusNotFound, "local-mutable-store://"+id, s.Data.Revision(), domain.BranchLoadError, "", ErrorBody{
			Code: "UNKNOWN_WORKSPACE", Message: fmt.Sprintf("未知工作区：%q", id), Reason: "无法向未注册的工作区写入记录。", NextAction: "switch-workspace",
		})
		return
	}
	var in CreateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeAPIError(w, http.StatusBadRequest, "local-mutable-store://"+id, s.Data.Revision(), domain.BranchLoadError, "", ErrorBody{
			Code: "INVALID_PAYLOAD", Message: "请求体不是合法 JSON", Reason: err.Error(), NextAction: "retry", Retryable: true,
		})
		return
	}
	if in.Title == "" {
		writeAPIError(w, http.StatusUnprocessableEntity, "local-mutable-store://"+id, s.Data.Revision(), domain.BranchEmptyData, "", ErrorBody{
			Code: "TITLE_REQUIRED", Message: "标题不能为空", Reason: "创建第一条记录至少需要填写标题。", NextAction: "create-item",
		})
		return
	}
	item := s.Data.Create(ws, in)
	writeJSON(w, http.StatusCreated, map[string]any{
		"ok": true, "source": "local-mutable-store://" + id, "version": s.Data.Revision(),
		"failureBranch": domain.BranchOK, "serverTime": time.Now(), "item": item,
	})
}

func (s *Server) handleImportSample(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, ok := domain.Find(id); !ok {
		writeAPIError(w, http.StatusNotFound, "local-seed://samples", s.Data.Revision(), domain.BranchLoadError, "", ErrorBody{
			Code: "UNKNOWN_WORKSPACE", Message: fmt.Sprintf("未知工作区：%q", id), Reason: "无法为未知工作区导入样例。",
		})
		return
	}
	imported := s.Data.ImportSample(id)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "source": "go-seed-sample://" + id, "version": s.Data.Revision(),
		"failureBranch": domain.BranchOK, "serverTime": time.Now(),
		"workspaceId": id, "imported": imported,
		"message": fmt.Sprintf("已从 Go 内置样例集导入 %d 条记录到「%s」。", imported, id),
	})
}

func (s *Server) handleAccessRequest(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ws, ok := domain.Find(id)
	if !ok {
		writeAPIError(w, http.StatusNotFound, "local-access", s.Data.Revision(), domain.BranchForbidden, "", ErrorBody{
			Code: "UNKNOWN_WORKSPACE", Message: fmt.Sprintf("未知工作区：%q", id), Reason: "无法对未知工作区提交权限申请。",
		})
		return
	}
	var body struct {
		Actor string `json:"actor"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	reqID := fmt.Sprintf("AR-%d", time.Now().UnixNano()%1_000_000)
	writeJSON(w, http.StatusAccepted, map[string]any{
		"ok": true, "source": "local-access-request", "version": s.Data.Revision(),
		"failureBranch": domain.BranchForbidden, "serverTime": time.Now(),
		"requestId": reqID, "workspaceId": id, "workspaceName": ws.Name,
		"status": "pending-approval", "actor": body.Actor,
		"message": fmt.Sprintf("已提交「%s」的访问权限申请（%s）。这是本地模拟器记录，可使用“模拟管理员授权”恢复访问。", ws.Name, reqID),
	})
}

func toSummary(ws domain.Workspace, count int) workspaceSummary {
	return workspaceSummary{
		ID: ws.ID, Name: ws.Name, ShortName: ws.ShortName, Description: ws.Description,
		SearchPlaceholder: ws.SearchPlaceholder, EmptyTitle: ws.EmptyTitle,
		StatusOptions: ws.StatusOptions, ItemCount: count,
	}
}

func stepsToAny(steps []domain.NextStep) []any {
	out := make([]any, len(steps))
	for i, st := range steps {
		out[i] = st
	}
	return out
}
