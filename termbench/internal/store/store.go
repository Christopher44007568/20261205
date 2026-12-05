package store

import (
	"errors"
	"sort"
	"strings"
	"sync"
)

var (
	ErrNotFound       = errors.New("termbench: 记录不存在")
	ErrAlreadyDecided = errors.New("termbench: 该概念已存在有效裁决，请先撤回再重新裁决")
	ErrNoCandidate    = errors.New("termbench: 候选译法不存在")
	ErrNoArbitration  = errors.New("termbench: 该概念没有可撤回的裁决")
	ErrConflict       = errors.New("termbench: 数据冲突")
)

// GroupFilter 对应裁决台的领域 / 语言 / 状态筛选。
type GroupFilter struct {
	Domain   string
	Language string
	Status   ConceptStatus
	Keyword  string
}

// Store 是带读写锁的内存存储，所有聚合查询都在锁内拷贝数据，
// 避免调用方在锁外读到被并发修改的切片。
type Store struct {
	mu sync.RWMutex

	concepts     map[string]*Concept
	terms        map[string]*ModuleTerm
	candidates   map[string]*Candidate
	arbitrations map[string]*Arbitration
	adoptions    map[string]*Adoption
	history      []HistoryEntry
	samples      map[string]*Sample

	// conceptTerms 索引概念下的模块术语 ID。
	conceptTerms map[string][]string
	// termKey 防止同一模块重复登记同一概念。
	termKey map[string]string
}

func New() *Store {
	return &Store{
		concepts:     map[string]*Concept{},
		terms:        map[string]*ModuleTerm{},
		candidates:   map[string]*Candidate{},
		arbitrations: map[string]*Arbitration{},
		adoptions:    map[string]*Adoption{},
		samples:      map[string]*Sample{},
		conceptTerms: map[string][]string{},
		termKey:      map[string]string{},
	}
}

func (s *Store) snapshotConcept(id string) (*Concept, bool) {
	c, ok := s.concepts[id]
	if !ok {
		return nil, false
	}
	cp := *c
	return &cp, true
}

// ConceptStatus 计算概念当前的裁决台状态：
// 模块更新导致待复核优先于已裁决展示。
func (s *Store) conceptStatus(conceptID string) (ConceptStatus, string) {
	arb, ok := s.arbitrations[conceptID]
	if !ok {
		return StatusPending, ""
	}
	status := arb.Status
	if status == StatusDecided {
		for _, ad := range s.adoptions {
			if ad.ConceptID == conceptID && ad.Status == AdoptionSuperseded {
				return StatusReview, arb.UpdatedAt
			}
		}
	}
	return status, arb.UpdatedAt
}

func (s *Store) reviewModules(conceptID string) []string {
	seen := map[string]bool{}
	var out []string
	for _, ad := range s.adoptions {
		if ad.ConceptID == conceptID && ad.Status == AdoptionSuperseded && !seen[ad.Module] {
			seen[ad.Module] = true
			out = append(out, ad.Module)
		}
	}
	sort.Strings(out)
	return out
}

// ListGroups 按筛选条件返回冲突分组。同名不同义概念始终分行。
func (s *Store) ListGroups(f GroupFilter) []ConflictGroup {
	s.mu.RLock()
	defer s.mu.RUnlock()

	ids := make([]string, 0, len(s.concepts))
	for id := range s.concepts {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	var groups []ConflictGroup
	for _, id := range ids {
		c := s.concepts[id]
		if f.Domain != "" && c.Domain != f.Domain {
			continue
		}
		if f.Language != "" && c.Language != f.Language {
			continue
		}
		if f.Keyword != "" && !strings.Contains(strings.ToLower(c.SourceTerm), strings.ToLower(f.Keyword)) {
			continue
		}
		status, updatedAt := s.conceptStatus(id)
		if f.Status != "" && status != f.Status {
			continue
		}
		terms := s.orderedTerms(id)
		candidateCount := 0
		for _, cand := range s.candidates {
			if cand.ConceptID == id {
				candidateCount++
			}
		}
		g := ConflictGroup{
			Concept:        *c,
			Status:         status,
			ModuleCount:    len(terms),
			Definitions:    append([]ModuleTerm(nil), terms...),
			CandidateCount: candidateCount,
			ReviewModules:  s.reviewModules(id),
			UpdatedAt:      updatedAt,
		}
		if arb, ok := s.arbitrations[id]; ok && arb.Status == StatusDecided {
			g.ChosenTranslation = arb.ChosenTranslation
		}
		groups = append(groups, g)
	}
	return groups
}

func (s *Store) orderedTerms(conceptID string) []ModuleTerm {
	ids := s.conceptTerms[conceptID]
	out := make([]ModuleTerm, 0, len(ids))
	for _, id := range ids {
		if t, ok := s.terms[id]; ok {
			out = append(out, *t)
		}
	}
	return out
}
