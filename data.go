package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

const (
	sampleSchema = "rtl-gallery/v1"
	sampleID     = "gallery-2026-12-05"
	sampleRev    = "rev.2026.12.05.1"
)

var sampleTasks = []TaskSample{
	{ID: "T-2048", Title: "修复结算导出", Description: "3 个地区 · 等待财务复核", Status: "active", Priority: "high", Assignee: "MK", UpdatedAt: "09:42"},
	{ID: "T-1842", Title: "复核权限映射", Description: "企业角色 · 2 条待审核", Status: "review", Priority: "medium", Assignee: "HN", UpdatedAt: "09:21"},
	{ID: "T-1607", Title: "同步退款备注", Description: "支付网关 · 已恢复连接", Status: "active", Priority: "low", Assignee: "YQ", UpdatedAt: "08:58"},
	{ID: "T-1421", Title: "归档旧版报表", Description: "2025 季度 · 手动归档", Status: "canceled", Priority: "low", Assignee: "MK", UpdatedAt: "08:30"},
	{ID: "T-1284", Title: "验证发票编号", Description: "供应商批次 · 校验通过", Status: "done", Priority: "medium", Assignee: "LS", UpdatedAt: "07:54"},
	{ID: "T-1102", Title: "调整通知模板", Description: "RTL 邮件 · 待本地化", Status: "active", Priority: "high", Assignee: "HN", UpdatedAt: "昨天"},
}

var sampleMenu = []MenuSample{
	{ID: "rename", Label: "重命名视图", Icon: "edit", Shortcut: "Ctrl+R", Description: "只修改当前工作视图名称"},
	{ID: "duplicate", Label: "复制到工作区", Icon: "copy", Shortcut: "Ctrl+D", Description: "创建内容相同的新任务"},
	{ID: "share", Label: "复制共享链接", Icon: "link", Shortcut: "Ctrl+Shift+S", Description: "权限与当前任务一致"},
	{ID: "archive", Label: "归档任务", Icon: "archive", Shortcut: "Ctrl+Shift+A", Description: "从活动列表移入归档"},
	{ID: "delete", Label: "删除任务", Icon: "trash", Shortcut: "Delete", Description: "需要二次确认，危险操作"},
}

var sampleTree = []TreeNode{
	{
		ID: "workspace", Label: "产品工作区", Meta: "12 项", Kind: "root",
		Children: []TreeNode{
			{
				ID: "design-system", Label: "设计系统", Meta: "6 项", Kind: "folder",
				Children: []TreeNode{
					{ID: "rtl-spec", Label: "RTL 规范", Meta: "2.4 kB", Kind: "file"},
					{ID: "icon-map", Label: "图标映射", Meta: "14 个方向", Kind: "file"},
					{ID: "focus-order", Label: "焦点顺序", Meta: "已验证", Kind: "file"},
				},
			},
			{
				ID: "release", Label: "发布计划", Meta: "4 项", Kind: "folder",
				Children: []TreeNode{
					{ID: "sprint-24", Label: "Sprint 24", Meta: "进行中", Kind: "file"},
					{ID: "locale-qa", Label: "本地化验收", Meta: "3 个语言", Kind: "file"},
				},
			},
			{
				ID: "archive-2025", Label: "2025 归档", Meta: "只读", Kind: "folder",
				Children: []TreeNode{
					{ID: "legacy-audit", Label: "旧版审计", Meta: "已封存", Kind: "file"},
				},
			},
		},
	},
	{
		ID: "shared-library", Label: "共享组件库", Meta: "8 项", Kind: "root",
		Children: []TreeNode{
			{ID: "buttons", Label: "按钮与图标", Meta: "24 个", Kind: "folder"},
			{ID: "forms", Label: "表单控件", Meta: "18 个", Kind: "folder"},
		},
	},
}

var sampleAccessibleNames = []AccessibleName{
	{ID: "task-list", Name: "工作流任务"},
	{ID: "task-menu", Name: "任务操作菜单"},
	{ID: "pagination", Name: "任务分页"},
	{ID: "date-picker", Name: "选择截止日期"},
	{ID: "tree", Name: "项目结构"},
	{ID: "T-2048", Name: "任务 T-2048，修复结算导出，进行中"},
	{ID: "T-1842", Name: "任务 T-1842，复核权限映射，待复核"},
	{ID: "T-1607", Name: "任务 T-1607，同步退款备注，进行中"},
}

var sampleShortcuts = []ShortcutContract{
	{Action: "列表焦点下移", Keys: "ArrowDown", Scope: "任务列表"},
	{Action: "列表焦点上移", Keys: "ArrowUp", Scope: "任务列表"},
	{Action: "打开操作菜单", Keys: "Enter / Space", Scope: "任务菜单"},
	{Action: "菜单下一项", Keys: "ArrowDown", Scope: "任务菜单"},
	{Action: "菜单上一项", Keys: "ArrowUp", Scope: "任务菜单"},
	{Action: "关闭菜单", Keys: "Escape", Scope: "任务菜单"},
	{Action: "前一个日期", Keys: "ArrowLeft", Scope: "日期选择"},
	{Action: "后一个日期", Keys: "ArrowRight", Scope: "日期选择"},
	{Action: "展开节点", Keys: "ArrowRight", Scope: "树形控件"},
	{Action: "收起节点", Keys: "ArrowLeft", Scope: "树形控件"},
}

func buildSample(direction string) GallerySample {
	order := map[string][]string{
		"tasks":     idsForTasks(sampleTasks),
		"menu":      idsForMenu(sampleMenu),
		"pages":     {"1", "2", "3", "4", "5", "6"},
		"treeRoots": {"workspace", "shared-library"},
		"calendar":  {"2026-12-01", "2026-12-31"},
	}
	sample := GallerySample{
		SchemaVersion: sampleSchema,
		SampleID:      sampleID,
		Revision:      sampleRev,
		Direction:     direction,
		Tasks:         sampleTasks,
		Menu:          sampleMenu,
		Pages:         []int{1, 2, 3, 4, 5, 6},
		Calendar: CalendarSample{
			Year: 2026, Month: 12, Selected: "2026-12-05",
			Marked: []string{"2026-12-02", "2026-12-09", "2026-12-15"},
		},
		Tree:       sampleTree,
		Accessible: sampleAccessibleNames,
		Shortcuts:  sampleShortcuts,
		Order:      order,
	}
	sample.Fingerprint = sampleFingerprint(sample)
	return sample
}

func sampleFingerprint(sample GallerySample) string {
	canonical := struct {
		SampleID   string             `json:"sampleId"`
		Revision   string             `json:"revision"`
		Tasks      []TaskSample       `json:"tasks"`
		Menu       []MenuSample       `json:"menu"`
		Pages      []int              `json:"pages"`
		Calendar   CalendarSample     `json:"calendar"`
		Tree       []TreeNode         `json:"tree"`
		Accessible []AccessibleName   `json:"accessibleNames"`
		Shortcuts  []ShortcutContract `json:"shortcuts"`
	}{
		SampleID: sample.SampleID, Revision: sample.Revision,
		Tasks: sample.Tasks, Menu: sample.Menu, Pages: sample.Pages,
		Calendar: sample.Calendar, Tree: sample.Tree,
		Accessible: sample.Accessible, Shortcuts: sample.Shortcuts,
	}
	raw, _ := json.Marshal(canonical)
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func idsForTasks(tasks []TaskSample) []string {
	ids := make([]string, len(tasks))
	for i, task := range tasks {
		ids[i] = task.ID
	}
	return ids
}

func idsForMenu(items []MenuSample) []string {
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = item.ID
	}
	return ids
}
