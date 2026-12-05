package store

// ConceptStatus 是裁决台层面的裁决状态。
type ConceptStatus string

const (
	StatusPending   ConceptStatus = "pending"   // 待裁决
	StatusDecided   ConceptStatus = "decided"   // 已裁决
	StatusWithdrawn ConceptStatus = "withdrawn" // 已撤回（历史理由保留可查）
	StatusFailed    ConceptStatus = "failed"    // 裁决流程失败，禁止伪装成完整结果
	StatusReview    ConceptStatus = "review"    // 模块更新后受影响，待复核
)

// AdoptionStatus 描述某个模块对裁决结果的采纳状态。
// 裁决永远不会让模块静默采用，必须显式应用。
type AdoptionStatus string

const (
	AdoptionPending    AdoptionStatus = "pending"    // 等待模块确认采纳
	AdoptionApplied    AdoptionStatus = "applied"    // 模块已显式应用
	AdoptionReverted   AdoptionStatus = "reverted"   // 裁决撤回后恢复为模块旧译法
	AdoptionSuperseded AdoptionStatus = "superseded" // 模块更新覆盖了采纳值，需复核
)

// Candidate 是一个候选译法，保留领域、语境、证据。
type Candidate struct {
	ID           string `json:"id"`
	ConceptID    string `json:"conceptId"`
	Translation  string `json:"translation"`
	Domain       string `json:"domain"`
	Context      string `json:"context"`
	Evidence     string `json:"evidence"`
	SourceModule string `json:"sourceModule"`
	CreatedBy    string `json:"createdBy"`
	CreatedAt    string `json:"createdAt"`
}

// ModuleTerm 是某个模块内对术语的定义与现行译法。
// 同一术语在不同模块中的定义并列展示，互不覆盖。
type ModuleTerm struct {
	ID                 string `json:"id"`
	ConceptID          string `json:"conceptId"`
	Module             string `json:"module"`
	SourceTerm         string `json:"sourceTerm"`
	Domain             string `json:"domain"`
	Language           string `json:"language"`
	Definition         string `json:"definition"`
	CurrentTranslation string `json:"currentTranslation"`
	Version            int    `json:"version"`
	UpdatedAt          string `json:"updatedAt"`
}

// Adoption 记录模块对裁决结果的显式采纳。
type Adoption struct {
	ID                  string         `json:"id"`
	ConceptID           string         `json:"conceptId"`
	Module              string         `json:"module"`
	Status              AdoptionStatus `json:"status"`
	AppliedTranslation  string         `json:"appliedTranslation"`
	PreviousTranslation string         `json:"previousTranslation"`
	Operator            string         `json:"operator"`
	UpdatedAt           string         `json:"updatedAt"`
}

// HistoryEntry 是裁决台的追加式操作流水。
type HistoryEntry struct {
	ID        string `json:"id"`
	ConceptID string `json:"conceptId"`
	Action    string `json:"action"`
	Operator  string `json:"operator"`
	Reason    string `json:"reason"`
	Detail    string `json:"detail"`
	CreatedAt string `json:"createdAt"`
}

// Arbitration 是针对一个概念（同名不同义必须拆成不同概念）的裁决。
type Arbitration struct {
	ID                string        `json:"id"`
	ConceptID         string        `json:"conceptId"`
	Status            ConceptStatus `json:"status"`
	ChosenCandidate   string        `json:"chosenCandidateId"`
	ChosenTranslation string        `json:"chosenTranslation"`
	Reason            string        `json:"reason"`
	Operator          string        `json:"operator"`
	FailedStep        string        `json:"failedStep,omitempty"`
	FailureDetail     string        `json:"failureDetail,omitempty"`
	Version           int           `json:"version"`
	UpdatedAt         string        `json:"updatedAt"`
}

// Concept 把同名术语按领域/语义拆分为独立概念。
type Concept struct {
	ID         string `json:"id"`
	SourceTerm string `json:"sourceTerm"`
	Domain     string `json:"domain"`
	Language   string `json:"language"`
	Note       string `json:"note"`
	CreatedAt  string `json:"createdAt"`
}

// Sample 是数据服务按业务标识返回的术语使用样例，可切换场景。
type Sample struct {
	ID          string `json:"id"`
	BizID       string `json:"bizId"`
	Scenario    string `json:"scenario"`
	ConceptID   string `json:"conceptId"`
	SourceText  string `json:"sourceText"`
	ContextHint string `json:"contextHint"`
	OccurredAt  string `json:"occurredAt"`
}

// ConceptDetail 是裁决台详情页的聚合视图。
type ConceptDetail struct {
	Concept     Concept        `json:"concept"`
	Terms       []ModuleTerm   `json:"moduleTerms"`
	Candidates  []Candidate    `json:"candidates"`
	Arbitration *Arbitration   `json:"arbitration,omitempty"`
	Adoptions   []Adoption     `json:"adoptions"`
	History     []HistoryEntry `json:"history"`
	Samples     []Sample       `json:"samples"`
}

// ConflictGroup 是列表页按概念聚合的冲突视图。
type ConflictGroup struct {
	Concept           Concept       `json:"concept"`
	Status            ConceptStatus `json:"status"`
	ModuleCount       int           `json:"moduleCount"`
	Definitions       []ModuleTerm  `json:"definitions"`
	CandidateCount    int           `json:"candidateCount"`
	ChosenTranslation string        `json:"chosenTranslation,omitempty"`
	ReviewModules     []string      `json:"reviewModules"`
	UpdatedAt         string        `json:"updatedAt"`
}
