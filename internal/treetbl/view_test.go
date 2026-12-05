package treetbl

import "testing"

func newTestStore() *Store {
	return NewStore([]Node{
		{ID: "r", Name: "root"},
		{ID: "a", ParentID: "r", Name: "alpha"},
		{ID: "a1", ParentID: "a", Name: "alpha-one"},
		{ID: "a2", ParentID: "a", Name: "alpha-two"},
		{ID: "b", ParentID: "r", Name: "beta"},
		{ID: "b1", ParentID: "b", Name: "beta-one"},
	})
}

func visibleIDs(rows []Row) []string {
	out := make([]string, len(rows))
	for i, row := range rows {
		out[i] = row.ID
	}
	return out
}

func TestFilterFocusesNearestVisibleAncestor(t *testing.T) {
	s := newTestStore()
	s.View.Expanded["r"] = true
	s.View.Expanded["a"] = true
	s.View.Focus = "a1"

	// "two" only matches a2; the previously focused a1 disappears.
	focus := s.View.SetFilter("two")
	if focus != "a" {
		t.Fatalf("focus = %s, want nearest visible ancestor a", focus)
	}
	ids := visibleIDs(s.View.Rows())
	want := []string{"r", "a", "a2"}
	if len(ids) != len(want) {
		t.Fatalf("rows = %v, want %v", ids, want)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("rows = %v, want %v", ids, want)
		}
	}

	// Clearing the filter keeps focus on an existing node.
	s.View.SetFilter("")
	if s.View.Focus != "a" {
		t.Fatalf("focus after clear = %s, want a", s.View.Focus)
	}
}

func TestFilterNoMatchFallsBackToFirstRow(t *testing.T) {
	s := newTestStore()
	s.View.Focus = "b1"
	focus := s.View.SetFilter("zzz-no-such-name")
	if focus != "" {
		t.Fatalf("focus = %q, want empty when no rows match", focus)
	}
	if len(s.View.Rows()) != 0 {
		t.Fatal("no rows should be visible without a match")
	}

	// Clearing the filter recovers focus to the first visible row.
	focus = s.View.SetFilter("")
	if focus != "r" {
		t.Fatalf("focus after clearing = %q, want first root r", focus)
	}
}

func TestFilterKeepsFocusWhenNodeStillVisible(t *testing.T) {
	s := newTestStore()
	s.View.Expanded["r"] = true
	s.View.Expanded["a"] = true
	s.View.Focus = "a1"

	// The focused node itself matches, so focus must not move.
	if focus := s.View.SetFilter("one"); focus != "a1" {
		t.Fatalf("focus = %q, want a1 which stays visible", focus)
	}
	// A sibling-only match pushes focus to the nearest visible ancestor.
	if focus := s.View.SetFilter("two"); focus != "a" {
		t.Fatalf("focus = %q, want nearest visible ancestor a", focus)
	}
}

func TestRowsNeverSerializeAsNil(t *testing.T) {
	s := newTestStore()
	s.View.SetFilter("nothing-matches")
	if rows := s.View.Rows(); rows == nil || len(rows) != 0 {
		t.Fatalf("rows = %v, want non-nil empty slice", rows)
	}
}

func TestKeyboardVerticalAndHorizontal(t *testing.T) {
	s := newTestStore()
	s.View.Expanded["r"] = true
	s.View.Focus = "r"

	if got := s.View.Navigate("ArrowDown"); got != "a" {
		t.Fatalf("ArrowDown = %s, want a", got)
	}
	if got := s.View.Navigate("ArrowUp"); got != "r" {
		t.Fatalf("ArrowUp = %s, want r", got)
	}

	// Horizontal: right expands a branch, left collapses then moves to parent.
	s.View.Focus = "a"
	if got := s.View.Navigate("ArrowRight"); got != "a" {
		t.Fatalf("ArrowRight keeps focus = %s, want a while expanding", got)
	}
	if !s.View.Expanded["a"] {
		t.Fatal("ArrowRight must expand the focused branch")
	}
	s.View.Navigate("ArrowLeft")
	if s.View.Expanded["a"] {
		t.Fatal("ArrowLeft must collapse the focused branch first")
	}
	if got := s.View.Navigate("ArrowLeft"); got != "r" {
		t.Fatalf("ArrowLeft on collapsed node = %s, want parent r", got)
	}

	// Vertical movement while expanded steps into children.
	s.View.Expanded["a"] = true
	s.View.Focus = "r"
	s.View.Navigate("ArrowDown")
	if s.View.Focus != "a" {
		t.Fatalf("focus = %s, want a", s.View.Focus)
	}
	s.View.Navigate("ArrowDown")
	if s.View.Focus != "a1" {
		t.Fatalf("focus = %s, want a1", s.View.Focus)
	}
}

func TestNavigationNeverChangesSelection(t *testing.T) {
	s := newTestStore()
	s.Selection.SetNode(s.Tree, "a1", true)
	before := s.Selection.Snapshot()

	for _, key := range []string{"ArrowDown", "ArrowUp", "ArrowLeft", "ArrowRight", "Home", "End"} {
		s.View.Navigate(key)
	}
	s.View.ToggleExpand("a")
	s.View.SetFilter("alpha")

	after := s.Selection.Snapshot()
	if !setsEqual(before.Checked, after.Checked) || !setsEqual(before.Excluded, after.Excluded) {
		t.Fatalf("selection changed during navigation: before=%+v after=%+v", before, after)
	}
}

func setsEqual(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}

func TestFocusAfterDeleteLandsOnNearestAncestor(t *testing.T) {
	s := newTestStore()
	s.View.Expanded["r"] = true
	s.View.Expanded["a"] = true
	s.View.Focus = "a1"

	if err := s.DeleteNode("a"); err != nil {
		t.Fatal(err)
	}
	if s.View.Focus != "r" {
		t.Fatalf("focus = %s, want nearest surviving ancestor r", s.View.Focus)
	}
}
