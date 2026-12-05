// Package domain defines the local workspaces, their seed data and filtering.
// It has no external dependencies and is safe to use from the HTTP layer.
package domain

import (
	"strings"
	"time"
)

// DataVersion is the revision tag of the bundled seed dataset.
const DataVersion = "seed-20261205-1"

// StatusOption is a filter option rendered in the toolbar.
type StatusOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Item is a single record inside a workspace.
type Item struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Status      string   `json:"status"`
	StatusLabel string   `json:"statusLabel"`
	Owner       string   `json:"owner"`
	UpdatedAt   string   `json:"updatedAt"`
	Tags        []string `json:"tags,omitempty"`
	Summary     string   `json:"summary,omitempty"`
}

// Workspace describes one local workspace and its dataset.
type Workspace struct {
	ID                string         `json:"id"`
	Name              string         `json:"name"`
	ShortName         string         `json:"shortName"`
	Description       string         `json:"description"`
	SearchPlaceholder string         `json:"searchPlaceholder"`
	EmptyTitle        string         `json:"emptyTitle"`
	EmptyReason       string         `json:"emptyReason"`
	StatusOptions     []StatusOption `json:"statusOptions"`
	Items             []Item         `json:"-"`
}

var fixedNow = time.Date(2026, 12, 5, 9, 0, 0, 0, time.FixedZone("CST", 8*3600))

func ts(minutesAgo int) string {
	return fixedNow.Add(-time.Duration(minutesAgo) * time.Minute).Format("2006-01-02 15:04")
}

// Workspaces returns the three local workspaces served by this process.
func Workspaces() []Workspace {
	return []Workspace{projectsWorkspace(), docsWorkspace(), ticketsWorkspace()}
}

// Find returns the workspace with the given id.
func Find(id string) (Workspace, bool) {
	for _, ws := range Workspaces() {
		if ws.ID == id {
			return ws, true
		}
	}
	return Workspace{}, false
}

func projectsWorkspace() Workspace {
	return Workspace{
		ID:                "projects",
		Name:              "项目工作区",
		ShortName:         "项目",
		Description:       "本地团队的项目台账、里程碑与负责人",
		SearchPlaceholder: "搜索项目名称、负责人或标签…",
		EmptyTitle:        "还没有任何项目",
		EmptyReason:       "项目工作区是全新的：本地种子数据中没有项目记录，也尚未通过行动引导创建第一条项目。",
		StatusOptions: []StatusOption{
			{Value: "all", Label: "全部状态"},
			{Value: "active", Label: "进行中"},
			{Value: "paused", Label: "已暂停"},
			{Value: "done", Label: "已完成"},
		},
		Items: []Item{
			{ID: "PRJ-1001", Title: "统一状态中心", Status: "active", StatusLabel: "进行中", Owner: "林晓", UpdatedAt: ts(12), Tags: []string{"a11y", "frontend"}, Summary: "为多个工作区落地空数据、失败、无结果与无权限统一状态。"},
			{ID: "PRJ-1002", Title: "本地模拟器控制台", Status: "active", StatusLabel: "进行中", Owner: "陈默", UpdatedAt: ts(48), Tags: []string{"simulator", "go"}, Summary: "用 Go HTTP 服务切换四类状态并注入引导样例。"},
			{ID: "PRJ-1003", Title: "行动引导版本化", Status: "paused", StatusLabel: "已暂停", Owner: "周远", UpdatedAt: ts(60 * 26), Tags: []string{"guide", "concurrency"}, Summary: "空状态行动引导附加来源、版本与失败分支，处理并发修改冲突。"},
			{ID: "PRJ-1004", Title: "屏幕阅读器通知适配", Status: "active", StatusLabel: "进行中", Owner: "林晓", UpdatedAt: ts(60 * 5), Tags: []string{"a11y", "aria-live"}, Summary: "错误摘要进入 aria-live 通知区域并管理焦点恢复。"},
			{ID: "PRJ-1005", Title: "旧报表迁移", Status: "done", StatusLabel: "已完成", Owner: "吴迪", UpdatedAt: ts(60 * 72), Tags: []string{"migration"}, Summary: "将旧版月度报表迁移到本地工作区。"},
			{ID: "PRJ-1006", Title: "离线打包工具", Status: "paused", StatusLabel: "已暂停", Owner: "陈默", UpdatedAt: ts(60 * 30), Tags: []string{"tooling"}, Summary: "为受限网络环境提供 Go 单二进制打包脚本。"},
			{ID: "PRJ-1007", Title: "焦点恢复审计", Status: "done", StatusLabel: "已完成", Owner: "何青", UpdatedAt: ts(60 * 96), Tags: []string{"a11y", "focus"}, Summary: "覆盖重试后焦点回到原操作位置的端到端用例。"},
			{ID: "PRJ-1008", Title: "多工作区筛选持久化", Status: "active", StatusLabel: "进行中", Owner: "周远", UpdatedAt: ts(90), Tags: []string{"filters", "state"}, Summary: "重试与切换工作区时保留关键词和筛选条件。"},
		},
	}
}

