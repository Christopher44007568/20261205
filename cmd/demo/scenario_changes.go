package main

import (
	"readingreturn/rrm"
)

func updateChapter(mgr *rrm.Manager, add func(string, any)) {
	// 新版 ch1：p2 被删除，术语引文“重映射”随新段落 p5 移动；
	// p3 被删除且“关键词”彻底消失，搜索返回点需要回退到最近标题 h1。
	newCh1 := rrm.Chapter{
		ID: "ch1", Title: "第一章 阅读的起点（修订版）", Order: 1, Version: 2,
		Blocks: []rrm.Block{
			{ID: "h1", Heading: true, Text: "第一章 阅读的起点（修订版）"},
			{ID: "p1", Text: "本章介绍阅读进度的记录方式，并在句末给出脚注[1]。"},
			{ID: "p5", Text: "编辑调整后的段落，术语“重映射”被保留下来。"},
			{ID: "h2", Heading: true, Text: "1.1 进度与返回点"},
			{ID: "p4", Text: "小节之后的段落用于验证最近标题回退。"},
		},
	}
	updated, affected, err := mgr.UpdateChapterContent(newCh1)
	must(err)

	summaries := make([]map[string]any, 0, len(affected))
	for _, p := range affected {
		summaries = append(summaries, map[string]any{
			"id": p.ID, "source": p.Source, "status": p.Status,
			"block": p.Current.Anchor.BlockID, "kind": p.Current.Anchor.Kind,
			"reason": p.Reason,
		})
	}
	add("章节内容变化后重新映射返回点与进度", map[string]any{
		"chapter":        updated.ID,
		"newVersion":     updated.Version,
		"affectedPoints": summaries,
		"rule":           "原块保留则精确定位；选区引文移动则重定位；无法定位则回退最近章节标题",
	})
}

func deleteChapter(mgr *rrm.Manager, add func(string, any)) {
	// ch2 整体删除，落在 ch2 上的点应回退到最近章节 ch3 的标题。
	ch2Point, err := mgr.CreateReturnPoint(rrm.CreatePointInput{
		BookID: "book-demo", Source: rrm.SourceFootnote, Ref: "footnote-9",
		Chapter: "ch2",
		Anchor:  rrm.TextAnchor{Kind: rrm.AnchorParagraph, BlockID: "p2", ScrollFraction: 0.4},
	})
	must(err)

	affected, err := mgr.DeleteChapter("ch2")
	must(err)
	fallback := map[string]any{}
	for _, p := range affected {
		fallback[p.ID] = map[string]any{
			"status": p.Status, "chapter": p.Current.ChapterID,
			"block": p.Current.Anchor.BlockID, "reason": p.Reason,
		}
	}
	add("章节整体删除：返回点落到最近章节标题并说明原因", map[string]any{
		"deleted":  "ch2",
		"pointId":  ch2Point.ID,
		"fallback": fallback,
		"rule":     "按章节 order 选择最近存活章节，锚点改为该章首个标题，滚动位置归零",
	})
}
