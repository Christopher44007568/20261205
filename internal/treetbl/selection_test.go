package treetbl

import "testing"

func testTree() *Tree {
	return NewTree([]Node{
		{ID: "r", Name: "root"},
		{ID: "a", ParentID: "r", Name: "a"},
		{ID: "a1", ParentID: "a", Name: "a1"},
		{ID: "a2", ParentID: "a", Name: "a2"},
		{ID: "b", ParentID: "r", Name: "b"},
		{ID: "b1", ParentID: "b", Name: "b1"},
	})
}

func TestExplicitVsInheritedSelection(t *testing.T) {
	tree := testTree()
	sel := NewSelection()

	if got := sel.State(tree, "r"); got != CheckUnchecked {
		t.Fatalf("empty state = %s, want unchecked", got)
	}

	sel.SetNode(tree, "a", true)
	if got := sel.State(tree, "a"); got != CheckExplicit {
		t.Fatalf("a state = %s, want explicit", got)
	}
	if got := sel.State(tree, "a1"); got != CheckInherited {
		t.Fatalf("a1 state = %s, want inherited", got)
	}
	if !sel.IsChecked(tree, "a2") {
		t.Fatal("a2 should be effectively checked via inheritance")
	}
	if sel.IsChecked(tree, "b1") {
		t.Fatal("sibling branch must not inherit")
	}
}

func TestExclusionCancelsInheritance(t *testing.T) {
	tree := testTree()
	sel := NewSelection()

	sel.SetNode(tree, "r", true)
	if !sel.IsChecked(tree, "a1") {
		t.Fatal("whole tree should be checked")
	}

	sel.SetNode(tree, "a1", false)
	if sel.IsChecked(tree, "a1") {
		t.Fatal("a1 explicit-off must win over inherited check")
	}
	if got := sel.State(tree, "a1"); got != CheckExplicitOff {
		t.Fatalf("a1 state = %s, want explicit-off", got)
	}
	if !sel.IsChecked(tree, "a2") {
		t.Fatal("a2 stays inherited")
	}
	if !sel.Excluded["a1"] || sel.Checked["a1"] {
		t.Fatal("exclusion must be stored in Excluded, never Checked")
	}

	// Re-checking the node removes the exclusion.
	sel.SetNode(tree, "a1", true)
	if sel.Excluded["a1"] {
		t.Fatal("re-check must clear the exclusion")
	}
}

func TestIndeterminateParent(t *testing.T) {
	tree := testTree()
	sel := NewSelection()

	sel.SetNode(tree, "a1", true)
	sel.SetNode(tree, "a2", false) // no inherited check, so no exclusion entry
	if got := sel.State(tree, "a"); got != CheckIndeterminate {
		t.Fatalf("a state = %s, want indeterminate", got)
	}

	sel.SetNode(tree, "a2", true)
	if got := sel.State(tree, "a"); got != CheckUnchecked {
		t.Fatalf("a state = %s, want unchecked (children fully on, a itself off)", got)
	}
}

func TestToggleCyclesAndCanonicalizes(t *testing.T) {
	tree := testTree()
	sel := NewSelection()

	sel.Toggle(tree, "r")  // whole tree on
	sel.Toggle(tree, "a1") // inherited -> off exclusion
	if !sel.Excluded["a1"] {
		t.Fatal("toggle off an inherited node must create exclusion")
	}
	sel.Toggle(tree, "a1") // back on: exclusion removed, node becomes explicit
	if sel.Excluded["a1"] || !sel.Checked["a1"] {
		t.Fatal("re-checked node must be explicit and lose its exclusion")
	}
	if !sel.Checked["r"] {
		t.Fatal("ancestor check must stay to cover sibling branches")
	}

	sel.Toggle(tree, "r") // all off: sets must be empty again
	if len(sel.Checked) != 0 || len(sel.Excluded) != 0 {
		t.Fatalf("sets not canonical after full toggle: %+v", sel)
	}
}

func TestBatchUndoRestoresOriginalSet(t *testing.T) {
	tree := testTree()
	sel := NewSelection()
	sel.SetNode(tree, "b", true)

	snap := sel.SetBatch(tree, []string{"a1", "a2"}, true)
	if !sel.IsChecked(tree, "a1") || !sel.IsChecked(tree, "a2") {
		t.Fatal("batch selection must apply to every id")
	}

	sel.Restore(snap)
	if sel.IsChecked(tree, "a1") {
		t.Fatal("undo must restore the pre-batch collection exactly")
	}
	if !sel.IsChecked(tree, "b") || !sel.Checked["b"] {
		t.Fatal("undo must preserve unrelated explicit selection")
	}
}

func TestPruneDropsOnlySubtreeExceptions(t *testing.T) {
	tree := testTree()
	sel := NewSelection()

	sel.SetNode(tree, "r", true)
	sel.SetNode(tree, "a1", false) // exclusion belonging to the deleted subtree
	sel.SetNode(tree, "b1", false) // exclusion in a surviving branch

	sel.Prune(tree, "a")
	if sel.Excluded["a1"] {
		t.Fatal("exclusion of a deleted node must be cleared")
	}
	if !sel.Excluded["b1"] {
		t.Fatal("surviving branch exceptions must be retained")
	}
	if !sel.Checked["r"] {
		t.Fatal("ancestor explicit selection must survive the prune")
	}
}
