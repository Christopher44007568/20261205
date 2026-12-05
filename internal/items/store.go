// Package items is the work-list data source for the admin console. It seeds
// a realistic ticket board and supports background insertion so the frontend
// scroll-anchor behavior can be exercised deterministically.
package items

import (
	"fmt"
	"sync"
	"time"
)

// SubTask is a child line inside an expandable ticket row.
type SubTask struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Done     bool   `json:"done"`
	Assignee string `json:"assignee"`
}

// Item is one board row (a work ticket).
type Item struct {
	ID         string    `json:"id"`
	Title      string    `json:"title"`
	Status     string    `json:"status"`   // 进行中|待处理|已完成|阻塞
	Priority   string    `json:"priority"` // 高|中|低
	Assignee   string    `json:"assignee"`
	Team       string    `json:"team"`
	UpdatedAt  string    `json:"updatedAt"`
	Tags       []string  `json:"tags"`
	Desc       string    `json:"desc"`
	SubTasks   []SubTask `json:"subtasks"`
	Seq        int64     `json:"seq"` // insertion order, monotonic
	InsertedAt time.Time `json:"insertedAt"`
}

// Store is a concurrency-safe in-memory ticket store.
type Store struct {
	mu    sync.Mutex
	items []*Item
	seq   int64
	clock func() time.Time
}

// NewStore seeds the board with deterministic demo rows.
func NewStore(clock func() time.Time) *Store {
	if clock == nil {
		clock = time.Now
	}
	s := &Store{clock: clock}
	s.seed()
	return s
}

