package service

import (
	"fmt"

	"termbench/internal/store"
)

// 裁决流程的显式步骤名。任何一步失败都会留下失败痕迹，
// API 返回错误，绝不把失败流程伪装成完整裁决结果。
const (
	StepValidateConcept   = "validate_concept"
	StepValidateCandidate = "validate_candidate"
	StepCheckConflict     = "check_conflict"
	StepPersistDecision   = "persist_decision"
	StepNotifyModules     = "notify_modules"
)

var allSteps = []string{
	StepValidateConcept,
	StepValidateCandidate,
	StepCheckConflict,
	StepPersistDecision,
	StepNotifyModules,
}

type DecideRequest struct {
	ConceptID   string `json:"conceptId"`
	CandidateID string `json:"candidateId"`
	Operator    string `json:"operator"`
	Reason      string `json:"reason"`
	// FailStep 用于演示/验证失败处理：命中后该步骤返回错误。
	FailStep string `json:"failStep,omitempty"`
}

type Service struct {
	store *store.Store
}

func New(st *store.Store) *Service { return &Service{store: st} }

func (s *Service) Store() *store.Store { return s.store }

// ErrStepFailed 表示裁决流水线在指定步骤失败。
type ErrStepFailed struct {
	Step   string
	Reason string
}

func (e *ErrStepFailed) Error() string {
	return fmt.Sprintf("裁决流程在步骤 %s 失败：%s", e.Step, e.Reason)
}

// Decide 执行多步骤裁决。失败时：
//   - 写入/保留 failed 状态裁决与失败流水（若已进入持久化阶段）；
//   - 返回 ErrStepFailed，HTTP 层据此返回非 2xx；
//   - 不会产生 decided 记录，模块不会被静默改写。
func (s *Service) Decide(req DecideRequest) (store.Arbitration, error) {
	fail := func(step, reason string, candidate store.Candidate) (store.Arbitration, error) {
		s.store.AppendHistory(store.HistoryEntry{
			ConceptID: req.ConceptID,
			Action:    "decide_failed",
			Operator:  req.Operator,
			Reason:    req.Reason,
			Detail:    fmt.Sprintf("步骤 %s 失败：%s", step, reason),
		})
		// 进入持久化阶段后的失败要落 failed 记录，保证失败可追溯、不被伪装成成功。
		if step == StepPersistDecision || step == StepNotifyModules {
			failed, _ := s.store.PutArbitration(store.Arbitration{
				ID:                fmt.Sprintf("arb-%s", req.ConceptID),
				ConceptID:         req.ConceptID,
				Status:            store.StatusFailed,
				ChosenCandidate:   req.CandidateID,
				ChosenTranslation: candidate.Translation,
				Reason:            req.Reason,
				Operator:          req.Operator,
				FailedStep:        step,
				FailureDetail:     reason,
			})
			return failed, &ErrStepFailed{Step: step, Reason: reason}
		}
		return store.Arbitration{}, &ErrStepFailed{Step: step, Reason: reason}
	}

	// 步骤 1：校验概念存在（同名不同义已拆分为不同概念 ID）。
	detail, err := s.store.GetConceptDetail(req.ConceptID)
	if err != nil {
		return fail(StepValidateConcept, "概念不存在", store.Candidate{})
	}
	if req.FailStep == StepValidateConcept {
		return fail(StepValidateConcept, "注入的概念校验故障", store.Candidate{})
	}

	// 步骤 2：校验候选译法存在且归属该概念，保留领域/语境/证据。
	var chosen store.Candidate
	found := false
	for _, cand := range detail.Candidates {
		if cand.ID == req.CandidateID {
			chosen, found = cand, true
			break
		}
	}
	if !found {
		return fail(StepValidateCandidate, "候选译法不存在或不属于该概念", store.Candidate{})
	}
	if req.FailStep == StepValidateCandidate {
		return fail(StepValidateCandidate, "注入的候选校验故障", chosen)
	}

	// 步骤 3：冲突检查，已裁决的概念必须先撤回。
	if arb, ok := s.store.GetArbitration(req.ConceptID); ok && arb.Status == store.StatusDecided {
		return fail(StepCheckConflict, "已有生效裁决，需先撤回", chosen)
	}
	if req.FailStep == StepCheckConflict {
		return fail(StepCheckConflict, "注入的冲突检查故障", chosen)
	}

	// 步骤 4：持久化裁决。
	if req.FailStep == StepPersistDecision {
		return fail(StepPersistDecision, "注入的持久化故障（裁决未生效）", chosen)
	}
	arb, err := s.store.PutArbitration(store.Arbitration{
		ID:                fmt.Sprintf("arb-%s", req.ConceptID),
		ConceptID:         req.ConceptID,
		Status:            store.StatusDecided,
		ChosenCandidate:   chosen.ID,
		ChosenTranslation: chosen.Translation,
		Reason:            req.Reason,
		Operator:          req.Operator,
	})
	if err != nil {
		return fail(StepPersistDecision, err.Error(), chosen)
	}

	// 步骤 5：通知模块——仅生成 pending 采纳单，绝不静默改写模块译法。
	if req.FailStep == StepNotifyModules {
		return fail(StepNotifyModules, "注入的模块通知故障（裁决未对模块生效）", chosen)
	}
	if err := s.store.OpenPendingAdoptions(req.ConceptID, req.Operator); err != nil {
		return fail(StepNotifyModules, err.Error(), chosen)
	}

	s.store.AppendHistory(store.HistoryEntry{
		ConceptID: req.ConceptID,
		Action:    "decide",
		Operator:  req.Operator,
		Reason:    req.Reason,
		Detail:    fmt.Sprintf("采用候选 %q，等待各模块显式采纳", chosen.Translation),
	})
	return arb, nil
}

// Steps 暴露流水线步骤，供界面与测试展示。
func Steps() []string { return append([]string(nil), allSteps...) }
