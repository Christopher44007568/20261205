package rrm

import (
	"errors"
	"testing"
	"time"
)

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time {
	c.t = c.t.Add(time.Minute)
	return c.t
}

func newTestManager(t *testing.T) (*Manager, *fakeClock) {
	t.Helper()
	clk := &fakeClock{t: time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)}
	mgr, err := NewManager(NewMemoryStore(), clk.now)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	return mgr, clk
}

func seedBook(t *testing.T, mgr *Manager) {
	t.Helper()
	if _, err := mgr.UpsertBook("book-1", "可复现样例书"); err != nil {
		t.Fatalf("UpsertBook: %v", err)
	}
	ch1 := Chapter{
		ID: "ch1", Title: "第一章 起点", Order: 1, Version: 1,
		Blocks: []Block{
			{ID: "h1", Heading: true, Text: "第一章 起点"},
			{ID: "p1", Text: "这是第一段，包含术语与脚注引用。"},
			{ID: "p2", Text: "这是第二段，搜索命中的关键词位于此处。"},
			{ID: "h2", Heading: true, Text: "1.2 小节标题"},
			{ID: "p3", Text: "第三段位于小节标题之后。"},
		},
	}
	ch2 := Chapter{
		ID: "ch2", Title: "第二章 转折", Order: 2, Version: 1,
		Blocks: []Block{
			{ID: "h1", Heading: true, Text: "第二章 转折"},
			{ID: "p1", Text: "第二章段落内容。"},
		},
	}
	if _, err := mgr.PutChapter(ch1); err != nil {
		t.Fatalf("PutChapter ch1: %v", err)
	}
	if _, err := mgr.PutChapter(ch2); err != nil {
		t.Fatalf("PutChapter ch2: %v", err)
	}
}

func TestCreateReturnPointsBySource(t *testing.T) {
	mgr, _ := newTestManager(t)
	seedBook(t, mgr)

	footnote, err := mgr.CreateReturnPoint(CreatePointInput{
		BookID: "book-1", Source: SourceFootnote, Ref: "fn-3",
		Chapter: "ch1",
		Anchor:  TextAnchor{Kind: AnchorParagraph, BlockID: "p1", ScrollFraction: 0.21},
	})
	if err != nil {
		t.Fatalf("footnote point: %v", err)
	}
	if got := footnote.Current.Anchor.ScrollFraction; got != 0.21 {
		t.Fatalf("scroll fraction = %v, want 0.21", got)
	}

	term, err := mgr.CreateReturnPoint(CreatePointInput{
		BookID: "book-1", Source: SourceTerm, Ref: "重映射",
		Chapter: "ch1",
		Anchor: TextAnchor{
			Kind: AnchorSelection, BlockID: "p2", Quote: "关键词",
			StartRune: 7, EndRune: 10, ScrollFraction: 0.45,
		},
	})
	if err != nil {
		t.Fatalf("term point: %v", err)
	}
	if term.Current.Anchor.Kind != AnchorSelection {
		t.Fatalf("term anchor kind = %q, want selection", term.Current.Anchor.Kind)
	}

	search, err := mgr.CreateReturnPoint(CreatePointInput{
		BookID: "book-1", Source: SourceSearch, Ref: "关键词",
		Chapter: "ch1",
		Anchor:  TextAnchor{Kind: AnchorParagraph, BlockID: "p2", ScrollFraction: 0.62},
	})
	if err != nil {
		t.Fatalf("search point: %v", err)
	}

	points := mgr.ListPoints()
	if len(points) != 3 {
		t.Fatalf("points = %d, want 3", len(points))
	}
	if points[0].ID != footnote.ID || points[2].ID != search.ID {
		t.Fatalf("points not sorted by id: %+v", points)
	}
}

func TestSourceAnchorValidation(t *testing.T) {
	mgr, _ := newTestManager(t)
	seedBook(t, mgr)

	if _, err := mgr.CreateReturnPoint(CreatePointInput{
		BookID: "book-1", Source: SourceFootnote, Ref: "fn-1",
		Chapter: "ch1", Anchor: TextAnchor{Kind: AnchorSelection, BlockID: "p1"},
	}); err == nil {
		t.Fatal("footnote with selection anchor should fail")
	}
	if _, err := mgr.CreateReturnPoint(CreatePointInput{
		BookID: "book-1", Source: SourceTerm, Ref: "词",
		Chapter: "ch1", Anchor: TextAnchor{Kind: AnchorParagraph, BlockID: "p1"},
	}); err == nil {
		t.Fatal("term with paragraph anchor should fail")
	}
	if _, err := mgr.CreateReturnPoint(CreatePointInput{
		BookID: "book-1", Source: SourceSearch, Ref: "x",
		Chapter: "ch1", Anchor: TextAnchor{Kind: AnchorParagraph, BlockID: "missing"},
	}); !errors.Is(err, ErrNotFound) && err == nil {
		t.Fatal("missing block should error")
	}
}

func TestProgressSaveAndDismiss(t *testing.T) {
	mgr, _ := newTestManager(t)
	seedBook(t, mgr)

	prog, err := mgr.SaveProgress("book-1", "ch1", TextAnchor{
		Kind: AnchorParagraph, BlockID: "p3", ScrollFraction: 1.4,
	})
	if err != nil {
		t.Fatalf("SaveProgress: %v", err)
	}
	if prog.Anchor.ScrollFraction != 1 {
		t.Fatalf("scroll not clamped: %v", prog.Anchor.ScrollFraction)
	}
	if prog.ChapterVersion != 1 {
		t.Fatalf("chapter version = %d, want 1", prog.ChapterVersion)
	}

	if err := mgr.DismissProgress("ch1"); err != nil {
		t.Fatalf("DismissProgress: %v", err)
	}
	if _, err := mgr.GetProgress("ch1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after dismiss want ErrNotFound, got %v", err)
	}
}
