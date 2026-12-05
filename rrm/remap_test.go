package rrm

import "testing"

func createThreePoints(t *testing.T, mgr *Manager) (fn, term, search *ReturnPoint) {
	t.Helper()
	var err error
	fn, err = mgr.CreateReturnPoint(CreatePointInput{
		BookID: "book-1", Source: SourceFootnote, Ref: "fn-1",
		Chapter: "ch1", Anchor: TextAnchor{Kind: AnchorParagraph, BlockID: "p1", ScrollFraction: 0.2},
	})
	if err != nil {
		t.Fatalf("footnote: %v", err)
	}
	term, err = mgr.CreateReturnPoint(CreatePointInput{
		BookID: "book-1", Source: SourceTerm, Ref: "关键词",
		Chapter: "ch1",
		Anchor: TextAnchor{
			Kind: AnchorSelection, BlockID: "p2", Quote: "关键词",
			StartRune: 7, EndRune: 10, ScrollFraction: 0.4,
		},
	})
	if err != nil {
		t.Fatalf("term: %v", err)
	}
	search, err = mgr.CreateReturnPoint(CreatePointInput{
		BookID: "book-1", Source: SourceSearch, Ref: "关键词",
		Chapter: "ch1", Anchor: TextAnchor{Kind: AnchorParagraph, BlockID: "p2", ScrollFraction: 0.6},
	})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	return fn, term, search
}

func TestRemapParagraphSurvivesAndSelectionMoves(t *testing.T) {
	mgr, _ := newTestManager(t)
	seedBook(t, mgr)
	fn, term, _ := createThreePoints(t, mgr)

	// 新版：p1 保留；p2 被删，其选区文字“关键词”移动到新段落 p4。
	newChapter := Chapter{
		ID: "ch1", Title: "第一章 起点", Order: 1, Version: 2,
		Blocks: []Block{
			{ID: "h1", Heading: true, Text: "第一章 起点"},
			{ID: "p1", Text: "这是第一段，包含术语与脚注引用。"},
			{ID: "p4", Text: "重新组织后的段落，关键词仍然保留。"},
			{ID: "h2", Heading: true, Text: "1.2 小节标题"},
			{ID: "p3", Text: "第三段位于小节标题之后。"},
		},
	}
	updated, affected, err := mgr.UpdateChapterContent(newChapter)
	if err != nil {
		t.Fatalf("UpdateChapterContent: %v", err)
	}
	if updated.Version != 2 {
		t.Fatalf("version = %d, want 2", updated.Version)
	}
	if len(affected) != 3 {
		t.Fatalf("affected points = %d, want 3", len(affected))
	}

	gotFn, _ := mgr.GetPoint(fn.ID)
	if gotFn.Status != StatusActive || gotFn.Current.Anchor.BlockID != "p1" {
		t.Fatalf("footnote remap = %+v, want active p1", gotFn)
	}

	gotTerm, _ := mgr.GetPoint(term.ID)
	if gotTerm.Status != StatusRemapped || gotTerm.Current.Anchor.BlockID != "p4" {
		t.Fatalf("term remap = %+v, want remapped p4", gotTerm)
	}
	if gotTerm.Current.Anchor.StartRune != 9 || gotTerm.Current.Anchor.EndRune != 12 {
		t.Fatalf("term rune range = [%d,%d], want [9,12]",
			gotTerm.Current.Anchor.StartRune, gotTerm.Current.Anchor.EndRune)
	}
	if len(gotTerm.History) != 1 || gotTerm.History[0].FromBlock != "p2" || gotTerm.History[0].ToBlock != "p4" {
		t.Fatalf("term history = %+v", gotTerm.History)
	}
}

func TestRemapFallsBackToNearestHeading(t *testing.T) {
	mgr, _ := newTestManager(t)
	seedBook(t, mgr)
	_, term, _ := createThreePoints(t, mgr)

	// 选区文字彻底删除，且 p2 原位置在 h2 之前，最近标题应回退到 h1。
	newChapter := Chapter{
		ID: "ch1", Title: "第一章 起点", Order: 1, Version: 2,
		Blocks: []Block{
			{ID: "h1", Heading: true, Text: "第一章 起点"},
			{ID: "p1", Text: "这是第一段，包含术语与脚注引用。"},
			{ID: "p5", Text: "全新的段落，不含旧文字。"},
			{ID: "h2", Heading: true, Text: "1.2 小节标题"},
			{ID: "p3", Text: "第三段位于小节标题之后。"},
		},
	}
	if _, _, err := mgr.UpdateChapterContent(newChapter); err != nil {
		t.Fatalf("UpdateChapterContent: %v", err)
	}
	got, _ := mgr.GetPoint(term.ID)
	if got.Status != StatusFallback {
		t.Fatalf("status = %q, want fallback", got.Status)
	}
	if got.Current.Anchor.Kind != AnchorHeading || got.Current.Anchor.BlockID != "h1" {
		t.Fatalf("fallback anchor = %+v, want heading h1", got.Current.Anchor)
	}
	if got.Reason == "" {
		t.Fatal("fallback reason must be recorded")
	}
}

