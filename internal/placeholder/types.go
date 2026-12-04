package placeholder

// Kind 标识占位符的大类。
type Kind string

const (
	KindVariable Kind = "variable"
	KindTagOpen  Kind = "tag_open"
	KindTagClose Kind = "tag_close"
	KindTagSelf  Kind = "tag_self"
	KindPunct    Kind = "punct"
)

// Token 是源文或译文中扫描出的一个占位符片段。
// Start/End 为字节偏移，Line/Column 从 1 开始（按 rune 计列）。
type Token struct {
	ID     string `json:"id"`
	Kind   Kind   `json:"kind"`
	Name   string `json:"name"`
	Raw    string `json:"raw"`
	Start  int    `json:"start"`
	End    int    `json:"end"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
}

// Issue 描述一条占位符语义问题。
type Issue struct {
	Code     string `json:"code"`
	Category string `json:"category"`
	Severity string `json:"severity"`
	Side     string `json:"side"`
	Message  string `json:"message"`
	Name     string `json:"name,omitempty"`
	Start    int    `json:"start"`
	End      int    `json:"end"`
	Line     int    `json:"line"`
	Column   int    `json:"column"`
	Preview  string `json:"preview"`
	// Ref* 指向关联位置，例如跨标签嵌套时对应的开标签。
	RefStart  int `json:"refStart,omitempty"`
	RefLine   int `json:"refLine,omitempty"`
	RefColumn int `json:"refColumn,omitempty"`
}

// OrderChange 记录合法的语序调整，仅作提示，不计为问题。
type OrderChange struct {
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	From    int    `json:"from"`
	To      int    `json:"to"`
	Message string `json:"message"`
}

// Report 是一次语义检查的完整结果。
type Report struct {
	Issues            []Issue        `json:"issues"`
	OrderChanges      []OrderChange  `json:"orderChanges"`
	SourceTokens      []Token        `json:"sourceTokens"`
	TranslationTokens []Token        `json:"translationTokens"`
	Total             int            `json:"total"`
	Counts            map[string]int `json:"counts"`
}

// 问题码与分类常量。
const (
	CategoryVariable = "variable"
	CategoryTag      = "tag"
	CategoryPunct    = "punct"

	VarMissing   = "variable_missing"
	VarDuplicate = "variable_duplicate"

	TagNesting        = "tag_nesting"
	TagUnmatchedClose = "tag_unmatched_close"
	TagUnclosed       = "tag_unclosed"
	TagMissing        = "tag_missing"
	TagDuplicate      = "tag_duplicate"

	PunctMissing   = "punct_missing"
	PunctDuplicate = "punct_duplicate"
)
