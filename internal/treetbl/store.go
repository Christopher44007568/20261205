package treetbl

import "sync"

// Store is the single in-memory application state. All mutations go through
// it so selection exceptions, focus and versioning stay consistent.
type Store struct {
	Mu        sync.RWMutex
	Tree      *Tree
	Selection *Selection
	View      *View
	Version   int
	batches   map[string]Snapshot
	Stage     *Stage
	audit     []AuditEntry
}

// NewStore seeds the app with demo data and an empty selection.
func NewStore(nodes []Node) *Store {
	tree := NewTree(nodes)
	sel := NewSelection()
	return &Store{
		Tree:      tree,
		Selection: sel,
		View:      NewView(tree, sel),
		Version:   1,
		batches:   map[string]Snapshot{},
		Stage:     nil,
	}
}

func (s *Store) bump() {
	s.Version++
}

// AddNode inserts a node. Selection exceptions are unchanged because the new
// subtree starts without any exceptions of its own.
func (s *Store) AddNode(n Node) error {
	return s.addNode(n)
}

func (s *Store) addNode(n Node) error {
	if n.ID == "" {
		return ErrInvalidID
	}
	if s.Tree.Has(n.ID) {
		return ErrDuplicateID
	}
	if n.ParentID != "" && !s.Tree.Has(n.ParentID) {
		return ErrUnknownParent
	}
	s.Tree.Nodes[n.ID] = &n
	if n.ParentID == "" {
		s.Tree.Roots = append(s.Tree.Roots, n.ID)
	} else {
		s.Tree.Tree_Attach(n.ParentID, n.ID)
	}
	s.bump()
	s.View.Refocus()
	return nil
}

// UpdateNode renames or reparents a node. On reparent, exceptions that belong
// exclusively to the moved subtree are pruned so they cannot leak into the
// new branch.
func (s *Store) UpdateNode(id string, name, parentID string, reparent bool) error {
	return s.updateNode(id, name, parentID, reparent)
}

func (s *Store) updateNode(id string, name, parentID string, reparent bool) error {
	n, ok := s.Tree.Nodes[id]
	if !ok {
		return ErrNotFound
	}
	if reparent {
		if parentID != "" && !s.Tree.Has(parentID) {
			return ErrUnknownParent
		}
		for _, pid := range s.Tree.Path(id) {
			if pid == parentID {
				return ErrCycle
			}
		}
		s.Selection.Prune(s.Tree, id)
		s.Tree.Detach(id)
		n.ParentID = parentID
		if parentID == "" {
			s.Tree.Roots = append(s.Tree.Roots, id)
		} else {
			s.Tree.Tree_Attach(parentID, id)
		}
	}
	if name != "" {
		n.Name = name
	}
	s.bump()
	s.View.Refocus()
	return nil
}

// DeleteNode removes a subtree and clears only the exceptions that belonged
// to nodes inside it.
func (s *Store) DeleteNode(id string) error {
	return s.deleteNode(id)
}

func (s *Store) deleteNode(id string) error {
	if !s.Tree.Has(id) {
		return ErrNotFound
	}
	s.Selection.Prune(s.Tree, id)
	gone := map[string]bool{}
	for _, gid := range s.Tree.Subtree(id) {
		gone[gid] = true
	}
	s.Tree.Detach(id)
	for gid := range gone {
		delete(s.Tree.Nodes, gid)
	}
	for pid := range s.Tree.Children {
		kept := s.Tree.Children[pid][:0]
		for _, cid := range s.Tree.Children[pid] {
			if !gone[cid] {
				kept = append(kept, cid)
			}
		}
		if len(kept) == 0 {
			delete(s.Tree.Children, pid)
		} else {
			s.Tree.Children[pid] = kept
		}
	}
	for gid := range gone {
		delete(s.Tree.Children, gid)
		delete(s.View.Expanded, gid)
	}
	roots := s.Tree.Roots[:0]
	for _, rid := range s.Tree.Roots {
		if !gone[rid] {
			roots = append(roots, rid)
		}
	}
	s.Tree.Roots = roots
	s.bump()
	s.View.Refocus()
	return nil
}

// Toggle flips one row and bumps the version.
func (s *Store) Toggle(id string) (CheckState, error) {
	if !s.Tree.Has(id) {
		return "", ErrNotFound
	}
	state := s.Selection.Toggle(s.Tree, id)
	s.bump()
	return state, nil
}

// Batch applies one target to many ids and remembers the original sets so
// the whole batch can be undone together.
func (s *Store) Batch(batchID string, ids []string, target bool) error {
	if batchID == "" {
		return ErrInvalidID
	}
	if _, exists := s.batches[batchID]; exists {
		return ErrDuplicateID
	}
	s.batches[batchID] = s.Selection.SetBatch(s.Tree, ids, target)
	s.bump()
	return nil
}

// UndoBatch restores the exact sets captured before the batch ran.
func (s *Store) UndoBatch(batchID string) error {
	snap, ok := s.batches[batchID]
	if !ok {
		return ErrNotFound
	}
	s.Selection.Restore(snap)
	delete(s.batches, batchID)
	s.bump()
	return nil
}
