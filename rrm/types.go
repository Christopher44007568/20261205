package rrm

import "time"

// SourceTag 标识返回点或位置的来源渠道，页面据此保留差异来源。
type SourceTag string

const (
	SourceFootnote SourceTag = "footnote" // 脚注：记录段落 + 滚动位置
	SourceTerm     SourceTag = "term"     // 术语：记录选区 + 滚动位置
	SourceSearch   SourceTag = "search"   // 搜索结果：记录段落/选区 + 滚动位置
)

// PointStatus 描述返回点当前的可用性与生命周期。
type PointStatus string

const (
	StatusActive    PointStatus = "active"    // 锚点可精确定位
	StatusRemapped  PointStatus = "remapped"  // 内容变化后已重新映射到新位置
	StatusFallback  PointStatus = "fallback"  // 目标删除，回退到最近章节标题
	StatusDismissed PointStatus = "dismissed" // 用户在恢复提示中放弃，刷新后不再恢复
	StatusConsumed  PointStatus = "consumed"  // 已通过返回操作消费
	StatusInvalid   PointStatus = "invalid"   // 失效（章节整体删除且无法回退等）
)

// AnchorKind 锚点种类。
type AnchorKind string

const (
	AnchorParagraph AnchorKind = "paragraph" // 段落锚点（脚注、搜索）
	AnchorSelection AnchorKind = "selection" // 选区锚点（术语、搜索）
	AnchorHeading   AnchorKind = "heading"   // 章节标题锚点（回退落点）
)

// Block 是章节内可寻址的最小内容单元（段落或标题）。
type Block struct {
	ID      string `json:"id"`
	Heading bool   `json:"heading"`
	Text    string `json:"text"`
}

// Chapter 是一版不可变快照的章节内容。
type Chapter struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Order    int      `json:"order"`
	Version  int      `json:"version"`
	Blocks   []Block  `json:"blocks"`
	Headings []string `json:"headings"` // 标题 Block ID 列表
}

// TextAnchor 定位章节正文内的具体位置。
type TextAnchor struct {
	Kind           AnchorKind `json:"kind"`
	BlockID        string     `json:"blockId"`
	Quote          string     `json:"quote,omitempty"` // 选区原文，用于内容变化后重定位
	StartRune      int        `json:"startRune,omitempty"`
	EndRune        int        `json:"endRune,omitempty"`
	ScrollFraction float64    `json:"scrollFraction"` // 0~1 阅读滚动位置
}

// Location 是返回点在某一版章节内容上的完整落点。
type Location struct {
	ChapterID string     `json:"chapterId"`
	Anchor    TextAnchor `json:"anchor"`
}

// RemapNote 记录一次内容变化后的重映射过程，供页面解释原因。
type RemapNote struct {
	At        time.Time `json:"at"`
	FromBlock string    `json:"fromBlock"`
	ToBlock   string    `json:"toBlock"`
	Reason    string    `json:"reason"`
}

// ReturnPoint 是脚注、术语或搜索详情页的返回点。
type ReturnPoint struct {
	ID        string      `json:"id"`
	BookID    string      `json:"bookId"`
	Source    SourceTag   `json:"source"`
	Ref       string      `json:"ref"` // 脚注号 / 术语词 / 搜索关键词
	Original  Location    `json:"original"`
	Current   Location    `json:"current"`
	Status    PointStatus `json:"status"`
	Reason    string      `json:"reason,omitempty"`
	History   []RemapNote `json:"history,omitempty"`
	CreatedAt time.Time   `json:"createdAt"`
	UpdatedAt time.Time   `json:"updatedAt"`
}

// ReadingProgress 是章节级阅读进度。
type ReadingProgress struct {
	BookID         string     `json:"bookId"`
	ChapterID      string     `json:"chapterId"`
	ChapterVersion int        `json:"chapterVersion"`
	Anchor         TextAnchor `json:"anchor"`
	UpdatedAt      time.Time  `json:"updatedAt"`
}

// PositionDiff 描述恢复时不同来源位置之间的差异。
type PositionDiff struct {
	PointID    string    `json:"pointId"`
	Source     SourceTag `json:"source"`
	FromSource SourceTag `json:"fromSource"` // 差异来源（如 search vs footnote）
	ChapterA   string    `json:"chapterA"`
	ChapterB   string    `json:"chapterB"`
	ScrollA    float64   `json:"scrollA"`
	ScrollB    float64   `json:"scrollB"`
	Note       string    `json:"note"`
}

// RestoreItem 是恢复提示中的单个可处理项。
type RestoreItem struct {
	Point *ReturnPoint     `json:"point,omitempty"`
	Prog  *ReadingProgress `json:"prog,omitempty"`
	Diffs []PositionDiff   `json:"diffs"`
	State string           `json:"state"` // pending / restored / dismissed
}

// RestoreSnapshot 是恢复提示对用户可见瞬间冻结的快照。
type RestoreSnapshot struct {
	ID            string            `json:"id"`
	BookID        string            `json:"bookId"`
	CreatedAt     time.Time         `json:"createdAt"`
	VisibleAt     time.Time         `json:"visibleAt"`
	Items         []RestoreItem     `json:"items"`
	ItemState     map[string]string `json:"itemState"`
	UnresolvedIDs []string          `json:"unresolvedIds"` // 未处理位置，可见后仍保留
	Closed        bool              `json:"closed"`
}

// snapshot 是 Manager 的完整持久化状态。
type snapshot struct {
	Book         *Book                       `json:"book,omitempty"`
	Points       map[string]*ReturnPoint     `json:"points"`
	Progress     map[string]*ReadingProgress `json:"progress"` // key: chapterID
	Snapshots    map[string]*RestoreSnapshot `json:"snapshots"`
	ActiveSnapID string                      `json:"activeSnapshotId,omitempty"`
	Counters     map[string]int              `json:"counters"`
}

// Book 聚合章节内容。
type Book struct {
	ID       string              `json:"id"`
	Title    string              `json:"title"`
	Chapters map[string]*Chapter `json:"chapters"`
}

// Manager 是阅读进度与返回点管理器的内存状态与存储句柄。
type Manager struct {
	store Store
	now   func() time.Time
	state snapshot
}
