package main

// StepType 区分录制动作类别：焦点、输入、快捷键、弹层状态。
type StepType string

const (
	StepFocus    StepType = "focus"
	StepInput    StepType = "input"
	StepShortcut StepType = "shortcut"
	StepPopup    StepType = "popup"
)

// Step 是一条键盘演示动作。
type Step struct {
	ID         string   `json:"id"`
	Type       StepType `json:"type"`
	Selector   string   `json:"selector"`
	Value      string   `json:"value,omitempty"`
	Keys       []string `json:"keys,omitempty"`
	PopupState string   `json:"popupState,omitempty"` // open | closed
	Danger     bool     `json:"danger,omitempty"`     // 真实危险提交，回放需再次确认
}

// ActionSet 是“键盘演示动作编排器”的一个版本快照。
type ActionSet struct {
	Name       string `json:"name"`
	Version    string `json:"version"`
	Checkpoint string `json:"checkpoint"`
	UpdatedAt  string `json:"updatedAt"`
	Steps      []Step `json:"steps"`
}

// SyncRequest 描述一个视图发起同步时携带的信息。
type SyncRequest struct {
	BaseVersion string    `json:"baseVersion"` // 视图编辑所基于的版本
	View        ActionSet `json:"view"`        // 视图当前内容
}

// SyncResponse 描述同步结果；冲突时同时携带两个版本，绝不悄悄选一个。
type SyncResponse struct {
	Status        string     `json:"status"` // synced | noop | conflict
	Version       string     `json:"version,omitempty"`
	ServerVersion string     `json:"serverVersion,omitempty"`
	ServerView    *ActionSet `json:"serverView,omitempty"`
	ClientBase    string     `json:"clientBase,omitempty"`
}

// ImportResponse 描述导入旧数据时的核对结果。
type ImportResponse struct {
	Status            string `json:"status"` // imported | checkpoint_conflict
	Version           string `json:"version,omitempty"`
	CurrentVersion    string `json:"currentVersion,omitempty"`
	CurrentCheckpoint string `json:"currentCheckpoint,omitempty"`
}
