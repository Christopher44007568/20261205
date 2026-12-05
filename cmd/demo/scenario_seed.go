package main

import (
	"readingreturn/rrm"
)

func seedContent(mgr *rrm.Manager, add func(string, any)) {
	_, err := mgr.UpsertBook("book-demo", "多章节阅读样例书")
	must(err)

	ch1 := rrm.Chapter{
		ID: "ch1", Title: "第一章 阅读的起点", Order: 1, Version: 1,
		Blocks: []rrm.Block{
			{ID: "h1", Heading: true, Text: "第一章 阅读的起点"},
			{ID: "p1", Text: "本章介绍阅读进度的记录方式，并在句末给出脚注[1]。"},
			{ID: "p2", Text: "术语“重映射”出现在这里，点击可查看术语详情。"},
			{ID: "p3", Text: "搜索结果命中的关键词位于这一段的中间位置。"},
			{ID: "h2", Heading: true, Text: "1.1 进度与返回点"},
			{ID: "p4", Text: "小节之后的段落用于验证最近标题回退。"},
		},
	}
	ch2 := rrm.Chapter{
		ID: "ch2", Title: "第二章 内容会变化", Order: 2, Version: 1,
		Blocks: []rrm.Block{
			{ID: "h1", Heading: true, Text: "第二章 内容会变化"},
			{ID: "p1", Text: "第二章的初始段落。"},
			{ID: "p2", Text: "第二章第二段，稍后会被整体删除。"},
		},
	}
	ch3 := rrm.Chapter{
		ID: "ch3", Title: "第三章 最近章节", Order: 3, Version: 1,
		Blocks: []rrm.Block{
			{ID: "h1", Heading: true, Text: "第三章 最近章节"},
			{ID: "p1", Text: "第三章段落，作为章节删除后的回退目标。"},
		},
	}
	for _, ch := range []rrm.Chapter{ch1, ch2, ch3} {
		stored, err := mgr.PutChapter(ch)
		must(err)
		add("写入章节内容", map[string]any{
			"chapterId": stored.ID, "title": stored.Title, "version": stored.Version,
			"blocks": len(stored.Blocks), "headings": stored.Headings,
		})
	}
}

func createReturnPoints(mgr *rrm.Manager, add func(string, any)) {
	footnote, err := mgr.CreateReturnPoint(rrm.CreatePointInput{
		BookID: "book-demo", Source: rrm.SourceFootnote, Ref: "footnote-1",
		Chapter: "ch1",
		Anchor:  rrm.TextAnchor{Kind: rrm.AnchorParagraph, BlockID: "p1", ScrollFraction: 0.18},
	})
	must(err)

	term, err := mgr.CreateReturnPoint(rrm.CreatePointInput{
		BookID: "book-demo", Source: rrm.SourceTerm, Ref: "重映射",
		Chapter: "ch1",
		Anchor: rrm.TextAnchor{
			Kind: rrm.AnchorSelection, BlockID: "p2", Quote: "重映射",
			StartRune: 3, EndRune: 6, ScrollFraction: 0.34,
		},
	})
	must(err)

	search, err := mgr.CreateReturnPoint(rrm.CreatePointInput{
		BookID: "book-demo", Source: rrm.SourceSearch, Ref: "关键词",
		Chapter: "ch1",
		Anchor:  rrm.TextAnchor{Kind: rrm.AnchorParagraph, BlockID: "p3", ScrollFraction: 0.52},
	})
	must(err)

	prog, err := mgr.SaveProgress("book-demo", "ch1", rrm.TextAnchor{
		Kind: rrm.AnchorParagraph, BlockID: "p4", ScrollFraction: 0.71,
	})
	must(err)

	add("记录脚注/术语/搜索返回点与阅读进度", map[string]any{
		"footnote": footnote.ID, "term": term.ID, "search": search.ID,
		"progressChapter": prog.ChapterID,
		"note":            "脚注记录段落，术语记录选区，搜索记录段落，三者均保存滚动位置",
	})
}
