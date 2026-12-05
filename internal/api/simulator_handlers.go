package api

import (
	"encoding/json"
	"net/http"
	"time"

	"uid5-0055/internal/guide"
	"uid5-0055/internal/simulator"
)

type scenarioRequest struct {
	Workspace string `json:"workspace"`
	Scenario  string `json:"scenario"`
	Actor     string `json:"actor"`
}

type guideModeRequest struct {
	Mode  string `json:"mode"`
	Actor string `json:"actor"`
}

func (s *Server) handleSimulatorState(w http.ResponseWriter, _ *http.Request) {
	snap := s.Sim.Snapshot()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "source": "local-simulator", "version": snap.Revision,
		"failureBranch": "none", "serverTime": time.Now(), "simulator": snap,
		"scenarioOptions": []map[string]string{
			{"value": string(simulator.ScenarioNormal), "label": "正常数据"},
			{"value": string(simulator.ScenarioEmpty), "label": "空数据"},
			{"value": string(simulator.ScenarioLoadError), "label": "加载失败"},
			{"value": string(simulator.ScenarioNoResults), "label": "搜索无结果"},
			{"value": string(simulator.ScenarioForbidden), "label": "无权限"},
		},
		"guideModeOptions": []map[string]string{
			{"value": string(simulator.GuideModeNormal), "label": "正常引导 + 空结果样例"},
			{"value": string(simulator.GuideModeEmpty), "label": "样例源返回空结果"},
			{"value": string(simulator.GuideModeError), "label": "样例源返回错误"},
		},
	})
}

func (s *Server) handleSetScenario(w http.ResponseWriter, r *http.Request) {
	var req scenarioRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "local-simulator", s.Sim.Snapshot().Revision, "service-error", "", ErrorBody{
			Code: "INVALID_PAYLOAD", Message: "请求体不是合法 JSON", Reason: err.Error(), NextAction: "retry", Retryable: true,
		})
		return
	}
	sc := simulator.Scenario(req.Scenario)
	if !simulator.ValidScenario(sc) {
		writeAPIError(w, http.StatusBadRequest, "local-simulator", s.Sim.Snapshot().Revision, "service-error", "", ErrorBody{
			Code: "UNKNOWN_SCENARIO", Message: "未知场景：" + req.Scenario,
			Reason: "支持 normal / empty / error / no-results / forbidden。", NextAction: "open-simulator",
		})
		return
	}
	target := req.Workspace
	if target == "" {
		target = "all"
	}
	actor := req.Actor
	if actor == "" {
		actor = "simulator-panel"
	}
	snap := s.Sim.SetScenario(target, sc, actor)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "source": "local-simulator", "version": snap.Revision,
		"failureBranch": scenarioBranch(sc), "serverTime": time.Now(), "simulator": snap,
	})
}

func (s *Server) handleSetGuideMode(w http.ResponseWriter, r *http.Request) {
	var req guideModeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "local-simulator", s.Sim.Snapshot().Revision, guide.BranchServiceError, "", ErrorBody{
			Code: "INVALID_PAYLOAD", Message: "请求体不是合法 JSON", Reason: err.Error(), NextAction: "retry", Retryable: true,
		})
		return
	}
	mode := simulator.GuideMode(req.Mode)
	if !simulator.ValidGuideMode(mode) {
		writeAPIError(w, http.StatusBadRequest, "local-simulator", s.Sim.Snapshot().Revision, guide.BranchServiceError, "", ErrorBody{
			Code: "UNKNOWN_GUIDE_MODE", Message: "未知引导模式：" + req.Mode,
			Reason: "支持 normal / empty / error。", NextAction: "open-guide",
		})
		return
	}
	actor := req.Actor
	if actor == "" {
		actor = "simulator-panel"
	}
	snap := s.Sim.SetGuideMode(mode, actor)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "source": "local-simulator", "version": snap.Revision,
		"failureBranch": "none", "serverTime": time.Now(), "simulator": snap,
	})
}

func (s *Server) handleSimulatorReset(w http.ResponseWriter, _ *http.Request) {
	snap := s.Sim.Reset("reset-button")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "source": "local-simulator", "version": snap.Revision,
		"failureBranch": "none", "serverTime": time.Now(), "simulator": snap,
	})
}

func scenarioBranch(sc simulator.Scenario) string {
	switch sc {
	case simulator.ScenarioEmpty:
		return "empty-data"
	case simulator.ScenarioLoadError:
		return "load-error"
	case simulator.ScenarioNoResults:
		return "search-no-results"
	case simulator.ScenarioForbidden:
		return "forbidden"
	default:
		return "none"
	}
}