var seedTitles = []struct {
	title    string
	status   string
	priority string
	assignee string
	team     string
	tags     []string
	desc     string
}{
	{"密度调节器三档切换联调", "进行中", "高", "林岚", "前端平台", []string{"密度", "a11y"}, "宽松/标准/紧凑三档令牌联调，验证行高、间距、图标与文字同步变化。"},
	{"紧凑档触控目标回归", "进行中", "高", "周屿", "体验质量", []string{"无障碍", "触控"}, "紧凑密度下所有可点击控件仍满足 44px 最小命中区域。"},
	{"自定义间距独立存储", "待处理", "中", "陈默", "前端平台", []string{"设置", "持久化"}, "自定义尺寸与预设档位分键记录，重置只清除对应来源。"},
	{"密度切换保持选择与展开", "进行中", "高", "苏晴", "前端平台", []string{"状态保持"}, "切换密度后选中行、展开项与滚动锚点不得丢失或跳变。"},
	{"后台插入滚动锚点补偿", "待处理", "中", "何川", "基础架构", []string{"滚动", "异步"}, "异步内容插入后按锚点项补偿 scrollTop，当前项不跳离视口。"},
	{"调节器并发修改队列", "阻塞", "高", "赵启", "服务端", []string{"队列", "并发"}, "依赖缺失的密度调节转入可恢复队列并保留待定状态。"},
	{"本地服务约定字段契约", "进行中", "中", "吴迪", "服务端", []string{"Go", "API"}, "Go 本地服务输出 status/revision/queueId/retryable 等约定字段。"},
	{"队列本地重试与排空", "待处理", "中", "郑南", "服务端", []string{"重试"}, "依赖恢复后可对单条或整队列本地重试，保持 Seq 顺序。"},
	{"恢复时拦截旧版回滚", "阻塞", "高", "王樾", "服务端", []string{"恢复", "版本"}, "存在较新未处理修改时，恢复流程不得直接还原旧版本。"},
	{"密度面板键盘可达性审计", "待处理", "低", "林岚", "体验质量", []string{"键盘", "a11y"}, "分段控件、滑块、队列按钮均可仅用键盘操作并保留焦点。"},
	{"深色主题下密度令牌校验", "已完成", "低", "周屿", "设计系统", []string{"主题"}, "三套密度在深色/浅色主题下对比度与令牌一致。"},
	{"移动端窄屏密度自适应", "进行中", "中", "苏晴", "移动端", []string{"响应式"}, "390px 宽度下紧凑档与 44px 触控目标共存。"},
	{"工单列表虚拟滚动评估", "待处理", "低", "何川", "基础架构", []string{"性能"}, "长列表虚拟滚动与锚点补偿方案对比。"},
	{"密度偏好跨会话同步", "待处理", "中", "陈默", "前端平台", []string{"同步"}, "预设与自定义偏好分别写入本地存储并与服务端状态对账。"},
	{"重置来源隔离测试", "进行中", "中", "吴迪", "服务端", []string{"测试"}, "reset source=preset/custom 互不影响对方记录。"},
	{"队列持久化与重启恢复", "待处理", "中", "赵启", "服务端", []string{"持久化", "恢复"}, "调节器 JSON 落盘后重启可重载待定队列。"},
	{"图标尺寸档位规范", "已完成", "低", "王樾", "设计系统", []string{"图标"}, "图标 20/18/16 三档与行高令牌绑定。"},
	{"字号阶梯与行高比例", "已完成", "低", "林岚", "设计系统", []string{"排版"}, "字号 15/14/13 与行高保持 1.35 以上行盒比例。"},
	{"批量选择操作条密度适配", "进行中", "中", "郑南", "前端平台", []string{"批量操作"}, "选中后浮现的批量操作条在三档密度下不遮挡列表。"},
	{"展开明细子任务交互", "进行中", "中", "苏晴", "前端平台", []string{"展开项"}, "展开行内子任务勾选状态在密度切换后保持。"},
	{"滚动锚点自动化用例", "待处理", "高", "何川", "测试", []string{"e2e", "滚动"}, "Playwright 用例覆盖顶部插入与中部插入两种锚点场景。"},
	{"调节器诊断面板", "待处理", "低", "吴迪", "全栈", []string{"可观测"}, "展示依赖就绪状态、队列条目与重试按钮。"},
	{"密度切换动效降级", "已完成", "低", "周屿", "动效", []string{"prefers-reduced-motion"}, "尊重减少动态效果偏好，密度切换不做位移动画。"},
	{"无障碍名称与 aria 状态", "进行中", "中", "林岚", "体验质量", []string{"ARIA"}, "复选、展开、分段控件均有 aria-checked/expanded/pressed。"},
	{"服务端字段兼容性检查", "待处理", "中", "赵启", "服务端", []string{"契约"}, "响应同时提供 status 与 queueState 等别名便于本地重试。"},
	{"并发压测调节器", "待处理", "高", "郑南", "测试", []string{"并发"}, "50 并发修改无丢失更新，revision 连续唯一。"},
	{"恢复报告字段约定", "已完成", "中", "王樾", "服务端", []string{"恢复", "契约"}, "recover 返回 blockedBy/newestUnprocessedSeq/applied/pending。"},
	{"自定义滑块边界反馈", "进行中", "低", "陈默", "前端平台", []string{"滑块"}, "超出范围的自定义尺寸被服务端 400 拒绝并提示。"},
	{"密度切换焦点保持", "待处理", "中", "苏晴", "体验质量", []string{"焦点"}, "通过键盘切换密度后焦点仍停留在密度控件。"},
	{"列表空态与加载态", "已完成", "低", "何川", "前端平台", []string{"空态"}, "异步插入期间保留旧列表与锚点，不出现跳动空白。"},
	{"后台同步开关", "进行中", "中", "吴迪", "全栈", []string{"轮询", "异步"}, "开关控制模拟后台定时插入，关闭后停止。"},
	{"统计卡片密度重排", "待处理", "低", "林岚", "布局", []string{"统计卡"}, "顶部统计卡在紧凑档收紧间距但数字可读。"},
	{"侧边导航命中区域", "已完成", "低", "周屿", "导航", []string{"导航", "a11y"}, "导航项始终保持 44px 以上命中高度。"},
	{"全局搜索过滤与选择保持", "进行中", "中", "陈默", "前端平台", []string{"搜索"}, "过滤后清除过滤条件，原选择与展开项恢复。"},
	{"工单优先级色彩语义", "已完成", "低", "王樾", "设计系统", []string{"色彩"}, "高/中/低优先级在三档密度下仍可辨识。"},
	{"队列重试幂等", "待处理", "中", "赵启", "服务端", []string{"幂等"}, "相同 clientId 重复提交返回原记录，不重复生效。"},
	{"本地端口与启动脚本", "已完成", "低", "郑南", "工程化", []string{"脚本"}, "go run . 默认 127.0.0.1:18047，verify.sh 一键验证。"},
	{"README 契约文档", "进行中", "低", "吴迪", "文档", []string{"README", "契约"}, "中文 README 说明端点、字段、队列与恢复规则。"},
	{"浏览器冒烟脚本", "进行中", "高", "何川", "测试", []string{"playwright"}, "scripts/smoke.cjs 覆盖密度、保持、锚点与队列 UI。"},
	{"Go 单元测试覆盖", "进行中", "高", "赵启", "测试", []string{"go test"}, "覆盖来源隔离、并发、队列、重试与恢复拦截。"},
	{"触控目标尺寸自动化断言", "待处理", "高", "林岚", "测试", []string{"a11y", "playwright"}, "遍历交互元素断言命中盒 ≥44px。"},
	{"滚动位置多场景验证", "待处理", "中", "苏晴", "测试", []string{"滚动"}, "顶部/中部/底部三种滚动位置切换密度均保持锚点。"},
	{"自定义与预设视觉区分", "进行中", "中", "陈默", "UI", []string{"自定义", "徽标"}, "自定义激活时显示独立徽标与配色，区别于三个预设芯片。"},
	{"重置按钮来源语义", "待处理", "中", "郑南", "UI", []string{"重置", "来源隔离"}, "两个重置按钮分别只清预设来源或自定义来源。"},
	{"队列条目状态可视化", "待处理", "中", "王樾", "UI", []string{"队列", "状态徽章"}, "pending/applied/blocked 状态徽章与 data-status 钩子。"},
	{"恢复拦截提示文案", "待处理", "中", "吴迪", "UI", []string{"恢复", "提示"}, "恢复被拦截时展示较新未处理条目与处理入口。"},
	{"异步插入批量合并", "进行中", "中", "何川", "前端", []string{"合并"}, "批量插入按 seq 合并去重，已存在 id 不重复渲染。"},
	{"无障碍实时区域", "待处理", "低", "林岚", "a11y", []string{"aria-live"}, "密度与队列状态变化通过 aria-live 区域播报。"},
	{"减少动态效果偏好", "已完成", "低", "周屿", "a11y", []string{"动效"}, "prefers-reduced-motion 下禁用过渡动画。"},
	{"嵌入静态资源", "已完成", "低", "赵启", "Go", []string{"embed"}, "web 资源通过 go:embed 打包进单一二进制。"},
	{"一键验证脚本", "进行中", "高", "郑南", "工程化", []string{"verify"}, "vet + test + build + 启动 + 冒烟一条龙。"},
	{"任务交付收尾", "进行中", "高", "吴迪", "交付", []string{"验收"}, "全部需求条款可追溯到代码与测试。"},
}