func TestNearestHeadingUsesPrecedingSectionHeading(t *testing.T) {
	mgr, _ := newTestManager(t)
	seedBook(t, mgr)
	// p3 位于 h2 之后，删除后应回退到 h2 而不是 h1。
	term, err := mgr.CreateReturnPoint(CreatePointInput{
		BookID: "book-1", Source: SourceTerm, Ref: "小节",
		Chapter: "ch1",
		Anchor:  TextAnchor{Kind: AnchorSelection, BlockID: "p3", Quote: "小节标题之后", StartRune: 3, EndRune: 9},
	})
	if err != nil {
		t.Fatalf("term: %v", err)
	}
	newChapter := Chapter{
		ID: "ch1", Title: "第一章 起点", Order: 1, Version: 2,
		Blocks: []Block{
			{ID: "h1", Heading: true, Text: "第一章 起点"},
			{ID: "p1", Text: "这是第一段。"},
			{ID: "h2", Heading: true, Text: "1.2 小节标题"},
			{ID: "p6", Text: "替换后的段落。"},
		},
	}
	if _, _, err := mgr.UpdateChapterContent(newChapter); err != nil {
		t.Fatalf("update: %v", err)
	}
	got, _ := mgr.GetPoint(term.ID)
	if got.Status != StatusFallback || got.Current.Anchor.BlockID != "h2" {
		t.Fatalf("fallback = %+v, want heading h2", got.Current.Anchor)
	}
}

func TestDeleteChapterFallsBackToNearestChapter(t *testing.T) {
	mgr, _ := newTestManager(t)
	seedBook(t, mgr)
	fn, _, _ := createThreePoints(t, mgr)
	if _, err := mgr.SaveProgress("book-1", "ch1",
		TextAnchor{Kind: AnchorParagraph, BlockID: "p1", ScrollFraction: 0.3}); err != nil {
		t.Fatalf("progress: %v", err)
	}

	affected, err := mgr.DeleteChapter("ch1")
	if err != nil {
		t.Fatalf("DeleteChapter: %v", err)
	}
	if len(affected) != 3 {
		t.Fatalf("affected = %d, want 3", len(affected))
	}
	got, _ := mgr.GetPoint(fn.ID)
	if got.Status != StatusFallback || got.Current.ChapterID != "ch2" {
		t.Fatalf("point after chapter delete = %+v", got)
	}
	if got.Current.Anchor.Kind != AnchorHeading || got.Current.Anchor.BlockID != "h1" {
		t.Fatalf("anchor = %+v, want ch2 heading h1", got.Current.Anchor)
	}
	if got.Current.Anchor.ScrollFraction != 0 {
		t.Fatalf("heading scroll should reset to 0, got %v", got.Current.Anchor.ScrollFraction)
	}

	prog, err := mgr.GetProgress("ch2")
	if err != nil {
		t.Fatalf("progress should move to ch2: %v", err)
	}
	if prog.Anchor.Kind != AnchorHeading {
		t.Fatalf("progress anchor = %+v, want heading", prog.Anchor)
	}
}

func TestDeleteOnlyChapterMarksInvalidAndClear(t *testing.T) {
	mgr, _ := newTestManager(t)
	seedBook(t, mgr)
	fn, _, _ := createThreePoints(t, mgr)
	if _, err := mgr.DeleteChapter("ch2"); err != nil {
		t.Fatalf("delete ch2: %v", err)
	}
	affected, err := mgr.DeleteChapter("ch1")
	if err != nil {
		t.Fatalf("delete ch1: %v", err)
	}
	if len(affected) != 3 {
		t.Fatalf("affected = %d, want 3", len(affected))
	}
	got, _ := mgr.GetPoint(fn.ID)
	if got.Status != StatusInvalid {
		t.Fatalf("status = %q, want invalid", got.Status)
	}
	removed := mgr.ClearInvalidPoints()
	if len(removed) != 3 {
		t.Fatalf("removed = %v, want 3 ids", removed)
	}
	if len(mgr.ListPoints()) != 0 {
		t.Fatalf("points remain after clear: %d", len(mgr.ListPoints()))
	}
}

func TestProgressRemapsToNearestHeading(t *testing.T) {
	mgr, _ := newTestManager(t)
	seedBook(t, mgr)
	if _, err := mgr.SaveProgress("book-1", "ch1", TextAnchor{
		Kind: AnchorParagraph, BlockID: "p3", ScrollFraction: 0.66,
	}); err != nil {
		t.Fatalf("progress: %v", err)
	}

	newChapter := Chapter{
		ID: "ch1", Title: "第一章", Order: 1, Version: 2,
		Blocks: []Block{
			{ID: "h1", Heading: true, Text: "第一章"},
			{ID: "p1", Text: "第一段。"},
			{ID: "h2", Heading: true, Text: "小节"},
			{ID: "p9", Text: "新段落。"},
		},
	}
	if _, _, err := mgr.UpdateChapterContent(newChapter); err != nil {
		t.Fatalf("update: %v", err)
	}
	got, err := mgr.GetProgress("ch1")
	if err != nil {
		t.Fatalf("get progress: %v", err)
	}
	if got.ChapterVersion != 2 {
		t.Fatalf("version = %d, want 2", got.ChapterVersion)
	}
	if got.Anchor.Kind != AnchorHeading || got.Anchor.BlockID != "h2" {
		t.Fatalf("progress fallback = %+v, want heading h2", got.Anchor)
	}
}
