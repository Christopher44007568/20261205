package mediaquery

import (
	"strconv"
	"strings"
)

// String renders the group back to canonical CSS media-query text.
func (g *Group) String() string {
	parts := make([]string, 0, len(g.Queries))
	for _, q := range g.Queries {
		parts = append(parts, q.String())
	}
	return strings.Join(parts, ", ")
}

// String renders one query, e.g. "screen and (orientation: landscape)".
func (q Query) String() string {
	var b strings.Builder
	if q.MediaType != "all" || len(q.Features) == 0 {
		b.WriteString(q.MediaType)
		if len(q.Features) > 0 {
			b.WriteString(" and ")
		}
	}
	for i, f := range q.Features {
		if i > 0 {
			b.WriteString(" and ")
		}
		b.WriteString("(" + f.Raw + ")")
	}
	return b.String()
}

// Conflict describes two conditions that cannot match the same environment.
type Conflict struct {
	A Feature `json:"a"`
	B Feature `json:"b"`
	// Reason is a human-readable explanation of the clash.
	Reason string `json:"reason"`
}

// Conflicts returns mutually exclusive conditions inside each query.
// Discrete features carrying different values always conflict; width bounds
// conflict when min-width exceeds max-width.
func (g *Group) Conflicts() []Conflict {
	var out []Conflict
	for _, q := range g.Queries {
		lastByFeature := map[string]Feature{}
		var minW, maxW *Feature
		for _, f := range q.Features {
			if prev, ok := lastByFeature[f.Name]; ok && prev.Value != f.Value {
				out = append(out, Conflict{
					A:      prev,
					B:      f,
					Reason: f.Name + " cannot be both " + prev.Value + " and " + f.Value,
				})
			}
			lastByFeature[f.Name] = f
			switch f.Name {
			case "min-width", "width":
				if f.Op == ">=" || f.Op == ">" || f.Op == ":" {
					cp := f
					minW = &cp
				}
			case "max-width":
				cp := f
				maxW = &cp
			}
		}
		if minW != nil && maxW != nil {
			a, b := pxValue(minW.Value), pxValue(maxW.Value)
			if a > b {
				out = append(out, Conflict{
					A:      *minW,
					B:      *maxW,
					Reason: "min-width " + minW.Value + " exceeds max-width " + maxW.Value,
				})
			}
		}
	}
	return out
}

func pxValue(v string) float64 {
	unit := ""
	for i, r := range v {
		if (r >= '0' && r <= '9') || r == '.' || r == '-' {
			continue
		}
		unit = v[i:]
		break
	}
	numPart := v
	if unit != "" {
		numPart = strings.TrimSuffix(v, unit)
	}
	n, err := strconv.ParseFloat(numPart, 64)
	if err != nil {
		return 0
	}
	switch unit {
	case "rem", "em":
		n *= 16
	case "%", "":
		// % and unitless cannot be compared reliably; keep raw scale.
	}
	return n
}

// Normalize de-duplicates identical conditions within each query and sorts
// features into a stable order, so repeated conditions never produce two
// distinct visual states.
func (g *Group) Normalize() *Group {
	cp := &Group{}
	for _, q := range g.Queries {
		nq := Query{MediaType: q.MediaType}
		seen := map[string]bool{}
		for _, f := range q.Features {
			if seen[f.Raw] {
				continue
			}
			seen[f.Raw] = true
			nq.Features = append(nq.Features, f)
		}
		sortFeatures(nq.Features)
		cp.Queries = append(cp.Queries, nq)
	}
	return cp
}

func sortFeatures(features []Feature) {
	for i := 1; i < len(features); i++ {
		for j := i; j > 0 && features[j-1].Raw > features[j].Raw; j-- {
			features[j-1], features[j] = features[j], features[j-1]
		}
	}
}
