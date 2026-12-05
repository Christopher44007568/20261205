package main

import (
	"readingreturn/rrm"
)

func restoreFlow(mgr *rrm.Manager, add func(string, any)) {
	snap, err := mgr.BuildRestoreBundle("book-demo")
	must(err)

	visible, err := mgr.MarkVisible(snap.ID)
	must(err)

	diffCount := map[string]int{}
	for _, item := range visible.Items {
		diffCount[itemIDLabel(item)] = len(item.Diffs)
	}
	add("恢复提示对用户可见：冻结快照并保留差异来源", map[string]any{
		"snapshotId":   visible.ID,
		"itemCount":    len(visible.Items),
		"unresolved":   visible.UnresolvedIDs,
		"diffCount":    diffCount,
		"visibleAt":    visible.VisibleAt,
		"preservation": "快照冻结后实体变化不改写内容，差异来源与未处理位置持续保留",
	})

	// 恢复第一个点，放弃第二个点。
	first := visible.Items[0]
	second := visible.Items[1]
	restored, err := mgr.RestoreItem(visible.ID, itemIDLabel(first))
	must(err)
	dismissed, err := mgr.DismissItem(visible.ID, itemIDLabel(second))
	must(err)

	add("用户恢复一项并放弃一项", map[string]any{
		"restoredItem":  itemIDLabel(first),
		"dismissedItem": itemIDLabel(second),
		"unresolved":    dismissed.UnresolvedIDs,
		"note":          "放弃的返回点状态变为 dismissed，刷新页面不会重复恢复",
	})

	closed, err := mgr.CloseBundle(restored.ID)
	must(err)
	add("关闭恢复提示，未处理位置仍保留", map[string]any{
		"snapshotId": closed.ID,
		"closed":     closed.Closed,
		"unresolved": closed.UnresolvedIDs,
	})
}

func refreshAfterDismiss(mgr *rrm.Manager, add func(string, any)) {
	before := mgr.ListPoints()
	bundle, err := mgr.BuildRestoreBundle("book-demo")
	must(err)

	shown := []string{}
	for _, item := range bundle.Items {
		shown = append(shown, itemIDLabel(item))
	}
	dismissedIDs := []string{}
	for _, p := range before {
		if p.Status == rrm.StatusDismissed {
			dismissedIDs = append(dismissedIDs, p.ID)
		}
	}
	add("刷新页面：已放弃位置不重复恢复", map[string]any{
		"newSnapshot":     bundle.ID,
		"shownItems":      shown,
		"dismissedPoints": dismissedIDs,
		"rule":            "dismissed/consumed 项与已删除进度不会进入新的恢复提示",
	})
}

func clearInvalid(mgr *rrm.Manager, add func(string, any)) {
	// 按 order 倒序逐章删除，最后一章删除时返回点无章节可回退，变为 invalid。
	for {
		target, order := lastChapter(mgr)
		if target == "" {
			break
		}
		_, _ = mgr.DeleteChapter(target)
		_ = order
	}
	invalidBefore := len(mgr.ListPoints(rrm.StatusInvalid))
	removed := mgr.ClearInvalidPoints()
	add("用户清除失效返回点", map[string]any{
		"invalidBefore": invalidBefore,
		"clearedIds":    removed,
		"remaining":     len(mgr.ListPoints()),
	})
}

func lastChapter(mgr *rrm.Manager) (string, int) {
	id := ""
	maxOrder := -1
	for cid, ch := range mgr.Book().Chapters {
		if ch.Order > maxOrder {
			id, maxOrder = cid, ch.Order
		}
	}
	return id, maxOrder
}

func itemIDLabel(item rrm.RestoreItem) string {
	if item.Point != nil {
		return item.Point.ID
	}
	if item.Prog != nil {
		return "progress:" + item.Prog.ChapterID
	}
	return ""
}
