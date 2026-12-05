package store

import (
	"fmt"
	"sort"
)

// ApplyAdoption 由模块显式采纳裁决译法。裁决本身绝不静默改写模块译法，
// 必须经过该步骤；旧译法留存在 PreviousTranslation 以便撤回恢复。
func (s *Store) ApplyAdoption(conceptID, module, operator string) (Adoption, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	arb, ok := s.arbitrations[conceptID]
	if !ok || arb.Status != StatusDecided {
		return Adoption{}, fmt.Errorf("%w: 该概念没有生效中的裁决", ErrConflict)
	}
	termID, ok := s.termKey[conceptID+"|"+module]
	if !ok {
		return Adoption{}, fmt.Errorf("%w: 模块 %s 未登记该术语", ErrNotFound, module)
	}
	term := s.terms[termID]
	previous := term.CurrentTranslation

	for _, ad := range s.adoptions {
		if ad.ConceptID == conceptID && ad.Module == module {
			ad.Status = AdoptionApplied
			ad.AppliedTranslation = arb.ChosenTranslation
			ad.PreviousTranslation = previous
			ad.Operator = operator
			ad.UpdatedAt = nowUTC()
			term.CurrentTranslation = arb.ChosenTranslation
			term.UpdatedAt = nowUTC()
			s.appendHistoryLocked(HistoryEntry{
				ConceptID: conceptID, Action: "adopt", Operator: operator,
				Detail: fmt.Sprintf("模块 %s 显式采纳 %q（旧译法 %q）", module, arb.ChosenTranslation, previous),
			})
			return *ad, nil
		}
	}

	ad := Adoption{
		ID:                  fmt.Sprintf("adopt-%d", len(s.adoptions)+1),
		ConceptID:           conceptID,
		Module:              module,
		Status:              AdoptionApplied,
		AppliedTranslation:  arb.ChosenTranslation,
		PreviousTranslation: previous,
		Operator:            operator,
		UpdatedAt:           nowUTC(),
	}
	s.adoptions[ad.ID] = &ad
	term.CurrentTranslation = arb.ChosenTranslation
	term.UpdatedAt = nowUTC()
	s.appendHistoryLocked(HistoryEntry{
		ConceptID: conceptID, Action: "adopt", Operator: operator,
		Detail: fmt.Sprintf("模块 %s 显式采纳 %q（旧译法 %q）", module, arb.ChosenTranslation, previous),
	})
	return ad, nil
}

// AddSample 登记按业务标识检索的术语使用样例。
// OpenPendingAdoptions 在裁决生效后为每个受影响模块建立待采纳单。
// 注意：模块当前译法保持不变，必须等待模块显式 ApplyAdoption。
func (s *Store) OpenPendingAdoptions(conceptID, operator string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	arb, ok := s.arbitrations[conceptID]
	if !ok {
		return fmt.Errorf("%w: 裁决不存在", ErrNotFound)
	}
	for _, termID := range s.conceptTerms[conceptID] {
		term := s.terms[termID]
		existing := false
		for _, ad := range s.adoptions {
			if ad.ConceptID == conceptID && ad.Module == term.Module {
				// superseded / reverted 的采纳单重新挂起，等待模块复核确认。
				if ad.Status != AdoptionApplied {
					ad.Status = AdoptionPending
					ad.AppliedTranslation = arb.ChosenTranslation
					ad.Operator = operator
					ad.UpdatedAt = nowUTC()
				}
				existing = true
				break
			}
		}
		if !existing {
			ad := Adoption{
				ID:                 fmt.Sprintf("adopt-%d", len(s.adoptions)+1),
				ConceptID:          conceptID,
				Module:             term.Module,
				Status:             AdoptionPending,
				AppliedTranslation: arb.ChosenTranslation,
				Operator:           operator,
				UpdatedAt:          nowUTC(),
			}
			s.adoptions[ad.ID] = &ad
		}
	}
	s.appendHistoryLocked(HistoryEntry{
		ConceptID: conceptID, Action: "notify_modules", Operator: operator,
		Detail: fmt.Sprintf("已通知受影响模块，裁决译法 %q 等待显式采纳", arb.ChosenTranslation),
	})
	return nil
}

func (s *Store) AddSample(sample Sample) (Sample, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.concepts[sample.ConceptID]; !ok {
		return Sample{}, fmt.Errorf("%w: 概念 %s", ErrNotFound, sample.ConceptID)
	}
	if sample.ID == "" {
		sample.ID = fmt.Sprintf("sample-%d", len(s.samples)+1)
	}
	if sample.OccurredAt == "" {
		sample.OccurredAt = nowUTC()
	}
	s.samples[sample.ID] = &sample
	return sample, nil
}

// QuerySamples 按业务标识返回样例；scenario 非空时切换场景过滤。
func (s *Store) QuerySamples(bizID, scenario string) []Sample {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Sample, 0)
	for _, sample := range s.samples {
		if sample.BizID != bizID {
			continue
		}
		if scenario != "" && sample.Scenario != scenario {
			continue
		}
		out = append(out, *sample)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// GetConceptDetail 聚合裁决台详情所需的全部并列数据。
func (s *Store) GetConceptDetail(conceptID string) (ConceptDetail, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	concept, ok := s.snapshotConcept(conceptID)
	if !ok {
		return ConceptDetail{}, fmt.Errorf("%w: 概念 %s", ErrNotFound, conceptID)
	}
	detail := ConceptDetail{
		Concept: *concept,
		Terms:   s.orderedTerms(conceptID),
	}
	for _, cand := range s.candidates {
		if cand.ConceptID == conceptID {
			detail.Candidates = append(detail.Candidates, *cand)
		}
	}
	sort.Slice(detail.Candidates, func(i, j int) bool {
		return detail.Candidates[i].ID < detail.Candidates[j].ID
	})
	if arb, ok := s.arbitrations[conceptID]; ok {
		cp := *arb
		detail.Arbitration = &cp
	}
	for _, ad := range s.adoptions {
		if ad.ConceptID == conceptID {
			detail.Adoptions = append(detail.Adoptions, *ad)
		}
	}
	sort.Slice(detail.Adoptions, func(i, j int) bool {
		return detail.Adoptions[i].Module < detail.Adoptions[j].Module
	})
	for _, h := range s.history {
		if h.ConceptID == conceptID {
			detail.History = append(detail.History, h)
		}
	}
	for _, sample := range s.samples {
		if sample.ConceptID == conceptID {
			detail.Samples = append(detail.Samples, *sample)
		}
	}
	sort.Slice(detail.Samples, func(i, j int) bool {
		return detail.Samples[i].BizID < detail.Samples[j].BizID
	})
	return detail, nil
}

// FilterMeta 返回筛选用的领域、语言、状态枚举与当前数据取值。
func (s *Store) FilterMeta() map[string]any {
	s.mu.RLock()
	defer s.mu.RUnlock()
	domainSet := map[string]bool{}
	langSet := map[string]bool{}
	for _, c := range s.concepts {
		domainSet[c.Domain] = true
		langSet[c.Language] = true
	}
	return map[string]any{
		"domains":   keys(domainSet),
		"languages": keys(langSet),
		"statuses":  []ConceptStatus{StatusPending, StatusDecided, StatusReview, StatusWithdrawn, StatusFailed},
	}
}

func keys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
