package locale

import "strings"

// pluralRules 是 CLDR plural rules 的常见语种子集（common categories）。
// 键为语言子标签（BCP47 主语言部分，小写），值为该语言允许的分类，
// 顺序遵循 CLDR 规范顺序。未知语言回退到 [one, other]。
var pluralRules = map[string][]string{
	"en": {"one", "other"},
	"zh": {"other"},
	"ja": {"other"},
	"ko": {"other"},
	"vi": {"other"},
	"tr": {"one", "other"},
	"fr": {"one", "many", "other"},
	"pt": {"one", "many", "other"},
	"de": {"one", "other"},
	"nl": {"one", "other"},
	"it": {"one", "many", "other"},
	"es": {"one", "many", "other"},
	"ru": {"one", "few", "many", "other"},
	"uk": {"one", "few", "many", "other"},
	"pl": {"one", "few", "many", "other"},
	"cs": {"one", "few", "many", "other"},
	"hr": {"one", "few", "many", "other"},
	"sr": {"one", "few", "many", "other"},
	"ro": {"one", "few", "other"},
	"ar": {"zero", "one", "two", "few", "many", "other"},
}

var canonicalOrder = []string{"zero", "one", "two", "few", "many", "other"}

// LanguageTag 从 BCP47 标签（如 zh-CN、pt_BR）提取主语言子标签并小写化。
func LanguageTag(tag string) string {
	t := strings.TrimSpace(tag)
	if i := strings.IndexAny(t, "-_"); i >= 0 {
		t = t[:i]
	}
	return strings.ToLower(t)
}

// AllowedPluralTags 返回目标语言允许的具名复数分类。
func AllowedPluralTags(language string) []string {
	if tags, ok := pluralRules[LanguageTag(language)]; ok {
		return append([]string(nil), tags...)
	}
	return []string{"one", "other"}
}

// namedPluralTags 过滤出 CLDR 具名分类，去掉 =0 这类精确匹配。
func namedPluralTags(tags []string) []string {
	out := make([]string, 0, len(tags))
	for _, tag := range tags {
		if tag == "" || tag[0] == '=' {
			continue
		}
		out = append(out, tag)
	}
	return uniqueSorted(out)
}

// containsTag 判断分类是否在列表中。
func containsTag(tags []string, tag string) bool {
	for _, t := range tags {
		if t == tag {
			return true
		}
	}
	return false
}

// orderTags 按 CLDR 规范顺序排列具名分类，未识别分类按字母序附后。
func orderTags(tags []string) []string {
	have := map[string]bool{}
	for _, t := range tags {
		have[t] = true
	}
	out := make([]string, 0, len(tags))
	for _, canon := range canonicalOrder {
		if have[canon] {
			out = append(out, canon)
			delete(have, canon)
		}
	}
	rest := make([]string, 0, len(have))
	for t := range have {
		rest = append(rest, t)
	}
	return append(out, uniqueSorted(rest)...)
}
