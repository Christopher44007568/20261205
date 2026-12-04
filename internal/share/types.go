package share

import "time"

// 分享任务状态。状态以明确的字符串返回，前端据此渲染。
const (
	StatusDraft       = "draft"       // 草稿：用户仍可继续编辑
	StatusConstruct   = "construct"   // 构造中：载荷构造器正在延迟生成
	StatusReady       = "ready"       // 就绪：构造完成，可发起系统分享
	StatusShared      = "shared"      // 已分享：系统分享成功完成
	StatusCancelled   = "cancelled"   // 已取消：用户取消系统分享，草稿保留
	StatusUnsupported = "unsupported" // 不支持：浏览器无 Web Share API
	StatusFailed      = "failed"      // 失败：构造或分享发生错误
)

// Task 是“分享载荷构造器”中的一个分享任务。
// 标题、摘要、链接分别存储，便于分字段编辑与回滚。
type Task struct {
	ID        string    `json:"id"`
	CardID    string    `json:"cardId"`
	Title     string    `json:"title"`
	Summary   string    `json:"summary"`
	Link      string    `json:"link"`
	Status    string    `json:"status"`
	Version   int       `json:"version"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Checkpoint 是任务在某一版本的不可变快照，回退时用它整体恢复。
type Checkpoint struct {
	ID        string    `json:"id"`
	TaskID    string    `json:"taskId"`
	Version   int       `json:"version"`
	Title     string    `json:"title"`
	Summary   string    `json:"summary"`
	Link      string    `json:"link"`
	Status    string    `json:"status"`
	Reason    string    `json:"reason"`
	CreatedAt time.Time `json:"createdAt"`
}

// HistoryEvent 只用于查看，不允许通过历史接口改写当前任务。
type HistoryEvent struct {
	ID        string    `json:"id"`
	TaskID    string    `json:"taskId"`
	Kind      string    `json:"kind"`
	FromVer   int       `json:"fromVersion"`
	ToVer     int       `json:"toVersion"`
	Summary   string    `json:"summary"`
	CreatedAt time.Time `json:"createdAt"`
}

// ConstructRequest 创建构造任务的请求体。
type ConstructRequest struct {
	CardID  string `json:"cardId"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
	Link    string `json:"link"`
	// IdempotencyKey 保证重复点击不会创建第二个分享任务。
	IdempotencyKey string `json:"idempotencyKey"`
}

// UpdateRequest 分字段更新；version 做乐观并发控制。
type UpdateRequest struct {
	Title   *string `json:"title,omitempty"`
	Summary *string `json:"summary,omitempty"`
	Link    *string `json:"link,omitempty"`
	Status  *string `json:"status,omitempty"`
	Version int     `json:"version"`
}

// RollbackRequest 回退到旧检查点。
type RollbackRequest struct {
	CheckpointID string `json:"checkpointId"`
}

// APIError 返回明确的机器可读错误码。
type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
