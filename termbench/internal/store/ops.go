package store

import (
	"fmt"
	"time"
)

func nowUTC() string { return time.Now().UTC().Format(time.RFC3339) }

// CreateConcept 登记概念；同名不同义通过不同概念 ID 分开。
func (s *Store) CreateConcept(c Concept) (Concept, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.concepts[c.ID]; exists {
		return Concept{}, fmt.Errorf("%w: 概念 %s 已存在", ErrConflict, c.ID)
	}
	if c.CreatedAt == "" {
		c.CreatedAt = nowUTC()
	}
	s.concepts[c.ID] = &c
	return c, nil
}

// UpsertModuleTerm 登记/更新模块术语定义。更新时版本号递增，
// 并把已应用裁决的采纳记录标记为 superseded（待复核）。
func (s *Store) UpsertModuleTerm(t ModuleTerm) (ModuleTerm, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.concepts[t.ConceptID]; !ok {
		return ModuleTerm{}, fmt.Errorf("%w: 概念 %s", ErrNotFound, t.ConceptID)
	}
	key := t.ConceptID + "|" + t.Module
	if existingID, ok := s.termKey[key]; ok {
		existing := s.terms[existingID]
		existing.Definition = t.Definition
		existing.CurrentTranslation = t.CurrentTranslation
		existing.Domain = t.Domain
		existing.Language = t.Language
		existing.SourceTerm = t.SourceTerm
		existing.Version++
		existing.UpdatedAt = nowUTC()
		s.markSupersededLocked(t.ConceptID, t.Module, existing.CurrentTranslation)
		return *existing, nil
	}
	if t.ID == "" {
		t.ID = fmt.Sprintf("term-%d", len(s.terms)+1)
	}
	t.Version = 1
	t.UpdatedAt = nowUTC()
	s.terms[t.ID] = &t
	s.termKey[key] = t.ID
	s.conceptTerms[t.ConceptID] = append(s.conceptTerms[t.ConceptID], t.ID)
	return t, nil
}

func (s *Store) markSupersededLocked(conceptID, module, newTranslation string) {
	for _, ad := range s.adoptions {
		if ad.ConceptID == conceptID && ad.Module == module && ad.Status == AdoptionApplied {
			ad.Status = AdoptionSuperseded
			ad.UpdatedAt = nowUTC()
			s.history = append(s.history, HistoryEntry{
				ID:        fmt.Sprintf("h-%d", len(s.history)+1),
				ConceptID: conceptID,
				Action:    "module_updated",
				Operator:  module,
				Detail:    fmt.Sprintf("模块更新为译法 %q，原裁决采纳进入待复核", newTranslation),
				CreatedAt: nowUTC(),
			})
		}
	}
}

// AddCandidate 追加候选译法，领域/语境/证据随候选保留。
func (s *Store) AddCandidate(c Candidate) (Candidate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.concepts[c.ConceptID]; !ok {
		return Candidate{}, fmt.Errorf("%w: 概念 %s", ErrNotFound, c.ConceptID)
	}
	if c.ID == "" {
		c.ID = fmt.Sprintf("cand-%d", len(s.candidates)+1)
	}
	c.CreatedAt = nowUTC()
	s.candidates[c.ID] = &c
	return c, nil
}

// PutArbitration 由服务层在多步骤流程成功后写入；失败流程写入 failed 状态。
func (s *Store) PutArbitration(a Arbitration) (Arbitration, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.concepts[a.ConceptID]; !ok {
		return Arbitration{}, fmt.Errorf("%w: 概念 %s", ErrNotFound, a.ConceptID)
	}
	if existing, ok := s.arbitrations[a.ConceptID]; ok && existing.Status == StatusDecided && a.Status == StatusDecided {
		return Arbitration{}, ErrAlreadyDecided
	}
	a.Version = 1
	if existing, ok := s.arbitrations[a.ConceptID]; ok {
		a.Version = existing.Version + 1
	}
	a.UpdatedAt = nowUTC()
	s.arbitrations[a.ConceptID] = &a
	return a, nil
}

// GetArbitration 读取裁决（含 failed/withdrawn，历史理由始终可查）。
func (s *Store) GetArbitration(conceptID string) (Arbitration, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.arbitrations[conceptID]
	if !ok {
		return Arbitration{}, false
	}
	return *a, true
}

// WithdrawArbitration 撤回裁决：模块采纳恢复为各自旧译法（reverted），
// 裁决本身转为 withdrawn，理由、操作者、流水全部保留。
func (s *Store) WithdrawArbitration(conceptID, operator, reason string) (Arbitration, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	arb, ok := s.arbitrations[conceptID]
	if !ok {
		return Arbitration{}, ErrNoArbitration
	}
	if arb.Status == StatusWithdrawn {
		return Arbitration{}, fmt.Errorf("%w: 裁决已撤回", ErrConflict)
	}
	arb.Status = StatusWithdrawn
	arb.FailedStep = ""
	arb.FailureDetail = ""
	arb.Version++
	arb.UpdatedAt = nowUTC()
	for _, ad := range s.adoptions {
		if ad.ConceptID != conceptID {
			continue
		}
		switch ad.Status {
		case AdoptionApplied:
			// 已应用到模块：恢复模块旧译法。
			if termID, ok := s.termKey[conceptID+"|"+ad.Module]; ok {
				if term, ok := s.terms[termID]; ok {
					term.CurrentTranslation = ad.PreviousTranslation
					term.UpdatedAt = nowUTC()
				}
			}
			ad.Status = AdoptionReverted
			ad.UpdatedAt = nowUTC()
		case AdoptionPending, AdoptionSuperseded:
			// 待采纳或已被模块更新覆盖：撤回仅关闭采纳单，
			// superseded 情况下模块译法是模块自身更新值，不得覆盖。
			ad.Status = AdoptionReverted
			ad.UpdatedAt = nowUTC()
		}
	}
	s.appendHistoryLocked(HistoryEntry{
		ConceptID: conceptID, Action: "withdraw", Operator: operator, Reason: reason,
		Detail: fmt.Sprintf("撤回裁决 %q，模块恢复旧译法，历史理由保留", arb.ChosenTranslation),
	})
	return *arb, nil
}

func (s *Store) appendHistoryLocked(h HistoryEntry) {
	h.ID = fmt.Sprintf("h-%d", len(s.history)+1)
	h.CreatedAt = nowUTC()
	s.history = append(s.history, h)
}

// AppendHistory 供服务层记录裁决、失败、采纳等流水。
func (s *Store) AppendHistory(h HistoryEntry) HistoryEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.appendHistoryLocked(h)
	return h
}
