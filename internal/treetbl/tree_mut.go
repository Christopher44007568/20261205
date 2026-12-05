package treetbl

// Tree_Attach appends child to parent's child list.
func (t *Tree) Tree_Attach(parentID, childID string) {
	t.Children[parentID] = append(t.Children[parentID], childID)
}

// Detach removes id from its parent's child list or the roots.
func (t *Tree) Detach(id string) {
	n, ok := t.Nodes[id]
	if !ok {
		// Node already gone: only the root list may still reference it.
		t.Roots = removeID(t.Roots, id)
		return
	}
	if n.ParentID == "" {
		t.Roots = removeID(t.Roots, id)
		return
	}
	t.Children[n.ParentID] = removeID(t.Children[n.ParentID], id)
	if len(t.Children[n.ParentID]) == 0 {
		delete(t.Children, n.ParentID)
	}
}

func removeID(ids []string, want string) []string {
	out := ids[:0]
	for _, id := range ids {
		if id != want {
			out = append(out, id)
		}
	}
	return out
}
