package search

type fieldCandidate struct {
	Kind   string
	Value  string
	Index  int
	Weight int
}

func candidatesFor(content LocalizedContent, filters Filters) []fieldCandidate {
	candidates := []fieldCandidate{
		{Kind: "title", Value: content.Title, Index: -1, Weight: 130},
		{Kind: "subtitle", Value: content.Subtitle, Index: -1, Weight: 48},
		{Kind: "category", Value: content.Category, Index: -1, Weight: 42},
	}
	for index, tag := range content.Tags {
		candidates = append(candidates, fieldCandidate{Kind: "tag", Value: tag, Index: index, Weight: 24})
	}
	if filters.Alias {
		for index, alias := range content.Aliases {
			candidates = append(candidates, fieldCandidate{Kind: "alias", Value: alias, Index: index, Weight: 76})
		}
	}
	return candidates
}

func contiguousMatches(query, target []string) bool {
	if len(query) == 0 || len(query) > len(target) {
		return false
	}
	if len(query) == 1 {
		for _, token := range target {
			if token == query[0] {
				return true
			}
		}
		return false
	}
	for start := 0; start <= len(target)-len(query); start++ {
		matches := true
		for offset := range query {
			if target[start+offset] != query[offset] {
				matches = false
				break
			}
		}
		if matches {
			return true
		}
	}
	return false
}

func prefixMatches(query, target []string) bool {
	if len(query) == 0 || len(query) > len(target) {
		return false
	}
	for start := 0; start <= len(target)-len(query); start++ {
		matches := true
		hasPartial := false
		for offset := range query {
			left := query[offset]
			right := target[start+offset]
			if left == right {
				continue
			}
			if !startsWith(right, left) {
				matches = false
				break
			}
			hasPartial = true
		}
		if matches && hasPartial {
			return true
		}
	}
	return false
}

func startsWith(value, prefix string) bool {
	if len(prefix) == 0 || len(prefix) >= len(value) {
		return false
	}
	for index := 0; index < len(prefix); index++ {
		if value[index] != prefix[index] {
			return false
		}
	}
	return true
}

func wordOrderMatches(query, target []string) bool {
	if len(query) == 0 || len(query) > len(target) || contiguousMatches(query, target) {
		return false
	}
	positions := make(map[string][]int, len(target))
	for index, token := range target {
		positions[token] = append(positions[token], index)
	}
	order := make([]int, 0, len(query))
	for _, token := range query {
		candidates := positions[token]
		if len(candidates) == 0 {
			return false
		}
		order = append(order, candidates[0])
		positions[token] = candidates[1:]
	}
	for index := 1; index < len(order); index++ {
		if order[index] < order[index-1] {
			return true
		}
	}
	return false
}

func matchMode(mode string, query, target []string, filters Filters) bool {
	switch mode {
	case "contiguous":
		return contiguousMatches(query, target)
	case "wordOrder":
		return filters.WordOrder && wordOrderMatches(query, target)
	case "prefix":
		return filters.Prefix && prefixMatches(query, target)
	default:
		return false
	}
}

func matchScore(field fieldCandidate, mode string, contributionCount int, queryTokenCount int) int {
	score := field.Weight
	switch mode {
	case "contiguous":
		score += 72
	case "wordOrder":
		score += 44
	case "prefix":
		score += 30
	}
	score += contributionCount * 5
	score += queryTokenCount * 4
	if field.Kind == "alias" {
		score -= 6
	}
	return score
}
