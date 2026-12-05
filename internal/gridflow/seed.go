package gridflow

// SeedRounds is the deterministic upstream dataset for the Grid 区域流程.
// Round 1 is identical to web/layout-core.js createDefaultLayout so the first
// data round agrees with the editor's initial formal layout.
func SeedRounds() []Round {
	return []Round{
		{
			Round: 1,
			ID:    "round-classic-five",
			Title: "经典五区",
			Note:  "页眉 / 侧栏 / 主内容 / 辅助栏 / 页脚，4 列 3 行。",
			Layout: Layout{
				Gap: 12,
				Columns: []Track{
					{ID: "col-1", Value: 200, Unit: "px", Min: 120, Max: 1400},
					{ID: "col-2", Value: 168, Unit: "px", Min: 96, Max: 1400},
					{ID: "col-3", Value: 200, Unit: "px", Min: 120, Max: 1400},
					{ID: "col-4", Value: 168, Unit: "px", Min: 96, Max: 1400},
				},
				Rows: []Track{
					{ID: "row-1", Value: 88, Unit: "px", Min: 64, Max: 1400},
					{ID: "row-2", Value: 190, Unit: "px", Min: 120, Max: 1400},
					{ID: "row-3", Value: 84, Unit: "px", Min: 64, Max: 1400},
				},
				Areas: []Area{
					{ID: "area-header", Name: "header", Label: "页眉 Header", Tone: "indigo", ColStart: 1, ColEnd: 5, RowStart: 1, RowEnd: 2, MinWidth: 480, MinHeight: 72},
					{ID: "area-sidebar", Name: "sidebar", Label: "侧栏 Sidebar", Tone: "teal", ColStart: 1, ColEnd: 2, RowStart: 2, RowEnd: 3, MinWidth: 160, MinHeight: 120},
					{ID: "area-main", Name: "main", Label: "主内容 Main", Tone: "amber", ColStart: 2, ColEnd: 4, RowStart: 2, RowEnd: 3, MinWidth: 280, MinHeight: 160},
					{ID: "area-aside", Name: "aside", Label: "辅助栏 Aside", Tone: "rose", ColStart: 4, ColEnd: 5, RowStart: 2, RowEnd: 3, MinWidth: 140, MinHeight: 120},
					{ID: "area-footer", Name: "footer", Label: "页脚 Footer", Tone: "slate", ColStart: 1, ColEnd: 5, RowStart: 3, RowEnd: 4, MinWidth: 480, MinHeight: 64},
				},
			},
		},
		{
			Round: 2,
			ID:    "round-sidebar-console",
			Title: "侧栏控制台",
			Note:  "固定侧栏 + 自适应主区，3 列 2 行。",
			Layout: Layout{
				Gap: 16,
				Columns: []Track{
					{ID: "col-nav", Value: 220, Unit: "px", Min: 160, Max: 420},
					{ID: "col-main-a", Value: 1, Unit: "fr", Min: 320},
					{ID: "col-main-b", Value: 1, Unit: "fr", Min: 240},
				},
				Rows: []Track{
					{ID: "row-top", Value: 72, Unit: "px", Min: 56, Max: 200},
					{ID: "row-body", Value: 260, Unit: "px", Min: 180, Max: 1200},
				},
				Areas: []Area{
					{ID: "area-topbar", Name: "topbar", Label: "顶栏 Topbar", Tone: "indigo", ColStart: 1, ColEnd: 4, RowStart: 1, RowEnd: 2, MinWidth: 560, MinHeight: 56},
					{ID: "area-nav", Name: "nav", Label: "导航 Nav", Tone: "teal", ColStart: 1, ColEnd: 2, RowStart: 2, RowEnd: 3, MinWidth: 160, MinHeight: 180},
					{ID: "area-panel-a", Name: "panel-a", Label: "面板 A", Tone: "amber", ColStart: 2, ColEnd: 3, RowStart: 2, RowEnd: 3, MinWidth: 320, MinHeight: 180},
					{ID: "area-panel-b", Name: "panel-b", Label: "面板 B", Tone: "rose", ColStart: 3, ColEnd: 4, RowStart: 2, RowEnd: 3, MinWidth: 240, MinHeight: 180},
				},
			},
		},
		{
			Round: 3,
			ID:    "round-dashboard-grid",
			Title: "仪表盘网格",
			Note:  "4 列 3 行，含跨两行的指标区与跨两列的图表区。",
			Layout: Layout{
				Gap: 12,
				Columns: []Track{
					{ID: "col-k1", Value: 180, Unit: "px", Min: 140, Max: 400},
					{ID: "col-k2", Value: 180, Unit: "px", Min: 140, Max: 400},
					{ID: "col-chart", Value: 1, Unit: "fr", Min: 300},
					{ID: "col-side", Value: 200, Unit: "px", Min: 160, Max: 420},
				},
				Rows: []Track{
					{ID: "row-kpi", Value: 110, Unit: "px", Min: 88, Max: 260},
					{ID: "row-chart", Value: 220, Unit: "px", Min: 160, Max: 900},
					{ID: "row-list", Value: 150, Unit: "px", Min: 110, Max: 700},
				},
				Areas: []Area{
					{ID: "area-kpi-a", Name: "kpi-a", Label: "指标 A", Tone: "indigo", ColStart: 1, ColEnd: 2, RowStart: 1, RowEnd: 2, MinWidth: 140, MinHeight: 88},
					{ID: "area-kpi-b", Name: "kpi-b", Label: "指标 B", Tone: "teal", ColStart: 2, ColEnd: 3, RowStart: 1, RowEnd: 2, MinWidth: 140, MinHeight: 88},
					{ID: "area-chart", Name: "chart", Label: "图表 Chart", Tone: "amber", ColStart: 3, ColEnd: 4, RowStart: 1, RowEnd: 3, MinWidth: 300, MinHeight: 260},
					{ID: "area-side", Name: "side", Label: "侧栏 Side", Tone: "rose", ColStart: 4, ColEnd: 5, RowStart: 1, RowEnd: 4, MinWidth: 160, MinHeight: 380},
					{ID: "area-table", Name: "table", Label: "表格 Table", Tone: "slate", ColStart: 1, ColEnd: 3, RowStart: 2, RowEnd: 4, MinWidth: 360, MinHeight: 260},
				},
			},
		},
	}
}

// RoundFor resolves a requested round number to a seed round. Round numbers
// are 1-based; out-of-range requests cycle deterministically so the flow can
// run indefinitely.
func RoundFor(round int) Round {
	rounds := SeedRounds()
	if round <= 0 {
		round = 1
	}
	idx := (round - 1) % len(rounds)
	r := rounds[idx]
	r.Round = round
	return r
}
