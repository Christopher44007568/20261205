package negotiate

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var (
	reSemicolonQ  = regexp.MustCompile(`(?i)^(.*?)[;]\s*q\s*=\s*(\S+?)\s*$`)
	reKeywordQ    = regexp.MustCompile(`(?i)^(.*?)\s+q\s*[=:]\s*(\S+?)\s*$`)
	reSepWeight   = regexp.MustCompile(`^(.*?)\s*[=:]\s*([0-9]+(?:\.[0-9]+)?)\s*$`)
	reTrailWeight = regexp.MustCompile(`^(.*?)\s+([0-9]+(?:\.[0-9]+)?)\s*$`)
)

// SplitTagWeight extracts the tag text and an optional raw weight from one
// preference entry. It accepts:
//
//	zh-CN;q=0.9   zh-CN; q=0.9
//	zh-CN q=0.9   zh-CN:0.9      zh-CN=0.9      zh-CN 0.9
//	zh-CN         (weight absent -> caller default)
func SplitTagWeight(entry string) (tagText string, weightRaw string, hasWeight bool) {
	entry = strings.TrimSpace(entry)
	if m := reSemicolonQ.FindStringSubmatch(entry); m != nil {
		return strings.TrimSpace(m[1]), strings.TrimSpace(m[2]), true
	}
	if m := reKeywordQ.FindStringSubmatch(entry); m != nil {
		return strings.TrimSpace(m[1]), strings.TrimSpace(m[2]), true
	}
	if m := reSepWeight.FindStringSubmatch(entry); m != nil {
		return strings.TrimSpace(m[1]), strings.TrimSpace(m[2]), true
	}
	if m := reTrailWeight.FindStringSubmatch(entry); m != nil {
		return strings.TrimSpace(m[1]), strings.TrimSpace(m[2]), true
	}
	return entry, "", false
}

// ParseLegacy is the baseline v1 preference parser.
//
// Baseline behaviour (kept as the historical "old version" profile):
//   - missing weight defaults to q=1;
//   - an unparseable weight silently becomes q=1;
//   - out-of-range weights are NOT clamped and influence ordering as-is;
//   - duplicate canonical tags keep the FIRST occurrence.
func ParseLegacy(text string) []Pref {
	prefs := make([]Pref, 0)
	seen := make(map[string]bool)
	order := 0
	for _, entry := range SplitEntries(text) {
		tagText, weightRaw, hasWeight := SplitTagWeight(entry)
		tag := ParseTag(tagText)
		key := tag.String()
		if key == "" || seen[strings.ToLower(key)] {
			continue
		}
		seen[strings.ToLower(key)] = true
		weight := 1.0
		if hasWeight {
			if value, err := strconv.ParseFloat(weightRaw, 64); err == nil {
				weight = value
			}
		}
		prefs = append(prefs, Pref{Raw: entry, Tag: tag, Weight: weight, Order: order})
		order++
	}
	sort.SliceStable(prefs, func(i, j int) bool {
		return prefs[i].Weight > prefs[j].Weight
	})
	return prefs
}
