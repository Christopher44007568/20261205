package search

import (
	"fmt"
	"sort"
	"strings"
)

const (
	accentPoints    = 18
	casePoints      = 14
	wordOrderPoints = 11
	prefixPoints    = 9
	aliasPoints     = 7
)

type Engine struct {
	records  []Record
	revision int
}

func NewEngine(records []Record, revision int) *Engine {
	return &Engine{records: cloneRecords(records), revision: revision}
}

func (e *Engine) Snapshot() ([]Record, int) {
	return cloneRecords(e.records), e.revision
}

func (e *Engine) SetRecords(records []Record, revision int) {
	e.records = cloneRecords(records)
	e.revision = revision
}

func (e *Engine) Search(query, locale string, filters Filters) SearchResponse {
	results, normalizedQuery := e.searchResults(query, locale, filters)
	for index := range results {
		results[index].Rank = index + 1
	}
	response := SearchResponse{
		Query:           query,
		Locale:          locale,
		Filters:         filters,
		Total:           len(results),
		Results:         results,
		Priority:        append([]FactorSpec(nil), FactorSpecs...),
		FactorImpact:    make(map[string]Impact, len(FactorSpecs)),
		RecordsRevision: e.revision,
		NormalizedQuery: normalizedQuery,
	}
	for _, spec := range FactorSpecs {
		withCount := len(results)
		if filters.Enabled(spec.Key) {
			withCount = len(results)
		} else {
			withResults, _ := e.searchResults(query, locale, filters.With(spec.Key, true))
			withCount = len(withResults)
		}
		withoutResults, _ := e.searchResults(query, locale, filters.With(spec.Key, false))
		withoutCount := len(withoutResults)
		response.FactorImpact[string(spec.Key)] = Impact{
			Current: len(results),
			With:    withCount,
			Without: withoutCount,
			Delta:   withoutCount - withCount,
		}
	}
	return response
}

func (e *Engine) searchResults(query, locale string, filters Filters) ([]Result, string) {
	trimmed := strings.TrimSpace(query)
	queryNormalized := normalize(trimmed, filters)
	if trimmed == "" {
		return []Result{}, queryNormalized
	}
	queryTokens := tokenize(queryNormalized)
	if len(queryTokens) == 0 {
		return []Result{}, queryNormalized
	}
	results := make([]Result, 0, len(e.records))
	for _, record := range e.records {
		content, ok := contentForLocale(record, locale)
		if !ok {
			continue
		}
		result, matched := matchRecord(record, content, trimmed, queryNormalized, queryTokens, locale, filters)
		if matched {
			results = append(results, result)
		}
	}
	sort.SliceStable(results, func(i, j int) bool {
		if results[i].Score != results[j].Score {
			return results[i].Score > results[j].Score
		}
		if results[i].ID != results[j].ID {
			return results[i].ID < results[j].ID
		}
		return results[i].MatchedField < results[j].MatchedField
	})
	return results, queryNormalized
}

func contentForLocale(record Record, locale string) (LocalizedContent, bool) {
	if content, ok := record.Localized[locale]; ok {
		return content, true
	}
	if content, ok := record.Localized["en-US"]; ok {
		return content, true
	}
	locales := make([]string, 0, len(record.Localized))
	for candidate := range record.Localized {
		locales = append(locales, candidate)
	}
	sort.Strings(locales)
	if len(locales) == 0 {
		return LocalizedContent{}, false
	}
	return record.Localized[locales[0]], true
}

func matchRecord(
	record Record,
	content LocalizedContent,
	query string,
	queryNormalized string,
	queryTokens []string,
	locale string,
	filters Filters,
) (Result, bool) {
	var best *Result
	for _, field := range candidatesFor(content, filters) {
		targetNormalized := normalize(field.Value, filters)
		targetTokens := tokenize(targetNormalized)
		for _, mode := range []string{"contiguous", "wordOrder", "prefix"} {
			if !matchMode(mode, queryTokens, targetTokens, filters) {
				continue
			}
			contributions := contributionsFor(field, mode, query, field.Value, queryTokens, targetTokens, filters)
			activeCount := 0
			for _, contribution := range contributions {
				if contribution.Active {
					activeCount++
				}
			}
			score := matchScore(field, mode, activeCount, len(queryTokens))
			if best != nil && score < best.Score {
				continue
			}
			candidate := buildResult(record, field, mode, score, query, queryNormalized, targetNormalized, contributions, locale)
			if best == nil || candidate.Score > best.Score ||
				(candidate.Score == best.Score && field.Kind < best.MatchedField) {
				best = &candidate
			}
		}
	}
	if best == nil {
		return Result{}, false
	}
	return *best, true
}

