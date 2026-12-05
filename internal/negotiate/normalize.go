package negotiate

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// NormalizedEntry is one preference after the hardened normalization
// introduced by the weight-normalize change (branch B).
type NormalizedEntry struct {
	Pref
	QIssue     string   `json:"qIssue"` // missing | invalid | clamped | rounded | zero
	Excluded   bool     `json:"excluded"`
	MergedFrom []string `json:"mergedFrom"`
}

// Normalization is the result of NormalizePreferences.
type Normalization struct {
	Entries []NormalizedEntry `json:"entries"`
	Report  Report            `json:"report"`
}

// NormalizePreferences is the hardened preference-list normalization:
// invalid weights are safely defaulted/clamped with a recorded action,
// over-precise weights are rounded to the HTTP q precision, q=0 entries are
// marked unacceptable, and duplicate canonical tags are merged by keeping
// the highest weight while preserving provenance. The returned entries are
// sorted by descending weight with stable original order for ties.
func NormalizePreferences(text string) Normalization {
	norm := Normalization{
		Entries: make([]NormalizedEntry, 0),
		Report: Report{
			WeightFixes: make([]WeightFix, 0),
			Duplicates:  make([]DuplicateMerge, 0),
			Notes:       make([]string, 0),
		},
	}

	rawEntries := SplitEntries(text)
	norm.Report.InputEntries = len(rawEntries)

	position := make(map[string]int)
	dupRecords := make(map[string]*DuplicateMerge)
	dupOrder := make([]string, 0)

	for idx, raw := range rawEntries {
		tagText, weightRaw, hasWeight := SplitTagWeight(raw)
		tag := ParseTag(tagText)
		key := tag.String()
		if key == "" {
			norm.Report.Notes = append(norm.Report.Notes,
				fmt.Sprintf("第 %d 条偏好无法识别语言标记，已忽略：%q", idx+1, raw))
			continue
		}

		q := 1.0
		issue := ""
		if !hasWeight {
			issue = "missing"
		} else if value, err := strconv.ParseFloat(strings.TrimSpace(weightRaw), 64); err != nil {
			q = 1.0
			issue = "invalid"
			norm.Report.WeightFixes = append(norm.Report.WeightFixes, WeightFix{
				Raw: raw, Original: weightRaw, Q: q, Action: "defaulted",
				Detail: fmt.Sprintf("权重 %q 不是合法数字，安全回退为 q=1.0", weightRaw),
			})
		} else {
			q = value
			if q < 0 || q > 1 {
				clamped := math.Max(0, math.Min(1, q))
				issue = "clamped"
				norm.Report.WeightFixes = append(norm.Report.WeightFixes, WeightFix{
					Raw: raw, Original: weightRaw, Q: clamped, Action: "clamped",
					Detail: fmt.Sprintf("权重 %s 超出 [0,1]，已钳制为 %.3f", weightRaw, clamped),
				})
				q = clamped
			}
			if decimals := decimalDigits(weightRaw); decimals > 3 {
				rounded := math.Round(q*1000) / 1000
				issue = "rounded"
				norm.Report.WeightFixes = append(norm.Report.WeightFixes, WeightFix{
					Raw: raw, Original: weightRaw, Q: rounded, Action: "rounded",
					Detail: fmt.Sprintf("权重小数位超过 3 位，按 q 精度四舍五入为 %.3f", rounded),
				})
				q = rounded
			}
			if q == 0 {
				issue = "zero"
				norm.Report.WeightFixes = append(norm.Report.WeightFixes, WeightFix{
					Raw: raw, Original: weightRaw, Q: 0, Action: "excluded",
					Detail: "q=0 表示该语言不可接受，协商时跳过",
				})
			}
		}

		entry := NormalizedEntry{
			Pref:       Pref{Raw: raw, Tag: tag, Weight: q, Order: idx},
			QIssue:     issue,
			Excluded:   q == 0,
			MergedFrom: []string{raw},
		}

		if pos, exists := position[key]; exists {
			kept := &norm.Entries[pos]
			merge, known := dupRecords[key]
			if !known {
				merge = &DuplicateMerge{Tag: key, KeptQ: kept.Weight, Count: 1, Dropped: []string{}, Strategy: "max_q"}
				dupRecords[key] = merge
				dupOrder = append(dupOrder, key)
			}
			merge.Count++
			kept.MergedFrom = append(kept.MergedFrom, raw)
			if q > kept.Weight {
				merge.KeptQ = q
				merge.Dropped = append(merge.Dropped, kept.Pref.Raw)
				// The higher-weight occurrence becomes the representative.
				kept.Pref.Weight = q
				kept.Pref.Raw = raw
				kept.QIssue = issue
				kept.Excluded = q == 0
			} else {
				merge.Dropped = append(merge.Dropped, raw)
			}
			continue
		}

		position[key] = len(norm.Entries)
		norm.Entries = append(norm.Entries, entry)
	}

	sort.SliceStable(norm.Entries, func(i, j int) bool {
		return norm.Entries[i].Weight > norm.Entries[j].Weight
	})
	for _, key := range dupOrder {
		norm.Report.Duplicates = append(norm.Report.Duplicates, *dupRecords[key])
	}
	norm.Report.EffectiveEntries = len(norm.Entries)
	if len(norm.Report.WeightFixes) == 0 && len(norm.Report.Duplicates) == 0 {
		norm.Report.Notes = append(norm.Report.Notes, "偏好列表无需规范化：权重合法且无重复语言")
	}
	return norm
}

func decimalDigits(s string) int {
	dot := strings.IndexByte(s, '.')
	if dot < 0 {
		return 0
	}
	digits := 0
	for _, r := range s[dot+1:] {
		if r >= '0' && r <= '9' {
			digits++
		}
	}
	return digits
}
