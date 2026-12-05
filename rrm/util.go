package rrm

import "sort"

func sortIDs(ids []string) {
	sort.Strings(ids)
}

func sortPointsByID(points []*ReturnPoint) {
	sort.Slice(points, func(i, j int) bool {
		return points[i].ID < points[j].ID
	})
}

func sortChapters(chapters map[string]*Chapter) []*Chapter {
	out := make([]*Chapter, 0, len(chapters))
	for _, ch := range chapters {
		out = append(out, ch)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Order != out[j].Order {
			return out[i].Order < out[j].Order
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// nearestChapter 返回与被删除章节 order 最接近的存活章节；距离相同时优先后一章。
func nearestChapter(remaining []*Chapter, removedOrder int) *Chapter {
	if len(remaining) == 0 {
		return nil
	}
	var best *Chapter
	bestDist := int(^uint(0) >> 1)
	for _, ch := range remaining {
		d := ch.Order - removedOrder
		if d < 0 {
			d = -d
		}
		// 距离相同时优先顺序靠后的章节（阅读方向上的下一章更符合“最近返回点”直觉）。
		if d < bestDist || (d == bestDist && best != nil && ch.Order > best.Order) {
			best, bestDist = ch, d
		}
	}
	return best
}
