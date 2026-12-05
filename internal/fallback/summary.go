package fallback

import "fmt"

type summaryCounts struct {
	covered    int
	primary    int
	fallback   int
	missing    int
	unverified int
}

func buildSummary(text string, candidates []Candidate, counts summaryCounts, missing, unverified []EvidenceGroup) Summary {
	total := len([]rune(text))
	reasons := []string{}
	if counts.missing > 0 {
		reasons = append(reasons, fmt.Sprintf(
			"%d 个字符出现位置在全部可读候选的 cmap 中均无有效字形映射，归为实测缺字", counts.missing))
	}
	if counts.unverified > 0 {
		reasons = append(reasons, fmt.Sprintf(
			"%d 个字符所在候选链包含无法加载或解析的字体，覆盖状态标记为无法确认，不做名称猜测", counts.unverified))
	}
	if counts.fallback > 0 {
		reasons = append(reasons, fmt.Sprintf(
			"%d 个字符不由首选候选承接，而由后续候选字体的 cmap 字形证据承接", counts.fallback))
	}
	if counts.primary == total && total > 0 {
		reasons = append(reasons, "首选候选的 cmap/hmtx 证据覆盖全部字符")
	}
	if names := fontLoadFailureNames(candidates); len(names) > 0 {
		reasons = append(reasons, "保留的字体加载失败条目："+joinChinese(names))
	}
	if len(reasons) == 0 {
		reasons = append(reasons, "未发现缺字、回退或加载异常")
	}

	riskLevel := RiskCovered
	riskLabel := "证据覆盖"
	coverageStatus := "verified-cmap"
	switch {
	case counts.missing > 0:
		riskLevel = RiskMissing
		riskLabel = "存在实测缺字"
		coverageStatus = "verified-missing"
	case counts.unverified > 0:
		riskLevel = RiskUnverified
		riskLabel = "覆盖无法确认"
		coverageStatus = "partially-unverified"
	case counts.fallback > 0:
		riskLevel = RiskFallback
		riskLabel = "需要候选回退"
		coverageStatus = "verified-fallback"
	case len(fontLoadFailureNames(candidates)) > 0:
		riskLevel = RiskLoadWarning
		riskLabel = "候选加载告警"
		coverageStatus = "verified-with-load-warning"
	}

	return Summary{
		TotalRunes:          total,
		CoveredRunes:        counts.covered,
		PrimaryCoveredRunes: counts.primary,
		FallbackRunes:       counts.fallback,
		MissingRunes:        counts.missing,
		UnverifiedRunes:     counts.unverified,
		DistinctMissing:     len(missing),
		DistinctUnverified:  len(unverified),
		RiskLevel:           riskLevel,
		RiskLabel:           riskLabel,
		CoverageStatus:      coverageStatus,
		Reasons:             reasons,
	}
}

func joinChinese(items []string) string {
	out := ""
	for i, item := range items {
		if i > 0 {
			out += "、"
		}
		out += item
	}
	return out
}
