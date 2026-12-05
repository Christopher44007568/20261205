// Package guide implements the empty-state action guide: a versioned guide
// document plus a local sample provider that can return empty result samples
// or errors. Concurrent modifications use optimistic version checks; every
// result carries its source, version and the failure branch taken.
package guide

import (
	"sync"
	"time"
)

// Failure branches reported on every guide result.
const (
	BranchNone            = "none"             // 引导正常组装
	BranchEmptyResult     = "empty-result"     // 样例源反馈空结果
	BranchServiceError    = "service-error"    // 样例源反馈错误
	BranchVersionConflict = "version-conflict" // 并发修改版本冲突
)

// Source labels identify where a guide document/result originated.
const (
	SourceBuiltinSeed = "builtin-seed"    // Go 服务内置引导
	SourceLocalEditor = "local-editor"    // 通过修改接口写入
	SourceEmptySample = "go-empty-sample" // 空结果样例回退引导
	SourceService     = "go-local-guide-service"
)

// Step is one suggested next action in the guide.
type Step struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Action      string `json:"action"`
	Primary     bool   `json:"primary,omitempty"`
	Target      string `json:"target,omitempty"`
}

// Document is the versioned action-guide content for one workspace.
type Document struct {
	WorkspaceID string    `json:"workspaceId"`
	Source      string    `json:"source"`
	Version     int64     `json:"version"`
	Title       string    `json:"title"`
	Summary     string    `json:"summary"`
	Steps       []Step    `json:"steps"`
	UpdatedBy   string    `json:"updatedBy"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// RevisionRecord is one entry in the modification history.
type RevisionRecord struct {
	Version         int64     `json:"version"`
	Source          string    `json:"source"`
	Actor           string    `json:"actor"`
	Branch          string    `json:"branch"`
	ExpectedVersion int64     `json:"expectedVersion,omitempty"`
	At              time.Time `json:"at"`
	Note            string    `json:"note,omitempty"`
}

// EmptySample is the Go-provided empty-result sample embedded in guide results.
type EmptySample struct {
	Kind      string         `json:"kind"`
	Source    string         `json:"source"`
	Workspace string         `json:"workspaceId"`
	Query     map[string]any `json:"query"`
	Items     []any          `json:"items"`
	Count     int            `json:"count"`
	Message   string         `json:"message"`
	At        time.Time      `json:"at"`
}

// ConflictInfo describes an optimistic-concurrency conflict.
type ConflictInfo struct {
	ExpectedVersion int64     `json:"expectedVersion"`
	CurrentVersion  int64     `json:"currentVersion"`
	CurrentSource   string    `json:"currentSource"`
	CurrentDoc      *Document `json:"currentDocument"`
}

// ModifyRequest is the payload for a guide modification.
type ModifyRequest struct {
	WorkspaceID     string `json:"workspaceId"`
	ExpectedVersion int64  `json:"expectedVersion"`
	Actor           string `json:"actor"`
	Title           string `json:"title"`
	Summary         string `json:"summary"`
	Steps           []Step `json:"steps"`
	Note            string `json:"note"`
}

// Store is a goroutine-safe versioned guide store.
type Store struct {
	mu      sync.Mutex
	docs    map[string]*Document
	history map[string][]RevisionRecord
	now     func() time.Time
}

// NewStore seeds every workspace with the builtin guide at version 1.
func NewStore(workspaceIDs []string) *Store {
	s := &Store{
		docs:    make(map[string]*Document, len(workspaceIDs)),
		history: make(map[string][]RevisionRecord, len(workspaceIDs)),
		now:     time.Now,
	}
	for _, id := range workspaceIDs {
		doc := builtinGuide(id)
		s.docs[id] = doc
		s.history[id] = []RevisionRecord{{
			Version: doc.Version, Source: SourceBuiltinSeed, Actor: "system",
			Branch: BranchNone, At: doc.UpdatedAt, Note: "内置空状态行动引导种子",
		}}
	}
	return s
}

// SetClock overrides the clock (tests only).
func (s *Store) SetClock(fn func() time.Time) { s.now = fn }

// Get returns a copy of the current document.
func (s *Store) Get(workspaceID string) *Document {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneDoc(s.docs[workspaceID])
}

// History returns the recent revision records for a workspace.
func (s *Store) History(workspaceID string) []RevisionRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	h := s.history[workspaceID]
	out := make([]RevisionRecord, len(h))
	copy(out, h)
	return out
}

// Modify applies an optimistic-concurrency update.
// On version mismatch it returns BranchVersionConflict and the current doc;
// on success it increments the version and records history.
func (s *Store) Modify(req ModifyRequest) (*Document, *ConflictInfo, RevisionRecord) {
	s.mu.Lock()
	defer s.mu.Unlock()

	doc := s.docs[req.WorkspaceID]
	if doc == nil {
		doc = builtinGuide(req.WorkspaceID)
		s.docs[req.WorkspaceID] = doc
	}

	if req.ExpectedVersion != doc.Version {
		rec := RevisionRecord{
			Version: doc.Version, Source: doc.Source, Actor: actorOr(req.Actor),
			Branch: BranchVersionConflict, ExpectedVersion: req.ExpectedVersion,
			At: s.now(), Note: "并发修改被乐观版本检查拒绝",
		}
		s.history[req.WorkspaceID] = appendHistory(s.history[req.WorkspaceID], rec)
		conflict := &ConflictInfo{
			ExpectedVersion: req.ExpectedVersion,
			CurrentVersion:  doc.Version,
			CurrentSource:   doc.Source,
			CurrentDoc:      cloneDoc(doc),
		}
		return nil, conflict, rec
	}

	next := cloneDoc(doc)
	next.Version = doc.Version + 1
	next.Source = SourceLocalEditor
	next.UpdatedBy = actorOr(req.Actor)
	next.UpdatedAt = s.now()
	if req.Title != "" {
		next.Title = req.Title
	}
	if req.Summary != "" {
		next.Summary = req.Summary
	}
	if len(req.Steps) > 0 {
		next.Steps = cloneSteps(req.Steps)
	}
	s.docs[req.WorkspaceID] = next

	rec := RevisionRecord{
		Version: next.Version, Source: next.Source, Actor: next.UpdatedBy,
		Branch: BranchNone, ExpectedVersion: req.ExpectedVersion,
		At: next.UpdatedAt, Note: req.Note,
	}
	s.history[req.WorkspaceID] = appendHistory(s.history[req.WorkspaceID], rec)
	return cloneDoc(next), nil, rec
}

func appendHistory(h []RevisionRecord, rec RevisionRecord) []RevisionRecord {
	h = append(h, rec)
	if len(h) > 30 {
		h = h[len(h)-30:]
	}
	return h
}

func actorOr(a string) string {
	if a == "" {
		return "anonymous"
	}
	return a
}

func cloneDoc(d *Document) *Document {
	if d == nil {
		return nil
	}
	cp := *d
	cp.Steps = cloneSteps(d.Steps)
	return &cp
}

func cloneSteps(in []Step) []Step {
	out := make([]Step, len(in))
	copy(out, in)
	return out
}

// EmptySampleFor builds the Go-provided empty-result sample for a workspace.
func EmptySampleFor(workspaceID, mode string) EmptySample {
	now := time.Now()
	return EmptySample{
		Kind:      "empty-result-sample",
		Source:    SourceService,
		Workspace: workspaceID,
		Query:     map[string]any{"q": "", "status": "all", "sampleMode": mode},
		Items:     []any{},
		Count:     0,
		Message:   "Go 本地服务提供的空结果样例：集合查询成功，但返回 0 条记录。",
		At:        now,
	}
}

// FallbackGuide is the guide used when the sample source reports an empty
// result branch. It still gives distinct, actionable next steps.
func FallbackGuide(workspaceID string) *Document {
	doc := builtinGuide(workspaceID)
	doc.Source = SourceEmptySample
	doc.Title = "空结果样例驱动的行动引导"
	doc.Summary = "引导数据源返回了空结果（failureBranch=empty-result），以下为 Go 服务内置的兜底行动。"
	doc.Steps = []Step{
		{ID: "fb-create", Title: "创建第一条记录", Description: "从空结果样例出发，直接在当前工作区创建第一条数据。", Action: "create-item", Primary: true, Target: "workspace:" + workspaceID},
		{ID: "fb-import", Title: "导入本地示例数据", Description: "使用 Go 服务内置的样例集填充工作区，随后即可体验正常列表。", Action: "import-sample", Target: "workspace:" + workspaceID},
		{ID: "fb-retry-sample", Title: "重新获取引导样例", Description: "样例源可能只是暂时返回空集合，重新请求以获取完整引导。", Action: "retry-guide", Target: "guide"},
	}
	return doc
}

func builtinGuide(workspaceID string) *Document {
	now := time.Date(2026, 12, 5, 9, 5, 0, 0, time.FixedZone("CST", 8*3600))
	meta := workspaceMeta(workspaceID)
	return &Document{
		WorkspaceID: workspaceID,
		Source:      SourceBuiltinSeed,
		Version:     1,
		Title:       meta.title,
		Summary:     meta.summary,
		UpdatedBy:   "system",
		UpdatedAt:   now,
		Steps: []Step{
			{ID: "create-first", Title: meta.createTitle, Description: meta.createDesc, Action: "create-item", Primary: true, Target: "workspace:" + workspaceID},
			{ID: "import-samples", Title: "导入本地示例数据", Description: "由 Go 本地服务写入一套示例记录，用于查看正常列表与筛选。", Action: "import-sample", Target: "workspace:" + workspaceID},
			{ID: "check-filters", Title: "检查搜索与筛选条件", Description: "如果是在搜索后进入空状态，请清空关键词或放宽状态筛选。", Action: "clear-filters", Target: "toolbar"},
			{ID: "open-simulator", Title: "打开本地模拟器", Description: "在模拟控制台把场景切回“正常数据”，验证状态恢复与焦点回归。", Action: "open-simulator", Target: "simulator"},
		},
	}
}

type guideMeta struct{ title, summary, createTitle, createDesc string }

func workspaceMeta(id string) guideMeta {
	switch id {
	case "projects":
		return guideMeta{
			title:       "项目工作区 · 空状态行动引导",
			summary:     "从创建第一个项目开始，或导入示例项目快速浏览统一状态。",
			createTitle: "创建第一个项目",
			createDesc:  "打开新建项目表单，填写名称与负责人；创建后列表立即出现数据。",
		}
	case "docs":
		return guideMeta{
			title:       "文档工作区 · 空状态行动引导",
			summary:     "新建第一篇文档，或导入 Go 服务内置的文档样例。",
			createTitle: "新建第一篇文档",
			createDesc:  "从模板创建设计文档或运维手册，保存后即可在列表检索。",
		}
	case "tickets":
		return guideMeta{
			title:       "工单工作区 · 空状态行动引导",
			summary:     "登记第一张工单，或导入示例工单体验筛选与优先级。",
			createTitle: "登记第一张工单",
			createDesc:  "填写标题、优先级与处理人，提交后工单进入当前工作区。",
		}
	default:
		return guideMeta{
			title:       "工作区 · 空状态行动引导",
			summary:     "创建第一条记录或导入示例数据，让空工作区开始运转。",
			createTitle: "创建第一条记录",
			createDesc:  "通过新建表单写入第一条数据，列表将立即刷新。",
		}
	}
}
