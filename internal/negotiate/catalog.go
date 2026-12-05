package negotiate

// CatalogOrder is the deterministic display/default order of built-in tags.
var CatalogOrder = []string{
	"zh-CN", "zh-TW", "zh-HK", "zh-Hant", "zh",
	"en-US", "en-GB", "en",
	"fr-FR", "fr-CA", "fr",
	"de-DE", "de",
	"ja-JP", "ja",
	"ko-KR", "ko",
	"es-ES", "es",
	"pt-BR", "pt",
	"ru-RU", "ru",
	"ar-SA", "ar",
	"it-IT", "it",
	"nl-NL", "nl",
	"pl-PL", "pl",
	"tr-TR", "tr",
	"vi-VN", "vi",
	"id-ID", "id",
	"th-TH", "th",
	"hi-IN", "hi",
	"sv-SE", "sv",
}

// CatalogLabels maps canonical tags to human-readable Chinese labels.
var CatalogLabels = map[string]string{
	"zh-CN":   "简体中文（中国大陆）",
	"zh-TW":   "繁體中文（台灣）",
	"zh-HK":   "繁體中文（香港）",
	"zh-Hant": "中文（繁体脚本）",
	"zh":      "中文（通用）",
	"en-US":   "English（美国）",
	"en-GB":   "English（英国）",
	"en":      "English（通用）",
	"fr-FR":   "Français（法国）",
	"fr-CA":   "Français（加拿大）",
	"fr":      "Français（通用）",
	"de-DE":   "Deutsch（德国）",
	"de":      "Deutsch（通用）",
	"ja-JP":   "日本語（日本）",
	"ja":      "日本語（通用）",
	"ko-KR":   "한국어（韩国）",
	"ko":      "한국어（通用）",
	"es-ES":   "Español（西班牙）",
	"es":      "Español（通用）",
	"pt-BR":   "Português（巴西）",
	"pt":      "Português（通用）",
	"ru-RU":   "Русский（俄罗斯）",
	"ru":      "Русский（通用）",
	"ar-SA":   "العربية（沙特）",
	"ar":      "العربية（通用）",
	"it-IT":   "Italiano（意大利）",
	"it":      "Italiano（通用）",
	"nl-NL":   "Nederlands（荷兰）",
	"nl":      "Nederlands（通用）",
	"pl-PL":   "Polski（波兰）",
	"pl":      "Polski（通用）",
	"tr-TR":   "Türkçe（土耳其）",
	"tr":      "Türkçe（通用）",
	"vi-VN":   "Tiếng Việt（越南）",
	"vi":      "Tiếng Việt（通用）",
	"id-ID":   "Bahasa Indonesia（印尼）",
	"id":      "Bahasa Indonesia（通用）",
	"th-TH":   "ไทย（泰国）",
	"th":      "ไทย（通用）",
	"hi-IN":   "हिन्दी（印度）",
	"hi":      "हिन्दी（通用）",
	"sv-SE":   "Svenska（瑞典）",
	"sv":      "Svenska（通用）",
}

// PresetSets are the selectable local-availability presets in the UI.
var PresetSets = map[string][]string{
	"standard": {"zh-CN", "en-US", "en"},
	"zh-en":    {"zh-CN", "zh-TW", "en-US", "en-GB", "en"},
	"eastasia": {"zh-CN", "zh-TW", "zh-HK", "zh", "ja-JP", "ko-KR"},
	"europe":   {"en-GB", "fr-FR", "fr-CA", "fr", "de-DE", "es-ES", "it-IT", "nl-NL"},
	"all":      append([]string(nil), CatalogOrder...),
	"minimal":  {"en-US"},
}

// PresetLabels renders preset names for the UI.
var PresetLabels = map[string]string{
	"standard": "标准中英",
	"zh-en":    "中英地区变体",
	"eastasia": "东亚语言",
	"europe":   "欧洲语言",
	"all":      "全部内置语言",
	"minimal":  "极简（仅 en-US）",
}

// Label returns the human label for a tag, falling back to the tag itself.
func Label(tag string) string {
	canonical := ParseTag(tag).String()
	if name, ok := CatalogLabels[canonical]; ok {
		return name
	}
	return canonical
}
