package negotiate

// SimpleChain is the baseline v1 fallback chain: exact tag first, then the
// primary language subtag. A script-bearing tag such as zh-Hant-TW jumps
// straight to zh (the intermediate script level is not tried).
func SimpleChain(tag Tag) []Candidate {
	chain := []Candidate{{Tag: tag.String(), Level: "exact", Depth: 0}}
	if tag.Language != "" && (tag.Region != "" || tag.Script != "") {
		chain = append(chain, Candidate{Tag: tag.Language, Level: "primary", Depth: 1})
	}
	return chain
}

// ChainLeveled is the region-variant enhancement (change A): every subtag
// level is tried one at a time, so an unsupported regional variant falls back
// step by step instead of jumping straight to the primary language.
//
//	zh-Hant-TW -> zh-Hant (drop region) -> zh (drop script)
//	zh-TW      -> zh                  (drop region, primary reached)
//	fr-CA      -> fr
func ChainLeveled(tag Tag) []Candidate {
	chain := make([]Candidate, 0, 4)
	seen := make(map[string]bool)
	add := func(candidateTag, level string) {
		if candidateTag == "" || seen[candidateTag] {
			return
		}
		seen[candidateTag] = true
		chain = append(chain, Candidate{
			Tag:   candidateTag,
			Level: level,
			Depth: len(chain),
		})
	}

	add(tag.String(), "exact")
	if tag.Region != "" && tag.Script != "" {
		add(tag.Language+"-"+tag.Script, "region")
	}
	if tag.Region != "" && tag.Script == "" {
		add(tag.Language, "region")
	}
	if tag.Script != "" {
		add(tag.Language, "script")
	}
	add(tag.Language, "primary")
	return chain
}

// AvailableIndex canonicalizes the locally available tags into a lookup map
// plus the deterministic default selection order.
func AvailableIndex(available []string) (map[string]string, []string) {
	index := make(map[string]string, len(available))
	extra := make([]string, 0)
	for _, raw := range available {
		raw = trimSpace(raw)
		if raw == "" {
			continue
		}
		canonical := ParseTag(raw).String()
		if _, exists := index[canonical]; !exists {
			index[canonical] = raw
		}
		if !catalogKnown(canonical) {
			extra = append(extra, canonical)
		}
	}
	return index, extra
}

func catalogKnown(tag string) bool {
	_, ok := CatalogLabels[tag]
	return ok
}

func trimSpace(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\t' || s[0] == '\n' || s[0] == '\r') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\t' || s[len(s)-1] == '\n' || s[len(s)-1] == '\r') {
		s = s[:len(s)-1]
	}
	return s
}

// DefaultSelection picks a deterministic fallback when no preference matches:
// first catalog tag in CatalogOrder that is available, then extra tags.
func DefaultSelection(index map[string]string, extra []string) string {
	for _, tag := range CatalogOrder {
		if _, ok := index[tag]; ok {
			return tag
		}
	}
	if len(extra) > 0 {
		return extra[0]
	}
	if len(index) > 0 {
		for tag := range index {
			return tag
		}
	}
	return ""
}
