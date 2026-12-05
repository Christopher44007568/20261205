package search

import "sort"

type FactorKey string

const (
	FactorAccent    FactorKey = "accent"
	FactorCase      FactorKey = "case"
	FactorWordOrder FactorKey = "wordOrder"
	FactorPrefix    FactorKey = "prefix"
	FactorAlias     FactorKey = "alias"
)

type FactorSpec struct {
	Key      FactorKey `json:"key"`
	Label    string    `json:"label"`
	Short    string    `json:"short"`
	Priority int       `json:"priority"`
	Hint     string    `json:"hint"`
}

var FactorSpecs = []FactorSpec{
	{Key: FactorAccent, Label: "重音折叠", Short: "重音", Priority: 1, Hint: "忽略 é、ü、ã 等变音符号"},
	{Key: FactorCase, Label: "大小写", Short: "大小写", Priority: 2, Hint: "忽略 A/a、É/é 的字母大小写"},
	{Key: FactorWordOrder, Label: "词序", Short: "词序", Priority: 3, Hint: "允许词项顺序不同"},
	{Key: FactorPrefix, Label: "前缀", Short: "前缀", Priority: 4, Hint: "允许查询词是目标词的前缀"},
	{Key: FactorAlias, Label: "别名", Short: "别名", Priority: 5, Hint: "允许命中对象维护的别名"},
}

func FactorSpecByKey(key FactorKey) (FactorSpec, bool) {
	for _, spec := range FactorSpecs {
		if spec.Key == key {
			return spec, true
		}
	}
	return FactorSpec{}, false
}

type Filters struct {
	Accent    bool `json:"accent"`
	Case      bool `json:"case"`
	WordOrder bool `json:"wordOrder"`
	Prefix    bool `json:"prefix"`
	Alias     bool `json:"alias"`
}

func AllFilters(enabled bool) Filters {
	return Filters{
		Accent:    enabled,
		Case:      enabled,
		WordOrder: enabled,
		Prefix:    enabled,
		Alias:     enabled,
	}
}

func (f Filters) Enabled(key FactorKey) bool {
	switch key {
	case FactorAccent:
		return f.Accent
	case FactorCase:
		return f.Case
	case FactorWordOrder:
		return f.WordOrder
	case FactorPrefix:
		return f.Prefix
	case FactorAlias:
		return f.Alias
	default:
		return false
	}
}

func (f Filters) With(key FactorKey, enabled bool) Filters {
	f.Set(key, enabled)
	return f
}

func (f *Filters) Set(key FactorKey, enabled bool) {
	switch key {
	case FactorAccent:
		f.Accent = enabled
	case FactorCase:
		f.Case = enabled
	case FactorWordOrder:
		f.WordOrder = enabled
	case FactorPrefix:
		f.Prefix = enabled
	case FactorAlias:
		f.Alias = enabled
	}
}

type LocalizedContent struct {
	Title    string   `json:"title"`
	Subtitle string   `json:"subtitle"`
	Category string   `json:"category"`
	Aliases  []string `json:"aliases"`
	Tags     []string `json:"tags"`
}

type Record struct {
	ID        string                      `json:"id"`
	Kind      string                      `json:"kind"`
	Emoji     string                      `json:"emoji"`
	Revision  int                         `json:"revision"`
	Localized map[string]LocalizedContent `json:"localized"`
}

type Contribution struct {
	Key      FactorKey `json:"key"`
	Label    string    `json:"label"`
	Priority int       `json:"priority"`
	Active   bool      `json:"active"`
	Points   int       `json:"points"`
	Detail   string    `json:"detail"`
}

type NormalizationTrace struct {
	QueryOriginal  string `json:"queryOriginal"`
	QueryFolded    string `json:"queryFolded"`
	TargetOriginal string `json:"targetOriginal"`
	TargetFolded   string `json:"targetFolded"`
}

type Result struct {
	ID            string             `json:"id"`
	StableKey     string             `json:"stableKey"`
	Rank          int                `json:"rank"`
	Title         string             `json:"title"`
	Subtitle      string             `json:"subtitle"`
	Category      string             `json:"category"`
	Kind          string             `json:"kind"`
	Emoji         string             `json:"emoji"`
	Revision      int                `json:"revision"`
	MatchedField  string             `json:"matchedField"`
	MatchedValue  string             `json:"matchedValue"`
	MatchMode     string             `json:"matchMode"`
	Score         int                `json:"score"`
	PrimaryFactor *FactorSpec        `json:"primaryFactor,omitempty"`
	Secondary     []FactorSpec       `json:"secondaryFactors"`
	Factors       []Contribution     `json:"factors"`
	Summary       string             `json:"summary"`
	Trace         NormalizationTrace `json:"trace"`
}

type Impact struct {
	Current int `json:"current"`
	With    int `json:"with"`
	Without int `json:"without"`
	Delta   int `json:"delta"`
}

type SearchRequest struct {
	Query         string  `json:"query"`
	Locale        string  `json:"locale"`
	Filters       Filters `json:"filters"`
	SimulateError bool    `json:"simulateError"`
}

type SearchResponse struct {
	Query           string            `json:"query"`
	Locale          string            `json:"locale"`
	Filters         Filters           `json:"filters"`
	Total           int               `json:"total"`
	Results         []Result          `json:"results"`
	Priority        []FactorSpec      `json:"priority"`
	FactorImpact    map[string]Impact `json:"factorImpact"`
	RecordsRevision int               `json:"recordsRevision"`
	NormalizedQuery string            `json:"normalizedQuery"`
}

func ActiveFactors(factors []Contribution) []FactorSpec {
	var active []FactorSpec
	for _, contribution := range factors {
		if contribution.Active {
			active = append(active, FactorSpec{
				Key:      contribution.Key,
				Label:    contribution.Label,
				Priority: contribution.Priority,
			})
		}
	}
	sort.SliceStable(active, func(i, j int) bool {
		return active[i].Priority < active[j].Priority
	})
	return active
}
