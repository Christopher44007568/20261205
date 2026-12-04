package collation

// Locale describes a supported UI locale and its collation behaviour.
type Locale struct {
	Code        string `json:"code"`
	Label       string `json:"label"`
	Description string `json:"description"`
}

// SupportedLocales is the fixed list of locales the simulator implements.
var SupportedLocales = []Locale{
	{Code: "en", Label: "English", Description: "重音与大小写折叠，按拉丁字母表排序与分组"},
	{Code: "de", Label: "Deutsch", Description: "ß 折叠为 ss，ä/ö/ü 折叠为 a/o/u 后按拉丁字母表排序"},
	{Code: "tr", Label: "Türkçe", Description: "I/ı 与 İ/i 区分，按土耳其字母表排序，ı 与 i 不同组"},
	{Code: "sv", Label: "Svenska", Description: "å/ä/ö 保留为独立字母并排在 z 之后，各自成组"},
}

// IsSupported reports whether code is an implemented locale.
func IsSupported(code string) bool {
	for _, l := range SupportedLocales {
		if l.Code == code {
			return true
		}
	}
	return false
}

// Fallback implements the explicit fallback rule for unsupported locales:
// language-only subtags (for example "de-AT") match their base language,
// everything else falls back to English ("en").
func Fallback(code string) (resolved string, rule string) {
	if IsSupported(code) {
		return code, "精确匹配受支持 locale。"
	}
	base := code
	for i := 0; i < len(code); i++ {
		if code[i] == '-' || code[i] == '_' {
			base = code[:i]
			break
		}
	}
	if IsSupported(base) {
		return base, "未直接支持 " + code + "，按语言子标签回退到 " + base + "。"
	}
	return "en", "未支持 locale " + code + "，明确回退到 en（拉丁字母表、重音与大小写折叠）。"
}