func docsWorkspace() Workspace {
	return Workspace{
		ID:                "docs",
		Name:              "文档工作区",
		ShortName:         "文档",
		Description:       "设计文档、运维手册与会议纪要",
		SearchPlaceholder: "搜索文档标题、作者或标签…",
		EmptyTitle:        "文档库还是空的",
		EmptyReason:       "文档工作区尚未收录任何文档：没有种子文档，也没有从模板新建或导入过文件。",
		StatusOptions: []StatusOption{
			{Value: "all", Label: "全部类型"},
			{Value: "design", Label: "设计文档"},
			{Value: "ops", Label: "运维手册"},
			{Value: "meeting", Label: "会议纪要"},
		},
		Items: []Item{
			{ID: "DOC-2001", Title: "统一空状态设计规范", Status: "design", StatusLabel: "设计文档", Owner: "何青", UpdatedAt: ts(20), Tags: []string{"design", "empty-state"}, Summary: "四类状态各自的原因文案、下一步动作与焦点规则。"},
			{ID: "DOC-2002", Title: "Go 本地服务运行手册", Status: "ops", StatusLabel: "运维手册", Owner: "陈默", UpdatedAt: ts(120), Tags: []string{"go", "runbook"}, Summary: "启动、端口、模拟器开关与故障注入说明。"},
			{ID: "DOC-2003", Title: "2026-12-05 站会纪要", Status: "meeting", StatusLabel: "会议纪要", Owner: "林晓", UpdatedAt: ts(300), Tags: []string{"meeting"}, Summary: "同步状态机、可访问性与并发引导的验收点。"},
			{ID: "DOC-2004", Title: "可访问性焦点管理方案", Status: "design", StatusLabel: "设计文档", Owner: "何青", UpdatedAt: ts(60 * 8), Tags: []string{"a11y", "focus"}, Summary: "触发元素记录、错误通告与恢复路径。"},
			{ID: "DOC-2005", Title: "模拟器场景清单", Status: "ops", StatusLabel: "运维手册", Owner: "周远", UpdatedAt: ts(60 * 20), Tags: []string{"simulator"}, Summary: "normal/empty/error/no-results/forbidden 五档场景定义。"},
			{ID: "DOC-2006", Title: "行动引导接口契约", Status: "design", StatusLabel: "设计文档", Owner: "周远", UpdatedAt: ts(60 * 12), Tags: []string{"api", "guide", "version"}, Summary: "source、version、failureBranch 字段与并发冲突分支。"},
			{ID: "DOC-2007", Title: "11 月复盘纪要", Status: "meeting", StatusLabel: "会议纪要", Owner: "吴迪", UpdatedAt: ts(60 * 40), Tags: []string{"retro"}, Summary: "回顾取消任务与重试策略。"},
		},
	}
}

