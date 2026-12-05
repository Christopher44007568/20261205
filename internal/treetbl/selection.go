package treetbl

// CheckState is the effective tri-state of a row.
type CheckState string

const (
	CheckUnchecked     CheckState = "unchecked"     // effective off, not inherited
	CheckExplicit      CheckState = "explicit"      // checked because the user set this node
	CheckInherited     CheckState = "inherited"     // checked because an ancestor is explicit
	CheckExplicitOff   CheckState = "explicit-off"  // user explicitly unchecked an inherited node
	CheckIndeterminate CheckState = "indeterminate" // mixed descendants
)

// Selection stores only exceptions relative to the forest roots:
//   - Checked holds nodes explicitly switched on (whole subtree inherited).
//   - Excluded holds nodes explicitly switched off to cancel an inherited
//     ancestor check.
//
// The two sets are mutually exclusive. A node in neither set inherits the
// nearest checked ancestor, defaulting to unchecked.
type Selection struct {
	Checked  map[string]bool `json:"checked"`
	Excluded map[string]bool `json:"excluded"`
}

// NewSelection returns an empty selection.
func NewSelection() *Selection {
	return &Selection{Checked: map[string]bool{}, Excluded: map[string]bool{}}
}

// IsChecked is the effective on/off answer used for batch operations.
func (s *Selection) IsChecked(tree *Tree, id string) bool {
	on := false
	for _, pid := range tree.Path(id) {
		// The deepest marker on the root-to-node path wins.
		if s.Checked[pid] {
			on = true
		}
		if s.Excluded[pid] {
			on = false
		}
	}
	return on
}

// State classifies a single row for rendering, including the indeterminate
// state for partially selected branches.
func (s *Selection) State(tree *Tree, id string) CheckState {
	switch {
	case s.Excluded[id]:
		return CheckExplicitOff
	case s.Checked[id]:
		return CheckExplicit
	}
	inherited := false
	for _, pid := range tree.Ancestors(id) {
		if s.Checked[pid] {
			inherited = true
		}
		if s.Excluded[pid] {
			inherited = false
		}
	}
	if s.hasMixedChildren(tree, id) {
		return CheckIndeterminate
	}
	if inherited {
		return CheckInherited
	}
	return CheckUnchecked
}

func (s *Selection) hasMixedChildren(tree *Tree, id string) bool {
	kids := tree.Children[id]
	if len(kids) == 0 {
		return false
	}
	first := s.IsChecked(tree, kids[0])
	for _, kid := range kids[1:] {
		if s.IsChecked(tree, kid) != first {
			return true
		}
	}
	return false
}

// Snapshot is an undo point for batch operations.
type Snapshot struct {
	Checked  map[string]bool
	Excluded map[string]bool
}

// Snapshot captures the current explicit sets.
func (s *Selection) Snapshot() Snapshot {
	return Snapshot{Checked: copySet(s.Checked), Excluded: copySet(s.Excluded)}
}

// Restore brings back a snapshot exactly, undoing a whole batch at once.
func (s *Selection) Restore(snap Snapshot) {
	s.Checked = copySet(snap.Checked)
	s.Excluded = copySet(snap.Excluded)
}

func copySet(in map[string]bool) map[string]bool {
	out := make(map[string]bool, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// Toggle flips one node using its effective state and canonicalizes the
// exception sets so inherited rows never carry redundant entries.
func (s *Selection) Toggle(tree *Tree, id string) CheckState {
	s.SetNode(tree, id, !s.IsChecked(tree, id))
	return s.State(tree, id)
}

// SetNode switches one subtree to target, distinguishing an explicit check
// from an exclusion that cancels an inherited parent check.
func (s *Selection) SetNode(tree *Tree, id string, target bool) {
	delete(s.Checked, id)
	delete(s.Excluded, id)
	for _, desc := range tree.Subtree(id)[1:] {
		delete(s.Checked, desc)
		delete(s.Excluded, desc)
	}
	if target {
		// The node now matches an inherited ancestor check. The ancestor
		// marker stays (it may cover sibling branches), but any exclusion on
		// the path above us is redundant.
		for _, pid := range tree.Ancestors(id) {
			delete(s.Excluded, pid)
		}
		s.Checked[id] = true
		return
	}
	if s.inheritsCheck(tree, id) {
		// The node is currently on via an ancestor: record an explicit-off
		// exception instead of silently dropping the parent selection.
		s.Excluded[id] = true
	}
}

func (s *Selection) inheritsCheck(tree *Tree, id string) bool {
	on := false
	for _, pid := range tree.Ancestors(id) {
		if s.Checked[pid] {
			on = true
		}
		if s.Excluded[pid] {
			on = false
		}
	}
	return on
}

// SetBatch applies the same target to many nodes in pre-order and returns a
// snapshot the caller can use to undo the entire batch atomically.
func (s *Selection) SetBatch(tree *Tree, ids []string, target bool) Snapshot {
	snap := s.Snapshot()
	for _, id := range ids {
		if tree.Has(id) {
			s.SetNode(tree, id, target)
		}
	}
	return snap
}

// Prune removes a subtree and drops only the exceptions that belonged to it;
// surviving ancestor exceptions are left untouched.
func (s *Selection) Prune(tree *Tree, id string) {
	for _, gone := range tree.Subtree(id) {
		delete(s.Checked, gone)
		delete(s.Excluded, gone)
	}
}
