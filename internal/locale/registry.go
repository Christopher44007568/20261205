// Package locale owns the local language registry: canonical BCP-47-ish
// codes, legacy alias normalization, regional-variant grouping and the
// multilingual resource metadata used by the inheritor.
package locale

import (
	"strings"
)

// Language describes one canonical locale known to the local product.
type Language struct {
	Code        string `json:"code"`
	Macro       string `json:"macro"`
	Script      string `json:"script,omitempty"`
	Region      string `json:"region,omitempty"`
	NativeName  string `json:"native_name"`
	EnglishName string `json:"english_name"`
	Direction   string `json:"direction"`
	Resource    bool   `json:"resource_available"`
}

// Registry is the deterministic local catalogue of supported languages.
var Registry = map[string]Language{
	"zh-CN": {Code: "zh-CN", Macro: "zh", Script: "Hans", Region: "CN", NativeName: "简体中文（中国大陆）", EnglishName: "Chinese (Simplified, China)", Direction: "ltr", Resource: true},
	"zh-TW": {Code: "zh-TW", Macro: "zh", Script: "Hant", Region: "TW", NativeName: "繁體中文（台灣）", EnglishName: "Chinese (Traditional, Taiwan)", Direction: "ltr", Resource: true},
	"zh-HK": {Code: "zh-HK", Macro: "zh", Script: "Hant", Region: "HK", NativeName: "繁體中文（香港）", EnglishName: "Chinese (Traditional, Hong Kong)", Direction: "ltr", Resource: true},
	"zh":    {Code: "zh", Macro: "zh", NativeName: "中文（无地区变体）", EnglishName: "Chinese (macro)", Direction: "ltr", Resource: false},
	"en-US": {Code: "en-US", Macro: "en", Region: "US", NativeName: "English (United States)", EnglishName: "English (United States)", Direction: "ltr", Resource: true},
	"en-GB": {Code: "en-GB", Macro: "en", Region: "GB", NativeName: "English (United Kingdom)", EnglishName: "English (United Kingdom)", Direction: "ltr", Resource: true},
	"en":    {Code: "en", Macro: "en", NativeName: "English (generic)", EnglishName: "English (generic)", Direction: "ltr", Resource: false},
	"ja-JP": {Code: "ja-JP", Macro: "ja", Region: "JP", NativeName: "日本語（日本）", EnglishName: "Japanese (Japan)", Direction: "ltr", Resource: true},
	"ja":    {Code: "ja", Macro: "ja", NativeName: "日本語", EnglishName: "Japanese (macro)", Direction: "ltr", Resource: false},
	"ko-KR": {Code: "ko-KR", Macro: "ko", Region: "KR", NativeName: "한국어（대한민국）", EnglishName: "Korean (Korea)", Direction: "ltr", Resource: false},
	"ko":    {Code: "ko", Macro: "ko", NativeName: "한국어", EnglishName: "Korean (macro)", Direction: "ltr", Resource: false},
	"fr-FR": {Code: "fr-FR", Macro: "fr", Region: "FR", NativeName: "Français (France)", EnglishName: "French (France)", Direction: "ltr", Resource: false},
	"de-DE": {Code: "de-DE", Macro: "de", Region: "DE", NativeName: "Deutsch (Deutschland)", EnglishName: "German (Germany)", Direction: "ltr", Resource: false},
	"es-ES": {Code: "es-ES", Macro: "es", Region: "ES", NativeName: "Español (España)", EnglishName: "Spanish (Spain)", Direction: "ltr", Resource: false},
	"ar-SA": {Code: "ar-SA", Macro: "ar", Region: "SA", NativeName: "العربية (السعودية)", EnglishName: "Arabic (Saudi Arabia)", Direction: "rtl", Resource: false},
}

// LegacyAliases maps old / non-canonical spellings to canonical codes.
// Keys are matched after light normalization (trim, underscore/hyphen, case).
var LegacyAliases = map[string]string{
	"zh_cn": "zh-CN", "zh-hans": "zh-CN", "zh-hans-cn": "zh-CN", "zh-cn-hans": "zh-CN",
	"zh_cn_hans": "zh-CN", "cn": "zh-CN", "zhcn": "zh-CN",
	"zh_tw": "zh-TW", "zh-hant": "zh-TW", "zh-hant-tw": "zh-TW", "zh-tw-hant": "zh-TW",
	"zh_tw_hant": "zh-TW", "tw": "zh-TW", "zhtw": "zh-TW",
	"zh_hk": "zh-HK", "zh-hant-hk": "zh-HK", "zh-hk-hant": "zh-HK", "hk": "zh-HK", "zhhk": "zh-HK",
	"en_us": "en-US", "en-us-posix": "en-US", "en_us_posix": "en-US", "us": "en-US", "enus": "en-US",
	"en_gb": "en-GB", "en_uk": "en-GB", "uk": "en-GB", "engb": "en-GB",
	"ja_jp": "ja-JP", "jajp": "ja-JP", "jp": "ja-JP",
	"ko_kr": "ko-KR", "korkr": "ko-KR", "kr": "ko-KR",
	"fr_fr": "fr-FR", "frfr": "fr-FR",
	"de_de": "de-DE", "dede": "de-DE",
	"es_es": "es-ES", "eses": "es-ES",
	"ar_sa": "ar-SA", "arsa": "ar-SA",
}

