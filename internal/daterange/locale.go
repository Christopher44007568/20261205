package daterange

import "strings"

// supportedLocales is the set of BCP-47 tags the UI can render. A tag's
// language subtag is accepted as an alias (zh -> zh-CN, en -> en-US).
var supportedLocales = map[string]string{
	"en-us": "en-US",
	"en":    "en-US",
	"zh-cn": "zh-CN",
	"zh":    "zh-CN",
	"ja-jp": "ja-JP",
	"ja":    "ja-JP",
}

// SupportedLocales returns the canonical tags the frontend may request.
func SupportedLocales() []string {
	return []string{"en-US", "zh-CN", "ja-JP"}
}

// IsLocaleSupported reports whether the tag (or its language alias) is usable.
func IsLocaleSupported(tag string) bool {
	_, ok := supportedLocales[strings.ToLower(strings.TrimSpace(tag))]
	return ok
}

// CanonicalLocale normalizes a requested tag to one of SupportedLocales.
// Empty input falls back to en-US.
func CanonicalLocale(tag string) string {
	if canonical, ok := supportedLocales[strings.ToLower(strings.TrimSpace(tag))]; ok {
		return canonical
	}
	return "en-US"
}
