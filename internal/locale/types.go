// Package locale 实现语言资源包的解析与差异校验，不依赖任何 HTTP 设施。
package locale

// ParseError 描述单个资源包自身的 JSON 语法或结构错误。
// 该错误只隔离所属资源包，不影响其他资源包的解析与比较。
type ParseError struct {
	Message string `json:"message"`
	Offset  int64  `json:"offset,omitempty"`
}

func (e ParseError) Error() string {
	if e.Offset > 0 {
		return e.Message + " (offset " + itoa(e.Offset) + ")"
	}
	return e.Message
}

// Rename 描述一条疑似重命名：旧键在基准中存在、新键在资源包中存在，
// 且二者值完全一致。重命名与缺失键、多余键分别统计。
type Rename struct {
	OldKey string `json:"oldKey"`
	NewKey string `json:"newKey"`
	Value  string `json:"value"`
}

// VarDiff 描述同一键上消息变量的差异。
type VarDiff struct {
	Key      string   `json:"key"`
	BaseVars []string `json:"baseVars"`
	PkgVars  []string `json:"pkgVars"`
	Missing  []string `json:"missing"`
	Extra    []string `json:"extra"`
}

// PluralDiff 描述同一键上 ICU 复数分类（plural/selectordinal）的差异。
// 这类差异只报告，绝不自动按字符串替换修复。
type PluralDiff struct {
	Key          string   `json:"key"`
	ArgName      string   `json:"argName"`
	ExpectedTags []string `json:"expectedTags"`
	ActualTags   []string `json:"actualTags"`
	MissingTags  []string `json:"missingTags"`
	ExtraTags    []string `json:"extraTags"`
	RuleTags     []string `json:"ruleTags,omitempty"`
	RuleViolated bool     `json:"ruleViolated,omitempty"`
}

// PackageReport 是单个资源包相对基准语言的完整比较结果。
type PackageReport struct {
	PackageName string      `json:"packageName"`
	Language    string      `json:"language"`
	ParseError  *ParseError `json:"parseError,omitempty"`

	MissingKeys []string `json:"missingKeys"`
	ExtraKeys   []string `json:"extraKeys"`
	Renames     []Rename `json:"renames"`

	VariableDiffs []VarDiff    `json:"variableDiffs"`
	PluralDiffs   []PluralDiff `json:"pluralDiffs"`

	Summary PackageSummary `json:"summary"`
}

// PackageSummary 是单包汇总。各包汇总独立计算，修复一个文件后
// 只需重新计算该包汇总，再汇总为总体计数。
type PackageSummary struct {
	ParsedOK      bool `json:"parsedOk"`
	MissingKeys   int  `json:"missingKeys"`
	ExtraKeys     int  `json:"extraKeys"`
	Renames       int  `json:"renames"`
	VariableDiffs int  `json:"variableDiffs"`
	PluralDiffs   int  `json:"pluralDiffs"`
	HasAnyIssue   bool `json:"hasAnyIssue"`
}

// OverallSummary 是跨资源包的总体汇总。
type OverallSummary struct {
	Packages      int `json:"packages"`
	ParseFailed   int `json:"parseFailed"`
	MissingKeys   int `json:"missingKeys"`
	ExtraKeys     int `json:"extraKeys"`
	Renames       int `json:"renames"`
	VariableDiffs int `json:"variableDiffs"`
	PluralDiffs   int `json:"pluralDiffs"`
	PackagesClean int `json:"packagesClean"`
}

// Report 是一次比较的完整结果。
type Report struct {
	BaseName string          `json:"baseName"`
	Packages []PackageReport `json:"packages"`
	Summary  OverallSummary  `json:"summary"`
}

// PackageInput 是待解析的单个资源包输入。
type PackageInput struct {
	Name     string `json:"name"`
	Language string `json:"language"`
	Content  string `json:"content"`
}

// CompareRequest 是一次完整比较的请求载荷。
type CompareRequest struct {
	BaseName string         `json:"baseName"`
	Base     PackageInput   `json:"base"`
	Packages []PackageInput `json:"packages"`
}
