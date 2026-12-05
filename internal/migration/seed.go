package migration

// SeedSnapshot is the deterministic legacy inventory returned by the sample
// API. Every value below is stable across restarts so local demos and retries
// are reproducible.
func SeedSnapshot() Snapshot {
	return Snapshot{
		Revision: 0,
		Phase:    PhaseLegacy,
		Categories: []Category{
			{
				Kind:        KindLocale,
				Title:       "旧 locale 标识",
				Description: "来自旧版 CLDR / Java 别名表的语言标签，单独映射。",
				Items: []Item{
					{ID: "loc-iw", Kind: KindLocale, Label: "希伯来语（旧 Java 代码）", Old: "iw", Target: "he", Auto: true, Resolved: true},
					{ID: "loc-in", Kind: KindLocale, Label: "印度尼西亚语（旧 Java 代码）", Old: "in", Target: "id", Auto: true, Resolved: true},
					{ID: "loc-ji", Kind: KindLocale, Label: "意第绪语（旧 Java 代码）", Old: "ji", Target: "yi", Auto: true, Resolved: true},
					{ID: "loc-zh-cn", Kind: KindLocale, Label: "中文（中国大陆）", Old: "zh-CN", Target: "zh-Hans-CN", Auto: true, Resolved: true},
					{ID: "loc-zh-tw", Kind: KindLocale, Label: "中文（台湾）", Old: "zh-TW", Target: "zh-Hant-TW", Auto: true, Resolved: true},
					{
						ID: "loc-sr-cs", Kind: KindLocale, Label: "塞尔维亚语（旧地区组合）", Old: "sr-CS",
						Reason:     "CS 与拉丁/西里尔脚本组合存在歧义，无法判定 sr-Latn 或 sr-Cyrl。",
						Suggestion: "sr-Latn-RS",
					},
				},
			},
			{
				Kind:        KindRegion,
				Title:       "地区别名",
				Description: "旧版 ISO 3166 别名与历史地区代码，单独映射。",
				Items: []Item{
					{ID: "reg-uk", Kind: KindRegion, Label: "英国（旧别名）", Old: "UK", Target: "GB", Auto: true, Resolved: true},
					{ID: "reg-bu", Kind: KindRegion, Label: "缅甸（旧别名）", Old: "BU", Target: "MM", Auto: true, Resolved: true},
					{ID: "reg-zr", Kind: KindRegion, Label: "刚果（金）（旧别名）", Old: "ZR", Target: "CD", Auto: true, Resolved: true},
					{
						ID: "reg-su", Kind: KindRegion, Label: "苏联（已解体）", Old: "SU",
						Reason:     "对应多个现代国家，必须按资源归属人工选择。",
						Suggestion: "RU",
					},
					{
						ID: "reg-yu", Kind: KindRegion, Label: "南斯拉夫（已解体）", Old: "YU",
						Reason:     "对应多个继承国，无法推断唯一目标代码。",
						Suggestion: "RS",
					},
				},
			},
			{
				Kind:        KindResource,
				Title:       "资源文件名",
				Description: "按目标代码重命名资源文件，独立于偏好写入。",
				Items: []Item{
					{ID: "res-zh-cn", Kind: KindResource, Label: "简体中文属性包", Old: "messages_zh-CN.properties", Target: "messages_zh-Hans-CN.properties", Context: "i18n/", Auto: true, Resolved: true},
					{ID: "res-zh-tw", Kind: KindResource, Label: "繁体中文属性包", Old: "messages_zh-TW.properties", Target: "messages_zh-Hant-TW.properties", Context: "i18n/", Auto: true, Resolved: true},
					{ID: "res-iw", Kind: KindResource, Label: "希伯来语 .NET 资源", Old: "strings_iw.resx", Target: "strings_he.resx", Context: "dotnet/", Auto: true, Resolved: true},
					{ID: "res-in", Kind: KindResource, Label: "印尼语 JSON 资源", Old: "resources_in.json", Target: "resources_id.json", Context: "web/", Auto: true, Resolved: true},
					{ID: "res-mo", Kind: KindResource, Label: "摩尔多瓦 XML 资源", Old: "legacy_mo.xml", Target: "legacy_ro-MD.xml", Context: "archive/", Auto: true, Resolved: true},
					{
						ID: "res-sr-cs", Kind: KindResource, Label: "塞尔维亚语 PO 资源", Old: "bundle_sr-CS.po", Context: "translations/",
						Reason:     "文件名中的 sr-CS 无法确定脚本与地区，无法推导目标文件名。",
						Suggestion: "bundle_sr-Latn-RS.po",
					},
					{
						ID: "res-legacy-xx", Kind: KindResource, Label: "未登记语言资源", Old: "messages_xx_LEGACY.properties", Context: "legacy/",
						Reason:     "源语言代码未登记在别名表，没有可验证的 CLDR 目标。",
						Suggestion: "messages_und.properties",
					},
				},
			},
			{
				Kind:        KindPreference,
				Title:       "已保存用户偏好",
				Description: "用户已保存的 locale、地区与资源选择，最后单独写入。",
				Items: []Item{
					{ID: "pref-ui-locale", Kind: KindPreference, Label: "界面语言", Old: "iw", Target: "he", Context: "ui.locale", Auto: true, Resolved: true},
					{ID: "pref-date-region", Kind: KindPreference, Label: "日期地区", Old: "UK", Target: "GB", Context: "date.region", Auto: true, Resolved: true},
					{ID: "pref-export-resource", Kind: KindPreference, Label: "导出资源包", Old: "resources_in.json", Target: "resources_id.json", Context: "export.resource", Auto: true, Resolved: true},
					{ID: "pref-fallback-locale", Kind: KindPreference, Label: "回退语言", Old: "zh-TW", Target: "zh-Hant-TW", Context: "fallback.locale", Auto: true, Resolved: true},
					{ID: "pref-dashboard-locale", Kind: KindPreference, Label: "仪表盘语言", Old: "zh-CN", Target: "zh-Hans-CN", Context: "dashboard.locale", Auto: true, Resolved: true},
					{
						ID: "pref-report-region", Kind: KindPreference, Label: "报表地区", Old: "SU", Context: "report.region",
						Reason:     "偏好引用了已解散地区 SU，需与地区别名决策保持一致。",
						Suggestion: "RU",
					},
				},
			},
		},
	}
}

func categoryByKind(categories []Category, kind string) *Category {
	for i := range categories {
		if categories[i].Kind == kind {
			return &categories[i]
		}
	}
	return nil
}

func resolveAll(categories []Category, overrides map[string]string) []Item {
	var resolved []Item
	for ci := range categories {
		for ii := range categories[ci].Items {
			item := &categories[ci].Items[ii]
			key := item.Kind + "/" + item.ID
			if value, ok := overrides[key]; ok && value != "" {
				item.Target = value
				item.Auto = false
				item.Reason = ""
			}
			item.Resolved = item.Target != ""
			if item.Resolved {
				resolved = append(resolved, *item)
			}
		}
	}
	return resolved
}
