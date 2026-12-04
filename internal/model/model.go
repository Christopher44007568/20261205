package model

// PhysicalKey 描述物理按键，物理位置在不同布局下保持稳定。
type PhysicalKey struct {
	Code string `json:"code"` // 物理码，例如 KeyA、Digit1、Space
	Row  int    `json:"row"`  // 键盘行号，0 为功能键行
	Col  int    `json:"col"`  // 行内列号，用于渲染物理位置
	W    int    `json:"w"`    // 占位宽度（单位键）
}

// Layout 是一套物理布局 + 字符映射的本地键盘布局数据。
type Layout struct {
	ID          string            `json:"id"`          // 例如 us-qwerty、de-qwertz
	Name        string            `json:"name"`        // 展示名
	Keys        []PhysicalKey     `json:"keys"`        // 物理键位置
	Labels      map[string]string `json:"labels"`      // 物理码 -> 键帽文案
	ShiftLabels map[string]string `json:"shiftLabels"` // 物理码 -> Shift 键帽文案
	AltLabels   map[string]string `json:"altLabels"`   // 物理码 -> AltGr 键帽文案
	// LogicalToPhysical 把逻辑键（KeyA 等）映射到该布局下的物理码。
	// 绝大多数布局逻辑码与物理码一致；AZERTY 等交换布局会不同。
	LogicalToPhysical map[string]string `json:"logicalToPhysical,omitempty"`
}

// Keymap 是逻辑快捷键到动作的绑定集合，按作用域组织。
type Keymap struct {
	Version  string                 `json:"version"`
	Bindings map[string]BindingList `json:"bindings"` // scope -> bindings
}

// Binding 是一条逻辑快捷键绑定。
type Binding struct {
	ID          string   `json:"id"`
	Action      string   `json:"action"`
	Modifiers   []string `json:"modifiers"` // 规范顺序 Ctrl/Alt/Shift/Meta
	Key         string   `json:"key"`       // 逻辑码，例如 KeyS
	Description string   `json:"description"`
	// HintOverrides 为多语言提示文案覆盖；修改文案不改变实际快捷键。
	HintOverrides map[string]string `json:"hintOverrides,omitempty"`
	// DialogID 非空时表示弹窗内绑定，空字符串表示页面/全局绑定。
	DialogID string `json:"dialogId,omitempty"`
}

type BindingList []Binding

// ReservedCombo 描述被浏览器或系统占用的组合键。
type ReservedCombo struct {
	Modifiers []string `json:"modifiers"`
	Key       string   `json:"key"`
	Owner     string   `json:"owner"` // browser / system
	ReasonKey string   `json:"reasonKey"`
}

// Scope 为冲突检测的三级作用域之一。
type Scope string

const (
	ScopeGlobal Scope = "global"
	ScopePage   Scope = "page"
	ScopeDialog Scope = "dialog"
)

// ConflictLevel 标记冲突级别。
type ConflictLevel string

const (
	LevelGlobal   ConflictLevel = "global"
	LevelPage     ConflictLevel = "page"
	LevelDialog   ConflictLevel = "dialog"
	LevelReserved ConflictLevel = "reserved"
)

// Conflict 描述一条冲突。
type Conflict struct {
	Level    ConflictLevel `json:"level"`
	Scope    string        `json:"scope"`
	BindingA string        `json:"bindingAId"`
	BindingB string        `json:"bindingBId,omitempty"` // reserved 级别为空
	Combo    ComboRef      `json:"combo"`
	Reason   string        `json:"reason"`
}

// ComboRef 是组合键的稳定引用，同时给出逻辑组合与物理组合。
type ComboRef struct {
	Modifiers    []string `json:"modifiers"`
	Key          string   `json:"key"`          // 逻辑码
	Display      string   `json:"display"`      // 当前布局/语言下的展示文案
	PhysicalCode string   `json:"physicalCode"` // 物理码
	PhysicalPos  [2]int   `json:"physicalPos"`  // [row, col]
}

// Alternative 是被占用组合键的安全替代建议。
type Alternative struct {
	Modifiers []string `json:"modifiers"`
	Key       string   `json:"key"`
	Display   string   `json:"display"`
	NoteKey   string   `json:"noteKey"`
}

// Hint 是解析后的单条按键提示。
type Hint struct {
	BindingID    string        `json:"bindingId"`
	Action       string        `json:"action"`
	Scope        Scope         `json:"scope"`
	Combo        ComboRef      `json:"combo"`
	HintText     string        `json:"hintText"`
	IMEEffect    string        `json:"imeEffect"` // none / swallowed / passthrough
	Conflicts    []Conflict    `json:"conflicts,omitempty"`
	Alternatives []Alternative `json:"alternatives,omitempty"`
	Editable     bool          `json:"editable"` // 文案是否可改（改文案不改键位）
}

// Envelope 是所有 HTTP 响应的统一信封，携带服务名与版本便于对账。
type Envelope struct {
	Service    string `json:"service"`
	Version    string `json:"version"`
	APIVersion string `json:"apiVersion"`
	Echo       string `json:"echo,omitempty"`
	Data       any    `json:"data,omitempty"`
	Error      *Error `json:"error,omitempty"`
}

type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ResolveRequest 是提示解析请求。
type ResolveRequest struct {
	LayoutID     string   `json:"layoutId"`
	Language     string   `json:"language"`
	IMEActive    bool     `json:"imeActive"`
	Scope        Scope    `json:"scope"`
	DialogID     string   `json:"dialogId,omitempty"`
	FocusControl string   `json:"focusControl,omitempty"` // 当前控件，过滤相关提示
	Modifiers    []string `json:"modifiers,omitempty"`    // 预览用，可选
}