// NormalizeResult is the outcome of parsing one raw language code.
type NormalizeResult struct {
	Raw       string    `json:"raw"`
	Canonical string    `json:"canonical"`
	Macro     string    `json:"macro"`
	Region    string    `json:"region,omitempty"`
	Script    string    `json:"script,omitempty"`
	Valid     bool      `json:"valid"`
	AliasUsed bool      `json:"alias_used"`
	Reasons   []string  `json:"reasons,omitempty"`
	Language  *Language `json:"language,omitempty"`
}

func lightKey(raw string) string {
	k := strings.TrimSpace(raw)
	k = strings.ReplaceAll(k, "_", "-")
	k = strings.ReplaceAll(k, " ", "")
	return strings.ToLower(k)
}

// normalizedAliases keys every legacy alias with the same light normalization
// used for raw input, so "zh_cn" and "zh-CN" resolve identically.
var normalizedAliases = func() map[string]string {
	m := make(map[string]string, len(LegacyAliases))
	for key, target := range LegacyAliases {
		m[lightKey(key)] = target
	}
	return m
}()

// Normalize validates and canonicalizes a raw code. Aliases and common
// case/separator variants are accepted; genuinely unknown or malformed codes
// return Valid=false with human-readable reasons.
func Normalize(raw string) NormalizeResult {
	res := NormalizeResult{Raw: raw}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		res.Reasons = append(res.Reasons, "语言代码为空")
		return res
	}

	// Exact canonical code: no alias processing.
	if lang, ok := Registry[trimmed]; ok {
		res.Canonical = trimmed
		res.Macro = lang.Macro
		res.Region = lang.Region
		res.Script = lang.Script
		res.Valid = true
		l := lang
		res.Language = &l
		return res
	}

	key := lightKey(trimmed)
	if target, ok := normalizedAliases[key]; ok {
		if lang, exists := Registry[target]; exists {
			res.AliasUsed = true
			res.Canonical = target
			res.Macro = lang.Macro
			res.Region = lang.Region
			res.Script = lang.Script
			res.Valid = true
			l := lang
			res.Language = &l
			return res
		}
	}

	parts := strings.Split(key, "-")
	for _, p := range parts {
		if p == "" {
			res.Reasons = append(res.Reasons, "代码包含空的子标签（连续或首尾分隔符）")
			return res
		}
	}
	langTag := parts[0]
	if len(langTag) < 2 || len(langTag) > 3 || !isLetters(langTag) {
		res.Reasons = append(res.Reasons, "主语言子标签不是 2-3 位字母")
		return res
	}

	canonical := strings.ToLower(parts[0])
	region := ""
	script := ""
	for _, sub := range parts[1:] {
		switch {
		case len(sub) == 4 && isLetters(sub):
			script = strings.ToUpper(sub[:1]) + strings.ToLower(sub[1:])
		case len(sub) == 2 && isLetters(sub):
			region = strings.ToUpper(sub)
		case len(sub) == 3 && isDigits(sub):
			region = sub
		default:
			res.Reasons = append(res.Reasons, "无法识别的地区/文字子标签: "+sub)
			return res
		}
	}

	if region != "" {
		canonical += "-" + region
	}
	if lang, ok := Registry[canonical]; ok {
		res.Canonical = canonical
		res.Macro = lang.Macro
		res.Region = lang.Region
		res.Script = lang.Script
		res.Valid = true
		l := lang
		res.Language = &l
		return res
	}

	if lang, ok := Registry[strings.ToLower(parts[0])]; ok && region == "" && script == "" {
		res.Canonical = lang.Code
		res.Macro = lang.Macro
		res.Valid = true
		l := lang
		res.Language = &l
		return res
	}

	if region != "" {
		res.Reasons = append(res.Reasons, "注册表里没有该地区变体: "+canonical)
	} else {
		res.Reasons = append(res.Reasons, "不支持的语言代码: "+trimmed)
	}
	return res
}

// SameMacro reports whether two canonical codes share the same language
// (e.g. zh-CN and zh-TW) — the precondition for a regional-variant conflict.
func SameMacro(a, b string) bool {
	ra, rb := Normalize(a), Normalize(b)
	return ra.Valid && rb.Valid && ra.Macro != "" && ra.Macro == rb.Macro
}

// IsRegionalVariantConflict reports whether distinct valid codes disagree
// only on region/script within one macro language.
func IsRegionalVariantConflict(codes []string) (string, bool) {
	macro := ""
	for _, code := range codes {
		r := Normalize(code)
		if !r.Valid {
			return "", false
		}
		if macro == "" {
			macro = r.Macro
		} else if r.Macro != macro {
			return macro, false
		}
	}
	return macro, len(unique(codes)) > 1
}

// DisplayName returns the native display name for a canonical code.
func DisplayName(code string) string {
	if lang, ok := Registry[code]; ok {
		return lang.NativeName
	}
	return code
}

// Direction returns the text direction for a canonical code.
func Direction(code string) string {
	if lang, ok := Registry[code]; ok {
		return lang.Direction
	}
	return "ltr"
}

// SupportedCodes returns all canonical codes that have full resources.
func SupportedCodes() []string {
	out := make([]string, 0, len(Registry))
	for code, lang := range Registry {
		if lang.Resource {
			out = append(out, code)
		}
	}
	return out
}

func isLetters(s string) bool {
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
			return false
		}
	}
	return true
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func unique(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, v := range in {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// CanonicalOrEmpty is a convenience for tests and handlers.
func CanonicalOrEmpty(raw string) string {
	r := Normalize(raw)
	if r.Valid {
		return r.Canonical
	}
	return ""
}