func contributionsFor(
	field fieldCandidate,
	mode string,
	query string,
	rawTarget string,
	queryTokens []string,
	targetTokens []string,
	filters Filters,
) []Contribution {
	accentActive := filters.Accent && !matchesWithout(field, mode, query, queryTokens, targetTokens, filters, FactorAccent)
	caseActive := filters.Case && !matchesWithout(field, mode, query, queryTokens, targetTokens, filters, FactorCase)
	wordOrderActive := mode == "wordOrder" && filters.WordOrder
	prefixActive := mode == "prefix" && filters.Prefix
	aliasActive := field.Kind == "alias" && filters.Alias
	return []Contribution{
		{
			Key: FactorAccent, Label: "重音折叠", Priority: 1, Active: accentActive,
			Points: pointsFor(accentActive, accentPoints),
			Detail: accentDetail(accentActive, queryNormalizedForEvidence(query, filters), rawTarget),
		},
		{
			Key: FactorCase, Label: "大小写", Priority: 2, Active: caseActive,
			Points: pointsFor(caseActive, casePoints),
			Detail: caseDetail(caseActive, query, rawTarget),
		},
		{
			Key: FactorWordOrder, Label: "词序", Priority: 3, Active: wordOrderActive,
			Points: pointsFor(wordOrderActive, wordOrderPoints),
			Detail: wordOrderDetail(wordOrderActive, queryTokens, rawTarget, filters),
		},
		{
			Key: FactorPrefix, Label: "前缀", Priority: 4, Active: prefixActive,
			Points: pointsFor(prefixActive, prefixPoints),
			Detail: prefixDetail(prefixActive, queryTokens, rawTarget, filters),
		},
		{
			Key: FactorAlias, Label: "别名", Priority: 5, Active: aliasActive,
			Points: pointsFor(aliasActive, aliasPoints),
			Detail: aliasDetail(aliasActive, rawTarget),
		},
	}
}

func matchesWithout(
	field fieldCandidate,
	mode string,
	query string,
	queryTokens []string,
	rawTargetTokens []string,
	filters Filters,
	key FactorKey,
) bool {
	alternateFilters := filters.With(key, false)
	queryTokens = tokenize(normalize(query, alternateFilters))
	targetTokensForMode := tokenize(normalize(field.Value, alternateFilters))
	return matchMode(mode, queryTokens, targetTokensForMode, alternateFilters)
}

func buildResult(
	record Record,
	field fieldCandidate,
	mode string,
	score int,
	query string,
	queryNormalized string,
	targetNormalized string,
	contributions []Contribution,
	locale string,
) Result {
	active := ActiveFactors(contributions)
	var primary *FactorSpec
	secondary := make([]FactorSpec, 0, len(active))
	if len(active) > 0 {
		first := active[0]
		primary = &first
		secondary = append(secondary, active[1:]...)
	}
	summary := "字面直接命中"
	if primary != nil {
		summary = fmt.Sprintf("主因：%s P%d", primary.Label, primary.Priority)
		if len(secondary) > 0 {
			labels := make([]string, 0, len(secondary))
			for _, factor := range secondary {
				labels = append(labels, fmt.Sprintf("%s P%d", factor.Label, factor.Priority))
			}
			summary += "；同时：" + strings.Join(labels, "、")
		}
	}
	content, _ := contentForLocale(record, locale)
	return Result{
		ID:            record.ID,
		StableKey:     record.ID,
		Title:         content.Title,
		Subtitle:      content.Subtitle,
		Category:      content.Category,
		Kind:          record.Kind,
		Emoji:         record.Emoji,
		Revision:      record.Revision,
		MatchedField:  field.Kind,
		MatchedValue:  field.Value,
		MatchMode:     mode,
		Score:         score,
		PrimaryFactor: primary,
		Secondary:     secondary,
		Factors:       contributions,
		Summary:       summary,
		Trace: NormalizationTrace{
			QueryOriginal:  query,
			QueryFolded:    queryNormalized,
			TargetOriginal: field.Value,
			TargetFolded:   targetNormalized,
		},
	}
}

func pointsFor(active bool, points int) int {
	if active {
		return points
	}
	return 0
}

func queryNormalizedForEvidence(query string, filters Filters) string {
	return normalize(strings.TrimSpace(query), filters)
}

func accentDetail(active bool, foldedQuery, rawTarget string) string {
	if !active {
		return "未贡献：无需去除变音符号"
	}
	return fmt.Sprintf("“%s” 去重音后可与 “%s” 比较", foldedQuery, foldAccents(rawTarget))
}

func caseDetail(active bool, query, rawTarget string) string {
	if !active {
		return "未贡献：大小写一致或不构成差异"
	}
	return fmt.Sprintf("忽略大小写后 “%s” 与 “%s” 对齐", query, rawTarget)
}

func wordOrderDetail(active bool, queryTokens []string, rawTarget string, filters Filters) string {
	if !active {
		return "未贡献：词项按原顺序出现"
	}
	targetTokens := tokenize(normalize(rawTarget, filters))
	return fmt.Sprintf("词项 “%s” 全部存在，但顺序不同于 “%s”", strings.Join(queryTokens, " "), strings.Join(targetTokens, " "))
}

func prefixDetail(active bool, queryTokens []string, rawTarget string, filters Filters) string {
	if !active {
		return "未贡献：查询未使用部分词前缀"
	}
	targetTokens := tokenize(normalize(rawTarget, filters))
	return fmt.Sprintf("“%s” 是目标词 “%s” 的前缀", strings.Join(queryTokens, " "), strings.Join(targetTokens, " "))
}

func aliasDetail(active bool, rawTarget string) string {
	if !active {
		return "未贡献：命中标题或其他字段"
	}
	return fmt.Sprintf("通过维护的别名 “%s” 命中", rawTarget)
}