func ticketsWorkspace() Workspace {
	return Workspace{
		ID:                "tickets",
		Name:              "工单工作区",
		ShortName:         "工单",
		Description:       "缺陷、支持请求与权限申请",
		SearchPlaceholder: "搜索工单标题、处理人或优先级…",
		EmptyTitle:        "当前没有工单",
		EmptyReason:       "工单工作区没有任何工单：本地模拟环境未生成工单，也没有从外部导入工单。",
		StatusOptions: []StatusOption{
			{Value: "all", Label: "全部优先级"},
			{Value: "P0", Label: "P0 紧急"},
			{Value: "P1", Label: "P1 高"},
			{Value: "P2", Label: "P2 普通"},
		},
		Items: []Item{
			{ID: "TKT-3001", Title: "重试后筛选条件被清空", Status: "P0", StatusLabel: "P0 紧急", Owner: "林晓", UpdatedAt: ts(35), Tags: []string{"retry", "filters"}, Summary: "失败重试必须复用最近一次查询快照。"},
			{ID: "TKT-3002", Title: "屏幕阅读器读不到错误摘要", Status: "P0", StatusLabel: "P0 紧急", Owner: "何青", UpdatedAt: ts(80), Tags: []string{"a11y", "live-region"}, Summary: "错误摘要需进入 aria-live 可访问通知。"},
			{ID: "TKT-3003", Title: "并发修改引导导致版本覆盖", Status: "P1", StatusLabel: "P1 高", Owner: "周远", UpdatedAt: ts(200), Tags: []string{"concurrency", "version"}, Summary: "使用乐观版本号，冲突时返回 failureBranch=version-conflict。"},
			{ID: "TKT-3004", Title: "切换空状态后列表数据丢失", Status: "P1", StatusLabel: "P1 高", Owner: "陈默", UpdatedAt: ts(60 * 6), Tags: []string{"cache", "state"}, Summary: "状态切换不得覆盖上次成功数据缓存。"},
			{ID: "TKT-3005", Title: "无权限页面缺少申请入口", Status: "P2", StatusLabel: "P2 普通", Owner: "吴迪", UpdatedAt: ts(60 * 18), Tags: []string{"permission"}, Summary: "403 状态需要区别于失败并给出授权下一步。"},
			{ID: "TKT-3006", Title: "搜索无结果文案未回显关键词", Status: "P2", StatusLabel: "P2 普通", Owner: "林晓", UpdatedAt: ts(60 * 28), Tags: []string{"search", "copy"}, Summary: "无结果原因需包含用户输入与筛选。"},
			{ID: "TKT-3007", Title: "恢复后焦点未回到触发按钮", Status: "P1", StatusLabel: "P1 高", Owner: "何青", UpdatedAt: ts(60 * 10), Tags: []string{"focus", "a11y"}, Summary: "重试成功后焦点恢复到原操作位置。"},
		},
	}
}

// Query is the normalized filter for an items request.
type Query struct {
	Q      string `json:"q"`
	Status string `json:"status"`
}

// Normalize trims input and defaults the status filter.
func (q Query) Normalize() Query {
	q.Q = strings.TrimSpace(q.Q)
	q.Status = strings.TrimSpace(q.Status)
	if q.Status == "" {
		q.Status = "all"
	}
	return q
}

// Active reports whether any filter besides the default is set.
func (q Query) Active() bool {
	return q.Q != "" || q.Status != "all"
}

// Filter returns items matching the keyword and status. Keyword matches
// title, id, owner, summary and tags (case-insensitive).
func Filter(ws Workspace, q Query) []Item {
	q = q.Normalize()
	out := make([]Item, 0, len(ws.Items))
	kw := strings.ToLower(q.Q)
	for _, item := range ws.Items {
		if q.Status != "all" && item.Status != q.Status {
			continue
		}
		if kw != "" && !matchesKeyword(item, kw) {
			continue
		}
		out = append(out, item)
	}
	return out
}

func matchesKeyword(item Item, kw string) bool {
	hay := strings.ToLower(item.Title + " " + item.ID + " " + item.Owner + " " + item.Summary + " " + strings.Join(item.Tags, " "))
	return strings.Contains(hay, kw)
}
