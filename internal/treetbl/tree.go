package treetbl

// Node is one row of the tree table.
type Node struct {
	ID       string `json:"id"`
	ParentID string `json:"parentId"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
}

// Tree is an indexed view of the node forest. The empty parent id denotes a
// root. Children order follows insertion order.
type Tree struct {
	Nodes    map[string]*Node
	Children map[string][]string
	Roots    []string
}

// NewTree builds the index, tolerating unknown parents by attaching them as
// roots so stale data never panics the UI.
func NewTree(nodes []Node) *Tree {
	t := &Tree{
		Nodes:    map[string]*Node{},
		Children: map[string][]string{},
	}
	for i := range nodes {
		n := nodes[i]
		t.Nodes[n.ID] = &n
	}
	for _, n := range nodes {
		if n.ParentID == "" {
			t.Roots = append(t.Roots, n.ID)
		} else if _, ok := t.Nodes[n.ParentID]; ok {
			t.Children[n.ParentID] = append(t.Children[n.ParentID], n.ID)
		} else {
			t.Roots = append(t.Roots, n.ID)
		}
	}
	return t
}

// Has reports whether id exists.
func (t *Tree) Has(id string) bool {
	_, ok := t.Nodes[id]
	return ok
}

// Subtree returns the node id and every descendant id in pre-order.
func (t *Tree) Subtree(id string) []string {
	out := []string{id}
	for _, child := range t.Children[id] {
		out = append(out, t.Subtree(child)...)
	}
	return out
}

// Ancestors returns the path from the root down to the node, excluding the
// node itself. Returns nil for unknown ids.
func (t *Tree) Ancestors(id string) []string {
	if !t.Has(id) {
		return nil
	}
	var path []string
	cur := t.Nodes[id].ParentID
	for cur != "" && t.Has(cur) {
		path = append([]string{cur}, path...)
		cur = t.Nodes[cur].ParentID
	}
	return path
}

// Path returns root-to-node ids including the node itself.
func (t *Tree) Path(id string) []string {
	path := t.Ancestors(id)
	if t.Has(id) {
		// Copy so appending cannot overwrite backing slots shared with
		// other callers of Ancestors.
		path = append([]string(nil), path...)
		path = append(path, id)
	}
	return path
}

// Parent returns the parent id and whether one exists.
func (t *Tree) Parent(id string) (string, bool) {
	n, ok := t.Nodes[id]
	if !ok || n.ParentID == "" {
		return "", false
	}
	return n.ParentID, true
}

// Depth is zero for roots.
func (t *Tree) Depth(id string) int {
	return len(t.Ancestors(id))
}

// NearestVisible walks the root-to-id path and returns the closest id on it
// that is contained in the visible set. A nil visible set means every node
// is visible; an empty (but non-nil) set means no node is visible.
func (t *Tree) NearestVisible(id string, visible map[string]bool) string {
	if visible == nil {
		return id
	}
	// Walk from the node upward: the deepest visible node is the nearest
	// visible ancestor (or the node itself when it stays visible).
	path := t.Path(id)
	for i := len(path) - 1; i >= 0; i-- {
		pid := path[i]
		if visible[pid] {
			return pid
		}
	}
	return ""
}
