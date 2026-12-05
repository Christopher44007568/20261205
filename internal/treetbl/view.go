package treetbl

import "strings"

// Row is one rendered, visible tree-table row.
type Row struct {
	ID         string     `json:"id"`
	Depth      int        `json:"depth"`
	Expandable bool       `json:"expandable"`
	Expanded   bool       `json:"expanded"`
	State      CheckState `json:"state"`
	Node       *Node      `json:"node"`
}

// View holds navigation-only state. Navigation never mutates selection.
type View struct {
	tree     *Tree
	sel      *Selection
	Expanded map[string]bool `json:"expanded"`
	Filter   string          `json:"filter"`
	Focus    string          `json:"focus"`
}

// NewView starts fully collapsed on the first root.
func NewView(tree *Tree, sel *Selection) *View {
	v := &View{tree: tree, sel: sel, Expanded: map[string]bool{}}
	if len(tree.Roots) > 0 {
		v.Focus = tree.Roots[0]
	}
	return v
}

func (v *View) visibleMatches() map[string]bool {
	q := strings.TrimSpace(strings.ToLower(v.Filter))
	if q == "" {
		return nil
	}
	visible := map[string]bool{}
	for id, n := range v.tree.Nodes {
		if strings.Contains(strings.ToLower(n.Name), q) {
			for _, pid := range v.tree.Path(id) {
				visible[pid] = true
			}
		}
	}
	return visible
}

// Rows returns the currently visible rows in display order.
func (v *View) Rows() []Row {
	visible := v.visibleMatches()
	filtered := visible != nil
	rows := []Row{}
	var walk func(id string, depth int)
	walk = func(id string, depth int) {
		kids := v.tree.Children[id]
		expandable := len(kids) > 0
		// Filtering forces every matching branch open; otherwise the
		// user-controlled expanded map decides.
		open := filtered || v.Expanded[id]
		rows = append(rows, Row{
			ID: id, Depth: depth, Expandable: expandable,
			Expanded: open, State: v.sel.State(v.tree, id), Node: v.tree.Nodes[id],
		})
		if open {
			for _, kid := range kids {
				if !filtered || visible[kid] {
					walk(kid, depth+1)
				}
			}
		}
	}
	for _, root := range v.tree.Roots {
		if !filtered || visible[root] {
			walk(root, 0)
		}
	}
	return rows
}

func (v *View) visibleIDs() []string {
	rows := v.Rows()
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	return ids
}

// SetFilter changes the filter and moves focus to the nearest still-visible
// ancestor of the previously focused node (the node itself when visible).
func (v *View) SetFilter(q string) string {
	v.Filter = q
	visible := v.visibleMatches()
	if visible == nil {
		v.Refocus()
		return v.Focus
	}
	target := v.tree.NearestVisible(v.Focus, visible)
	if target == "" {
		// Either no row matches (empty set) or the old focus path has no
		// visible node anymore. Land on the first visible row instead of a
		// hidden node; stays empty when the filter matches nothing.
		target = v.firstVisible()
	}
	v.Focus = target
	return v.Focus
}

func (v *View) firstVisible() string {
	ids := v.visibleIDs()
	if len(ids) == 0 {
		return ""
	}
	return ids[0]
}

// Refocus validates focus after structural updates and falls back to the
// nearest visible ancestor.
func (v *View) Refocus() string {
	if v.Focus != "" && v.tree.Has(v.Focus) {
		visible := v.visibleMatches()
		if visible == nil || visible[v.Focus] {
			return v.Focus
		}
		v.Focus = v.tree.NearestVisible(v.Focus, visible)
	}
	if v.Focus == "" || !v.tree.Has(v.Focus) {
		v.Focus = v.firstVisible()
	}
	return v.Focus
}

// ToggleExpand flips expansion for one branch without touching selection.
func (v *View) ToggleExpand(id string) bool {
	if len(v.tree.Children[id]) == 0 {
		return false
	}
	v.Expanded[id] = !v.Expanded[id]
	return v.Expanded[id]
}

// Navigate handles one key. Horizontal keys change expansion/indent level,
// vertical keys move between visible rows. None of them alter selection.
func (v *View) Navigate(key string) string {
	ids := v.visibleIDs()
	idx := indexOf(ids, v.Focus)
	switch key {
	case "ArrowDown":
		if idx >= 0 && idx < len(ids)-1 {
			v.Focus = ids[idx+1]
		} else if idx < 0 && len(ids) > 0 {
			v.Focus = ids[0]
		}
	case "ArrowUp":
		if idx > 0 {
			v.Focus = ids[idx-1]
		}
	case "ArrowRight":
		if v.Focus != "" && len(v.tree.Children[v.Focus]) > 0 && !v.Expanded[v.Focus] {
			v.Expanded[v.Focus] = true
		} else if idx >= 0 && idx < len(ids)-1 {
			v.Focus = ids[idx+1]
		}
	case "ArrowLeft":
		if v.Focus != "" && v.Expanded[v.Focus] {
			v.Expanded[v.Focus] = false
		} else if parent, ok := v.tree.Parent(v.Focus); ok {
			v.Focus = parent
		}
	case "Home":
		if len(ids) > 0 {
			v.Focus = ids[0]
		}
	case "End":
		if len(ids) > 0 {
			v.Focus = ids[len(ids)-1]
		}
	}
	return v.Focus
}

func indexOf(ids []string, want string) int {
	for i, id := range ids {
		if id == want {
			return i
		}
	}
	return -1
}
