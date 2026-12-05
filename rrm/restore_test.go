package rrm

import (
	"errors"
	"testing"
)

func TestRestoreBundleLifecycleAndDiffs(t *testing.T) {
	mgr, _ := newTestManager(t)
	seedBook(t, mgr)
	fn, term, search := createThreePoints(t, mgr)
	if _, err := mgr.SaveProgress("book-1", "ch1",
		TextAnchor{Kind: AnchorParagraph, BlockID: "p1", ScrollFraction: 0.8}); err != nil {
		t.Fatalf("progress: %v", err)
	}

	snap, err := mgr.BuildRestoreBundle("book-1")
	if err != nil {
		t.Fatalf("BuildRestoreBundle: %v", err)
	}
	if len(snap.Items) != 4 {
		t.Fatalf("items = %d, want 4 (3 points + progress)", len(snap.Items))
	}
	if len(snap.UnresolvedIDs) != 4 {
		t.Fatalf("unresolved = %d, want 4", len(snap.UnresolvedIDs))
	}

	// 恢复提示对用户可见时冻结快照。
	visible, err := mgr.MarkVisible(snap.ID)
	if err != nil {
		t.Fatalf("MarkVisible: %v", err)
	}
	if visible.VisibleAt.IsZero() {
		t.Fatal("VisibleAt should be recorded")
	}

	// 差异来源：脚注点应记录与术语、搜索两个来源的差异。
	var fnItem *RestoreItem
	for i := range snap.Items {
		if itemIDOf(snap.Items[i]) == fn.ID {
			fnItem = &snap.Items[i]
		}
	}
	if fnItem == nil || len(fnItem.Diffs) != 2 {
		t.Fatalf("footnote diffs = %+v, want 2 source diffs", fnItem)
	}
	sources := map[SourceTag]bool{}
	for _, d := range fnItem.Diffs {
		sources[d.FromSource] = true
	}
	if !sources[SourceTerm] || !sources[SourceSearch] {
		t.Fatalf("diff sources = %v, want term and search", sources)
	}

	// 恢复一个、放弃一个，未处理列表应保留其余两项。
	if _, err := mgr.RestoreItem(snap.ID, fn.ID); err != nil {
		t.Fatalf("RestoreItem: %v", err)
	}
	if _, err := mgr.DismissItem(snap.ID, term.ID); err != nil {
		t.Fatalf("DismissItem: %v", err)
	}
	dismissed, _ := mgr.GetPoint(term.ID)
	if dismissed.Status != StatusDismissed {
		t.Fatalf("term status = %q, want dismissed", dismissed.Status)
	}
	updated, _ := mgr.GetSnapshot(snap.ID)
	if len(updated.UnresolvedIDs) != 2 {
		t.Fatalf("unresolved after handling = %v, want 2", updated.UnresolvedIDs)
	}
	for _, id := range updated.UnresolvedIDs {
		if id == fn.ID || id == term.ID {
			t.Fatalf("handled id %s still unresolved", id)
		}
	}

	closed, err := mgr.CloseBundle(snap.ID)
	if err != nil || !closed.Closed {
		t.Fatalf("CloseBundle: %v %+v", err, closed)
	}

	// 刷新页面：已放弃的术语点不再进入新恢复提示，且已关闭快照会生成新快照。
	refreshed, err := mgr.BuildRestoreBundle("book-1")
	if err != nil {
		t.Fatalf("refresh bundle: %v", err)
	}
	if refreshed.ID == snap.ID {
		t.Fatal("closed snapshot must not be reused after refresh")
	}
	for _, item := range refreshed.Items {
		if item.Point != nil && item.Point.ID == term.ID {
			t.Fatal("dismissed point must not reappear after refresh")
		}
	}
	// 剩余脚注（已 restore，但点本身未消费）与搜索点 + 进度：恢复项状态仍保留差异来源。
	if len(refreshed.Items) != 3 {
		t.Fatalf("refreshed items = %d, want 3", len(refreshed.Items))
	}
	_ = search
}

func TestRestoreSurvivesReloadFromSameStore(t *testing.T) {
	store := NewMemoryStore()
	mgr, err := NewManager(store, nil)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	seedBook(t, mgr)
	_, term, _ := createThreePoints(t, mgr)

	snap, err := mgr.BuildRestoreBundle("book-1")
	if err != nil {
		t.Fatalf("bundle: %v", err)
	}
	if _, err := mgr.DismissItem(snap.ID, term.ID); err != nil {
		t.Fatalf("dismiss: %v", err)
	}

	// 模拟刷新：用同一持久化存储重新构造管理器。
	reloaded, err := NewManager(store, nil)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	bundle, err := reloaded.BuildRestoreBundle("book-1")
	if err != nil {
		t.Fatalf("reloaded bundle: %v", err)
	}
	for _, item := range bundle.Items {
		if item.Point != nil && item.Point.ID == term.ID {
			t.Fatal("dismissed position restored after reload")
		}
	}
	if _, err := reloaded.GetPoint(term.ID); err != nil {
		t.Fatalf("dismissed point record should still exist: %v", err)
	}
}

func TestConsumedAndUnknownItems(t *testing.T) {
	mgr, _ := newTestManager(t)
	seedBook(t, mgr)
	fn, _, _ := createThreePoints(t, mgr)
	snap, _ := mgr.BuildRestoreBundle("book-1")

	if _, err := mgr.ConsumeReturnPoint(fn.ID); err != nil {
		t.Fatalf("consume: %v", err)
	}
	got, _ := mgr.GetPoint(fn.ID)
	if got.Status != StatusConsumed {
		t.Fatalf("status = %q, want consumed", got.Status)
	}
	if _, err := mgr.RestoreItem(snap.ID, "unknown"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown item want ErrNotFound, got %v", err)
	}
	if _, err := mgr.MarkVisible("missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing snapshot want ErrNotFound, got %v", err)
	}
}