func (s *Store) seed() {
	base := time.Date(2026, 12, 5, 9, 0, 0, 0, time.Local)
	for i, t := range seedTitles {
		s.seq++
		id := fmt.Sprintf("T-%d", 1001+i)
		updated := base.Add(-time.Duration(i*37) * time.Minute)
		item := &Item{
			ID: id, Title: t.title, Status: t.status, Priority: t.priority,
			Assignee: t.assignee, Team: t.team, Tags: append([]string(nil), t.tags...),
			Desc: t.desc, Seq: s.seq, UpdatedAt: updated.Format("01-02 15:04"),
			InsertedAt: updated,
			SubTasks: []SubTask{
				{ID: id + "-s1", Title: "确认需求与验收标准", Done: i%3 != 0, Assignee: t.assignee},
				{ID: id + "-s2", Title: "实现并自检关键路径", Done: i%4 == 0, Assignee: "协作成员"},
				{ID: id + "-s3", Title: "补充测试与文档", Done: false, Assignee: "值班同学"},
			},
		}
		s.items = append(s.items, item)
	}
}

// List returns all items in board order (seed order = Seq ascending).
func (s *Store) List() []Item {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Item, len(s.items))
	for i, it := range s.items {
		out[i] = *it
	}
	return out
}

// InsertResult describes inserted rows.
type InsertResult struct {
	Inserted []Item `json:"inserted"`
	Total    int    `json:"total"`
}

// Insert adds count fresh items. Position "top" prepends them (newest first
// within the batch); "bottom" appends. Unknown positions default to top.
func (s *Store) Insert(count int, position string) InsertResult {
	if count <= 0 {
		count = 1
	}
	if count > 20 {
		count = 20
	}
	if position == "" {
		position = "top"
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.clock()
	var batch []*Item
	for i := 0; i < count; i++ {
		s.seq++
		id := fmt.Sprintf("T-%d", 2000+s.seq)
		item := &Item{
			ID:         id,
			Title:      fmt.Sprintf("后台同步插入的新工单 #%d", s.seq),
			Status:     "待处理",
			Priority:   []string{"高", "中", "低"}[s.seq%3],
			Assignee:   []string{"林岚", "周屿", "吴迪", "郑南"}[s.seq%4],
			Team:       "后台同步",
			UpdatedAt:  now.Format("01-02 15:04:05"),
			Tags:       []string{"异步插入", "后台同步"},
			Desc:       "由后台异步任务插入的内容，用于验证滚动锚点不跳离当前项。",
			Seq:        s.seq,
			InsertedAt: now,
			SubTasks: []SubTask{
				{ID: id + "-s1", Title: "核对插入位置与锚点", Done: false, Assignee: "系统"},
				{ID: id + "-s2", Title: "确认列表状态保持", Done: false, Assignee: "系统"},
			},
		}
		batch = append(batch, item)
	}
	inserted := make([]Item, len(batch))
	for i, it := range batch {
		inserted[i] = *it
	}
	if position == "bottom" {
		s.items = append(s.items, batch...)
	} else {
		// Newest batch first: reverse so the first generated is on top?
		// Keep generation order visible: prepend in reverse then the last
		// generated (highest seq) sits at very top.
		reversed := make([]*Item, len(batch))
		for i := range batch {
			reversed[len(batch)-1-i] = batch[i]
		}
		s.items = append(reversed, s.items...)
	}
	return InsertResult{Inserted: inserted, Total: len(s.items)}
}
