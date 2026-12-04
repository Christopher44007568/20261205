package server

// Fixture 是用于重复测试的异常流程备选数据。
// 每个场景包含多个源文版本，切换版本会触发占位符重新映射。
type Fixture struct {
	ID          string          `json:"id"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
	Versions    []SourceVersion `json:"versions"`
	Translation string          `json:"translation"`
	// Failure 模拟后端异常流程，便于前端重复演练错误处理。
	Failure FailureMode `json:"failure,omitempty"`
}

// SourceVersion 是一版源文；切换后占位符 ID 重新分配。
type SourceVersion struct {
	Version string `json:"version"`
	Label   string `json:"label"`
	Source  string `json:"source"`
}

// FailureMode 描述模拟的服务端异常。
type FailureMode struct {
	Type       string `json:"type,omitempty"` // none | error | timeout | empty
	StatusCode int    `json:"statusCode,omitempty"`
	Message    string `json:"message,omitempty"`
	DelayMs    int    `json:"delayMs,omitempty"`
}

// Fixtures 内置的备选数据集，覆盖全部异常类型与合法语序场景。
var Fixtures = []Fixture{
	{
		ID:          "mixed-errors",
		Title:       "混合异常：变量缺失 + 跨标签嵌套",
		Description: "译文中缺少变量，且富文本标签层级被破坏，可分别定位两类问题。",
		Translation: "<b>欢迎 ${user}，您的订单 <i>${orderId}</b></i> 已确认。",
		Versions: []SourceVersion{
			{Version: "v1", Label: "版本 1 · 标准文案", Source: "<b>Hello ${user}, your order <i>${orderId}</i> is confirmed</b> for ${count} items."},
			{Version: "v2", Label: "版本 2 · 调整措辞", Source: "<b>Hi ${user}, order <i>${orderId}</i> confirmed</b> — ${count} items included."},
		},
	},
	{
		ID:          "legal-reorder",
		Title:       "合法语序调整（不应报错）",
		Description: "变量与标签整体换位但层级完整，检查器只能给出语序提示。",
		Translation: "在 ${place}，${guest} 收到了 <a>${gift}</a>。",
		Versions: []SourceVersion{
			{Version: "v1", Label: "版本 1", Source: "${guest} received <a>${gift}</a> at ${place}."},
			{Version: "v2", Label: "版本 2 · 倒装", Source: "At ${place}, <a>${gift}</a> was received by ${guest}."},
		},
	},
	{
		ID:          "duplicate-vars",
		Title:       "变量重复与新增",
		Description: "译文重复出现变量并引入源文不存在的变量，逐条定位重复位置。",
		Translation: "${name} 与 ${name}、${extra} 一起到达，进度 ${percent}%。",
		Versions: []SourceVersion{
			{Version: "v1", Label: "版本 1", Source: "${name} arrived, progress ${percent}%."},
		},
	},
	{
		ID:          "punctuation",
		Title:       "标点占位符缺失与重复",
		Description: "覆盖省略号、破折号与 HTML 实体类标点占位符的对比。",
		Translation: "加载中… 请稍候 &mdash; 马上好 &mdash; 真的。",
		Versions: []SourceVersion{
			{Version: "v1", Label: "版本 1", Source: "Loading&hellip; please wait &mdash; almost done."},
			{Version: "v2", Label: "版本 2 · 双破折号", Source: "Loading&hellip; wait &mdash; then &mdash; done."},
		},
	},
	{
		ID:          "server-error",
		Title:       "异常流程 · 服务端 500",
		Description: "检查接口返回 500，用于重复测试前端错误提示与重试。",
		Translation: "fallback translation ${x}",
		Failure:     FailureMode{Type: "error", StatusCode: 500, Message: "模拟的检查服务内部错误"},
		Versions: []SourceVersion{
			{Version: "v1", Label: "版本 1", Source: "fallback source ${x}"},
		},
	},
	{
		ID:          "server-timeout",
		Title:       "异常流程 · 服务端超时",
		Description: "检查接口延迟响应，用于测试超时与请求取消。",
		Translation: "slow translation",
		Failure:     FailureMode{Type: "timeout", DelayMs: 3000, Message: "模拟超时"},
		Versions: []SourceVersion{
			{Version: "v1", Label: "版本 1", Source: "slow source"},
		},
	},
	{
		ID:          "empty-payload",
		Title:       "异常流程 · 空数据",
		Description: "检查接口返回空负载，验证前端对空响应的兜底展示。",
		Translation: "",
		Failure:     FailureMode{Type: "empty", Message: "模拟空响应"},
		Versions: []SourceVersion{
			{Version: "v1", Label: "版本 1", Source: ""},
		},
	},
}

func findFixture(id string) *Fixture {
	for i := range Fixtures {
		if Fixtures[i].ID == id {
			return &Fixtures[i]
		}
	}
	return nil
}
