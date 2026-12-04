package store

import "time"

func (s *Store) seed() {
	base := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)

	hero := Component{
		ID:   "hero-banner",
		Name: "主视觉横幅",
		Variants: []Variant{
			{ID: "hero-default", Label: "默认横幅", Query: "", Notes: "未命中任何条件时的基础版本"},
			{ID: "hero-landscape-wide", Label: "横屏宽幅", Query: "(orientation: landscape) and (min-width: 768px)"},
			{ID: "hero-portrait", Label: "竖屏紧凑", Query: "(orientation: portrait) and (max-width: 600px)"},
			{ID: "hero-contrast", Label: "高对比横幅", Query: "(prefers-contrast: more)"},
			{ID: "hero-reduced", Label: "静态横幅（减弱动效）", Query: "(prefers-reduced-motion: reduce)"},
			{ID: "hero-touch", Label: "触控大按钮版", Query: "(pointer: coarse)"},
		},
	}
	nav := Component{
		ID:   "nav-bar",
		Name: "导航栏",
		Variants: []Variant{
			{ID: "nav-default", Label: "完整导航", Query: ""},
			{ID: "nav-hamburger", Label: "汉堡菜单", Query: "(max-width: 640px)"},
			{ID: "nav-touch", Label: "触控导航", Query: "(pointer: coarse) and (max-width: 640px)"},
			{ID: "nav-contrast", Label: "高对比导航", Query: "(prefers-contrast: more), (forced-colors: active)"},
		},
	}

	s.samples["BIZ-1001"] = []Sample{
		{BizID: "BIZ-1001", Revision: 1, PublishedAt: base, Components: []Component{hero}},
		{
			BizID: "BIZ-1001", Revision: 2, PublishedAt: base.Add(72 * time.Hour),
			Components: []Component{hero, nav},
		},
	}

	card := Component{
		ID:   "info-card",
		Name: "信息卡片",
		Variants: []Variant{
			{ID: "card-default", Label: "标准卡片", Query: ""},
			{ID: "card-grid", Label: "双列网格", Query: "(min-width: 720px)"},
			{ID: "card-reduced", Label: "去阴影卡片", Query: "(prefers-reduced-motion: reduce)"},
			// 故意包含一对冲突条件，用于演示实际命中组合提示。
			{ID: "card-conflict-a", Label: "冲突演示 A（细指针）", Query: "(pointer: fine) and (pointer: coarse)"},
		},
	}
	s.samples["BIZ-1002"] = []Sample{
		{BizID: "BIZ-1002", Revision: 1, PublishedAt: base.Add(24 * time.Hour), Components: []Component{card}},
	}

	// BIZ-9001 不预置数据：用于演示“无记录”（区别于接口失败）。
	// BIZ-ERR-* 前缀在 handler 层模拟上游接口失败。
}
