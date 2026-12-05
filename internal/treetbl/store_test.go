package treetbl

import (
	"errors"
	"testing"
)

func TestDeleteCleansSubtreeOnlyExceptions(t *testing.T) {
	s := newTestStore()
	s.Selection.SetNode(s.Tree, "r", true)
	s.Selection.SetNode(s.Tree, "a1", false)
	s.Selection.SetNode(s.Tree, "b1", false)

	if err := s.DeleteNode("a"); err != nil {
		t.Fatal(err)
	}
	if s.Tree.Has("a") || s.Tree.Has("a1") || s.Tree.Has("a2") {
		t.Fatal("subtree nodes must be gone")
	}
	if s.Selection.Excluded["a1"] {
		t.Fatal("deleted subtree exclusion must be removed")
	}
	if !s.Selection.Excluded["b1"] {
		t.Fatal("surviving exclusion must remain")
	}
	if !s.Selection.Checked["r"] {
		t.Fatal("root explicit check must remain")
	}
}

func TestStoreBatchUndo(t *testing.T) {
	s := newTestStore()
	if err := s.Batch("b1-op", []string{"a1", "a2"}, true); err != nil {
		t.Fatal(err)
	}
	if !s.Selection.IsChecked(s.Tree, "a1") {
		t.Fatal("batch check missing")
	}
	if err := s.UndoBatch("b1-op"); err != nil {
		t.Fatal(err)
	}
	if s.Selection.IsChecked(s.Tree, "a1") {
		t.Fatal("undo did not restore original collection")
	}
	if err := s.UndoBatch("b1-op"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second undo = %v, want ErrNotFound", err)
	}
}

func TestStageIsLocalUntilCommit(t *testing.T) {
	s := newTestStore()
	_, err := s.StageEdit([]StagedChange{{Kind: ChangeAdd, Node: Node{ID: "new", ParentID: "r", Name: "New"}}})
	if err != nil {
		t.Fatal(err)
	}
	if s.Tree.Has("new") {
		t.Fatal("staged change must not mutate committed tree data")
	}
	if s.Stage == nil || s.Stage.BaseVersion != s.Version {
		t.Fatal("stage must pin the base version")
	}

	// A second draft cannot overwrite the pending local buffer.
	if _, err := s.StageEdit(nil); !errors.Is(err, ErrStageExists) {
		t.Fatalf("second stage = %v, want ErrStageExists", err)
	}

	if err := s.Commit(); err != nil {
		t.Fatal(err)
	}
	if !s.Tree.Has("new") || s.Stage != nil {
		t.Fatal("commit must apply the draft and clear it")
	}
}

func TestCommitRejectsConcurrentModification(t *testing.T) {
	s := newTestStore()
	_, err := s.StageEdit([]StagedChange{{Kind: ChangeAdd, Node: Node{ID: "new", ParentID: "r", Name: "New"}}})
	if err != nil {
		t.Fatal(err)
	}

	// Someone else commits a change first, bumping the version.
	if err := s.AddNode(Node{ID: "other", ParentID: "r", Name: "Other"}); err != nil {
		t.Fatal(err)
	}
	err = s.Commit()
	if !errors.Is(err, ErrStaleVersion) {
		t.Fatalf("commit = %v, want ErrStaleVersion", err)
	}
	if s.Tree.Has("new") {
		t.Fatal("failed commit must leave committed data untouched")
	}
	if s.Stage == nil {
		t.Fatal("failed commit must preserve the draft for review")
	}

	if s.DiscardStage(); s.Stage != nil {
		t.Fatal("discard must clear the local draft")
	}
}

func TestUpdateReparentsAndPrunesLocalExceptions(t *testing.T) {
	s := newTestStore()
	s.Selection.SetNode(s.Tree, "a1", true)
	if err := s.UpdateNode("a1", "", "b", true); err != nil {
		t.Fatal(err)
	}
	if s.Selection.Checked["a1"] {
		t.Fatal("reparent must prune exceptions belonging exclusively to the moved node")
	}
	if got := s.Tree.Nodes["a1"].ParentID; got != "b" {
		t.Fatalf("new parent = %s, want b", got)
	}

	if err := s.UpdateNode("a1", "Renamed", "b", false); err != nil {
		t.Fatal(err)
	}
	if s.Tree.Nodes["a1"].Name != "Renamed" {
		t.Fatal("rename without reparent should update the name")
	}
}
