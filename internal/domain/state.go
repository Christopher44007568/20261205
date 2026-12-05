package domain

import "fmt"

// Page-state branches shared by the HTTP API and the frontend state machine.
// Each branch maps to exactly one unified state view with its own reason and
// next step.
const (
	BranchOK        = "none"              // 正常数据
	BranchEmptyData = "empty-data"        // 空数据
	BranchLoadError = "load-error"        // 加载失败
	BranchNoResults = "search-no-results" // 搜索无结果
	BranchForbidden = "forbidden"         // 无权限
)

// ReasonFor returns the distinct human-readable reason for a state branch.
func ReasonFor(ws Workspace, branch string, q Query) string {
	q = q.Normalize()
	switch branch {
	case BranchEmptyData:
		return ws.EmptyReason
	case BranchLoadError:
		return fmt.Sprintf("本地 HTTP 服务在读取「%s」数据时返回故障（模拟场景 error）：请求未拿到任何记录。这通常对应服务重启、端口占用或上游样例源异常，属于可重试故障。", ws.Name)
	case BranchNoResults:
		if q.Q != "" && q.Status != "all" {
			return fmt.Sprintf("在「%s」中没有找到同时匹配关键词「%s」且状态筛选为「%s」的记录。", ws.Name, q.Q, statusLabel(ws, q.Status))
		}
		if q.Q != "" {
			return fmt.Sprintf("在「%s」中没有找到与关键词「%s」匹配的记录，请换一个关键词或检查拼写。", ws.Name, q.Q)
		}
		return fmt.Sprintf("在「%s」当前的状态/类型筛选条件下没有匹配的记录。", ws.Name)
	case BranchForbidden:
		return fmt.Sprintf("当前本地身份（模拟角色：访客）没有被授予「%s」的访问权限；模拟器注入了 403 场景，因此列表数据不会返回。", ws.Name)
	default:
		return ""
	}
}

// NextStep describes the recommended action for a branch.
type NextStep struct {
	Action string `json:"action"`
	Label  string `json:"label"`
	Hint   string `json:"hint"`
}

// NextStepsFor returns the ordered, branch-specific next actions.
func NextStepsFor(branch string, ws Workspace) []NextStep {
	switch branch {
	case BranchEmptyData:
		return []NextStep{
			{Action: "create-item", Label: fmt.Sprintf("创建第一条%s", ws.ShortName), Hint: "打开新建表单，提交后该工作区立即出现数据"},
			{Action: "open-guide", Label: "查看空状态行动引导", Hint: "由 Go 服务返回带来源、版本与失败分支的引导建议"},
			{Action: "import-sample", Label: "导入本地示例数据", Hint: "写入 Go 内置样例集并恢复正常列表"},
		}
	case BranchLoadError:
		return []NextStep{
			{Action: "retry", Label: "重试加载", Hint: "保留当前关键词与筛选条件，重新请求同一查询"},
			{Action: "recover-service", Label: "模拟恢复本地服务", Hint: "通过模拟器把该工作区切回正常场景后重新加载"},
			{Action: "open-simulator", Label: "打开模拟器控制台", Hint: "检查并切换当前故障场景"},
		}
	case BranchNoResults:
		return []NextStep{
			{Action: "clear-filters", Label: "清空搜索与筛选", Hint: "清除关键词和状态条件，重新加载全部数据"},
			{Action: "focus-search", Label: "修改搜索关键词", Hint: "焦点回到搜索输入框，保留当前筛选以便微调"},
			{Action: "retry", Label: "按当前条件重试", Hint: "不改变输入，重新执行一次查询"},
		}
	case BranchForbidden:
		return []NextStep{
			{Action: "request-access", Label: "申请访问权限", Hint: "提交本地模拟授权申请，错误摘要会进入可访问通知"},
			{Action: "grant-admin", Label: "模拟管理员授权后重试", Hint: "由模拟器把身份/场景切回正常并恢复列表，焦点回到原操作位置"},
			{Action: "switch-workspace", Label: "切换到其他工作区", Hint: "使用顶部工作区标签继续浏览有权限的空间"},
		}
	default:
		return nil
	}
}

func statusLabel(ws Workspace, value string) string {
	for _, opt := range ws.StatusOptions {
		if opt.Value == value {
			return opt.Label
		}
	}
	return value
}
