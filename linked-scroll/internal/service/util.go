package service

import "sort"

func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for key := range set {
		if set[key] {
			out = append(out, key)
		}
	}
	sort.Strings(out)
	return out
}
