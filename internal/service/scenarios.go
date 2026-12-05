package service

// DefaultScenarios is the sample data served to the page. Switching scenarios
// swaps the whole demo context without touching stored records elsewhere.
func DefaultScenarios() []Scenario {
	return []Scenario{
		{
			ID:          "multilingual-rtl",
			Name:        "多语言 / RTL 混合",
			Description: "阿拉伯语、希伯来语标题中夹带 RLM/RLO 等方向控制符，验证清理逻辑。",
			Documents: []Document{
				{
					ID: "doc-rtl-1",
					// Includes RLM (U+200F), RLO (U+202E) and a zero-width space.
					Title:        "تقرير السوق‏ ‎السنوي",
					LanguageCode: "ar",
					DocTypeID:    "report",
					Version:      "v3.0",
					Status:       StatusPublished,
					Synced:       true,
				},
				{
					ID:           "doc-rtl-2",
					Title:        "חוזה התקשרות",
					LanguageCode: "he",
					DocTypeID:    "contract",
					Version:      "v1.4",
					Status:       StatusPendingDraft,
					Synced:       false,
				},
			},
		},
		{
			ID:          "illegal-chars",
			Name:        "非法字符与保留名",
			Description: "标题包含 Windows 非法字符、路径分隔符以及 CON 等保留设备名。",
			Documents: []Document{
				{
					ID:           "doc-bad-1",
					Title:        "Q4 2026: revenue/earnings? <final>",
					LanguageCode: "en",
					DocTypeID:    "report",
					Version:      "2026.12",
					Status:       StatusPublished,
					Synced:       true,
				},
				{
					ID:           "doc-bad-2",
					Title:        "CON",
					LanguageCode: "en",
					DocTypeID:    "specsheet",
					Version:      "v2",
					Status:       StatusPublished,
					Synced:       false,
				},
				{
					ID:           "doc-bad-3",
					Title:        "报价/合同: 2026*  | 终稿...",
					LanguageCode: "zh-CN",
					DocTypeID:    "contract",
					Version:      "v5.2",
					Status:       StatusPendingDraft,
					Synced:       false,
				},
			},
		},
		{
			ID:          "repeated-downloads",
			Name:        "同日多次下载",
			Description: "同一文档版本在同一日期重复下载，按稳定序号 01、02 区分。",
			Documents: []Document{
				{
					ID:           "doc-rep-1",
					Title:        "年度合规报告",
					LanguageCode: "zh-CN",
					DocTypeID:    "report",
					Version:      "v2.1",
					Status:       StatusPublished,
					Synced:       true,
				},
				{
					ID:           "doc-rep-2",
					Title:        "Invoice Template",
					LanguageCode: "de",
					DocTypeID:    "invoice",
					Version:      "v1.0",
					Status:       StatusPublished,
					Synced:       false,
				},
			},
		},
		{
			ID:          "draft-sync-review",
			Name:        "草稿与同步状态",
			Description: "待审草稿不得计入已同步；筛选只改变展示范围，不改变任何状态。",
			Documents: []Document{
				{
					ID:           "doc-sync-1",
					Title:        "Platform Specification",
					LanguageCode: "en",
					DocTypeID:    "specsheet",
					Version:      "v7",
					Status:       StatusPublished,
					Synced:       true,
				},
				{
					ID:           "doc-sync-2",
					Title:        "仕様書ドラフト",
					LanguageCode: "ja",
					DocTypeID:    "specsheet",
					Version:      "v0.9",
					Status:       StatusPendingDraft,
					Synced:       false,
				},
				{
					ID:           "doc-sync-3",
					Title:        "Legacy Data Sheet",
					LanguageCode: "en",
					DocTypeID:    "datasheet",
					Version:      "v12",
					Status:       StatusArchived,
					Synced:       false,
				},
				{
					ID:           "doc-sync-4",
					Title:        "销售演示稿",
					LanguageCode: "zh-CN",
					DocTypeID:    "presentation",
					Version:      "v3.3",
					Status:       StatusPublished,
					Synced:       false,
				},
			},
		},
	}
}
